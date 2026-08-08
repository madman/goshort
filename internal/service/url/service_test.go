package urlservice_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	localcache "github.com/madman/goshort/internal/cache/local"
	rediscache "github.com/madman/goshort/internal/cache/redis"
	"github.com/madman/goshort/internal/config"
	domainurl "github.com/madman/goshort/internal/domain/url"
	"github.com/madman/goshort/internal/resilience"
	urlservice "github.com/madman/goshort/internal/service/url"
)

type mockRepo struct {
	saveFunc      func(ctx context.Context, u *domainurl.URL) error
	getByCodeFunc func(ctx context.Context, code string) (*domainurl.URL, error)
}

func (m *mockRepo) Save(ctx context.Context, u *domainurl.URL) error {
	if m.saveFunc != nil {
		return m.saveFunc(ctx, u)
	}
	return nil
}

func (m *mockRepo) GetByCode(ctx context.Context, code string) (*domainurl.URL, error) {
	if m.getByCodeFunc != nil {
		return m.getByCodeFunc(ctx, code)
	}
	return nil, domainurl.ErrURLNotFound
}

func newTestService(t *testing.T, repo domainurl.Repository) (urlservice.Service, localcache.Cache, rediscache.Cache, *miniredis.Miniredis) {
	mr := miniredis.RunT(t)

	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})
	t.Cleanup(func() {
		client.Close()
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{
		LocalCacheMaxItems:    100,
		LocalCacheTTL:         1 * time.Minute,
		NegativeCacheTTL:      1 * time.Minute,
		RedisCacheTTL:         15 * time.Minute,
		RedisNegativeCacheTTL: 15 * time.Second,
		RedisTimeout:          100 * time.Millisecond,
		RedisCBMaxFailures:    3,
		RedisCBResetTimeout:   5 * time.Second,
		RedisJitterPercent:    0.10,
	}

	cb := resilience.NewCircuitBreaker(resilience.Config{
		Name:        "test-redis-cb",
		MaxFailures: cfg.RedisCBMaxFailures,
		Logger:      logger,
	})

	rCache := rediscache.NewCache(client, cb, cfg, logger)
	lCache := localcache.NewCache(cfg)

	svc := urlservice.NewService(urlservice.ServiceParams{
		Repo:       repo,
		LocalCache: lCache,
		RedisCache: rCache,
		Cfg:        cfg,
		Logger:     logger,
	})
	return svc, lCache, rCache, mr
}

func TestURLService_CreateURL_Success(t *testing.T) {
	saved := false

	repo := &mockRepo{
		saveFunc: func(ctx context.Context, u *domainurl.URL) error {
			saved = true
			if u.TargetURL != "https://example.com/test" {
				t.Errorf("unexpected target URL: %s", u.TargetURL)
			}
			return nil
		},
	}

	svc, _, rCache, _ := newTestService(t, repo)
	res, err := svc.CreateURL(context.Background(), "https://example.com/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !saved {
		t.Errorf("expected repo.Save to be called")
	}

	if len(res.Code) != 8 {
		t.Errorf("expected code length 8, got %d", len(res.Code))
	}

	// Verify Redis shared cache is primed on creation
	uRedis, _, hit := rCache.Get(context.Background(), res.Code)
	if !hit {
		t.Errorf("expected Redis cache to be primed on URL creation")
	}
	if uRedis != nil && uRedis.TargetURL != "https://example.com/test" {
		t.Errorf("expected primed target URL https://example.com/test, got %s", uRedis.TargetURL)
	}
}

func TestURLService_CreateURL_InvalidScheme(t *testing.T) {
	repo := &mockRepo{}
	svc, _, _, _ := newTestService(t, repo)

	invalidURLs := []string{
		"ftp://example.com",
		"javascript:alert(1)",
		"invalid-url",
		"",
	}

	for _, invalidURL := range invalidURLs {
		_, err := svc.CreateURL(context.Background(), invalidURL, nil)
		if err == nil {
			t.Errorf("expected error for invalid URL %q, got nil", invalidURL)
		}
		if !errors.Is(err, domainurl.ErrInvalidURL) {
			t.Errorf("expected ErrInvalidURL, got %v", err)
		}
	}
}

func TestURLService_CreateURL_CollisionRetrySuccess(t *testing.T) {
	attempts := 0

	repo := &mockRepo{
		saveFunc: func(ctx context.Context, u *domainurl.URL) error {
			attempts++
			if attempts < 3 {
				return domainurl.ErrCodeCollision
			}
			return nil
		},
	}

	svc, _, _, _ := newTestService(t, repo)
	res, err := svc.CreateURL(context.Background(), "https://example.com/retry", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if attempts != 3 {
		t.Errorf("expected 3 save attempts, got %d", attempts)
	}
	if res == nil {
		t.Errorf("expected non-nil response")
	}
}

func TestURLService_CreateURL_MaxCollisionsExceeded(t *testing.T) {
	repo := &mockRepo{
		saveFunc: func(ctx context.Context, u *domainurl.URL) error {
			return domainurl.ErrCodeCollision
		},
	}

	svc, _, _, _ := newTestService(t, repo)
	_, err := svc.CreateURL(context.Background(), "https://example.com/always-collide", nil)
	if err == nil {
		t.Fatalf("expected error when max retries exceeded, got nil")
	}

	if !errors.Is(err, domainurl.ErrCodeCollision) {
		t.Errorf("expected ErrCodeCollision, got %v", err)
	}
}

func TestURLService_GetURL_Success_L1_L2_DB(t *testing.T) {
	repoCalls := 0
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			repoCalls++
			return &domainurl.URL{
				Code:      code,
				TargetURL: "https://example.com/target",
				Status:    domainurl.StatusActive,
				CreatedAt: time.Now().UTC(),
			}, nil
		},
	}

	svc, lCache, rCache, _ := newTestService(t, repo)
	code := "aZ4m81Qx"

	// 1st request: Misses L1 and L2 -> Queries DB (repoCalls = 1), primes L1 and L2
	u, err := svc.GetURL(context.Background(), code)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u.TargetURL != "https://example.com/target" {
		t.Errorf("expected target URL https://example.com/target, got %s", u.TargetURL)
	}
	if repoCalls != 1 {
		t.Errorf("expected 1 repo call, got %d", repoCalls)
	}

	// 2nd request: Hits L1 (repoCalls remains 1)
	u2, err2 := svc.GetURL(context.Background(), code)
	if err2 != nil {
		t.Fatalf("unexpected error on second call: %v", err2)
	}
	if u2.TargetURL != "https://example.com/target" {
		t.Errorf("expected cached target URL, got %s", u2.TargetURL)
	}
	if repoCalls != 1 {
		t.Errorf("expected repo calls to remain 1 on L1 hit, got %d", repoCalls)
	}

	// Flush L1 local cache to simulate L1 miss, forcing L2 (Redis) check
	lCache.Delete(code)

	// 3rd request: Misses L1 -> Hits L2 (repoCalls remains 1), re-primes L1
	u3, err3 := svc.GetURL(context.Background(), code)
	if err3 != nil {
		t.Fatalf("unexpected error on L2 hit call: %v", err3)
	}
	if u3.TargetURL != "https://example.com/target" {
		t.Errorf("expected cached target URL from L2, got %s", u3.TargetURL)
	}
	if repoCalls != 1 {
		t.Errorf("expected repo calls to remain 1 on L2 hit, got %d", repoCalls)
	}

	// Verify L1 is re-primed after L2 hit
	lMetrics := lCache.Metrics()
	if lMetrics.Hits != 1 {
		t.Errorf("expected 1 local cache hit, got %d", lMetrics.Hits)
	}

	// Verify Redis hit
	uRedis, _, rHit := rCache.Get(context.Background(), code)
	if !rHit || uRedis == nil {
		t.Errorf("expected positive L2 hit in Redis")
	}
}

