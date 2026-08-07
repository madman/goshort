package url

import "errors"

var (
	// ErrInvalidURL is returned when the provided target URL is invalid or unsupported scheme.
	ErrInvalidURL = errors.New("invalid target URL")

	// ErrCodeCollision is returned when a generated short code already exists in storage.
	ErrCodeCollision = errors.New("short code collision")

	// ErrURLNotFound is returned when the requested short URL does not exist.
	ErrURLNotFound = errors.New("short URL not found")

	// ErrURLBlocked is returned when accessing a blocked URL.
	ErrURLBlocked = errors.New("short URL is blocked")

	// ErrURLExpired is returned when accessing an expired URL.
	ErrURLExpired = errors.New("short URL has expired")

	// ErrDatabaseUnavailable is returned when the underlying database is unavailable or circuit breaker is open.
	ErrDatabaseUnavailable = errors.New("database service unavailable")
)
