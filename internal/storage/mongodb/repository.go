package mongodb

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"

	domainurl "github.com/madman/goshort/internal/domain/url"
	"github.com/madman/goshort/internal/resilience"
)

const (
	urlsCollectionName = "urls"
)

// urlDocument maps the domainurl.URL entity to MongoDB BSON format.
type urlDocument struct {
	ID        string     `bson:"_id"`
	TargetURL string     `bson:"target_url"`
	Status    string     `bson:"status"`
	CreatedAt time.Time  `bson:"created_at"`
	UpdatedAt time.Time  `bson:"updated_at"`
	ExpiresAt *time.Time `bson:"expires_at,omitempty"`
}

func toDocument(u *domainurl.URL) *urlDocument {
	return &urlDocument{
		ID:        u.Code,
		TargetURL: u.TargetURL,
		Status:    string(u.Status),
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
		ExpiresAt: u.ExpiresAt,
	}
}

func (doc *urlDocument) toDomain() *domainurl.URL {
	return &domainurl.URL{
		Code:      doc.ID,
		TargetURL: doc.TargetURL,
		Status:    domainurl.Status(doc.Status),
		CreatedAt: doc.CreatedAt,
		UpdatedAt: doc.UpdatedAt,
		ExpiresAt: doc.ExpiresAt,
	}
}

// Repository implements domainurl.Repository for MongoDB storage.
type Repository struct {
	db     *mongo.Database
	cb     *resilience.CircuitBreaker
	logger *slog.Logger
}

// NewRepository creates a new instance of Repository.
func NewRepository(db *mongo.Database, cb *resilience.CircuitBreaker, logger *slog.Logger) domainurl.Repository {
	return &Repository{
		db:     db,
		cb:     cb,
		logger: logger,
	}
}

// Save inserts a new URL document into MongoDB, protected by Circuit Breaker.
func (r *Repository) Save(ctx context.Context, u *domainurl.URL) error {
	doc := toDocument(u)

	err := r.cb.Execute(ctx, func(execCtx context.Context) error {
		coll := r.db.Collection(urlsCollectionName)
		_, insertErr := coll.InsertOne(execCtx, doc)
		return insertErr
	})

	if err != nil {
		if errors.Is(err, resilience.ErrCircuitOpen) {
			r.logger.WarnContext(ctx, "mongodb circuit breaker is open, rejecting save", slog.String("code", u.Code))
			return domainurl.ErrDatabaseUnavailable
		}

		if mongo.IsDuplicateKeyError(err) {
			return domainurl.ErrCodeCollision
		}

		r.logger.ErrorContext(ctx, "failed to insert url into mongodb", slog.String("code", u.Code), slog.Any("error", err))
		return fmt.Errorf("%w: %v", domainurl.ErrDatabaseUnavailable, err)
	}

	return nil
}

// GetByCode fetches a URL document by short code from MongoDB, protected by Circuit Breaker.
func (r *Repository) GetByCode(ctx context.Context, code string) (*domainurl.URL, error) {
	var doc urlDocument

	err := r.cb.Execute(ctx, func(execCtx context.Context) error {
		coll := r.db.Collection(urlsCollectionName)
		findErr := coll.FindOne(execCtx, map[string]string{"_id": code}).Decode(&doc)
		return findErr
	})

	if err != nil {
		if errors.Is(err, resilience.ErrCircuitOpen) {
			return nil, domainurl.ErrDatabaseUnavailable
		}
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, domainurl.ErrURLNotFound
		}
		return nil, fmt.Errorf("%w: %v", domainurl.ErrDatabaseUnavailable, err)
	}

	return doc.toDomain(), nil
}
