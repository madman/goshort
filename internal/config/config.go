package config

import (
	"os"
	"time"

	"go.uber.org/fx"
)

// Config holds the application configuration parameters.
type Config struct {
	// Port specifies the HTTP server port (e.g., "8080").
	Port string
	// BaseURL specifies the domain base URL prefix for short URLs (e.g., "http://localhost:8080").
	BaseURL string
	// MongoURI specifies the MongoDB connection string.
	MongoURI string
	// MongoDBName specifies the MongoDB database name.
	MongoDBName string
	// MongoConnectTimeout specifies the timeout duration for connecting/pinging MongoDB.
	MongoConnectTimeout time.Duration
	// MongoServerSelectionTimeout specifies the server selection timeout for MongoDB driver.
	MongoServerSelectionTimeout time.Duration
	// MongoMaxPoolSize specifies the maximum connection pool size for MongoDB.
	MongoMaxPoolSize uint64
	// MongoMinPoolSize specifies the minimum connection pool size for MongoDB.
	MongoMinPoolSize uint64
	// MongoCBMaxFailures specifies the consecutive failures threshold before opening the Circuit Breaker.
	MongoCBMaxFailures uint32
	// MongoCBResetTimeout specifies the duration to wait before attempting recovery (Half-Open state).
	MongoCBResetTimeout time.Duration
	// LocalCacheMaxItems specifies the maximum number of items held in the local in-memory cache.
	LocalCacheMaxItems int
	// LocalCacheTTL specifies the default Time-To-Live duration for positive cache entries in local cache.
	LocalCacheTTL time.Duration
	// NegativeCacheTTL specifies the Time-To-Live duration for non-existent code entries (negative cache).
	NegativeCacheTTL time.Duration
	// RedisAddr specifies the Redis server host:port address (e.g., "localhost:6379").
	RedisAddr string
	// RedisPassword specifies the Redis server password.
	RedisPassword string
	// RedisDB specifies the Redis database index (e.g., 0).
	RedisDB int
	// RedisCacheTTL specifies the default Time-To-Live duration for positive cache entries in Redis.
	RedisCacheTTL time.Duration
	// RedisNegativeCacheTTL specifies the Time-To-Live duration for negative cache entries in Redis.
	RedisNegativeCacheTTL time.Duration
	// RedisTimeout specifies execution timeout for individual Redis operations.
	RedisTimeout time.Duration
	// RedisCBMaxFailures specifies the consecutive failures threshold before opening Redis Circuit Breaker.
	RedisCBMaxFailures uint32
	// RedisCBResetTimeout specifies duration to wait before attempting recovery (Half-Open state) for Redis Circuit Breaker.
	RedisCBResetTimeout time.Duration
	// RedisJitterPercent specifies the max ratio (0.0 - 0.5) of random jitter added to Redis TTLs.
	RedisJitterPercent float64
}

