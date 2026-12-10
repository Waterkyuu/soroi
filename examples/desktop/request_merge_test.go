package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
	"github.com/egoist/mygo/ui"
)

// TestStartMergedQueries uses a fast source to verify that all handles join the initial load.
func TestStartMergedQueries(t *testing.T) {
	client := soroi.NewClient(soroi.Options{})
	t.Cleanup(client.Close)
	var calls atomic.Int32
	handles := startMergedQueries(client, func(context.Context) ([]project, error) {
		calls.Add(1)
		return []project{{id: 101, name: "Atlas"}}, nil
	})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for _, handle := range handles {
		t.Cleanup(handle.Close)
		for {
			select {
			case snapshot := <-handle.Updates():
				if snapshot.Err != nil || !snapshot.Fetching && !snapshot.HasData {
					t.Fatalf("unexpected snapshot: %+v", snapshot)
				}
				if !snapshot.HasData {
					continue
				}
				if len(snapshot.Data) != 1 || snapshot.Data[0].name != "Atlas" {
					t.Fatalf("unexpected shared result %v", snapshot.Data)
				}
			case <-ctx.Done():
				t.Fatal("a joined query never received the result")
			}
			break
		}
	}
	if stats := client.Stats(); stats.Loads != 1 || stats.MergedRequests != 2 || stats.CacheHits != 0 ||
		calls.Load() != 1 {
		t.Fatalf("source calls = %d, stats = %+v", calls.Load(), stats)
	}
}

// TestMergeRequestsNavigation observes loading, fan-out, and cleanup through native controls.
func TestMergeRequestsNavigation(t *testing.T) {
	release := make(chan struct{}, 1)
	thirdStarted := make(chan struct{})
	canceled := make(chan struct{}, 1)
	var calls atomic.Int32
	a := newApp(func(ctx context.Context, page int) ([]project, error) {
		if calls.Add(1) == 3 {
			close(thirdStarted)
		}
		select {
		case <-release:
			return demoProjects(ctx, page, 0)
		case <-ctx.Done():
			canceled <- struct{}{}
			return nil, ctx.Err()
		}
	}, &reviewSource{wait: waitForReview})
	t.Cleanup(a.client.Close)
	tt := ui.NewTester(a.view, 860, 538)
	t.Cleanup(tt.Close)

	click(t, tt, "Open request merging")
	for run := int32(1); run <= 2; run++ {
		assertText(
			t,
			tt,
			"Overview",
			"Project picker",
			"Quick preview",
			"View requests: 3",
			"Merged requests: 2",
			"Source loads: 1",
		)
		waitForText(t, tt, "Loading", "Loading", "Loading")
		release <- struct{}{}
		waitForText(t, tt, "4 projects", "4 projects", "4 projects", "Atlas", "Atlas", "Atlas")
		if got := calls.Load(); got != run {
			t.Fatalf("after %d runs the source was invoked %d times", run, got)
		}
		if run == 1 {
			click(t, tt, "Run again")
		}
	}

	click(t, tt, "Run again")
	deadline := time.After(5 * time.Second)
	select {
	case <-thirdStarted:
	case <-deadline:
		t.Fatal("the third run never started")
	}
	click(t, tt, "Back to home")
	select {
	case <-canceled:
	case <-deadline:
		t.Fatal("leaving did not cancel the in-flight source load")
	}
}
