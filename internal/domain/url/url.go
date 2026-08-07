package url

import (
	"context"
	"time"
)

// Status represents the state of a shortened URL.
type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
	StatusBlocked  Status = "blocked"
	StatusExpired  Status = "expired"
)

// URL represents the core domain model for a shortened URL entity.
type URL struct {
	Code      string
	TargetURL string
	Status    Status
	CreatedAt time.Time
	UpdatedAt time.Time
	ExpiresAt *time.Time
}

// IsExpired checks if the URL has passed its expiration timestamp.
func (u *URL) IsExpired(now time.Time) bool {
	if u.ExpiresAt == nil {
		return false
	}
	return now.After(*u.ExpiresAt) || now.Equal(*u.ExpiresAt)
}

// Repository defines the storage interface for URL persistence.
type Repository interface {
	// Save persists a new URL entity into storage.
	// Returns ErrCodeCollision if a URL with the same Code already exists.
	// Returns ErrDatabaseUnavailable if storage is down or circuit breaker is open.
	Save(ctx context.Context, u *URL) error

	// GetByCode retrieves a URL entity by its short code.
	// Returns ErrURLNotFound if no URL is found.
	GetByCode(ctx context.Context, code string) (*URL, error)
}
