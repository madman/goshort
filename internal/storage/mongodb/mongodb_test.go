package mongodb_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx/fxtest"

	"github.com/madman/goshort/internal/config"
	"github.com/madman/goshort/internal/storage/mongodb"
)

func TestNewDatabase(t *testing.T) {
	cfg := &config.Config{
		MongoURI:            "mongodb://localhost:27017",
		MongoDBName:         "test_db",
		MongoConnectTimeout: 1 * time.Second,
	}

	client, err := mongo.Connect()
	if err != nil {
		t.Fatalf("failed to create dummy client: %v", err)
	}

	db := mongodb.NewDatabase(client, cfg)
	if db == nil {
		t.Fatal("expected non-nil mongo database")
	}
	if db.Name() != "test_db" {
		t.Errorf("expected database name 'test_db', got %s", db.Name())
	}
}

func TestNewClient_Creation(t *testing.T) {
	cfg := &config.Config{
		MongoURI:            "mongodb://localhost:27017",
		MongoDBName:         "test_db",
		MongoConnectTimeout: 100 * time.Millisecond,
	}

	lc := fxtest.NewLifecycle(t)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	client, err := mongodb.NewClient(lc, cfg, logger)
	if err != nil {
		t.Fatalf("expected client creation to succeed, got %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil mongo client")
	}
}

func TestNewCircuitBreaker(t *testing.T) {
	cfg := &config.Config{
		MongoCBMaxFailures:  3,
		MongoCBResetTimeout: 5 * time.Second,
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	cb := mongodb.NewCircuitBreaker(cfg, logger)
	if cb == nil {
		t.Fatal("expected non-nil circuit breaker")
	}
	if cb.State().String() != "CLOSED" {
		t.Errorf("expected initial state CLOSED, got %s", cb.State().String())
	}
}
