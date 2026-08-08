package mongodb

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	domainstats "github.com/madman/goshort/internal/domain/stats"
	"github.com/madman/goshort/internal/resilience"
)

const (
	statsCollectionName = "url_stats_minutely"
)

// statsDocument represents the BSON structure stored in MongoDB.
type statsDocument struct {
	ShortCode     string    `bson:"short_code"`
	BucketStart   time.Time `bson:"bucket_start"`
	Clicks        int64     `bson:"clicks"`
	LastClickedAt time.Time `bson:"last_clicked_at"`
}

func (d statsDocument) toDomain() domainstats.MinutelyStats {
	return domainstats.MinutelyStats{
		ShortCode:     d.ShortCode,
		BucketStart:   d.BucketStart,
		Clicks:        d.Clicks,
		LastClickedAt: d.LastClickedAt,
	}
}

// StatsRepository implements domainstats.Repository for MongoDB.
type StatsRepository struct {
	db     *mongo.Database
	cb     *resilience.CircuitBreaker
	logger *slog.Logger
}

// NewStatsRepository creates a new instance of StatsRepository.
func NewStatsRepository(db *mongo.Database, cb *resilience.CircuitBreaker, logger *slog.Logger) *StatsRepository {
	return &StatsRepository{
		db:     db,
		cb:     cb,
		logger: logger,
	}
}

// InitIndexes creates unique compound index on (short_code, bucket_start).
func (r *StatsRepository) InitIndexes(ctx context.Context) error {
	coll := r.db.Collection(statsCollectionName)
	indexModel := mongo.IndexModel{
		Keys: bson.D{
			{Key: "short_code", Value: 1},
			{Key: "bucket_start", Value: 1},
		},
		Options: options.Index().SetUnique(true),
	}

	_, err := coll.Indexes().CreateOne(ctx, indexModel)
	if err != nil {
		r.logger.ErrorContext(ctx, "failed to create stats indexes", slog.Any("error", err))
		return fmt.Errorf("failed to create stats indexes: %w", err)
	}

	return nil
}

// WriteBatch performs bulk upsert of minutely click statistics.
func (r *StatsRepository) WriteBatch(ctx context.Context, items []domainstats.MinutelyStats) error {
	if len(items) == 0 {
		return nil
	}

	models := make([]mongo.WriteModel, 0, len(items))
	for _, item := range items {
		filter := bson.M{
			"short_code":   item.ShortCode,
			"bucket_start": item.BucketStart.UTC().Truncate(time.Minute),
		}
		update := bson.M{
			"$inc": bson.M{"clicks": item.Clicks},
			"$max": bson.M{"last_clicked_at": item.LastClickedAt.UTC()},
		}
		model := mongo.NewUpdateOneModel().SetFilter(filter).SetUpdate(update).SetUpsert(true)
		models = append(models, model)
	}

	err := r.cb.Execute(ctx, func(execCtx context.Context) error {
		coll := r.db.Collection(statsCollectionName)
		_, bulkErr := coll.BulkWrite(execCtx, models)
		return bulkErr
	})

	if err != nil {
		if errors.Is(err, resilience.ErrCircuitOpen) {
			r.logger.WarnContext(ctx, "mongodb circuit breaker open, skipping stats batch write")
			return fmt.Errorf("stats repository unavailable: %w", err)
		}
		r.logger.ErrorContext(ctx, "failed to write stats batch to mongodb", slog.Any("error", err), slog.Int("count", len(items)))
		return fmt.Errorf("failed to write stats batch: %w", err)
	}

	return nil
}

// GetStats queries minutely stats for a given short code and time range.
func (r *StatsRepository) GetStats(ctx context.Context, query domainstats.StatsQuery) ([]domainstats.MinutelyStats, error) {
	if err := query.Validate(); err != nil {
		return nil, err
	}

	filter := bson.M{
		"short_code": query.ShortCode,
		"bucket_start": bson.M{
			"$gte": query.From.UTC().Truncate(time.Minute),
			"$lte": query.To.UTC().Truncate(time.Minute),
		},
	}

	opts := options.Find().SetSort(bson.D{{Key: "bucket_start", Value: 1}})

	var docs []statsDocument
	err := r.cb.Execute(ctx, func(execCtx context.Context) error {
		coll := r.db.Collection(statsCollectionName)
		cursor, findErr := coll.Find(execCtx, filter, opts)
		if findErr != nil {
			return findErr
		}
		return cursor.All(execCtx, &docs)
	})

	if err != nil {
		if errors.Is(err, resilience.ErrCircuitOpen) {
			return nil, fmt.Errorf("stats repository unavailable: %w", err)
		}
		return nil, fmt.Errorf("failed to fetch stats: %w", err)
	}

	result := make([]domainstats.MinutelyStats, len(docs))
	for i, doc := range docs {
		result[i] = doc.toDomain()
	}

	return result, nil
}
