package stats

import (
	"go.uber.org/fx"

	domainstats "github.com/madman/goshort/internal/domain/stats"
)

// NewCollectorServiceAdapter provides domainstats.Collector interface for uber.fx.
func NewCollectorServiceAdapter(params CollectorParams) domainstats.Collector {
	return NewCollectorService(params)
}

// Module provides statistics collector service dependencies for uber.fx.
var Module = fx.Module("stats",
	fx.Provide(
		NewCollectorServiceAdapter,
	),
)
