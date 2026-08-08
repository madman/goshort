//go:build integration

package rediscache_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"go.uber.org/fx/fxtest"

	rediscache "github.com/madman/goshort/internal/cache/redis"
	"github.com/madman/goshort/internal/config"
	domainurl "github.com/madman/goshort/internal/domain/url"
)

func TestRedisLifecycleIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	cfg := config.LoadConfig()
	cfg.RedisTimeout = 2 * time.Second

	lc := fxtest.NewLifecycle(t)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	client, err := rediscache.NewClient(lc, cfg, logger)
	if err != nil {
		t.Fatalf("failed to construct redis client: %v", err)
	}

	startCtx, cancelStart := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelStart()

	if err := lc.Start(startCtx); err != nil {
		t.Skipf("skipping test as Redis is unreachable at %s: %v", cfg.RedisAddr, err)
	}

	pingCtx, cancelPing := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancelPing()
	if err := client.Ping(pingCtx).Err(); err != nil {
		t.Skipf("skipping test as Redis server is unreachable at %s (run 'docker-compose up -d' to start infrastructure): %v", cfg.RedisAddr, err)
	}

	cmdable := rediscache.NewCmdable(client)
	cb := rediscache.NewCircuitBreaker(cfg, logger)
	cache := rediscache.NewCache(cmdable, cb, cfg, logger)

	ctx := context.Background()
	u := &domainurl.URL{
		Code:      "integration1",
		TargetURL: "https://example.com/integration",
		Status:    domainurl.StatusActive,
		CreatedAt: time.Now().UTC(),
	}

	// Test Set & Get on real Redis server
	if setErr := cache.Set(ctx, u.Code, u, nil, 1*time.Minute); setErr != nil {
		t.Errorf("failed to set key in real redis: %v", setErr)
	}

	gotURL, _, hit := cache.Get(ctx, u.Code)
	if !hit || gotURL == nil || gotURL.TargetURL != u.TargetURL {
		t.Errorf("expected hit with target URL https://example.com/integration, got hit=%v url=%v", hit, gotURL)
	}

	// Cleanup
	_ = cache.Delete(ctx, u.Code)

	stopCtx, cancelStop := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelStop()

	if err := lc.Stop(stopCtx); err != nil {
		t.Errorf("error during redis lifecycle stop: %v", err)
	}
}
