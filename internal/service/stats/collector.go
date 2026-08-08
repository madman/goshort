package stats

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/fx"

	domainstats "github.com/madman/goshort/internal/domain/stats"
)

// Config defines the configuration options for the click statistics collector worker.
type Config struct {
	QueueCapacity int           `env:"STATS_QUEUE_CAPACITY" envDefault:"10000"`
	FlushInterval time.Duration `env:"STATS_FLUSH_INTERVAL" envDefault:"1s"`
	BatchSize     int           `env:"STATS_BATCH_SIZE" envDefault:"100"`
}

type bucketKey struct {
	shortCode   string
	bucketStart time.Time
}

// CollectorService implements domainstats.Collector, asynchronously buffering click events
// and flushing minutely aggregated statistics batches to storage.
type CollectorService struct {
	repo          domainstats.Repository
	queue         chan domainstats.ClickEvent
	logger        *slog.Logger
	cfg           Config
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
	droppedCount  atomic.Int64
	recordedCount atomic.Int64
}

// CollectorParams encapsulates dependencies for constructing CollectorService using fx.In.
type CollectorParams struct {
	fx.In
	Lifecycle fx.Lifecycle
	Repo      domainstats.Repository
	Config    Config
	Logger    *slog.Logger
}

// NewCollectorService constructs a CollectorService and registers Uber Fx Lifecycle hooks.
func NewCollectorService(params CollectorParams) *CollectorService {
	ctx, cancel := context.WithCancel(context.Background())

	if params.Config.QueueCapacity <= 0 {
		params.Config.QueueCapacity = 10000
	}
	if params.Config.FlushInterval <= 0 {
		params.Config.FlushInterval = 1 * time.Second
	}
	if params.Config.BatchSize <= 0 {
		params.Config.BatchSize = 100
	}

	cs := &CollectorService{
		repo:   params.Repo,
		queue:  make(chan domainstats.ClickEvent, params.Config.QueueCapacity),
		logger: params.Logger,
		cfg:    params.Config,
		ctx:    ctx,
		cancel: cancel,
	}

	if params.Lifecycle != nil {
		params.Lifecycle.Append(fx.Hook{
			OnStart: func(startCtx context.Context) error {
				// Initialize DB indexes
				if err := cs.repo.InitIndexes(startCtx); err != nil {
					cs.logger.WarnContext(startCtx, "failed to initialize stats indexes on start", slog.Any("error", err))
				}
				cs.Start()
				return nil
			},
			OnStop: func(stopCtx context.Context) error {
				cs.Stop(stopCtx)
				return nil
			},
		})
	}

	return cs
}

// Start launches the background flusher worker goroutine.
func (c *CollectorService) Start() {
	c.wg.Add(1)
	go c.workerLoop()
	c.logger.Info("started statistics collector worker",
		slog.Int("capacity", c.cfg.QueueCapacity),
		slog.Duration("flush_interval", c.cfg.FlushInterval),
		slog.Int("batch_size", c.cfg.BatchSize),
	)
}

// RecordClick submits a click event asynchronously to the bounded queue.
// Returns false if the queue is full (event is dropped to prevent blocking redirect).
func (c *CollectorService) RecordClick(code string, clickedAt time.Time) bool {
	if code == "" {
		return false
	}

	event := domainstats.ClickEvent{
		ShortCode: code,
		ClickedAt: clickedAt.UTC(),
	}

	select {
	case c.queue <- event:
		c.recordedCount.Add(1)
		return true
	default:
		c.droppedCount.Add(1)
		c.logger.Warn("stats collector queue full, dropped click event",
			slog.String("short_code", code),
			slog.Int64("total_dropped", c.droppedCount.Load()),
		)
		return false
	}
}

// DroppedCount returns the total number of dropped click events due to queue overflow.
func (c *CollectorService) DroppedCount() int64 {
	return c.droppedCount.Load()
}

// RecordedCount returns the total number of successfully enqueued click events.
func (c *CollectorService) RecordedCount() int64 {
	return c.recordedCount.Load()
}

// Stop safely stops the collector worker, draining remaining queue items and flushing pending batches.
func (c *CollectorService) Stop(ctx context.Context) {
	c.cancel()
	close(c.queue)

	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		c.logger.Info("statistics collector stopped gracefully",
			slog.Int64("recorded", c.recordedCount.Load()),
			slog.Int64("dropped", c.droppedCount.Load()),
		)
	case <-ctx.Done():
		c.logger.Error("statistics collector stop timed out before worker finished")
	}
}

func (c *CollectorService) workerLoop() {
	defer c.wg.Done()

	ticker := time.NewTicker(c.cfg.FlushInterval)
	defer ticker.Stop()

	aggregated := make(map[bucketKey]*domainstats.MinutelyStats)

	flush := func() {
		if len(aggregated) == 0 {
			return
		}

		batch := make([]domainstats.MinutelyStats, 0, len(aggregated))
		for _, item := range aggregated {
			batch = append(batch, *item)
		}

		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := c.repo.WriteBatch(flushCtx, batch)
		cancel()

		if err != nil {
			c.logger.Error("failed to flush stats batch to repository", slog.Any("error", err), slog.Int("items", len(batch)))
		} else {
			c.logger.Debug("flushed stats batch to repository", slog.Int("items", len(batch)))
		}

		// Reset in-memory map
		aggregated = make(map[bucketKey]*domainstats.MinutelyStats)
	}

	for {
		select {
		case event, ok := <-c.queue:
			if !ok {
				// Queue channel closed during shutdown, flush remaining aggregated stats
				flush()
				return
			}

			bStart := domainstats.TruncateToMinute(event.ClickedAt)
			key := bucketKey{shortCode: event.ShortCode, bucketStart: bStart}

			stat, exists := aggregated[key]
			if !exists {
				aggregated[key] = &domainstats.MinutelyStats{
					ShortCode:     event.ShortCode,
					BucketStart:   bStart,
					Clicks:        1,
					LastClickedAt: event.ClickedAt,
				}
			} else {
				stat.Clicks++
				if event.ClickedAt.After(stat.LastClickedAt) {
					stat.LastClickedAt = event.ClickedAt
				}
			}

			if len(aggregated) >= c.cfg.BatchSize {
				flush()
			}

		case <-ticker.C:
			flush()
		}
	}
}
