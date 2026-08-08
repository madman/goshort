package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/madman/goshort/internal/config"
	api "github.com/madman/goshort/internal/httpapi/gen"
)

// ServerParams specifies the dependencies for constructing the HTTP server.
type ServerParams struct {
	fx.In

	Lc      fx.Lifecycle
	Cfg     *config.Config
	Handler api.Handler
	Logger  *slog.Logger
	Tp      trace.TracerProvider
	Mp      metric.MeterProvider
}

// NewHTTPServer constructs and registers the net/http.Server lifecycle hooks with fx.Lifecycle.
func NewHTTPServer(params ServerParams) (*http.Server, error) {
	ogenServer, err := api.NewServer(
		params.Handler,
		api.WithTracerProvider(params.Tp),
		api.WithMeterProvider(params.Mp),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create ogen server: %w", err)
	}

	addr := net.JoinHostPort("", params.Cfg.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      Recovery(params.Logger)(ogenServer),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	params.Lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			ln, err := net.Listen("tcp", srv.Addr)
			if err != nil {
				return fmt.Errorf("failed to listen on %s: %w", srv.Addr, err)
			}

			params.Logger.Info("HTTP server starting", slog.String("port", params.Cfg.Port), slog.String("addr", srv.Addr))

			go func() {
				if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
					params.Logger.Error("HTTP server error", slog.String("error", err.Error()))
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			params.Logger.Info("HTTP server shutting down gracefully")
			shutdownCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()

			if err := srv.Shutdown(shutdownCtx); err != nil {
				params.Logger.Error("HTTP server shutdown error", slog.String("error", err.Error()))
				return err
			}
			params.Logger.Info("HTTP server stopped cleanly")
			return nil
		},
	})

	return srv, nil
}

// Module provides httpapi handler and server constructors for uber.fx.
var Module = fx.Module("httpapi",
	fx.Provide(
		NewServerHandler,
		NewHTTPServer,
	),
)
