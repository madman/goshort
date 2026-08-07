package config_test

import (
	"os"
	"testing"
	"time"

	"github.com/madman/goshort/internal/config"
)

func TestLoadConfig_Defaults(t *testing.T) {
	os.Unsetenv("PORT")
	os.Unsetenv("MONGO_URI")
	os.Unsetenv("MONGO_DATABASE")
	os.Unsetenv("MONGO_CONNECT_TIMEOUT")
	os.Unsetenv("MONGO_SERVER_SELECTION_TIMEOUT")
	os.Unsetenv("MONGO_MAX_POOL_SIZE")
	os.Unsetenv("MONGO_MIN_POOL_SIZE")
	os.Unsetenv("MONGO_CB_MAX_FAILURES")
	os.Unsetenv("LOCAL_CACHE_MAX_ITEMS")
	os.Unsetenv("LOCAL_CACHE_TTL")
	os.Unsetenv("NEGATIVE_CACHE_TTL")

	cfg := config.LoadConfig()
	if cfg.Port != "8080" {
		t.Errorf("expected default port 8080, got %s", cfg.Port)
	}
	if cfg.MongoURI != "mongodb://root:example_password@localhost:27017" {
		t.Errorf("expected default mongo URI, got %s", cfg.MongoURI)
	}
	if cfg.MongoDBName != "goshort" {
		t.Errorf("expected default mongo database 'goshort', got %s", cfg.MongoDBName)
	}
	if cfg.MongoConnectTimeout != 5*time.Second {
		t.Errorf("expected default timeout 5s, got %v", cfg.MongoConnectTimeout)
	}
	if cfg.MongoServerSelectionTimeout != 1*time.Second {
		t.Errorf("expected default server selection timeout 1s, got %v", cfg.MongoServerSelectionTimeout)
	}
	if cfg.MongoMaxPoolSize != 100 {
		t.Errorf("expected default max pool size 100, got %d", cfg.MongoMaxPoolSize)
	}
	if cfg.MongoMinPoolSize != 5 {
		t.Errorf("expected default min pool size 5, got %d", cfg.MongoMinPoolSize)
	}
	if cfg.MongoCBMaxFailures != 3 {
		t.Errorf("expected default CB max failures 3, got %d", cfg.MongoCBMaxFailures)
	}
	if cfg.MongoCBResetTimeout != 5*time.Second {
		t.Errorf("expected default CB reset timeout 5s, got %v", cfg.MongoCBResetTimeout)
	}
	if cfg.LocalCacheMaxItems != 100000 {
		t.Errorf("expected default local cache max items 100000, got %d", cfg.LocalCacheMaxItems)
	}
	if cfg.LocalCacheTTL != 60*time.Second {
		t.Errorf("expected default local cache TTL 60s, got %v", cfg.LocalCacheTTL)
	}
	if cfg.NegativeCacheTTL != 15*time.Second {
		t.Errorf("expected default negative cache TTL 15s, got %v", cfg.NegativeCacheTTL)
	}
}

func TestLoadConfig_CustomValues(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("MONGO_URI", "mongodb://localhost:27018")
	t.Setenv("MONGO_DATABASE", "goshort_test")
	t.Setenv("MONGO_CONNECT_TIMEOUT", "10s")
	t.Setenv("MONGO_SERVER_SELECTION_TIMEOUT", "2s")
	t.Setenv("MONGO_MAX_POOL_SIZE", "50")
	t.Setenv("MONGO_MIN_POOL_SIZE", "10")
	t.Setenv("MONGO_CB_MAX_FAILURES", "5")
	t.Setenv("MONGO_CB_RESET_TIMEOUT", "15s")
	t.Setenv("LOCAL_CACHE_MAX_ITEMS", "50000")
	t.Setenv("LOCAL_CACHE_TTL", "30s")
	t.Setenv("NEGATIVE_CACHE_TTL", "10s")

	cfg := config.LoadConfig()
	if cfg.Port != "9090" {
		t.Errorf("expected custom port 9090, got %s", cfg.Port)
	}
	if cfg.MongoURI != "mongodb://localhost:27018" {
		t.Errorf("expected custom mongo URI, got %s", cfg.MongoURI)
	}
	if cfg.MongoDBName != "goshort_test" {
		t.Errorf("expected custom database 'goshort_test', got %s", cfg.MongoDBName)
	}
	if cfg.MongoConnectTimeout != 10*time.Second {
		t.Errorf("expected custom timeout 10s, got %v", cfg.MongoConnectTimeout)
	}
	if cfg.MongoServerSelectionTimeout != 2*time.Second {
		t.Errorf("expected custom server selection timeout 2s, got %v", cfg.MongoServerSelectionTimeout)
	}
	if cfg.MongoMaxPoolSize != 50 {
		t.Errorf("expected custom max pool size 50, got %d", cfg.MongoMaxPoolSize)
	}
	if cfg.MongoMinPoolSize != 10 {
		t.Errorf("expected custom min pool size 10, got %d", cfg.MongoMinPoolSize)
	}
	if cfg.MongoCBMaxFailures != 5 {
		t.Errorf("expected custom CB max failures 5, got %d", cfg.MongoCBMaxFailures)
	}
	if cfg.MongoCBResetTimeout != 15*time.Second {
		t.Errorf("expected custom CB reset timeout 15s, got %v", cfg.MongoCBResetTimeout)
	}
	if cfg.LocalCacheMaxItems != 50000 {
		t.Errorf("expected custom local cache max items 50000, got %d", cfg.LocalCacheMaxItems)
	}
	if cfg.LocalCacheTTL != 30*time.Second {
		t.Errorf("expected custom local cache TTL 30s, got %v", cfg.LocalCacheTTL)
	}
	if cfg.NegativeCacheTTL != 10*time.Second {
		t.Errorf("expected custom negative cache TTL 10s, got %v", cfg.NegativeCacheTTL)
	}
}
