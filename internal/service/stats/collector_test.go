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
	writeCh  chan struct{}
	initErr  error
	writeErr error
}

func (m *mockStatsRepo) InitIndexes(ctx context.Context) error {
	return m.initErr
}

func (m *mockStatsRepo) WriteBatch(ctx context.Context, items []domainstats.MinutelyStats) error {
	m.mu.Lock()
	if m.writeErr != nil {
		err := m.writeErr
		m.mu.Unlock()
		return err
	}
	cp := make([]domainstats.MinutelyStats, len(items))
	copy(cp, items)
	m.batches = append(m.batches, cp)
	m.mu.Unlock()

	if m.writeCh != nil {
		select {
		case m.writeCh <- struct{}{}:
		default:
		}
	}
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

type statsKey struct {
	shortCode   string
	bucketStart time.Time
}

func aggregateWritten(batches [][]domainstats.MinutelyStats) map[statsKey]int64 {
	totals := make(map[statsKey]int64)
	for _, batch := range batches {
		for _, item := range batch {
			k := statsKey{
				shortCode:   item.ShortCode,
				bucketStart: item.BucketStart.UTC(),
			}
			totals[k] += item.Clicks
		}
	}
	return totals
}

func TestCollectorService_AggregationAndFlush(t *testing.T) {
	mockRepo := &mockStatsRepo{writeCh: make(chan struct{}, 16)}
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

	// Fixed UTC timestamp well away from the minute boundary (:10, :20, :30).
	baseTime := time.Date(2026, 12, 26, 12, 0, 10, 0, time.UTC)
	minute1 := domainstats.TruncateToMinute(baseTime)

	// Record 3 clicks for minute1
	if !collector.RecordClick("code1", baseTime) {
		t.Error("expected RecordClick to return true")
	}
	if !collector.RecordClick("code1", baseTime.Add(10*time.Second)) {
		t.Error("expected RecordClick to return true")
	}
	if !collector.RecordClick("code1", baseTime.Add(20*time.Second)) {
		t.Error("expected RecordClick to return true")
	}

	// Wait deterministically for at least one periodic flush (bounded timeout).
	select {
	case <-mockRepo.writeCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for periodic stats flush")
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	collector.Stop(stopCtx)

	if collector.RecordedCount() != 3 {
		t.Fatalf("expected RecordedCount=3, got %d", collector.RecordedCount())
	}
	if collector.DroppedCount() != 0 {
		t.Fatalf("expected DroppedCount=0, got %d", collector.DroppedCount())
	}

	batches := mockRepo.WrittenBatches()
	if len(batches) == 0 {
		t.Fatal("expected at least 1 written batch, got 0")
	}

	totals := aggregateWritten(batches)
	if len(totals) != 1 {
		t.Fatalf("expected exactly 1 aggregated key, got %d: %+v", len(totals), totals)
	}
	wantKey := statsKey{shortCode: "code1", bucketStart: minute1}
	if got := totals[wantKey]; got != 3 {
		t.Errorf("expected 3 clicks for %+v, got %d", wantKey, got)
	}
}

func TestCollectorService_AggregationAcrossMinuteBoundary(t *testing.T) {
	mockRepo := &mockStatsRepo{writeCh: make(chan struct{}, 16)}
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

	// Fixed UTC timestamp crossing minute boundary: :45, :55 -> 12:00; +20s (12:01:05) -> 12:01.
	baseTime := time.Date(2026, 12, 26, 12, 0, 45, 0, time.UTC)
	minute1 := domainstats.TruncateToMinute(baseTime)
	minute2 := minute1.Add(time.Minute)

	for _, ts := range []time.Time{baseTime, baseTime.Add(10 * time.Second), baseTime.Add(20 * time.Second)} {
		if !collector.RecordClick("code1", ts) {
			t.Fatalf("expected RecordClick(%v) to return true", ts)
		}
	}

	select {
	case <-mockRepo.writeCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for periodic stats flush")
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	collector.Stop(stopCtx)

	totals := aggregateWritten(mockRepo.WrittenBatches())
	if len(totals) != 2 {
		t.Fatalf("expected exactly 2 aggregated keys across minute boundary, got %d: %+v", len(totals), totals)
	}
	if got := totals[statsKey{shortCode: "code1", bucketStart: minute1}]; got != 2 {
		t.Errorf("expected 2 clicks in minute1 (%v), got %d", minute1, got)
	}
	if got := totals[statsKey{shortCode: "code1", bucketStart: minute2}]; got != 1 {
		t.Errorf("expected 1 click in minute2 (%v), got %d", minute2, got)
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
