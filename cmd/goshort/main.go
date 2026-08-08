package main

import (
	"log/slog"
	"net/http"
	"os"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"

	localcache "github.com/madman/goshort/internal/cache/local"
	rediscache "github.com/madman/goshort/internal/cache/redis"
	"github.com/madman/goshort/internal/config"
	"github.com/madman/goshort/internal/httpapi"
	urlservice "github.com/madman/goshort/internal/service/url"
	"github.com/madman/goshort/internal/storage/mongodb"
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

func main() {
	app := fx.New(
		fx.Provide(NewLogger),
		config.Module,
		localcache.Module,
		rediscache.Module,
		mongodb.Module,
		urlservice.Module,
		httpapi.Module,
		fx.Invoke(func(srv *http.Server, db *mongo.Database, rCache rediscache.Cache) {
			// Invoking srv, db, and rCache guarantees that HTTPServer, MongoDB, and Redis client lifecycle hooks are registered and initialized.
		}),
	)

	app.Run()
}
