package rediscache

import (
	"context"
	"log/slog"

	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"

	"github.com/madman/goshort/internal/config"
	"github.com/madman/goshort/internal/resilience"
)

// NewClient constructs a Redis client and registers lifecycle hooks for Uber Fx.
func NewClient(lc fx.Lifecycle, cfg *config.Config, logger *slog.Logger) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			pingCtx, cancel := context.WithTimeout(ctx, cfg.RedisTimeout*5)
			defer cancel()

			logger.Info("connecting to Redis...", slog.String("addr", cfg.RedisAddr), slog.Int("db", cfg.RedisDB))
			if err := client.Ping(pingCtx).Err(); err != nil {
				logger.Warn("redis ping failed during startup (circuit breaker will manage resilience)", slog.String("addr", cfg.RedisAddr), slog.Any("error", err))
			} else {
				logger.Info("successfully connected to Redis", slog.String("addr", cfg.RedisAddr))
			}
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info("closing Redis client connection...")
			if err := client.Close(); err != nil {
				logger.Error("error closing Redis client", slog.Any("error", err))
				return err
			}
			logger.Info("successfully closed Redis client")
			return nil
		},
	})

	return client, nil
}

// NewCmdable exposes redis.Cmdable interface for dependency injection.
func NewCmdable(client *redis.Client) redis.Cmdable {
	return client
}

// NewCircuitBreaker constructs a CircuitBreaker for Redis cache operations.
func NewCircuitBreaker(cfg *config.Config, logger *slog.Logger) *resilience.CircuitBreaker {
	return resilience.NewCircuitBreaker(resilience.Config{
		Name:         "redis",
		MaxFailures:  cfg.RedisCBMaxFailures,
		ResetTimeout: cfg.RedisCBResetTimeout,
		Logger:       logger,
	})
}

// Module provides Redis client, cmdable, circuit breaker, and cache dependencies for uber.fx.
var Module = fx.Module("rediscache",
	fx.Provide(NewCircuitBreaker, fx.Private),
	fx.Provide(
		NewClient,
		NewCmdable,
		NewCache,
	),
)
