package lru

import (
	"testing"
	"time"
)

func TestCleanupStopsWhenEmpty(t *testing.T) {
	c := NewLRU[int, int](2, nil, time.Hour)
	if c.done != nil {
		t.Fatal("cleanup started before the first entry")
	}
	c.Add(1, 1)
	c.Add(2, 2)
	done := c.done
	c.Remove(1)
	select {
	case <-done:
		t.Fatal("cleanup stopped with an entry remaining")
	default:
	}
	c.Remove(2)
	select {
	case <-done:
	default:
		t.Fatal("removing the last entry left cleanup running")
	}

	c.Add(3, 3)
	done = c.done
	c.Purge()
	select {
	case <-done:
	default:
		t.Fatal("purging a reused cache left cleanup running")
	}
}

func TestCleanupRestartsAfterExpiration(t *testing.T) {
	evicted := make(chan int, 2)
	c := NewLRU(2, func(k, _ int) { evicted <- k }, 50*time.Millisecond)
	for i := 1; i <= 2; i++ {
		c.Add(i, i)
		select {
		case k := <-evicted:
			if k != i {
				t.Fatalf("evicted %d, want %d", k, i)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("entry %d was never evicted", i)
		}
		c.mu.RLock()
		stopped := c.done == nil
		c.mu.RUnlock()
		if !stopped {
			t.Fatal("expiring the last entry left cleanup running")
		}
	}
}
