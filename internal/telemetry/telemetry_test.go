package telemetry

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"go.uber.org/fx/fxtest"
)

func TestTelemetryProviders(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	lc := fxtest.NewLifecycle(t)

	res, err := NewResource()
	if err != nil {
		t.Fatalf("unexpected error creating resource: %v", err)
	}
	if res == nil {
		t.Fatal("expected non-nil resource")
	}

	tp, err := NewTracerProvider(lc, res, logger)
	if err != nil {
		t.Fatalf("unexpected error creating tracer provider: %v", err)
	}
	if tp == nil {
		t.Fatal("expected non-nil tracer provider")
	}

	mp, err := NewMeterProvider(lc, res, logger)
	if err != nil {
		t.Fatalf("unexpected error creating meter provider: %v", err)
	}
	if mp == nil {
		t.Fatal("expected non-nil meter provider")
	}

	// Verify creating spans and recording metrics work cleanly
	tracer := tp.Tracer("test-tracer")
	ctx, span := tracer.Start(context.Background(), "test-span")
	if span == nil {
		t.Fatal("expected non-nil span")
	}
	span.End()
	_ = ctx

	meter := mp.Meter("test-meter")
	counter, err := meter.Int64Counter("test_counter")
	if err != nil {
		t.Fatalf("unexpected error creating counter: %v", err)
	}
	counter.Add(context.Background(), 1)

	// Start and stop lifecycle to verify shutdown hooks
	if err := lc.Start(context.Background()); err != nil {
		t.Fatalf("failed to start lifecycle: %v", err)
	}
	if err := lc.Stop(context.Background()); err != nil {
		t.Fatalf("failed to stop lifecycle: %v", err)
	}
}
