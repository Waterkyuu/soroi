package soroi

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// TestQueryInteractionRetryLifecycle implements QI-04 at the controlled retry-delay callback boundary.
func TestQueryInteractionRetryLifecycle(t *testing.T) {
	client, timers, events := newInteractionClient(t, Options{StaleTime: time.Hour})
	if err := Set(client, "target", 10); err != nil {
		t.Fatal(err)
	}
	slowRelease, releaseSlow := interactionGate(t)
	delayRelease, releaseDelay := interactionGate(t)
	slowEntered := make(chan context.Context, 8)
	fastEntered := make(chan context.Context, 8)
	delayEntered := make(chan int, 8)
	var slowCalls, fastCalls, delayCalls atomic.Int32
	slow := Query(client, "target", func(ctx context.Context) (int, error) {
		slowCalls.Add(1)
		slowEntered <- ctx
		select {
		case <-slowRelease:
			return 50, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}, QueryOptions{RefetchInterval: 5 * time.Second})
	t.Cleanup(slow.Close)
	oldSlow := nextPollingTimer(t, timers)
	retries := 1
	failure := errors.New("interaction attempt failed")
	fast := Query(client, "target", func(ctx context.Context) (int, error) {
		fastCalls.Add(1)
		fastEntered <- ctx
		return 0, failure
	}, QueryOptions{
		RefetchInterval: time.Second, Retry: &retries,
		RetryDelay: func(attempt int) time.Duration {
			delayCalls.Add(1)
			delayEntered <- attempt
			<-delayRelease
			return time.Hour
		},
	})
	t.Cleanup(fast.Close)
	current := nextPollingTimer(t, timers)
	if !oldSlow.stopped.Load() || current.delay != time.Second {
		t.Fatal("fast subscriber failed to replace the slow schedule")
	}
	current.fire()
	fastCtx := interactionReceive(t, fastEntered)
	if attempt := interactionReceive(t, delayEntered); attempt != 1 {
		t.Fatalf("retry delay argument = %d, want 1", attempt)
	}
	start := interactionEvent(t, events, EventLoadStarted, 0)
	if err := client.Invalidate("target", InvalidateOptions{RefetchAfterLoad: true}); err != nil {
		t.Fatal(err)
	}
	want := Snapshot[int]{Data: 10, HasData: true, Status: Success, Stale: true, Fetching: true}
	interactionState(t, slow.Snapshot(), want)
	for range 3 {
		nextPollingTimer(t, timers).fire()
	}
	current = nextPollingTimer(t, timers)
	if fastCalls.Load() != 1 || slowCalls.Load() != 0 || client.Stats().Loads != 1 {
		t.Fatalf("ticks duplicated retrying work: fast=%d slow=%d stats=%+v",
			fastCalls.Load(), slowCalls.Load(), client.Stats())
	}
	if err := fast.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	if !current.stopped.Load() {
		t.Fatal("disabled fast owner retained its timer")
	}
	oldFast := current
	current = nextPollingTimer(t, timers)
	if current.delay != 5*time.Second {
		t.Fatalf("new owner interval = %v, want 5s", current.delay)
	}
	if err := fastCtx.Err(); err != nil {
		t.Fatalf("disable canceled the retrying load: %v", err)
	}
	if err := client.Cancel("target"); err != nil {
		t.Fatal(err)
	}
	want.Fetching = false
	interactionState(t, slow.Snapshot(), want)
	if !errors.Is(fastCtx.Err(), context.Canceled) {
		t.Fatalf("explicit cancellation = %v", fastCtx.Err())
	}
	releaseDelay()
	interactionEvent(t, events, EventLoadFinished, start.LoadID)
	interactionEvent(t, events, EventResultDiscarded, start.LoadID)
	// S stays enabled until this read: observer loss cannot conceal a surviving follow-up.
	interactionState(t, slow.Snapshot(), want)
	if slowCalls.Load() != 0 || fastCalls.Load() != 1 || client.Stats().Loads != 1 {
		t.Fatalf("canceled retry/follow-up admitted work: fast=%d slow=%d stats=%+v",
			fastCalls.Load(), slowCalls.Load(), client.Stats())
	}
	if err := slow.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	if !current.stopped.Load() {
		t.Fatal("last enabled subscriber retained polling")
	}
	for _, obsolete := range []*pollTestTimer{oldSlow, oldFast, current} {
		obsolete.fire()
	}
	assertNoPollingTimer(t, timers)
	if err := slow.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	slowCtx := interactionReceive(t, slowEntered)
	nextStart := interactionEvent(t, events, EventLoadStarted, 0)
	current = nextPollingTimer(t, timers)
	if current.delay != 5*time.Second {
		t.Fatalf("resumed interval = %v, want 5s", current.delay)
	}
	slow.Close()
	fast.Close()
	if !current.stopped.Load() || slowCtx.Err() != nil {
		t.Fatal("subscription release retained polling or canceled active work")
	}
	current.fire()
	assertNoPollingTimer(t, timers)
	releaseSlow()
	interactionEvent(t, events, EventLoadFinished, nextStart.LoadID)
	interactionFresh(t, client, 50)
	assertNoPollingTimer(t, timers)
	interactionClosed(t, slow.Updates())
	interactionClosed(t, fast.Updates())
	if fastCalls.Load() != 1 || slowCalls.Load() != 1 || delayCalls.Load() != 1 || client.Stats().Loads != 2 {
		t.Fatalf("fast=%d slow=%d delays=%d stats=%+v",
			fastCalls.Load(), slowCalls.Load(), delayCalls.Load(), client.Stats())
	}
}

// TestQueryInteractionLatePoll implements QI-05S/U/R with old completion ordered after new loader entry.
func TestQueryInteractionLatePoll(t *testing.T) {
	for _, operation := range []string{"QI-05S", "QI-05U", "QI-05R"} {
		t.Run(operation, func(t *testing.T) {
			client, timers, events := newInteractionClient(t, Options{StaleTime: time.Hour})
			if err := Set(client, "target", 10); err != nil {
				t.Fatal(err)
			}
			oldRelease, releaseOld := interactionGate(t)
			newRelease, releaseNew := interactionGate(t)
			entered := make(chan context.Context, 8)
			var calls, updaterCalls atomic.Int32
			query := Query(client, "target", func(ctx context.Context) (int, error) {
				call := calls.Add(1)
				entered <- ctx
				if call == 1 {
					// Simulate a source returning late after cancellation; publication must reject it.
					<-oldRelease
					return 99, nil
				}
				<-newRelease
				return 30, nil
			}, QueryOptions{RefetchInterval: time.Second})
			t.Cleanup(query.Close)
			nextPollingTimer(t, timers).fire()
			oldCtx := interactionReceive(t, entered)
			oldStart := interactionEvent(t, events, EventLoadStarted, 0)
			var err error
			switch operation {
			case "QI-05S":
				err = Set(client, "target", 20)
			case "QI-05U":
				err = Update(client, "target", func(value int) (int, error) {
					updaterCalls.Add(1)
					if value != 10 {
						t.Errorf("updater input = %d, want 10", value)
					}
					return value + 10, nil
				})
			case "QI-05R":
				err = client.Remove("target")
			}
			if err != nil {
				t.Fatal(err)
			}
			want := Snapshot[int]{Data: 20, HasData: true, Status: Success}
			if operation == "QI-05R" {
				want = Snapshot[int]{Status: Idle, Stale: true}
			}
			interactionState(t, query.Snapshot(), want)
			if !errors.Is(oldCtx.Err(), context.Canceled) {
				t.Fatalf("superseded context = %v", oldCtx.Err())
			}
			nextPollingTimer(t, timers).fire()
			newCtx := interactionReceive(t, entered)
			newStart := interactionEvent(t, events, EventLoadStarted, 0)
			if newStart.LoadID == oldStart.LoadID {
				t.Fatal("replacement reused the old load identity")
			}
			releaseOld()
			oldEnd := interactionEvent(t, events, EventLoadFinished, oldStart.LoadID)
			interactionEvent(t, events, EventResultDiscarded, oldStart.LoadID)
			if oldEnd.Applied {
				t.Fatal("superseded result was applied")
			}
			want.Fetching = true
			if operation == "QI-05R" {
				want.Status = Pending
				if value, ok := Get[int](client, "target"); value != 0 || ok {
					t.Fatalf("late result restored removed data: %d, %t", value, ok)
				}
			}
			interactionState(t, query.Snapshot(), want)
			if err := newCtx.Err(); err != nil {
				t.Fatalf("old completion canceled new work: %v", err)
			}
			releaseNew()
			interactionEvent(t, events, EventLoadFinished, newStart.LoadID)
			interactionFresh(t, client, 30)
			wantUpdaterCalls := int32(0)
			if operation == "QI-05U" {
				wantUpdaterCalls = 1
			}
			current := nextPollingTimer(t, timers)
			query.Close()
			if !current.stopped.Load() {
				t.Fatal("closed polling subscriber retained its timer")
			}
			current.fire()
			assertNoPollingTimer(t, timers)
			interactionClosed(t, query.Updates())
			if calls.Load() != 2 || updaterCalls.Load() != wantUpdaterCalls || client.Stats().Loads != 2 {
				t.Fatalf("loaders=%d updaters=%d stats=%+v", calls.Load(), updaterCalls.Load(), client.Stats())
			}
		})
	}
}

// TestQueryInteractionUnreadClose implements QI-06 without requiring a particular write/close race winner.
func TestQueryInteractionUnreadClose(t *testing.T) {
	client, timers, _ := newInteractionClient(t, Options{StaleTime: time.Hour})
	if err := Set(client, "target", 0); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	query := Query(client, "target", func(context.Context) (int, error) {
		calls.Add(1)
		return 99, nil
	}, QueryOptions{Disable: true})
	t.Cleanup(query.Close)
	// Bound the whole writer operation while leaving the stream unread until every write has finished.
	result := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for value := 1; value <= 31; value++ {
			if err := Set(client, "target", value); err != nil {
				result <- err
				return
			}
		}
		result <- nil
	}()
	t.Cleanup(func() { interactionReceive(t, done) })
	if err := interactionReceive(t, result); err != nil {
		t.Fatal(err)
	}
	writeResult := make(chan error, 1)
	interactionRace(t, func() { writeResult <- Set(client, "target", 32) }, query.Close)
	if err := interactionReceive(t, writeResult); err != nil {
		t.Fatal(err)
	}
	later := make(chan error, 1)
	laterDone := make(chan struct{})
	go func() {
		defer close(laterDone)
		for value := 33; value <= 64; value++ {
			if err := Set(client, "target", value); err != nil {
				later <- err
				return
			}
		}
		later <- nil
	}()
	t.Cleanup(func() { interactionReceive(t, laterDone) })
	if err := interactionReceive(t, later); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	drained := false
	for !drained {
		select {
		case state, open := <-query.Updates():
			if !open {
				drained = true
				continue
			}
			if state.Data < 0 || state.Data > 32 || !state.HasData || state.Status != Success || state.Err != nil {
				t.Fatalf("invalid pre-close snapshot: %+v", state)
			}
			if state.Stale || state.Fetching {
				t.Fatalf("invalid pre-close activity: %+v", state)
			}
		case <-timer.C:
			t.Fatal("unread stream failed to close")
		}
	}
	interactionFresh(t, client, 64)
	query.Close()
	if err := query.SetEnabled(true); !errors.Is(err, ErrQueryClosed) {
		t.Fatalf("released enable = %v", err)
	}
	assertNoPollingTimer(t, timers)
	if calls.Load() != 0 || client.Stats().Loads != 0 {
		t.Fatalf("disabled observer admitted work: loaders=%d stats=%+v", calls.Load(), client.Stats())
	}
}
