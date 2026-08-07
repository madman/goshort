package localcache

import (
	"container/list"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/fx"

	"github.com/madman/goshort/internal/config"
	domainurl "github.com/madman/goshort/internal/domain/url"
)

// Cache defines the local in-memory caching operations.
type Cache interface {
	Get(key string) (*domainurl.URL, error, bool)
	Set(key string, val *domainurl.URL, err error, ttl time.Duration)
	Delete(key string)
	Metrics() Metrics
}

// Metrics tracks local cache performance counters.
type Metrics struct {
	Hits         uint64
	Misses       uint64
	NegativeHits uint64
	Evictions    uint64
}

type entry struct {
	key       string
	val       *domainurl.URL
	err       error
	expiresAt time.Time
}

// LocalCache implements thread-safe LRU in-memory cache with TTL.
type LocalCache struct {
	mu        sync.RWMutex
	items     map[string]*list.Element
	evictList *list.List
	maxItems  int

	hits         atomic.Uint64
	misses       atomic.Uint64
	negativeHits atomic.Uint64
	evictions    atomic.Uint64
}

// NewCache constructs a new LocalCache instance based on config limits.
func NewCache(cfg *config.Config) Cache {
	maxItems := cfg.LocalCacheMaxItems
	if maxItems <= 0 {
		maxItems = 100000
	}
	return &LocalCache{
		items:     make(map[string]*list.Element),
		evictList: list.New(),
		maxItems:  maxItems,
	}
}

// Get fetches an item from cache. Returns (val, err, hit).
// If item is expired, it is removed from cache and returned as a miss.
func (c *LocalCache) Get(key string) (*domainurl.URL, error, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, exists := c.items[key]
	if !exists {
		c.misses.Add(1)
		return nil, nil, false
	}

	e := elem.Value.(*entry)
	if time.Now().After(e.expiresAt) {
		c.removeElement(elem)
		c.misses.Add(1)
		return nil, nil, false
	}

	c.evictList.MoveToFront(elem)

	if e.err != nil {
		c.negativeHits.Add(1)
		c.hits.Add(1)
		return nil, e.err, true
	}

	c.hits.Add(1)
	return e.val, nil, true
}

// Set stores an item in cache with a TTL duration.
func (c *LocalCache) Set(key string, val *domainurl.URL, err error, ttl time.Duration) {
	if ttl <= 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	expiresAt := time.Now().Add(ttl)

	if elem, exists := c.items[key]; exists {
		c.evictList.MoveToFront(elem)
		e := elem.Value.(*entry)
		e.val = val
		e.err = err
		e.expiresAt = expiresAt
		return
	}

	e := &entry{
		key:       key,
		val:       val,
		err:       err,
		expiresAt: expiresAt,
	}
	elem := c.evictList.PushFront(e)
	c.items[key] = elem

	if c.evictList.Len() > c.maxItems {
		c.removeOldest()
	}
}

// Delete removes a key from cache.
func (c *LocalCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, exists := c.items[key]; exists {
		c.removeElement(elem)
	}
}

// Metrics snapshot of cache counters.
func (c *LocalCache) Metrics() Metrics {
	return Metrics{
		Hits:         c.hits.Load(),
		Misses:       c.misses.Load(),
		NegativeHits: c.negativeHits.Load(),
		Evictions:    c.evictions.Load(),
	}
}

func (c *LocalCache) removeElement(elem *list.Element) {
	c.evictList.Remove(elem)
	e := elem.Value.(*entry)
	delete(c.items, e.key)
}

func (c *LocalCache) removeOldest() {
	elem := c.evictList.Back()
	if elem != nil {
		c.removeElement(elem)
		c.evictions.Add(1)
	}
}

// Module provides local cache dependency for uber.fx.
var Module = fx.Module("localcache",
	fx.Provide(NewCache),
)
