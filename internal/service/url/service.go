package urlservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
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
	repo             domainurl.Repository
	generator        shortcode.Generator
	localCache       localcache.Cache
	redisCache       rediscache.Cache
	cfg              *config.Config
	logger           *slog.Logger
	tracer           trace.Tracer
	createdCounter   metric.Int64Counter
	retrievedCounter metric.Int64Counter
	cacheHitCounter  metric.Int64Counter
	cacheMissCounter metric.Int64Counter
	collisionCounter metric.Int64Counter
	singleGroup      singleflight.Group
}

// ServiceParams specifies dependencies required to construct the URL service.
type ServiceParams struct {
	fx.In

	Repo       domainurl.Repository
	LocalCache localcache.Cache
	RedisCache rediscache.Cache
	Cfg        *config.Config
	Logger     *slog.Logger
	Tp         trace.TracerProvider `optional:"true"`
	Mp         metric.MeterProvider `optional:"true"`
}

// NewService creates a new URLService instance.
func NewService(params ServiceParams) Service {
	var tracer trace.Tracer
	if params.Tp != nil {
		tracer = params.Tp.Tracer("github.com/madman/goshort/internal/service/url")
	} else {
		tracer = otel.GetTracerProvider().Tracer("github.com/madman/goshort/internal/service/url")
	}

	var meter metric.Meter
	if params.Mp != nil {
		meter = params.Mp.Meter("github.com/madman/goshort/internal/service/url")
	} else {
		meter = otel.GetMeterProvider().Meter("github.com/madman/goshort/internal/service/url")
	}

	createdCounter, _ := meter.Int64Counter("goshort.urls.created.total")
	retrievedCounter, _ := meter.Int64Counter("goshort.urls.retrieved.total")
	cacheHitCounter, _ := meter.Int64Counter("goshort.cache.hits.total")
	cacheMissCounter, _ := meter.Int64Counter("goshort.cache.misses.total")
	collisionCounter, _ := meter.Int64Counter("goshort.shortcode.collisions.total")

	return &URLService{
		repo:             params.Repo,
		generator:        shortcode.NewRandomGenerator(shortcode.DefaultLength),
		localCache:       params.LocalCache,
		redisCache:       params.RedisCache,
		cfg:              params.Cfg,
		logger:           params.Logger,
		tracer:           tracer,
		createdCounter:   createdCounter,
		retrievedCounter: retrievedCounter,
		cacheHitCounter:  cacheHitCounter,
		cacheMissCounter: cacheMissCounter,
		collisionCounter: collisionCounter,
	}
}

// CreateURL validates target URL, generates short code with collision handling, and persists to storage.
func (s *URLService) CreateURL(ctx context.Context, targetURL string, expiresAt *time.Time) (*domainurl.URL, error) {
	ctx, span := s.tracer.Start(ctx, "URLService.CreateURL")
	defer span.End()

	if err := validateURL(targetURL); err != nil {
		s.logger.DebugContext(ctx, "url validation failed", slog.String("url", targetURL), slog.Any("error", err))
		span.RecordError(err)
		return nil, fmt.Errorf("%w: %v", domainurl.ErrInvalidURL, err)
	}

	now := time.Now().UTC()

	var createdURL *domainurl.URL
	var lastErr error

	for attempt := 1; attempt <= maxCollisionRetries; attempt++ {
		code, err := s.generator.Generate()
		if err != nil {
			span.RecordError(err)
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
			if s.createdCounter != nil {
				s.createdCounter.Add(ctx, 1)
			}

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
			if s.collisionCounter != nil {
				s.collisionCounter.Add(ctx, 1)
			}
			lastErr = err
			continue
		}

		span.RecordError(err)
		return nil, err
	}

	s.logger.ErrorContext(ctx, "max collision retries reached", slog.Int("max_retries", maxCollisionRetries))
	err := fmt.Errorf("%w: max retries reached (%v)", domainurl.ErrCodeCollision, lastErr)
	span.RecordError(err)
	return nil, err
}

// GetURL retrieves a shortened URL by its short code, checking local cache (L1) and Redis cache (L2) first.
func (s *URLService) GetURL(ctx context.Context, code string) (*domainurl.URL, error) {
	ctx, span := s.tracer.Start(ctx, "URLService.GetURL")
	defer span.End()

	// L1 Local Cache check
	if cachedURL, cachedErr, hit := s.localCache.Get(code); hit {
		if s.cacheHitCounter != nil {
			s.cacheHitCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("cache_level", "L1")))
		}
		if cachedErr != nil {
			s.logger.DebugContext(ctx, "local cache negative hit", slog.String("code", code), slog.Any("error", cachedErr))
			return nil, cachedErr
		}

		s.logger.DebugContext(ctx, "local cache positive hit", slog.String("code", code), slog.String("target_url", cachedURL.TargetURL))
		return s.verifyURLStatus(ctx, code, cachedURL)
	}

	// L2 Redis Shared Cache check
	if sharedURL, sharedErr, hit := s.redisCache.Get(ctx, code); hit {
		if s.cacheHitCounter != nil {
			s.cacheHitCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("cache_level", "L2")))
		}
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

	if s.cacheMissCounter != nil {
		s.cacheMissCounter.Add(ctx, 1)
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
		span.RecordError(err)
		return nil, err
	}

	u := v.(*domainurl.URL)
	resURL, resErr := s.verifyURLStatus(ctx, code, u)
	if resErr == nil && s.retrievedCounter != nil {
		s.retrievedCounter.Add(ctx, 1)
	}
	return resURL, resErr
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
