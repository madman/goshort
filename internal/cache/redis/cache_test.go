//go:build integration

package rediscache

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/madman/goshort/internal/config"
	domainurl "github.com/madman/goshort/internal/domain/url"
	"github.com/madman/goshort/internal/resilience"
)

func setupTestRedis(t *testing.T) (*miniredis.Miniredis, Cache, *resilience.CircuitBreaker) {
	mr := miniredis.RunT(t)

	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})
	t.Cleanup(func() {
		client.Close()
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{
		RedisTimeout:        100 * time.Millisecond,
		RedisJitterPercent:  0.10,
		RedisCBMaxFailures:  2,
		RedisCBResetTimeout: 50 * time.Millisecond,
	}

	cb := resilience.NewCircuitBreaker(resilience.Config{
		Name:         "test-redis-cb",
		MaxFailures:  cfg.RedisCBMaxFailures,
		ResetTimeout: cfg.RedisCBResetTimeout,
		Logger:       logger,
	})

	cache := NewCache(client, cb, cfg, logger)
	return mr, cache, cb
}

func TestRedisCache_SetAndGet_Positive(t *testing.T) {
	_, cache, _ := setupTestRedis(t)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Millisecond)
	expiresAt := now.Add(1 * time.Hour)
	u := &domainurl.URL{
		Code:      "abc1234",
		TargetURL: "https://example.com/test",
		Status:    domainurl.StatusActive,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: &expiresAt,
	}

	err := cache.Set(ctx, u.Code, u, nil, 10*time.Minute)
	if err != nil {
		t.Fatalf("expected no error setting item, got %v", err)
	}

	gotURL, gotErr, hit := cache.Get(ctx, u.Code)
	if !hit {
		t.Fatalf("expected cache hit, got miss")
	}
	if gotErr != nil {
		t.Fatalf("expected nil error on hit, got %v", gotErr)
	}
	if gotURL.Code != u.Code || gotURL.TargetURL != u.TargetURL {
		t.Errorf("got url mismatch: %+v vs %+v", gotURL, u)
	}
}

func TestRedisCache_SetAndGet_Negative(t *testing.T) {
	_, cache, _ := setupTestRedis(t)
	ctx := context.Background()

	code := "nonexistent"
	err := cache.Set(ctx, code, nil, domainurl.ErrURLNotFound, 1*time.Minute)
	if err != nil {
		t.Fatalf("expected no error setting negative cache, got %v", err)
	}

	gotURL, gotErr, hit := cache.Get(ctx, code)
	if !hit {
		t.Fatalf("expected negative cache hit, got miss")
	}
	if gotURL != nil {
		t.Errorf("expected nil url on negative hit, got %+v", gotURL)
	}
	if gotErr != domainurl.ErrURLNotFound {
		t.Errorf("expected ErrURLNotFound on negative hit, got %v", gotErr)
	}
}

func TestRedisCache_Get_Miss(t *testing.T) {
	_, cache, _ := setupTestRedis(t)
	ctx := context.Background()

	gotURL, gotErr, hit := cache.Get(ctx, "missingcode")
	if hit {
		t.Errorf("expected cache miss, got hit")
	}
	if gotURL != nil || gotErr != nil {
		t.Errorf("expected nil url and error on miss, got url=%v err=%v", gotURL, gotErr)
	}
}

func TestRedisCache_Delete(t *testing.T) {
	_, cache, _ := setupTestRedis(t)
	ctx := context.Background()

	u := &domainurl.URL{
		Code:      "del123",
		TargetURL: "https://example.com",
		Status:    domainurl.StatusActive,
	}

	_ = cache.Set(ctx, u.Code, u, nil, 10*time.Minute)
	_, _, hitBefore := cache.Get(ctx, u.Code)
	if !hitBefore {
		t.Fatalf("expected hit before delete")
	}

	err := cache.Delete(ctx, u.Code)
	if err != nil {
		t.Fatalf("expected no error deleting key, got %v", err)
	}

	_, _, hitAfter := cache.Get(ctx, u.Code)
	if hitAfter {
		t.Errorf("expected miss after delete, got hit")
	}
}

func TestRedisCache_CircuitBreaker_Open(t *testing.T) {
	mr, cache, cb := setupTestRedis(t)
	ctx := context.Background()

	// Close miniredis connection to force errors
	mr.Close()

	// Trigger failures to trip Circuit Breaker
	_, _, _ = cache.Get(ctx, "k1")
	_, _, _ = cache.Get(ctx, "k2")

	if cb.State() != resilience.StateOpen {
		t.Fatalf("expected circuit breaker state OPEN, got %v", cb.State())
	}

	// Subsequent Get/Set while Circuit Breaker is OPEN should fail fast without hanging
	start := time.Now()
	_, _, hit := cache.Get(ctx, "k3")
	duration := time.Since(start)

	if hit {
		t.Errorf("expected hit=false when circuit breaker open")
	}
	if duration > 10*time.Millisecond {
		t.Errorf("expected fail-fast execution, took %v", duration)
	}

	setErr := cache.Set(ctx, "k3", &domainurl.URL{Code: "k3"}, nil, 10*time.Minute)
	if setErr != nil {
		t.Errorf("expected Set to fail-silent when circuit breaker open, got %v", setErr)
	}
}

func TestRedisCache_TTL_Jitter(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{
		RedisJitterPercent: 0.20, // 20% jitter
	}
	rc := &RedisCache{
		cfg:    cfg,
		logger: logger,
	}

	baseTTL := 100 * time.Second
	for i := 0; i < 100; i++ {
		jittered := rc.calculateJitteredTTL(baseTTL)
		if jittered < baseTTL {
			t.Errorf("jittered TTL %v should be >= base TTL %v", jittered, baseTTL)
		}
		maxAllowed := time.Duration(float64(baseTTL) * 1.201) // 120% + small epsilon
		if jittered > maxAllowed {
			t.Errorf("jittered TTL %v exceeded max allowed %v", jittered, maxAllowed)
		}
	}
}
