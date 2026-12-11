// Package cache is a small in-memory TTL cache that keeps expired entries for
// a retention window so callers can serve stale data when upstream fails.
package cache

import (
	"sync"
	"time"
)

// TTL is a concurrency-safe cache. Zero value is not usable; use New.
type TTL[K comparable, V any] struct {
	mu        sync.Mutex
	items     map[K]entry[V]
	retention time.Duration // how long past expiry an entry is kept for stale reads
	now       func() time.Time
	sets      int
}

type entry[V any] struct {
	val     V
	expires time.Time
}

// New returns a cache that keeps entries for retention after they expire.
func New[K comparable, V any](retention time.Duration, now func() time.Time) *TTL[K, V] {
	if now == nil {
		now = time.Now
	}
	return &TTL[K, V]{items: map[K]entry[V]{}, retention: retention, now: now}
}

// Get returns the value and whether it is still fresh. ok is false when the
// key is absent or past its retention window.
func (c *TTL[K, V]) Get(k K) (v V, fresh, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, found := c.items[k]
	if !found {
		return v, false, false
	}
	now := c.now()
	if now.After(e.expires.Add(c.retention)) {
		delete(c.items, k)
		return v, false, false
	}
	return e.val, now.Before(e.expires), true
}

// Set stores v for ttl.
func (c *TTL[K, V]) Set(k K, v V, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.items[k] = entry[V]{val: v, expires: now.Add(ttl)}
	c.sets++
	if c.sets%256 == 0 {
		c.pruneLocked(now)
	}
}

// Len returns the number of stored entries (including stale ones).
func (c *TTL[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

func (c *TTL[K, V]) pruneLocked(now time.Time) {
	for k, e := range c.items {
		if now.After(e.expires.Add(c.retention)) {
			delete(c.items, k)
		}
	}
}
