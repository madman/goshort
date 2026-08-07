package localcache_test

import (
	"sync"
	"testing"
	"time"

	"github.com/madman/goshort/internal/cache/local"
	"github.com/madman/goshort/internal/config"
	domainurl "github.com/madman/goshort/internal/domain/url"
)

func TestLocalCache_SetAndGet(t *testing.T) {
	cfg := &config.Config{LocalCacheMaxItems: 10}
	c := localcache.NewCache(cfg)

	// Miss initial
	_, _, hit := c.Get("abc")
	if hit {
		t.Fatal("expected cache miss for non-existent key")
	}

	u := &domainurl.URL{
		Code:      "abc",
		TargetURL: "https://example.com",
		Status:    domainurl.StatusActive,
	}

	// Set positive entry
	c.Set("abc", u, nil, 1*time.Minute)

	got, err, hit := c.Get("abc")
	if !hit {
		t.Fatal("expected cache hit for key abc")
	}
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if got.TargetURL != u.TargetURL {
		t.Errorf("expected target URL %s, got %s", u.TargetURL, got.TargetURL)
	}

	metrics := c.Metrics()
	if metrics.Hits != 1 {
		t.Errorf("expected 1 hit, got %d", metrics.Hits)
	}
	if metrics.Misses != 1 {
		t.Errorf("expected 1 miss, got %d", metrics.Misses)
	}
}

func TestLocalCache_NegativeCache(t *testing.T) {
	cfg := &config.Config{LocalCacheMaxItems: 10}
	c := localcache.NewCache(cfg)

	c.Set("missing", nil, domainurl.ErrURLNotFound, 1*time.Minute)

	got, err, hit := c.Get("missing")
	if !hit {
		t.Fatal("expected hit for negative cached item")
	}
	if got != nil {
		t.Errorf("expected nil URL for negative cache hit, got %v", got)
	}
	if err != domainurl.ErrURLNotFound {
		t.Errorf("expected ErrURLNotFound, got %v", err)
	}

	metrics := c.Metrics()
	if metrics.NegativeHits != 1 {
		t.Errorf("expected 1 negative hit, got %d", metrics.NegativeHits)
	}
}

func TestLocalCache_TTLExpiration(t *testing.T) {
	cfg := &config.Config{LocalCacheMaxItems: 10}
	c := localcache.NewCache(cfg)

	u := &domainurl.URL{Code: "exp", TargetURL: "https://example.com"}
	c.Set("exp", u, nil, 10*time.Millisecond)

	time.Sleep(20 * time.Millisecond)

	_, _, hit := c.Get("exp")
	if hit {
		t.Fatal("expected cache miss for expired key")
	}
}

func TestLocalCache_LRUEviction(t *testing.T) {
	cfg := &config.Config{LocalCacheMaxItems: 2}
	c := localcache.NewCache(cfg)

	c.Set("k1", &domainurl.URL{Code: "k1"}, nil, 1*time.Minute)
	c.Set("k2", &domainurl.URL{Code: "k2"}, nil, 1*time.Minute)

	// Access k1 to make it most recently used
	_, _, _ = c.Get("k1")

	// Set k3, should evict k2 (least recently used)
	c.Set("k3", &domainurl.URL{Code: "k3"}, nil, 1*time.Minute)

	_, _, hitK2 := c.Get("k2")
	if hitK2 {
		t.Error("expected k2 to be evicted")
	}

	_, _, hitK1 := c.Get("k1")
	if !hitK1 {
		t.Error("expected k1 to remain in cache")
	}

	metrics := c.Metrics()
	if metrics.Evictions != 1 {
		t.Errorf("expected 1 eviction, got %d", metrics.Evictions)
	}
}

func TestLocalCache_Delete(t *testing.T) {
	cfg := &config.Config{LocalCacheMaxItems: 10}
	c := localcache.NewCache(cfg)

	c.Set("k1", &domainurl.URL{Code: "k1"}, nil, 1*time.Minute)
	c.Delete("k1")

	_, _, hit := c.Get("k1")
	if hit {
		t.Error("expected k1 to be deleted")
	}
}

func TestLocalCache_Concurrency(t *testing.T) {
	cfg := &config.Config{LocalCacheMaxItems: 100}
	c := localcache.NewCache(cfg)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := "key"
			u := &domainurl.URL{Code: key}
			c.Set(key, u, nil, 50*time.Millisecond)
			c.Get(key)
			c.Delete(key)
		}(i)
	}
	wg.Wait()
}
