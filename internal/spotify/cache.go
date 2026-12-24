package spotify

import (
	"sync"
	"time"
)

const (
	cacheTTL  = time.Hour
	cacheSize = 2000
)

// cache is a small in-memory map, emptied when full. Its zero value is ready.
type cache[V any] struct {
	mu      sync.Mutex
	entries map[string]entry[V]
}

type entry[V any] struct {
	value   V
	expires time.Time
}

func (c *cache[V]) get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Now().After(e.expires) {
		var zero V
		return zero, false
	}
	return e.value, true
}

func (c *cache[V]) put(key string, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil || len(c.entries) >= cacheSize {
		c.entries = map[string]entry[V]{}
	}
	c.entries[key] = entry[V]{value: value, expires: time.Now().Add(cacheTTL)}
}
