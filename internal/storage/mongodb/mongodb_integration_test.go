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
	"github.com/madman/goshort/internal/storage/mongodb"
)

func TestMongoDBLifecycleIntegration(t *testing.T) {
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
		t.Skipf("skipping test as MongoDB is unreachable at %s (run 'docker-compose up -d' to start infrastructure): %v", cfg.MongoURI, err)
	}

	db := mongodb.NewDatabase(client, cfg)
	if db == nil {
		t.Error("expected non-nil database instance")
	}

	stopCtx, cancelStop := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelStop()

	if err := lc.Stop(stopCtx); err != nil {
		t.Errorf("error during mongodb lifecycle stop: %v", err)
	}
}
