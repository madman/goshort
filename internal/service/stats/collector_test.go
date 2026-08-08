package stats_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	domainstats "github.com/madman/goshort/internal/domain/stats"
	servicestats "github.com/madman/goshort/internal/service/stats"
)

type mockStatsRepo struct {
	mu       sync.Mutex
	batches  [][]domainstats.MinutelyStats
	initErr  error
	writeErr error
}

func (m *mockStatsRepo) InitIndexes(ctx context.Context) error {
	return m.initErr
}

func (m *mockStatsRepo) WriteBatch(ctx context.Context, items []domainstats.MinutelyStats) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeErr != nil {
		return m.writeErr
	}
	cp := make([]domainstats.MinutelyStats, len(items))
	copy(cp, items)
	m.batches = append(m.batches, cp)
	return nil
}

func (m *mockStatsRepo) GetStats(ctx context.Context, query domainstats.StatsQuery) ([]domainstats.MinutelyStats, error) {
	return nil, nil
}

func (m *mockStatsRepo) WrittenBatches() [][]domainstats.MinutelyStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	res := make([][]domainstats.MinutelyStats, len(m.batches))
	copy(res, m.batches)
	return res
}

func TestCollectorService_AggregationAndFlush(t *testing.T) {
	mockRepo := &mockStatsRepo{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := servicestats.Config{
		QueueCapacity: 100,
		FlushInterval: 50 * time.Millisecond,
		BatchSize:     10,
	}

	collector := servicestats.NewCollectorService(servicestats.CollectorParams{
		Repo:   mockRepo,
		Config: cfg,
		Logger: logger,
	})

	collector.Start()

	now := time.Now().UTC()
	minute1 := domainstats.TruncateToMinute(now)

	// Record 3 clicks for minute1
	if !collector.RecordClick("code1", now) {
		t.Error("expected RecordClick to return true")
	}
	if !collector.RecordClick("code1", now.Add(10*time.Second)) {
		t.Error("expected RecordClick to return true")
	}
	if !collector.RecordClick("code1", now.Add(20*time.Second)) {
		t.Error("expected RecordClick to return true")
	}

	// Wait for ticker flush
	time.Sleep(100 * time.Millisecond)

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	collector.Stop(stopCtx)

	batches := mockRepo.WrittenBatches()
	if len(batches) == 0 {
		t.Fatal("expected at least 1 written batch, got 0")
	}

	var found *domainstats.MinutelyStats
	for _, batch := range batches {
		for _, item := range batch {
			if item.ShortCode == "code1" && item.BucketStart.Equal(minute1) {
				found = &item
				break
			}
		}
	}

	if found == nil {
		t.Fatal("expected to find aggregated stats for code1")
	}

	if found.Clicks != 3 {
		t.Errorf("expected 3 clicks, got %d", found.Clicks)
	}
}

func TestCollectorService_QueueOverflow(t *testing.T) {
	mockRepo := &mockStatsRepo{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := servicestats.Config{
		QueueCapacity: 2, // Very small queue
		FlushInterval: 1 * time.Hour,
		BatchSize:     100,
	}

	// Create collector WITHOUT starting worker thread so queue fills up
	collector := servicestats.NewCollectorService(servicestats.CollectorParams{
		Repo:   mockRepo,
		Config: cfg,
		Logger: logger,
	})

	now := time.Now().UTC()

	// Fill queue capacity = 2
	collector.RecordClick("code1", now)
	collector.RecordClick("code2", now)

	// 3rd click should overflow and return false
	accepted := collector.RecordClick("code3", now)
	if accepted {
		t.Errorf("expected RecordClick to return false when queue is full")
	}

	if collector.DroppedCount() != 1 {
		t.Errorf("expected DroppedCount to be 1, got %d", collector.DroppedCount())
	}
}
