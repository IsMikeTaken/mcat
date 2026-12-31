// Package lru is a small least-recently-used cache, safe for use from several goroutines.
package lru

import (
	linked "container/list"
	"sync"
)

// Cache holds up to max entries, dropping the least recently used one when a new one doesn't fit.
type Cache[K comparable, V any] struct {
	mu           sync.Mutex
	max          int
	budget, used int
	weight       func(V) int
	order        *linked.List // of *lruEntry, most recently used first
	items        map[K]*linked.Element
}

type lruEntry[K comparable, V any] struct {
	key    K
	val    V
	weight int
}

// New returns an empty cache that holds up to size entries.
func New[K comparable, V any](size int) *Cache[K, V] {
	return &Cache[K, V]{max: size, order: linked.New(), items: map[K]*linked.Element{}}
}

// NewWeighted also limits the weight of all entries. A value over budget bypasses the cache.
func NewWeighted[K comparable, V any](size, budget int, weight func(V) int) *Cache[K, V] {
	c := New[K, V](size)
	c.budget, c.weight = budget, weight
	return c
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

// Put adds or replaces key, dropping the least recently used entry when full.
func (c *Cache[K, V]) Put(key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.max <= 0 {
		return
	}
	weight := 0
	if c.weight != nil {
		weight = c.weight(value)
	}
	if existing, ok := c.items[key]; ok {
		c.remove(existing)
	}
	if weight > c.budget {
		return
	}
	c.items[key] = c.order.PushFront(&lruEntry[K, V]{key: key, val: value, weight: weight})
	c.used += weight
	for c.order.Len() > c.max || c.used > c.budget {
		c.remove(c.order.Back())
	}
}

func (c *Cache[K, V]) remove(e *linked.Element) {
	entry := e.Value.(*lruEntry[K, V])
	c.used -= entry.weight
	c.order.Remove(e)
	delete(c.items, entry.key)
}

// RemoveIf drops every entry whose key matches.
func (c *Cache[K, V]) RemoveIf(match func(K) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.items {
		if match(k) {
			c.remove(e)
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
