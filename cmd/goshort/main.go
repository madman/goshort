package main

import (
	"log/slog"
	"net/http"
	"os"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	localcache "github.com/madman/goshort/internal/cache/local"
	rediscache "github.com/madman/goshort/internal/cache/redis"
	"github.com/madman/goshort/internal/config"
	domainstats "github.com/madman/goshort/internal/domain/stats"
	"github.com/madman/goshort/internal/httpapi"
	statsservice "github.com/madman/goshort/internal/service/stats"
	urlservice "github.com/madman/goshort/internal/service/url"
	"github.com/madman/goshort/internal/storage/mongodb"
	"github.com/madman/goshort/internal/telemetry"
)

// NewLogger constructs structured logger using log/slog.
func NewLogger() *slog.Logger {
	opts := &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}
	handler := slog.NewJSONHandler(os.Stdout, opts).WithAttrs([]slog.Attr{
		slog.String("service", "goshort"),
	})
	return slog.New(handler)
}

// MainParams specifies dependencies required by the application lifecycle invocation.
type MainParams struct {
	fx.In

	Srv       *http.Server
	DB        *mongo.Database
	RCache    rediscache.Cache
	Collector domainstats.Collector
	Tp        trace.TracerProvider
	Mp        metric.MeterProvider
}

func appOptions() []fx.Option {
	return []fx.Option{
		fx.Provide(NewLogger),
		config.Module,
		telemetry.Module,
		localcache.Module,
		rediscache.Module,
		mongodb.Module,
		urlservice.Module,
		statsservice.Module,
		httpapi.Module,
		fx.Invoke(func(params MainParams) {
			// Invoking Srv, DB, RCache, Collector, Tp, and Mp guarantees that HTTPServer, MongoDB, Redis, Stats, and Telemetry lifecycle hooks are registered and initialized.
			_ = params
		}),
	}
}

func main() {
	app := fx.New(appOptions()...)
	app.Run()
}
