package soroi

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// TestCapacityLRU evicts the least recently used result after reads, writes, or handle creation.
func TestCapacityLRU(t *testing.T) {
	for _, use := range []string{"get", "value-get", "typed-get", "fetch", "query", "set", "invalidate"} {
		t.Run(use, func(t *testing.T) {
			c := NewClient(Options{StaleTime: time.Hour, MaxEntries: 2})
			t.Cleanup(c.Close)
			Set(c, "a", 1)
			Set(c, "b", 2)
			switch use {
			case "get":
				GetState[int](c, "a")
			case "value-get":
				if value, ok := c.Get("a"); !ok || value != 1 {
					t.Fatalf("value read = (%v, %v)", value, ok)
				}
			case "typed-get":
				if value, ok := Get[int](c, "a"); !ok || value != 1 {
					t.Fatalf("typed read = (%v, %v)", value, ok)
				}
			case "fetch":
				if _, err := Fetch[int](context.Background(), c, "a", nil); err != nil {
					t.Fatal(err)
				}
			case "query":
				query := Query(c, "a", func(context.Context) (int, error) { return 4, nil })
				t.Cleanup(query.Close)
			case "set":
				Set(c, "a", 4)
			case "invalidate":
				c.Invalidate("a", InvalidateOptions{Refetch: RefetchNone})
			}
			Set(c, "c", 3)
			if GetState[int](c, "b").HasData || !GetState[int](c, "a").HasData || !GetState[int](c, "c").HasData {
				t.Fatal("capacity did not evict only the least recently used result")
			}
		})
	}
}

// TestCapacityConcurrentWrites keeps the global limit visible after every completed write.
func TestCapacityConcurrentWrites(t *testing.T) {
	client := NewClient(Options{MaxEntries: 4})
	t.Cleanup(client.Close)
	start := make(chan struct{})
	failures := make(chan error, 8)
	var workers sync.WaitGroup
	for worker := range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			for sequence := range 32 {
				key := [2]int{worker, sequence}
				if err := Set(client, key, sequence); err != nil {
					failures <- err
					return
				}
				if retained := client.Stats().CacheEntries; retained > 4 {
					failures <- fmt.Errorf("retained %d results after a completed write", retained)
					return
				}
			}
		}()
	}
	close(start)
	workers.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	if stats := client.Stats(); stats.CacheEntries != 4 || stats.LRUEvictions != 252 {
		t.Fatalf("completed unique writes = %+v", stats)
	}
}

