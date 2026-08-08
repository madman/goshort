package urlservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"go.uber.org/fx"
	"golang.org/x/sync/singleflight"

	localcache "github.com/madman/goshort/internal/cache/local"
	rediscache "github.com/madman/goshort/internal/cache/redis"
	"github.com/madman/goshort/internal/config"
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
	repo        domainurl.Repository
	generator   shortcode.Generator
	localCache  localcache.Cache
	redisCache  rediscache.Cache
	cfg         *config.Config
	logger      *slog.Logger
	singleGroup singleflight.Group
}

// NewService creates a new URLService instance.
func NewService(repo domainurl.Repository, localCache localcache.Cache, redisCache rediscache.Cache, cfg *config.Config, logger *slog.Logger) Service {
	return &URLService{
		repo:       repo,
		generator:  shortcode.NewRandomGenerator(shortcode.DefaultLength),
		localCache: localCache,
		redisCache: redisCache,
		cfg:        cfg,
		logger:     logger,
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

			// Prime Redis shared cache (L2) and local cache (L1) on creation
			redisTTL := s.cfg.RedisCacheTTL
			localTTL := s.cfg.LocalCacheTTL

			if expiresAt != nil {
				remaining := expiresAt.Sub(now)
				if remaining < redisTTL {
					redisTTL = remaining
				}
				if remaining < localTTL {
					localTTL = remaining
				}
			}

			if redisTTL > 0 {
				_ = s.redisCache.Set(ctx, code, createdURL, nil, redisTTL)
			}
			if localTTL > 0 {
				s.localCache.Set(code, createdURL, nil, localTTL)
			}

			return createdURL, nil
		}

		if errors.Is(err, domainurl.ErrCodeCollision) {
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

// GetURL retrieves a shortened URL by its short code, checking local cache (L1) and Redis cache (L2) first.
func (s *URLService) GetURL(ctx context.Context, code string) (*domainurl.URL, error) {
	// L1 Local Cache check
	if cachedURL, cachedErr, hit := s.localCache.Get(code); hit {
		if cachedErr != nil {
			s.logger.DebugContext(ctx, "local cache negative hit", slog.String("code", code), slog.Any("error", cachedErr))
			return nil, cachedErr
		}

		s.logger.DebugContext(ctx, "local cache positive hit", slog.String("code", code), slog.String("target_url", cachedURL.TargetURL))
		return s.verifyURLStatus(ctx, code, cachedURL)
	}

	// L2 Redis Shared Cache check
	if sharedURL, sharedErr, hit := s.redisCache.Get(ctx, code); hit {
		if sharedErr != nil {
			s.logger.DebugContext(ctx, "redis cache negative hit", slog.String("code", code), slog.Any("error", sharedErr))
			s.localCache.Set(code, nil, sharedErr, s.cfg.NegativeCacheTTL)
			return nil, sharedErr
		}

		s.logger.DebugContext(ctx, "redis cache positive hit", slog.String("code", code), slog.String("target_url", sharedURL.TargetURL))

		// Populate L1 Local Cache on L2 hit
		now := time.Now().UTC()
		localTTL := s.cfg.LocalCacheTTL
		if sharedURL.ExpiresAt != nil {
			rem := sharedURL.ExpiresAt.Sub(now)
			if rem < localTTL {
				localTTL = rem
			}
		}
		if localTTL > 0 {
			s.localCache.Set(code, sharedURL, nil, localTTL)
		}

		return s.verifyURLStatus(ctx, code, sharedURL)
	}

	// Cache miss: use singleflight to coalesce concurrent database queries for the same short code.
	v, err, _ := s.singleGroup.Do(code, func() (interface{}, error) {
		u, repoErr := s.repo.GetByCode(ctx, code)
		if repoErr != nil {
			if errors.Is(repoErr, domainurl.ErrURLNotFound) {
				_ = s.redisCache.Set(ctx, code, nil, domainurl.ErrURLNotFound, s.cfg.RedisNegativeCacheTTL)
				s.localCache.Set(code, nil, domainurl.ErrURLNotFound, s.cfg.NegativeCacheTTL)
			}
			return nil, repoErr
		}

		now := time.Now().UTC()
		redisTTL := s.cfg.RedisCacheTTL
		localTTL := s.cfg.LocalCacheTTL

		if u.ExpiresAt != nil {
			remaining := u.ExpiresAt.Sub(now)
			if remaining < redisTTL {
				redisTTL = remaining
			}
			if remaining < localTTL {
				localTTL = remaining
			}
		}

		if redisTTL > 0 {
			_ = s.redisCache.Set(ctx, code, u, nil, redisTTL)
		}
		if localTTL > 0 {
			s.localCache.Set(code, u, nil, localTTL)
		}

		return u, nil
	})

	if err != nil {
		return nil, err
	}

	u := v.(*domainurl.URL)
	return s.verifyURLStatus(ctx, code, u)
}

func (s *URLService) verifyURLStatus(ctx context.Context, code string, u *domainurl.URL) (*domainurl.URL, error) {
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
