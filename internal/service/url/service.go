package urlservice

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"go.uber.org/fx"

	domainurl "github.com/madman/goshort/internal/domain/url"
	"github.com/madman/goshort/internal/shortcode"
)

const maxCollisionRetries = 5

// Service defines the business logic operations for URL shortening.
type Service interface {
	CreateURL(ctx context.Context, targetURL string, expiresAt *time.Time) (*domainurl.URL, error)
	GetURL(ctx context.Context, code string) (*domainurl.URL, error)
}

// URLService implements Service.
type URLService struct {
	repo      domainurl.Repository
	generator shortcode.Generator
	logger    *slog.Logger
}

// NewService creates a new URLService instance.
func NewService(repo domainurl.Repository, logger *slog.Logger) Service {
	return &URLService{
		repo:      repo,
		generator: shortcode.NewRandomGenerator(shortcode.DefaultLength),
		logger:    logger,
	}
}

// CreateURL validates target URL, generates short code with collision handling, and persists to storage.
func (s *URLService) CreateURL(ctx context.Context, targetURL string, expiresAt *time.Time) (*domainurl.URL, error) {
	if err := validateURL(targetURL); err != nil {
		s.logger.DebugContext(ctx, "url validation failed", slog.String("url", targetURL), slog.Any("error", err))
		return nil, fmt.Errorf("%w: %v", domainurl.ErrInvalidURL, err)
	}

	now := time.Now().UTC()

	var createdURL *domainurl.URL
	var lastErr error

	for attempt := 1; attempt <= maxCollisionRetries; attempt++ {
		code, err := s.generator.Generate()
		if err != nil {
			return nil, fmt.Errorf("failed to generate code: %w", err)
		}

		u := &domainurl.URL{
			Code:      code,
			TargetURL: targetURL,
			Status:    domainurl.StatusActive,
			CreatedAt: now,
			UpdatedAt: now,
			ExpiresAt: expiresAt,
		}

		err = s.repo.Save(ctx, u)
		if err == nil {
			createdURL = u
			s.logger.InfoContext(ctx, "url shortened successfully",
				slog.String("code", code),
				slog.String("target_url", targetURL),
				slog.Int("attempt", attempt),
			)
			return createdURL, nil
		}

		if err == domainurl.ErrCodeCollision {
			s.logger.WarnContext(ctx, "short code collision detected, retrying",
				slog.String("code", code),
				slog.Int("attempt", attempt),
			)
			lastErr = err
			continue
		}

		return nil, err
	}

	s.logger.ErrorContext(ctx, "max collision retries reached", slog.Int("max_retries", maxCollisionRetries))
	return nil, fmt.Errorf("%w: max retries reached (%v)", domainurl.ErrCodeCollision, lastErr)
}

// GetURL retrieves a shortened URL by its short code, verifying existence, status, and expiry.
func (s *URLService) GetURL(ctx context.Context, code string) (*domainurl.URL, error) {
	u, err := s.repo.GetByCode(ctx, code)
	if err != nil {
		return nil, err
	}

	if u.Status == domainurl.StatusDisabled || u.Status == domainurl.StatusBlocked {
		s.logger.DebugContext(ctx, "url is disabled or blocked", slog.String("code", code), slog.String("status", string(u.Status)))
		return nil, domainurl.ErrURLBlocked
	}

	now := time.Now().UTC()
	if u.IsExpired(now) || u.Status == domainurl.StatusExpired {
		s.logger.DebugContext(ctx, "url has expired", slog.String("code", code))
		return nil, domainurl.ErrURLExpired
	}

	s.logger.DebugContext(ctx, "url retrieved successfully", slog.String("code", code), slog.String("target_url", u.TargetURL))
	return u, nil
}

func validateURL(targetURL string) error {
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return fmt.Errorf("url cannot be empty")
	}

	parsed, err := url.ParseRequestURI(targetURL)
	if err != nil {
		return fmt.Errorf("invalid url format: %w", err)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("unsupported scheme %q (only http and https allowed)", parsed.Scheme)
	}

	if parsed.Host == "" {
		return fmt.Errorf("url host cannot be empty")
	}

	return nil
}

// Module provides the URLService dependency for uber.fx.
var Module = fx.Module("urlservice",
	fx.Provide(NewService),
)