// TestCapacityGroupedEviction preserves ordered group updates when global LRU removes a member.
func TestCapacityGroupedEviction(t *testing.T) {
	client := NewClient(Options{MaxEntries: 2, StaleTime: time.Hour})
	t.Cleanup(client.Close)
	Set(client, "a", 1)
	Set(client, "b", 2)
	fetch := func(context.Context) (int, error) { return 99, nil }
	first, err := QueryDefinition("a", fetch, QueryOptions{Disable: true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := QueryDefinition("b", fetch, QueryOptions{Disable: true})
	if err != nil {
		t.Fatal(err)
	}
	group := Queries(client, first, second)
	t.Cleanup(group.Close)
	Set(client, "c", 3)
	states := group.Snapshot()
	if states[0].HasData || !states[1].HasData || states[1].Data != 2 {
		t.Fatalf("group after eviction = %+v", states)
	}
	if err := Set(client, "a", "wrong type"); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("evicted group member binding = %v", err)
	}
	client.Clear()
	for _, state := range group.Snapshot() {
		if state.HasData {
			t.Fatalf("group retained cleared data = %+v", state)
		}
	}
	group.Close()
	if err := Set(client, "a", "replacement"); err != nil {
		t.Fatalf("closed group retained a cleared binding: %v", err)
	}
}

// TestCapacityRetentionBoundaries keeps eviction, idle collection and maximum age consistent.
func TestCapacityRetentionBoundaries(t *testing.T) {
	scheduler := &manualGCScheduler{timers: make([]*manualGCTimer, 0)}
	client := NewClient(Options{
		MaxEntries: 2,
		MaxAge:     2 * time.Minute,
		GCTime:     time.Minute,
		Clock:      func() time.Time { return time.Unix(0, scheduler.now.Load()) },
	})
	client.gcAfterFunc = scheduler.schedule
	t.Cleanup(client.Close)
	Set(client, "a", 1)
	Set(client, "b", 2)
	evicted := scheduler.latest(t)
	scheduler.now.Store(int64(30 * time.Second))
	if value, ok := Get[int](client, "a"); !ok || value != 1 {
		t.Fatalf("retained read = (%v, %v)", value, ok)
	}
	renewed := scheduler.latest(t)
	Set(client, "c", 3)
	if !evicted.stopped.Load() {
		t.Fatal("eviction left an idle timer attached")
	}
	evicted.callback()
	if stats := client.Stats(); stats.CacheEntries != 2 || stats.LRUEvictions != 1 {
		t.Fatalf("obsolete eviction timer changed retained state: %+v", stats)
	}
	scheduler.now.Store(int64(90 * time.Second))
	renewed.callback()
	if _, ok := client.Get("a"); ok || client.Stats().GCCollections != 1 {
		t.Fatal("idle collection did not remove the renewed key at its deadline")
	}
	scheduler.now.Store(int64(150 * time.Second))
	if _, ok := client.Get("c"); ok {
		t.Fatal("maximum age retained data at its deadline")
	}
	if stats := client.Stats(); stats.CacheEntries != 0 || stats.AgeExpirations != 1 {
		t.Fatalf("retention boundary stats = %+v", stats)
	}
}

// TestCapacityDisabled preserves all cached results for zero and negative limits.
func TestCapacityDisabled(t *testing.T) {
	for _, limit := range []int{0, -1} {
		c := NewClient(Options{MaxEntries: limit})
		for i := 0; i < 3; i++ {
			Set(c, i, i)
		}
		for i := 0; i < 3; i++ {
			if state := GetState[int](c, i); !state.HasData || state.Data != i {
				t.Fatalf("limit %d, key %d = %+v", limit, i, state)
			}
		}
		c.Close()
	}
}

// TestCapacitySubscription notifies evicted observers and preserves their static result contract.
func TestCapacitySubscription(t *testing.T) {
	c := NewClient(Options{StaleTime: time.Hour, MaxEntries: 1})
	t.Cleanup(c.Close)
	Set(c, "a", 1)
	query := Query(c, "a", func(context.Context) (int, error) { return 3, nil })
	t.Cleanup(query.Close)
	<-query.Updates()
	Set(c, "b", "second")
	state := <-query.Updates()
	if state.HasData || state.Data != 0 || state.Fetching || state.Status != Idle {
		t.Fatalf("evicted subscription = %+v", state)
	}
	if err := Set(c, "a", "wrong type"); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("evicted binding = %v", err)
	}
	if value, err := query.Refetch(context.Background()); value != 3 || err != nil {
		t.Fatalf("refetch after eviction = %d, %v", value, err)
	}
	if GetState[string](c, "b").HasData {
		t.Fatal("refetch exceeded capacity")
	}
}

// TestCapacityActiveLoad evicts old data without canceling a refresh or accepting a conflicting result type.
func TestCapacityActiveLoad(t *testing.T) {
	c := NewClient(Options{MaxEntries: 1})
	t.Cleanup(c.Close)
	Set(c, "a", 1)
	started, release := make(chan struct{}), make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		_, err := Fetch(context.Background(), c, "a", func(ctx context.Context) (int, error) {
			close(started)
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-release:
				return 2, nil
			}
		})
		finished <- err
	}()
	<-started
	Set(c, "b", "second")
	if state := GetState[int](c, "a"); state.HasData || !state.Fetching || state.Status != Pending {
		t.Fatalf("evicted refresh = %+v", state)
	}
	if err := Set(c, "a", "wrong type"); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("active binding = %v", err)
	}
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if state := GetState[int](c, "a"); !state.HasData || state.Data != 2 || GetState[string](c, "b").HasData {
		t.Fatalf("completed refresh = %+v", state)
	}
}