// LoadConfig loads configuration settings from environment variables.
func LoadConfig() *Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:" + port
	}

	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://root:example_password@localhost:27017"
	}

	mongoDatabase := os.Getenv("MONGO_DATABASE")
	if mongoDatabase == "" {
		mongoDatabase = "goshort"
	}

	timeoutStr := os.Getenv("MONGO_CONNECT_TIMEOUT")
	timeout := 5 * time.Second
	if timeoutStr != "" {
		if parsedTimeout, err := time.ParseDuration(timeoutStr); err == nil && parsedTimeout > 0 {
			timeout = parsedTimeout
		}
	}

	serverSelectionTimeoutStr := os.Getenv("MONGO_SERVER_SELECTION_TIMEOUT")
	serverSelectionTimeout := 1 * time.Second
	if serverSelectionTimeoutStr != "" {
		if parsed, err := time.ParseDuration(serverSelectionTimeoutStr); err == nil && parsed > 0 {
			serverSelectionTimeout = parsed
		}
	}

	maxPoolSize := uint64(100)
	if poolStr := os.Getenv("MONGO_MAX_POOL_SIZE"); poolStr != "" {
		if parsed, err := parseUint64(poolStr); err == nil && parsed > 0 {
			maxPoolSize = parsed
		}
	}

	minPoolSize := uint64(5)
	if poolStr := os.Getenv("MONGO_MIN_POOL_SIZE"); poolStr != "" {
		if parsed, err := parseUint64(poolStr); err == nil {
			minPoolSize = parsed
		}
	}

	cbMaxFailures := uint32(3)
	if cbFailStr := os.Getenv("MONGO_CB_MAX_FAILURES"); cbFailStr != "" {
		if parsed, err := parseUint32(cbFailStr); err == nil && parsed > 0 {
			cbMaxFailures = parsed
		}
	}

	cbResetTimeoutStr := os.Getenv("MONGO_CB_RESET_TIMEOUT")
	cbResetTimeout := 5 * time.Second
	if cbResetTimeoutStr != "" {
		if parsed, err := time.ParseDuration(cbResetTimeoutStr); err == nil && parsed > 0 {
			cbResetTimeout = parsed
		}
	}

	localCacheMaxItems := 100000
	if maxItemsStr := os.Getenv("LOCAL_CACHE_MAX_ITEMS"); maxItemsStr != "" {
		if parsed, err := parseUint64(maxItemsStr); err == nil && parsed > 0 {
			localCacheMaxItems = int(parsed)
		}
	}

	localCacheTTLStr := os.Getenv("LOCAL_CACHE_TTL")
	localCacheTTL := 60 * time.Second
	if localCacheTTLStr != "" {
		if parsed, err := time.ParseDuration(localCacheTTLStr); err == nil && parsed > 0 {
			localCacheTTL = parsed
		}
	}

	negativeCacheTTLStr := os.Getenv("NEGATIVE_CACHE_TTL")
	negativeCacheTTL := 15 * time.Second
	if negativeCacheTTLStr != "" {
		if parsed, err := time.ParseDuration(negativeCacheTTLStr); err == nil && parsed > 0 {
			negativeCacheTTL = parsed
		}
	}

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	redisPassword := os.Getenv("REDIS_PASSWORD")

	redisDB := 0
	if dbStr := os.Getenv("REDIS_DB"); dbStr != "" {
		if parsed, err := parseUint64(dbStr); err == nil {
			redisDB = int(parsed)
		}
	}

	redisCacheTTL := 15 * time.Minute
	if redisTTLStr := os.Getenv("REDIS_CACHE_TTL"); redisTTLStr != "" {
		if parsed, err := time.ParseDuration(redisTTLStr); err == nil && parsed > 0 {
			redisCacheTTL = parsed
		}
	}

	redisNegativeCacheTTL := 15 * time.Second
	if redisNegTTLStr := os.Getenv("REDIS_NEGATIVE_CACHE_TTL"); redisNegTTLStr != "" {
		if parsed, err := time.ParseDuration(redisNegTTLStr); err == nil && parsed > 0 {
			redisNegativeCacheTTL = parsed
		}
	}

	redisTimeout := 50 * time.Millisecond
	if redisTimeoutStr := os.Getenv("REDIS_TIMEOUT"); redisTimeoutStr != "" {
		if parsed, err := time.ParseDuration(redisTimeoutStr); err == nil && parsed > 0 {
			redisTimeout = parsed
		}
	}

	redisCBMaxFailures := uint32(3)
	if redisCBFailStr := os.Getenv("REDIS_CB_MAX_FAILURES"); redisCBFailStr != "" {
		if parsed, err := parseUint32(redisCBFailStr); err == nil && parsed > 0 {
			redisCBMaxFailures = parsed
		}
	}

	redisCBResetTimeout := 5 * time.Second
	if redisCBResetTimeoutStr := os.Getenv("REDIS_CB_RESET_TIMEOUT"); redisCBResetTimeoutStr != "" {
		if parsed, err := time.ParseDuration(redisCBResetTimeoutStr); err == nil && parsed > 0 {
			redisCBResetTimeout = parsed
		}
	}

	redisJitterPercent := 0.10

	return &Config{
		Port:                        port,
		BaseURL:                     baseURL,
		MongoURI:                    mongoURI,
		MongoDBName:                 mongoDatabase,
		MongoConnectTimeout:         timeout,
		MongoServerSelectionTimeout: serverSelectionTimeout,
		MongoMaxPoolSize:            maxPoolSize,
		MongoMinPoolSize:            minPoolSize,
		MongoCBMaxFailures:          cbMaxFailures,
		MongoCBResetTimeout:         cbResetTimeout,
		LocalCacheMaxItems:          localCacheMaxItems,
		LocalCacheTTL:               localCacheTTL,
		NegativeCacheTTL:            negativeCacheTTL,
		RedisAddr:                   redisAddr,
		RedisPassword:               redisPassword,
		RedisDB:                     redisDB,
		RedisCacheTTL:               redisCacheTTL,
		RedisNegativeCacheTTL:       redisNegativeCacheTTL,
		RedisTimeout:                redisTimeout,
		RedisCBMaxFailures:          redisCBMaxFailures,
		RedisCBResetTimeout:         redisCBResetTimeout,
		RedisJitterPercent:          redisJitterPercent,
	}
}

func parseUint64(s string) (uint64, error) {
	var val uint64
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, os.ErrInvalid
		}
		val = val*10 + uint64(ch-'0')
	}
	return val, nil
}

func parseUint32(s string) (uint32, error) {
	val, err := parseUint64(s)
	if err != nil || val > 4294967295 {
		return 0, os.ErrInvalid
	}
	return uint32(val), nil
}

// Module provides the configuration dependency for uber.fx.
var Module = fx.Module("config",
	fx.Provide(LoadConfig),
)
