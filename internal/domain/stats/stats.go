package stats

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrInvalidTimeRange is returned when the query 'from' timestamp is after 'to'.
	ErrInvalidTimeRange = errors.New("invalid time range: 'from' must be before or equal to 'to'")
	// ErrEmptyShortCode is returned when short code is empty.
	ErrEmptyShortCode = errors.New("short code cannot be empty")
)

// MinutelyStats represents aggregated click metrics for a specific short code
// within a 1-minute window.
type MinutelyStats struct {
	ShortCode     string    `bson:"short_code" json:"short_code"`
	BucketStart   time.Time `bson:"bucket_start" json:"bucket_start"`
	Clicks        int64     `bson:"clicks" json:"clicks"`
	LastClickedAt time.Time `bson:"last_clicked_at" json:"last_clicked_at"`
}

// ClickEvent represents a single click event recorded by the system.
type ClickEvent struct {
	ShortCode string
	ClickedAt time.Time
}

// StatsQuery contains filtering parameters for fetching click statistics.
type StatsQuery struct {
	ShortCode string
	From      time.Time
	To        time.Time
}

// Validate checks if the query parameters are valid.
func (q StatsQuery) Validate() error {
	if q.ShortCode == "" {
		return ErrEmptyShortCode
	}
	if q.From.After(q.To) {
		return ErrInvalidTimeRange
	}
	return nil
}

// TruncateToMinute truncates a timestamp to the start of its 1-minute bucket (in UTC).
func TruncateToMinute(t time.Time) time.Time {
	return t.UTC().Truncate(time.Minute)
}

// Repository defines the storage interface for URL click statistics.
type Repository interface {
	// InitIndexes ensures required collection indexes are created.
	InitIndexes(ctx context.Context) error

	// WriteBatch writes a batch of minutely aggregated stats to storage atomically.
	WriteBatch(ctx context.Context, items []MinutelyStats) error

	// GetStats retrieves minutely stats for a short code within the specified time window.
	GetStats(ctx context.Context, query StatsQuery) ([]MinutelyStats, error)
}

// Collector defines the non-blocking service interface for recording click events.
type Collector interface {
	// RecordClick records a click event asynchronously. Returns false if the queue is full.
	RecordClick(code string, clickedAt time.Time) bool
}
