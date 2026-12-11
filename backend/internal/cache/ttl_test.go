package cache

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func TestTTL(t *testing.T) {
	clk := &clock{t: time.Unix(1_000_000, 0)}
	c := New[string, int](time.Hour, clk.now)

	if _, _, ok := c.Get("a"); ok {
		t.Fatal("empty cache returned a value")
	}

	c.Set("a", 1, time.Minute)
	if v, fresh, ok := c.Get("a"); !ok || !fresh || v != 1 {
		t.Fatalf("fresh get = %v %v %v", v, fresh, ok)
	}

	clk.advance(2 * time.Minute)
	if v, fresh, ok := c.Get("a"); !ok || fresh || v != 1 {
		t.Fatalf("stale get = %v %v %v", v, fresh, ok)
	}

	clk.advance(time.Hour)
	if _, _, ok := c.Get("a"); ok {
		t.Fatal("entry past retention still returned")
	}
	if c.Len() != 0 {
		t.Fatalf("Len = %d after expiry read", c.Len())
	}
}

func TestPrune(t *testing.T) {
	clk := &clock{t: time.Unix(1_000_000, 0)}
	c := New[int, int](time.Minute, clk.now)
	for i := 0; i < 100; i++ {
		c.Set(i, i, time.Second)
	}
	clk.advance(time.Hour)
	for i := 100; i < 256; i++ { // the 256th Set triggers a prune
		c.Set(i, i, time.Hour)
	}
	if got := c.Len(); got != 156 {
		t.Fatalf("Len = %d, want 156 (old entries pruned)", got)
	}
}