// TestCapacityErrors counts retained failures and releases the evicted key for another result type.
func TestCapacityErrors(t *testing.T) {
	c := NewClient(Options{MaxEntries: 1})
	t.Cleanup(c.Close)
	Set(c, "a", 1)
	failure := errors.New("offline")
	_, err := Fetch(
		context.Background(),
		c,
		"b",
		func(context.Context) (string, error) { return "", failure },
	)
	if !errors.Is(err, failure) || GetState[int](c, "a").HasData {
		t.Fatalf("cached failure did not consume capacity: %v", err)
	}
	Set(c, "c", true)
	if state := GetState[string](c, "b"); state.Err != nil || state.Status != Idle {
		t.Fatalf("evicted failure = %+v", state)
	}
	if err := Set(c, "b", 2); err != nil {
		t.Fatalf("evicted key retained an unused type binding: %v", err)
	}
}

// TestCapacityRemoval releases capacity records so discarded keys cannot evict later writes.
func TestCapacityRemoval(t *testing.T) {
	for _, action := range []string{"remove", "clear", "gc"} {
		t.Run(action, func(t *testing.T) {
			c, scheduler := newGCClient(t, time.Minute)
			c.options.MaxEntries = 1
			Set(c, "a", 1)
			old := scheduler.latest(t)
			switch action {
			case "remove":
				c.Remove("a")
			case "clear":
				c.Clear()
			case "gc":
				scheduler.now.Add(int64(time.Minute))
				old.callback()
			}
			Set(c, "b", 2)
			evicted := scheduler.latest(t)
			Set(c, "c", 3)
			if !evicted.stopped.Load() {
				t.Fatal("capacity eviction retained a cleanup timer")
			}
			old.callback()
			if GetState[int](c, "a").HasData || GetState[int](c, "b").HasData || !GetState[int](c, "c").HasData {
				t.Fatal("discarded capacity records affected later cache state")
			}
		})
	}
}

// TestCapacityHandleClose releases a consumer without making its unread data more recently used.
func TestCapacityHandleClose(t *testing.T) {
	c := NewClient(Options{MaxEntries: 2, StaleTime: time.Hour})
	t.Cleanup(c.Close)
	Set(c, "a", 1)
	query := Query(c, "a", func(context.Context) (int, error) { return 4, nil })
	Set(c, "b", 2)
	query.Close()
	Set(c, "c", 3)
	if GetState[int](c, "a").HasData || !GetState[int](c, "b").HasData || !GetState[int](c, "c").HasData {
		t.Fatal("closing a handle changed recency without reading its data")
	}
}

// TestCapacityEvictedHandleRelease removes an unused type binding after the final evicted consumer leaves.
func TestCapacityEvictedHandleRelease(t *testing.T) {
	c := NewClient(Options{MaxEntries: 1, StaleTime: time.Hour})
	t.Cleanup(c.Close)
	Set(c, "a", 1)
	query := Query(c, "a", func(context.Context) (int, error) { return 3, nil })
	Set(c, "b", 2)
	query.Close()
	if err := Set(c, "a", "new type"); err != nil {
		t.Fatalf("released evicted consumer retained metadata: %v", err)
	}
}

// TestCapacityCanceledBinding releases metadata from a canceled initial load without requiring timed GC.
func TestCapacityCanceledBinding(t *testing.T) {
	c := NewClient(Options{MaxEntries: 1})
	t.Cleanup(c.Close)
	started := make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		_, err := Fetch(context.Background(), c, "a", func(ctx context.Context) (int, error) {
			close(started)
			<-ctx.Done()
			return 0, ctx.Err()
		})
		finished <- err
	}()
	<-started
	c.Cancel("a")
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled initial load = %v", err)
	}
	if err := Set(c, "a", "new type"); err != nil {
		t.Fatalf("canceled load retained unowned metadata: %v", err)
	}
}
