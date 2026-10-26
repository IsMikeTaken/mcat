// Package lru is a small least-recently-used cache, safe for use from several goroutines.
package lru

import (
	linked "container/list"
	"sync"
)

// Cache holds up to max entries, dropping the least recently used one when a new one doesn't fit.
type Cache[K comparable, V any] struct {
	mu    sync.Mutex
	max   int
	order *linked.List // of *lruEntry, most recently used first
	items map[K]*linked.Element
}

type lruEntry[K comparable, V any] struct {
	key K
	val V
}

// New returns an empty cache that holds up to max entries.
func New[K comparable, V any](max int) *Cache[K, V] {
	return &Cache[K, V]{max: max, order: linked.New(), items: map[K]*linked.Element{}}
}

// Get returns the value for k, marking it the most recently used.
func (c *Cache[K, V]) Get(k K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.items[k]; ok {
		c.order.MoveToFront(e)
		return e.Value.(*lruEntry[K, V]).val, true
	}
	var zero V
	return zero, false
}

// Put adds or replaces k, dropping the least recently used entry when full.
func (c *Cache[K, V]) Put(k K, v V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.items[k]; ok {
		e.Value.(*lruEntry[K, V]).val = v
		c.order.MoveToFront(e)
		return
	}
	c.items[k] = c.order.PushFront(&lruEntry[K, V]{k, v})
	if c.order.Len() > c.max {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.items, last.Value.(*lruEntry[K, V]).key)
	}
}

// RemoveIf drops every entry whose key matches.
func (c *Cache[K, V]) RemoveIf(match func(K) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.items {
		if match(k) {
			c.order.Remove(e)
			delete(c.items, k)
		}
	}
}

// Clear empties the cache.
func (c *Cache[K, V]) Clear() { c.RemoveIf(func(K) bool { return true }) }

// Len is how many entries the cache holds.
func (c *Cache[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}
