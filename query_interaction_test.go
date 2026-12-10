package soroi

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newInteractionClient supplies independently controlled comparison time, ticks and lifecycle barriers.
func newInteractionClient(t *testing.T, options Options) (*Client, <-chan *pollTestTimer, *EventSubscription) {
	t.Helper()
	if options.Clock == nil {
		options.Clock = func() time.Time { return time.Unix(1000, 0) }
	}
	client, timers := newPollingClient(t, options)
	events := subscribeTestEvents(t, client, EventOptions{Key: "target", Buffer: 128})
	t.Cleanup(func() {
		if dropped := events.Dropped(); dropped != 0 {
			t.Errorf("lost %d lifecycle barrier events", dropped)
		}
	})
	return client, timers, events
}

// interactionReceive bounds harness waits without using elapsed time to establish operation order.
func interactionReceive[V any](t *testing.T, values <-chan V) V {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("interaction barrier was not reached")
		var zero V
		return zero
	}
}

// interactionGate releases blocked callbacks even when an assertion aborts the test.
func interactionGate(t *testing.T) (<-chan struct{}, func()) {
	t.Helper()
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	return release, unblock
}

// interactionRace releases two ready workers together and joins them, including on assertion failure.
func interactionRace(t *testing.T, first, second func()) {
	t.Helper()
	gate, open := interactionGate(t)
	ready, done := make(chan struct{}, 2), make(chan struct{})
	var workers sync.WaitGroup
	for _, action := range []func(){first, second} {
		workers.Add(1)
		go func() {
			defer workers.Done()
			ready <- struct{}{}
			<-gate
			action()
		}()
	}
	go func() {
		workers.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		open()
		interactionReceive(t, done)
	})
	interactionReceive(t, ready)
	interactionReceive(t, ready)
	open()
	interactionReceive(t, done)
}

// interactionEvent waits for a positively observed lifecycle transition of the specified shared load.
func interactionEvent(
	t *testing.T,
	events *EventSubscription,
	kind EventKind,
	loadID uint64,
) Event {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case event, open := <-events.Events():
			if !open {
				t.Fatal("event stream closed before interaction barrier")
			}
			if event.Kind == kind && (loadID == 0 || event.LoadID == loadID) {
				if events.Dropped() != 0 {
					t.Fatal("interaction event history was incomplete")
				}
				return event
			}
		case <-timer.C:
			t.Fatalf("missing interaction event %v for load %d", kind, loadID)
		}
	}
}

// interactionPrefetch registers cleanup cancellation and joins its goroutine on every exit path.
func interactionPrefetch(
	t *testing.T,
	parent context.Context,
	client *Client,
	load Fetcher[int],
	options QueryOptions,
) <-chan error {
	t.Helper()
	ctx, cancel := context.WithCancel(parent)
	result, done := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(done)
		result <- Prefetch(ctx, client, "target", load, options)
	}()
	t.Cleanup(func() {
		cancel()
		interactionReceive(t, done)
	})
	return result
}

// interactionState compares contract fields while deliberately leaving unspecified timestamps unconstrained.
func interactionState(t *testing.T, got, want Snapshot[int]) {
	t.Helper()
	sameData := got.Data == want.Data && got.HasData == want.HasData
	sameResult := got.Status == want.Status && errors.Is(got.Err, want.Err)
	sameActivity := got.Stale == want.Stale && got.Fetching == want.Fetching
	if !sameData || !sameResult || !sameActivity {
		t.Fatalf("state = %+v, want contract fields %+v", got, want)
	}
}

// interactionFresh checks both state and retained-value APIs after all requested work completes.
func interactionFresh(t *testing.T, client *Client, value int) {
	t.Helper()
	interactionState(t, GetState[int](client, "target"), Snapshot[int]{
		Data: value, HasData: true, Status: Success,
	})
	if got, ok := Get[int](client, "target"); !ok || got != value {
		t.Fatalf("retained value = %d, %t; want %d, true", got, ok, value)
	}
}

