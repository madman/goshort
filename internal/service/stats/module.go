package stats

import (
	"time"

	"go.uber.org/fx"

	domainstats "github.com/madman/goshort/internal/domain/stats"
)

// NewConfig provides default configuration for the click statistics collector.
func NewConfig() Config {
	return Config{
		QueueCapacity: 10000,
		FlushInterval: 1 * time.Second,
		BatchSize:     100,
	}
}

// NewCollectorServiceAdapter provides domainstats.Collector interface for uber.fx.
func NewCollectorServiceAdapter(params CollectorParams) domainstats.Collector {
	return NewCollectorService(params)
}

// Module provides statistics collector service dependencies for uber.fx.
var Module = fx.Module("stats",
	fx.Provide(
		NewConfig,
		NewCollectorServiceAdapter,
	),
)
