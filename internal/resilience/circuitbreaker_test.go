package resilience_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/madman/goshort/internal/resilience"
)

func TestCircuitBreaker_SuccessFlow(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cb := resilience.NewCircuitBreaker(resilience.Config{
		Name:         "test",
		MaxFailures:  2,
		ResetTimeout: 100 * time.Millisecond,
		Logger:       logger,
	})

	if cb.State() != resilience.StateClosed {
		t.Fatalf("expected initial state CLOSED, got %s", cb.State())
	}

	ctx := context.Background()
	err := cb.Execute(ctx, func(ctx context.Context) error {
		return nil
	})

	if err != nil {
		t.Fatalf("expected success, got error %v", err)
	}

	if cb.State() != resilience.StateClosed {
		t.Fatalf("expected state CLOSED after success, got %s", cb.State())
	}
}

func TestCircuitBreaker_TrippingToOpen(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cb := resilience.NewCircuitBreaker(resilience.Config{
		Name:         "test",
		MaxFailures:  2,
		ResetTimeout: 200 * time.Millisecond,
		Logger:       logger,
	})

	dummyErr := errors.New("database connection failed")
	ctx := context.Background()

	// Failure 1
	_ = cb.Execute(ctx, func(ctx context.Context) error {
		return dummyErr
	})
	if cb.State() != resilience.StateClosed {
		t.Fatalf("expected state CLOSED after 1 failure, got %s", cb.State())
	}

	// Failure 2 -> should trip to OPEN
	_ = cb.Execute(ctx, func(ctx context.Context) error {
		return dummyErr
	})
	if cb.State() != resilience.StateOpen {
		t.Fatalf("expected state OPEN after 2 failures, got %s", cb.State())
	}

	// Call while OPEN -> fail fast without executing fn
	executed := false
	err := cb.Execute(ctx, func(ctx context.Context) error {
		executed = true
		return nil
	})

	if !errors.Is(err, resilience.ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}
	if executed {
		t.Fatal("expected function NOT to be executed when circuit is OPEN")
	}
}

func TestCircuitBreaker_RecoveryHalfOpenToClosed(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cb := resilience.NewCircuitBreaker(resilience.Config{
		Name:         "test",
		MaxFailures:  1,
		ResetTimeout: 50 * time.Millisecond,
		Logger:       logger,
	})

	ctx := context.Background()
	dummyErr := errors.New("service down")

	// Trip to OPEN
	_ = cb.Execute(ctx, func(ctx context.Context) error { return dummyErr })
	if cb.State() != resilience.StateOpen {
		t.Fatalf("expected state OPEN, got %s", cb.State())
	}

	// Wait for reset timeout
	time.Sleep(60 * time.Millisecond)

	// Next call should transition to HALF-OPEN and attempt execution
	executed := false
	err := cb.Execute(ctx, func(ctx context.Context) error {
		executed = true
		return nil
	})

	if err != nil {
		t.Fatalf("expected trial execution to succeed, got %v", err)
	}
	if !executed {
		t.Fatal("expected trial execution function to run")
	}
	if cb.State() != resilience.StateClosed {
		t.Fatalf("expected state CLOSED after successful trial, got %s", cb.State())
	}
}

func TestCircuitBreaker_RecoveryHalfOpenToOpen(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cb := resilience.NewCircuitBreaker(resilience.Config{
		Name:         "test",
		MaxFailures:  1,
		ResetTimeout: 50 * time.Millisecond,
		Logger:       logger,
	})

	ctx := context.Background()
	dummyErr := errors.New("service down")

	// Trip to OPEN
	_ = cb.Execute(ctx, func(ctx context.Context) error { return dummyErr })
	time.Sleep(60 * time.Millisecond)

	// Trial call fails -> should transition back to OPEN
	err := cb.Execute(ctx, func(ctx context.Context) error {
		return dummyErr
	})

	if !errors.Is(err, dummyErr) {
		t.Fatalf("expected dummyErr, got %v", err)
	}
	if cb.State() != resilience.StateOpen {
		t.Fatalf("expected state OPEN after failed trial, got %s", cb.State())
	}
}

func TestCircuitBreaker_Concurrency(t *testing.T) {
	cb := resilience.NewCircuitBreaker(resilience.Config{
		Name:         "concurrent_test",
		MaxFailures:  10,
		ResetTimeout: 50 * time.Millisecond,
	})

	ctx := context.Background()
	var wg sync.WaitGroup
	workers := 50

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			_ = cb.Execute(ctx, func(ctx context.Context) error {
				if id%5 == 0 {
					return errors.New("err")
				}
				return nil
			})
		}(i)
	}

	wg.Wait()
}