func TestURLService_GetURL_NegativeCaching(t *testing.T) {
	repoCalls := 0
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			repoCalls++
			return nil, domainurl.ErrURLNotFound
		},
	}

	svc, lCache, _, _ := newTestService(t, repo)
	_, err := svc.GetURL(context.Background(), "notexist")
	if !errors.Is(err, domainurl.ErrURLNotFound) {
		t.Errorf("expected ErrURLNotFound, got %v", err)
	}
	if repoCalls != 1 {
		t.Errorf("expected 1 repo call, got %d", repoCalls)
	}

	// Second request should hit negative cache
	_, err2 := svc.GetURL(context.Background(), "notexist")
	if !errors.Is(err2, domainurl.ErrURLNotFound) {
		t.Errorf("expected ErrURLNotFound on cached negative hit, got %v", err2)
	}
	if repoCalls != 1 {
		t.Errorf("expected repo calls to remain 1 for negative cache hit, got %d", repoCalls)
	}

	metrics := lCache.Metrics()
	if metrics.NegativeHits != 1 {
		t.Errorf("expected 1 negative hit, got %d", metrics.NegativeHits)
	}
}

func TestURLService_GetURL_DatabaseErrorNotCached(t *testing.T) {
	repoCalls := 0
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			repoCalls++
			return nil, domainurl.ErrDatabaseUnavailable
		},
	}

	svc, _, _, _ := newTestService(t, repo)
	_, err := svc.GetURL(context.Background(), "dbdown11")
	if !errors.Is(err, domainurl.ErrDatabaseUnavailable) {
		t.Errorf("expected ErrDatabaseUnavailable, got %v", err)
	}

	// Second request should query repo again (not cached)
	_, err2 := svc.GetURL(context.Background(), "dbdown11")
	if !errors.Is(err2, domainurl.ErrDatabaseUnavailable) {
		t.Errorf("expected ErrDatabaseUnavailable on second attempt, got %v", err2)
	}
	if repoCalls != 2 {
		t.Errorf("expected 2 repo calls because DB errors are not cached, got %d", repoCalls)
	}
}

