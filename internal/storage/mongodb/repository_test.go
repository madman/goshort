package mongodb_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	domainurl "github.com/madman/goshort/internal/domain/url"
	"github.com/madman/goshort/internal/resilience"
	"github.com/madman/goshort/internal/storage/mongodb"
)

func TestRepository_Save_CircuitBreakerOpen(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cb := resilience.NewCircuitBreaker(resilience.Config{
		MaxFailures:  1,
		ResetTimeout: 1 * time.Hour,
		Logger:       logger,
	})

	// Trip the circuit breaker
	_ = cb.Execute(context.Background(), func(ctx context.Context) error {
		return domainurl.ErrDatabaseUnavailable
	})

	if cb.State() != resilience.StateOpen {
		t.Fatalf("expected CB state OPEN, got %v", cb.State())
	}

	repo := mongodb.NewRepository(nil, cb, logger)

	u := &domainurl.URL{
		Code:      "abc12345",
		TargetURL: "https://example.com",
		Status:    domainurl.StatusActive,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	err := repo.Save(context.Background(), u)
	if err == nil {
		t.Fatal("expected error when CB is open, got nil")
	}

	if err != domainurl.ErrDatabaseUnavailable {
		t.Errorf("expected ErrDatabaseUnavailable, got %v", err)
	}
}
