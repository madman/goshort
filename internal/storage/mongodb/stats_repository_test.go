package mongodb_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	domainstats "github.com/madman/goshort/internal/domain/stats"
	"github.com/madman/goshort/internal/resilience"
	"github.com/madman/goshort/internal/storage/mongodb"
)

func TestStatsRepository_CircuitBreakerOpen(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cb := resilience.NewCircuitBreaker(resilience.Config{
		MaxFailures:  1,
		ResetTimeout: 1 * time.Hour,
		Logger:       logger,
	})

	// Trip the circuit breaker
	_ = cb.Execute(context.Background(), func(ctx context.Context) error {
		return domainstats.ErrInvalidTimeRange
	})

	if cb.State() != resilience.StateOpen {
		t.Fatalf("expected CB state OPEN, got %v", cb.State())
	}

	repo := mongodb.NewStatsRepository(nil, cb, logger)

	ctx := context.Background()
	items := []domainstats.MinutelyStats{
		{
			ShortCode:     "abc12345",
			BucketStart:   time.Now().Truncate(time.Minute),
			Clicks:        5,
			LastClickedAt: time.Now(),
		},
	}

	err := repo.WriteBatch(ctx, items)
	if err == nil {
		t.Fatal("expected error when writing batch with open CB, got nil")
	}

	_, err = repo.GetStats(ctx, domainstats.StatsQuery{
		ShortCode: "abc12345",
		From:      time.Now().Add(-1 * time.Hour),
		To:        time.Now(),
	})
	if err == nil {
		t.Fatal("expected error when fetching stats with open CB, got nil")
	}
}

func TestStatsRepository_WriteBatch_Empty(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cb := resilience.NewCircuitBreaker(resilience.Config{
		MaxFailures:  5,
		ResetTimeout: 1 * time.Hour,
		Logger:       logger,
	})

	repo := mongodb.NewStatsRepository(nil, cb, logger)

	err := repo.WriteBatch(context.Background(), nil)
	if err != nil {
		t.Fatalf("expected nil error for empty batch, got %v", err)
	}
}