// interactionClosed drains only after closure and bounds the wait for release of a latest-state stream.
func interactionClosed(t *testing.T, updates <-chan Snapshot[int]) {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case _, open := <-updates:
			if !open {
				return
			}
		case <-timer.C:
			t.Fatal("released interaction subscription remained open")
		}
	}
}

// TestQueryInteractionWaiterRelease implements QI-01 without giving joining callers ownership of a poll.
func TestQueryInteractionWaiterRelease(t *testing.T) {
	client, timers, events := newInteractionClient(t, Options{StaleTime: time.Hour})
	if err := Set(client, "target", 10); err != nil {
		t.Fatal(err)
	}
	release, unblock := interactionGate(t)
	entered := make(chan context.Context, 8)
	var calls, sentinelCalls atomic.Int32
	load := func(ctx context.Context) (int, error) {
		calls.Add(1)
		entered <- ctx
		select {
		case <-release:
			return 20, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	sentinel := func(context.Context) (int, error) {
		sentinelCalls.Add(1)
		return 99, nil
	}
	query := Query(client, "target", load, QueryOptions{RefetchInterval: time.Second})
	t.Cleanup(query.Close)
	nextPollingTimer(t, timers).fire()
	loadCtx := interactionReceive(t, entered)
	start := interactionEvent(t, events, EventLoadStarted, 0)
	current := nextPollingTimer(t, timers)
	zero := time.Duration(0)
	ctxA, cancelA := context.WithCancel(context.Background())
	t.Cleanup(cancelA)
	a := interactionPrefetch(t, ctxA, client, sentinel, QueryOptions{StaleTime: &zero})
	interactionEvent(t, events, EventLoadJoined, start.LoadID)
	ctxB, cancelB := context.WithCancel(context.Background())
	t.Cleanup(cancelB)
	b := interactionPrefetch(t, ctxB, client, sentinel, QueryOptions{StaleTime: &zero})
	interactionEvent(t, events, EventLoadJoined, start.LoadID)
	cancelA()
	if err := interactionReceive(t, a); !errors.Is(err, context.Canceled) {
		t.Fatalf("A cancellation = %v", err)
	}
	cancelB()
	if err := interactionReceive(t, b); !errors.Is(err, context.Canceled) {
		t.Fatalf("B cancellation = %v", err)
	}
	query.Close()
	if !current.stopped.Load() {
		t.Fatal("last polling subscriber retained its timer")
	}
	current.fire()
	assertNoPollingTimer(t, timers)
	if err := loadCtx.Err(); err != nil {
		t.Fatalf("waiter or subscription release canceled poll: %v", err)
	}
	unblock()
	interactionEvent(t, events, EventLoadFinished, start.LoadID)
	interactionFresh(t, client, 20)
	assertNoPollingTimer(t, timers)
	if value, err := Fetch(context.Background(), client, "target", sentinel); err != nil || value != 20 {
		t.Fatalf("fresh C = %d, %v", value, err)
	}
	interactionClosed(t, query.Updates())
	if err := query.SetEnabled(true); !errors.Is(err, ErrQueryClosed) {
		t.Fatalf("released enable = %v", err)
	}
	if calls.Load() != 1 || sentinelCalls.Load() != 0 || client.Stats().Loads != 1 {
		t.Fatalf("loaders=%d sentinel=%d stats=%+v", calls.Load(), sentinelCalls.Load(), client.Stats())
	}
}

// TestQueryInteractionCompletionCancellation implements QI-02's legal error set without assuming a race winner.
func TestQueryInteractionCompletionCancellation(t *testing.T) {
	client, timers, events := newInteractionClient(t, Options{StaleTime: time.Hour})
	release, unblock := interactionGate(t)
	entered := make(chan context.Context, 8)
	var calls, sentinelCalls atomic.Int32
	query := Query(client, "target", func(ctx context.Context) (int, error) {
		calls.Add(1)
		entered <- ctx
		select {
		case <-release:
			return 20, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	})
	t.Cleanup(query.Close)
	interactionReceive(t, entered)
	start := interactionEvent(t, events, EventLoadStarted, 0)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	result := interactionPrefetch(t, ctx, client, func(context.Context) (int, error) {
		sentinelCalls.Add(1)
		return 99, nil
	}, QueryOptions{})
	interactionEvent(t, events, EventLoadJoined, start.LoadID)
	interactionRace(t, cancel, unblock)
	if err := interactionReceive(t, result); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("illegal racing waiter outcome: %v", err)
	}
	interactionEvent(t, events, EventLoadFinished, start.LoadID)
	interactionFresh(t, client, 20)
	interactionState(t, query.Snapshot(), Snapshot[int]{Data: 20, HasData: true, Status: Success})
	if calls.Load() != 1 || sentinelCalls.Load() != 0 || client.Stats().Loads != 1 {
		t.Fatalf("loaders=%d sentinel=%d stats=%+v", calls.Load(), sentinelCalls.Load(), client.Stats())
	}
	query.Close()
	interactionClosed(t, query.Updates())
	assertNoPollingTimer(t, timers)
}

// TestQueryInteractionAgeBoundary implements QI-03 with comparison time advanced separately from tick delivery.
func TestQueryInteractionAgeBoundary(t *testing.T) {
	var elapsed atomic.Int64
	base := time.Unix(1000, 0)
	client, timers, events := newInteractionClient(t, Options{
		StaleTime: 10 * time.Second, MaxAge: 20 * time.Second,
		Clock: func() time.Time { return base.Add(time.Duration(elapsed.Load())) },
	})
	if err := Set(client, "target", 7); err != nil {
		t.Fatal(err)
	}
	release, unblock := interactionGate(t)
	entered := make(chan context.Context, 8)
	failure := errors.New("interaction refresh failed")
	var calls atomic.Int32
	load := func(ctx context.Context) (int, error) {
		calls.Add(1)
		entered <- ctx
		select {
		case <-release:
			return 0, failure
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	query := Query(client, "target", load, QueryOptions{RefetchInterval: time.Second})
	t.Cleanup(query.Close)
	elapsed.Store(int64(10*time.Second - time.Nanosecond))
	nextPollingTimer(t, timers).fire()
	loadCtx := interactionReceive(t, entered)
	start := interactionEvent(t, events, EventLoadStarted, 0)
	want := Snapshot[int]{Data: 7, HasData: true, Status: Success, Fetching: true}
	interactionState(t, query.Snapshot(), want)
	elapsed.Store(int64(10 * time.Second))
	want.Stale = true
	interactionState(t, query.Snapshot(), want)
	result := make(chan error, 1)
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer close(done)
		value, err := Fetch(ctx, client, "target", load)
		if value != 0 {
			t.Errorf("failed shared result = %d, want source value 0", value)
		}
		result <- err
	}()
	t.Cleanup(func() {
		cancel()
		interactionReceive(t, done)
	})
	interactionEvent(t, events, EventLoadJoined, start.LoadID)
	elapsed.Store(int64(20 * time.Second))
	interactionState(t, query.Snapshot(), Snapshot[int]{Status: Pending, Stale: true, Fetching: true})
	if value, ok := Get[int](client, "target"); value != 0 || ok {
		t.Fatalf("over-age data = %d, %t", value, ok)
	}
	if err := loadCtx.Err(); err != nil {
		t.Fatalf("comparison boundary canceled active load: %v", err)
	}
	unblock()
	if err := interactionReceive(t, result); !errors.Is(err, failure) {
		t.Fatalf("failed shared outcome = %v", err)
	}
	interactionEvent(t, events, EventLoadFinished, start.LoadID)
	interactionState(t, query.Snapshot(), Snapshot[int]{Status: Error, Stale: true, Err: failure})
	if value, ok := Get[int](client, "target"); value != 0 || ok {
		t.Fatalf("failed refresh resurrected data = %d, %t", value, ok)
	}
	if calls.Load() != 1 || client.Stats().Loads != 1 {
		t.Fatalf("loaders=%d stats=%+v", calls.Load(), client.Stats())
	}
	current := nextPollingTimer(t, timers)
	query.Close()
	if !current.stopped.Load() {
		t.Fatal("released age-boundary query retained its timer")
	}
	current.fire()
	assertNoPollingTimer(t, timers)
	interactionClosed(t, query.Updates())
}
