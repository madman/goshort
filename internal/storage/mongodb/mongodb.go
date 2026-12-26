package mongodb

import (
	"context"
	"fmt"
	"log/slog"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.uber.org/fx"

	"github.com/madman/goshort/internal/config"
	domainstats "github.com/madman/goshort/internal/domain/stats"
	"github.com/madman/goshort/internal/resilience"
)

// NewClient constructs a MongoDB client and registers OnStart and OnStop lifecycle hooks.
func NewClient(lc fx.Lifecycle, cfg *config.Config, logger *slog.Logger) (*mongo.Client, error) {
	clientOpts := options.Client().
		ApplyURI(cfg.MongoURI).
		SetConnectTimeout(cfg.MongoConnectTimeout).
		SetServerSelectionTimeout(cfg.MongoServerSelectionTimeout).
		SetMaxPoolSize(cfg.MongoMaxPoolSize).
		SetMinPoolSize(cfg.MongoMinPoolSize)

	client, err := mongo.Connect(clientOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to create mongodb client: %w", err)
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			pingCtx, cancel := context.WithTimeout(ctx, cfg.MongoConnectTimeout)
			defer cancel()

			logger.Info("connecting to MongoDB...", slog.String("uri", cfg.MongoURI))
			if err := client.Ping(pingCtx, nil); err != nil {
				logger.Error("failed to ping MongoDB", slog.String("uri", cfg.MongoURI), slog.Any("error", err))
				return fmt.Errorf("mongodb ping failed: %w", err)
			}
			logger.Info("successfully connected to MongoDB", slog.String("database", cfg.MongoDBName))
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info("disconnecting from MongoDB...")
			disconnectCtx, cancel := context.WithTimeout(ctx, cfg.MongoConnectTimeout)
			defer cancel()

			if err := client.Disconnect(disconnectCtx); err != nil {
				logger.Error("error while disconnecting from MongoDB", slog.Any("error", err))
				return err
			}
			logger.Info("successfully disconnected from MongoDB")
			return nil
		},
	})

	return client, nil
}

// NewDatabase provides the *mongo.Database instance from the connected client.
func NewDatabase(client *mongo.Client, cfg *config.Config) *mongo.Database {
	return client.Database(cfg.MongoDBName)
}

// NewCircuitBreaker constructs a CircuitBreaker for MongoDB operations.
func NewCircuitBreaker(cfg *config.Config, logger *slog.Logger) *resilience.CircuitBreaker {
	return resilience.NewCircuitBreaker(resilience.Config{
		Name:         "mongodb",
		MaxFailures:  cfg.MongoCBMaxFailures,
		ResetTimeout: cfg.MongoCBResetTimeout,
		Logger:       logger,
	})
}

// NewStatsRepositoryAdapter provides domainstats.Repository using MongoDB.
func NewStatsRepositoryAdapter(db *mongo.Database, cb *resilience.CircuitBreaker, logger *slog.Logger) domainstats.Repository {
	return NewStatsRepository(db, cb, logger)
}

// Module provides MongoDB client, database, circuit breaker, and repositories for uber.fx.
var Module = fx.Module("mongodb",
	fx.Provide(NewCircuitBreaker, fx.Private),
	fx.Provide(
		NewClient,
		NewDatabase,
		NewRepository,
		NewStatsRepositoryAdapter,
	),
)
