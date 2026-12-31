package lru

import (
	"strconv"
	"sync"
	"testing"
)

func TestLRU(t *testing.T) {
	c := New[string, int](2)
	c.Put("a", 1)
	c.Put("b", 2)
	c.Get("a")    // a is now the most recent
	c.Put("c", 3) // so b goes
	if _, ok := c.Get("b"); ok || c.Len() != 2 {
		t.Errorf("b should be evicted, len %d", c.Len())
	}
	if v, ok := c.Get("a"); !ok || v != 1 {
		t.Errorf("a = %v %v", v, ok)
	}
	c.Put("a", 10) // replace, no growth
	if v, _ := c.Get("a"); v != 10 || c.Len() != 2 {
		t.Errorf("replace: %v len %d", v, c.Len())
	}
	c.RemoveIf(func(k string) bool { return k == "a" })
	if _, ok := c.Get("a"); ok || c.Len() != 1 {
		t.Error("removeIf")
	}
	c.Clear()
	if c.Len() != 0 {
		t.Error("clear")
	}

	// safe from many goroutines (run with -race)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				k := strconv.Itoa(i % 5)
				c.Put(k, g)
				c.Get(k)
				if i%50 == 0 {
					c.RemoveIf(func(string) bool { return false })
				}
			}
		})
	}
	wg.Wait()
	if c.Len() > 2 {
		t.Errorf("grew past its size: %d", c.Len())
	}
}

// BenchmarkCache is the document cache's traffic: a hit on a full cache, and a miss that evicts.
func BenchmarkCache(b *testing.B) {
	c := New[int, int](8)
	for i := range 8 {
		c.Put(i, i)
	}
	b.Run("hit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			c.Get(3)
		}
	})
	b.Run("put-evict", func(b *testing.B) {
		b.ReportAllocs()
		i := 8
		for b.Loop() {
			c.Put(i, i)
			i++
		}
	})
}

func TestWeightedCacheEvictsByTotalAndRecountsReplacement(t *testing.T) {
	c := NewWeighted[string](8, 10, func(n int) int { return n })
	c.Put("a", 4)
	c.Put("b", 4)
	c.Get("a")
	c.Put("c", 5)
	if _, ok := c.Get("b"); ok {
		t.Fatal("the oldest entry still exists after exceeding the weight budget")
	}
	c.Put("a", 1)
	c.Put("d", 4)
	if c.Len() != 3 {
		t.Fatalf("replacement should free space for d without evictions, got %d entries", c.Len())
	}
}
