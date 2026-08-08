package telemetry

import (
	"context"
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// NewResource constructs an OpenTelemetry resource with standard service attributes.
func NewResource() (*resource.Resource, error) {
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			resource.Default().SchemaURL(),
			semconv.ServiceNameKey.String("goshort"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create telemetry resource: %w", err)
	}
	return res, nil
}

// NewTracerProvider constructs a TracerProvider with no external exporter and registers global OTEL providers.
func NewTracerProvider(lc fx.Lifecycle, res *resource.Resource, logger *slog.Logger) (trace.TracerProvider, error) {
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
	)

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	lc.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			logger.Info("shutting down OpenTelemetry TracerProvider")
			if err := tp.Shutdown(ctx); err != nil {
				logger.Error("failed to shutdown TracerProvider", slog.String("error", err.Error()))
				return fmt.Errorf("tracer provider shutdown failed: %w", err)
			}
			return nil
		},
	})

	return tp, nil
}

// NewMeterProvider constructs a MeterProvider with no external exporter and registers global OTEL providers.
func NewMeterProvider(lc fx.Lifecycle, res *resource.Resource, logger *slog.Logger) (metric.MeterProvider, error) {
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
	)

	otel.SetMeterProvider(mp)

	lc.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			logger.Info("shutting down OpenTelemetry MeterProvider")
			if err := mp.Shutdown(ctx); err != nil {
				logger.Error("failed to shutdown MeterProvider", slog.String("error", err.Error()))
				return fmt.Errorf("meter provider shutdown failed: %w", err)
			}
			return nil
		},
	})

	return mp, nil
}

// Module provides OpenTelemetry resource, TracerProvider, and MeterProvider for uber.fx.
var Module = fx.Module("telemetry",
	fx.Provide(
		NewResource,
		NewTracerProvider,
		NewMeterProvider,
	),
)