func TestURLService_GetURL_DegradedMode_DBUnavailableWithCacheHit(t *testing.T) {
	repoCalls := 0
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			repoCalls++
			return nil, domainurl.ErrDatabaseUnavailable
		},
	}

	svc, _, rCache, _ := newTestService(t, repo)
	code := "degraded1"

	// Pre-populate L2 Redis cache
	u := &domainurl.URL{
		Code:      code,
		TargetURL: "https://example.com/degraded",
		Status:    domainurl.StatusActive,
	}
	_ = rCache.Set(context.Background(), code, u, nil, 10*time.Minute)

	// Even though DB returns ErrDatabaseUnavailable, L2 hit provides graceful degradation with 200 OK / redirect URL!
	gotURL, err := svc.GetURL(context.Background(), code)
	if err != nil {
		t.Fatalf("expected successful redirect URL during DB outage via cache hit, got %v", err)
	}
	if gotURL.TargetURL != "https://example.com/degraded" {
		t.Errorf("expected target URL https://example.com/degraded, got %s", gotURL.TargetURL)
	}
	if repoCalls != 0 {
		t.Errorf("expected 0 DB calls when served from L2 cache, got %d", repoCalls)
	}
}

func TestURLService_GetURL_Singleflight(t *testing.T) {
	var repoCalls atomic.Int32
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			repoCalls.Add(1)
			time.Sleep(20 * time.Millisecond)
			return &domainurl.URL{
				Code:      code,
				TargetURL: "https://example.com/singleflight",
				Status:    domainurl.StatusActive,
			}, nil
		},
	}

	svc, _, _, _ := newTestService(t, repo)
	var wg sync.WaitGroup
	concurrentReqs := 10

	for i := 0; i < concurrentReqs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u, err := svc.GetURL(context.Background(), "sfcode")
			if err != nil {
				t.Errorf("unexpected error in concurrent GetURL: %v", err)
			}
			if u.TargetURL != "https://example.com/singleflight" {
				t.Errorf("unexpected target URL: %s", u.TargetURL)
			}
		}()
	}
	wg.Wait()

	if repoCalls.Load() != 1 {
		t.Errorf("expected singleflight to reduce repo calls to 1, got %d", repoCalls.Load())
	}
}

func TestURLService_GetURL_Expired(t *testing.T) {
	past := time.Now().UTC().Add(-10 * time.Minute)

	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return &domainurl.URL{
				Code:      code,
				TargetURL: "https://example.com/expired",
				Status:    domainurl.StatusActive,
				ExpiresAt: &past,
			}, nil
		},
	}

	svc, _, _, _ := newTestService(t, repo)
	_, err := svc.GetURL(context.Background(), "expired1")
	if !errors.Is(err, domainurl.ErrURLExpired) {
		t.Errorf("expected ErrURLExpired, got %v", err)
	}
}

func TestURLService_GetURL_Blocked(t *testing.T) {
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return &domainurl.URL{
				Code:      code,
				TargetURL: "https://example.com/blocked",
				Status:    domainurl.StatusBlocked,
			}, nil
		},
	}

	svc, _, _, _ := newTestService(t, repo)
	_, err := svc.GetURL(context.Background(), "blocked1")
	if !errors.Is(err, domainurl.ErrURLBlocked) {
		t.Errorf("expected ErrURLBlocked, got %v", err)
	}
}
