package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"go.uber.org/fx"

	"github.com/madman/goshort/internal/config"
	api "github.com/madman/goshort/internal/httpapi/gen"
)

// NewHTTPServer constructs and registers the net/http.Server lifecycle hooks with fx.Lifecycle.
func NewHTTPServer(
	lc fx.Lifecycle,
	cfg *config.Config,
	handler api.Handler,
	logger *slog.Logger,
) (*http.Server, error) {
	ogenServer, err := api.NewServer(handler)
	if err != nil {
		return nil, fmt.Errorf("failed to create ogen server: %w", err)
	}

	addr := net.JoinHostPort("", cfg.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      Recovery(logger)(ogenServer),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			ln, err := net.Listen("tcp", srv.Addr)
			if err != nil {
				return fmt.Errorf("failed to listen on %s: %w", srv.Addr, err)
			}

			logger.Info("HTTP server starting", slog.String("port", cfg.Port), slog.String("addr", srv.Addr))

			go func() {
				if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
					logger.Error("HTTP server error", slog.String("error", err.Error()))
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info("HTTP server shutting down gracefully")
			shutdownCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()

			if err := srv.Shutdown(shutdownCtx); err != nil {
				logger.Error("HTTP server shutdown error", slog.String("error", err.Error()))
				return err
			}
			logger.Info("HTTP server stopped cleanly")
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
