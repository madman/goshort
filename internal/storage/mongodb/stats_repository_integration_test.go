//go:build integration

package mongodb_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"go.uber.org/fx/fxtest"

	"github.com/madman/goshort/internal/config"
	domainstats "github.com/madman/goshort/internal/domain/stats"
	"github.com/madman/goshort/internal/resilience"
	"github.com/madman/goshort/internal/storage/mongodb"
)

func TestStatsRepository_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	cfg := config.LoadConfig()
	cfg.MongoConnectTimeout = 2 * time.Second

	lc := fxtest.NewLifecycle(t)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	client, err := mongodb.NewClient(lc, cfg, logger)
	if err != nil {
		t.Fatalf("failed to construct mongodb client: %v", err)
	}

	startCtx, cancelStart := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelStart()

	if err := lc.Start(startCtx); err != nil {
		t.Skipf("skipping test as MongoDB is unreachable at %s: %v", cfg.MongoURI, err)
	}
	defer func() {
		stopCtx, cancelStop := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelStop()
		_ = lc.Stop(stopCtx)
	}()

	db := mongodb.NewDatabase(client, cfg)
	cb := resilience.NewCircuitBreaker(resilience.Config{
		MaxFailures:  5,
		ResetTimeout: 1 * time.Minute,
		Logger:       logger,
	})

	repo := mongodb.NewStatsRepository(db, cb, logger)

	ctx := context.Background()

	// Init indexes
	if err := repo.InitIndexes(ctx); err != nil {
		t.Fatalf("failed to initialize indexes: %v", err)
	}

	shortCode := "testStatsCode"
	now := time.Now().UTC()
	minute1 := domainstats.TruncateToMinute(now)
	minute2 := minute1.Add(1 * time.Minute)

	// Write batch 1
	batch1 := []domainstats.MinutelyStats{
		{
			ShortCode:     shortCode,
			BucketStart:   minute1,
			Clicks:        3,
			LastClickedAt: now.Add(-30 * time.Second),
		},
		{
			ShortCode:     shortCode,
			BucketStart:   minute2,
			Clicks:        1,
			LastClickedAt: now,
		},
	}

	if err := repo.WriteBatch(ctx, batch1); err != nil {
		t.Fatalf("WriteBatch 1 failed: %v", err)
	}

	// Write batch 2 (Upsert / increment existing bucket)
	batch2 := []domainstats.MinutelyStats{
		{
			ShortCode:     shortCode,
			BucketStart:   minute1,
			Clicks:        2,
			LastClickedAt: now.Add(-10 * time.Second),
		},
	}

	if err := repo.WriteBatch(ctx, batch2); err != nil {
		t.Fatalf("WriteBatch 2 failed: %v", err)
	}

	// Query stats
	query := domainstats.StatsQuery{
		ShortCode: shortCode,
		From:      minute1.Add(-1 * time.Minute),
		To:        minute2.Add(1 * time.Minute),
	}

	results, err := repo.GetStats(ctx, query)
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 minutely stat entries, got %d", len(results))
	}

	// Verify minute1 aggregated clicks: 3 + 2 = 5
	if results[0].Clicks != 5 {
		t.Errorf("expected 5 clicks for minute1, got %d", results[0].Clicks)
	}
	if results[1].Clicks != 1 {
		t.Errorf("expected 1 click for minute2, got %d", results[1].Clicks)
	}
}
