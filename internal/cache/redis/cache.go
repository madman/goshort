package rediscache

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/madman/goshort/internal/config"
	domainurl "github.com/madman/goshort/internal/domain/url"
	"github.com/madman/goshort/internal/resilience"
)

const notFoundSentinel = "__NOT_FOUND__"

// Cache defines the operations for Redis shared cache.
type Cache interface {
	Get(ctx context.Context, key string) (*domainurl.URL, error, bool)
	Set(ctx context.Context, key string, val *domainurl.URL, err error, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}

// RedisCache implements Cache using go-redis, protected by CircuitBreaker and applying TTL Jitter.
type RedisCache struct {
	rdb    redis.Cmdable
	cb     *resilience.CircuitBreaker
	cfg    *config.Config
	logger *slog.Logger
}

// NewCache constructs a new RedisCache instance.
func NewCache(rdb redis.Cmdable, cb *resilience.CircuitBreaker, cfg *config.Config, logger *slog.Logger) Cache {
	return &RedisCache{
		rdb:    rdb,
		cb:     cb,
		cfg:    cfg,
		logger: logger,
	}
}

// Get fetches an item from Redis. Returns (val, err, hit).
// If Redis circuit breaker is open or Redis fails, returns (nil, nil, false) to bypass Redis cleanly.
func (c *RedisCache) Get(ctx context.Context, key string) (*domainurl.URL, error, bool) {
	var valStr string

	execCtx, cancel := context.WithTimeout(ctx, c.cfg.RedisTimeout)
	defer cancel()

	err := c.cb.Execute(execCtx, func(cCtx context.Context) error {
		res, rErr := c.rdb.Get(cCtx, key).Result()
		valStr = res
		return rErr
	})

	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil, false
		}

		if errors.Is(err, resilience.ErrCircuitOpen) {
			c.logger.DebugContext(ctx, "redis circuit breaker is open, bypassing shared cache", slog.String("key", key))
			return nil, nil, false
		}

		c.logger.WarnContext(ctx, "redis cache read error", slog.String("key", key), slog.Any("error", err))
		return nil, nil, false
	}

	if valStr == notFoundSentinel {
		return nil, domainurl.ErrURLNotFound, true
	}

	var u domainurl.URL
	if uErr := json.Unmarshal([]byte(valStr), &u); uErr != nil {
		c.logger.ErrorContext(ctx, "failed to unmarshal url from redis cache", slog.String("key", key), slog.Any("error", uErr))
		return nil, nil, false
	}

	return &u, nil, true
}

// Set stores an item in Redis cache with jittered TTL.
// Supports negative caching when err == domainurl.ErrURLNotFound.
func (c *RedisCache) Set(ctx context.Context, key string, val *domainurl.URL, err error, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}

	var data string
	if errors.Is(err, domainurl.ErrURLNotFound) {
		data = notFoundSentinel
	} else if val != nil {
		b, jErr := json.Marshal(val)
		if jErr != nil {
			return fmt.Errorf("failed to marshal url for redis cache: %w", jErr)
		}
		data = string(b)
	} else {
		return nil
	}

	jitteredTTL := c.calculateJitteredTTL(ttl)

	execCtx, cancel := context.WithTimeout(ctx, c.cfg.RedisTimeout)
	defer cancel()

	cbErr := c.cb.Execute(execCtx, func(cCtx context.Context) error {
		return c.rdb.Set(cCtx, key, data, jitteredTTL).Err()
	})

	if cbErr != nil {
		if errors.Is(cbErr, resilience.ErrCircuitOpen) {
			c.logger.DebugContext(ctx, "redis circuit breaker is open, skipping set", slog.String("key", key))
			return nil
		}
		c.logger.WarnContext(ctx, "failed to set item in redis cache", slog.String("key", key), slog.Any("error", cbErr))
	}

	return nil
}

// Delete removes a key from Redis cache.
func (c *RedisCache) Delete(ctx context.Context, key string) error {
	execCtx, cancel := context.WithTimeout(ctx, c.cfg.RedisTimeout)
	defer cancel()

	err := c.cb.Execute(execCtx, func(cCtx context.Context) error {
		return c.rdb.Del(cCtx, key).Err()
	})

	if err != nil && !errors.Is(err, resilience.ErrCircuitOpen) {
		c.logger.WarnContext(ctx, "failed to delete key from redis cache", slog.String("key", key), slog.Any("error", err))
	}

	return nil
}

// calculateJitteredTTL adds a uniform random jitter percentage [0, jitterPercent] to baseTTL.
func (c *RedisCache) calculateJitteredTTL(baseTTL time.Duration) time.Duration {
	pct := c.cfg.RedisJitterPercent
	if pct <= 0 {
		return baseTTL
	}
	if pct > 0.5 {
		pct = 0.5
	}

	rnd := randomFloat64()
	jitterFactor := 1.0 + (rnd * pct)
	return time.Duration(float64(baseTTL) * jitterFactor)
}

func randomFloat64() float64 {
	var b [8]byte
	_, err := rand.Read(b[:])
	if err != nil {
		return 0.0
	}
	num := binary.BigEndian.Uint64(b[:])
	return float64(num) / float64(1<<64-1)
}
