package main

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/v2/mongo"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/fx"

	rediscache "github.com/madman/goshort/internal/cache/redis"
	"github.com/madman/goshort/internal/config"
	domainstats "github.com/madman/goshort/internal/domain/stats"
	domainurl "github.com/madman/goshort/internal/domain/url"
	"github.com/madman/goshort/internal/storage/mongodb"
)

func TestAppOptions_Validate(t *testing.T) {
	if err := fx.ValidateApp(appOptions()...); err != nil {
		t.Fatalf("fx.ValidateApp failed: %v", err)
	}
}

func breakerPtr(t *testing.T, v any, label string) uintptr {
	t.Helper()
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	f := rv.FieldByName("cb")
	if !f.IsValid() || f.Kind() != reflect.Ptr || f.IsNil() {
		t.Fatalf("%s: expected non-nil *resilience.CircuitBreaker field 'cb'", label)
	}
	return f.Pointer()
}

func TestCircuitBreakers_IsolatedPerModule(t *testing.T) {
	var (
		rc        rediscache.Cache
		urlRepo   domainurl.Repository
		statsRepo domainstats.Repository
	)

	// Decorate external clients with nil/dummy values so constructors do not open network connections.
	app := fx.New(
		fx.NopLogger,
		fx.Provide(NewLogger),
		config.Module,
		rediscache.Module,
		mongodb.Module,
		fx.Decorate(func() *goredis.Client { return nil }),
		fx.Decorate(func() *mongo.Database { return nil }),
		fx.Populate(&rc, &urlRepo, &statsRepo),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("fx.New failed: %v", err)
	}

	redisPtr := breakerPtr(t, rc, "rediscache.Cache")
	mongoURLPtr := breakerPtr(t, urlRepo, "mongodb.Repository")
	mongoStatsPtr := breakerPtr(t, statsRepo, "mongodb.StatsRepository")

	if redisPtr == mongoURLPtr {
		t.Fatalf("expected distinct CircuitBreaker instances for Redis and MongoDB, both got %#x", redisPtr)
	}
	if mongoURLPtr != mongoStatsPtr {
		t.Fatalf("expected MongoDB URL and Stats repositories to share one CircuitBreaker, got %#x vs %#x", mongoURLPtr, mongoStatsPtr)
	}
}
