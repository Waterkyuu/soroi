package main

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestReviewSource verifies that both projections read the same saved approval state.
func TestReviewSource(t *testing.T) {
	source := reviewSource{wait: func(ctx context.Context, _ string) error { return ctx.Err() }}
	for _, tc := range []struct {
		approved bool
		pending  int
	}{
		{approved: false, pending: 1},
		{approved: true, pending: 0},
	} {
		source.approved.Store(tc.approved)
		approved, err := source.detail(t.Context())
		if err != nil || approved != tc.approved {
			t.Fatalf("detail = %v, %v, want %v", approved, err, tc.approved)
		}
		pending, err := source.pending(t.Context())
		if err != nil || pending != tc.pending {
			t.Fatalf("pending = %d, %v, want %d", pending, err, tc.pending)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := source.detail(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled detail read returned %v", err)
	}
	if _, err := source.pending(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled summary read returned %v", err)
	}
}

// TestAutoRefreshNavigation verifies that saving once refreshes both subscribed cards independently.
func TestAutoRefreshNavigation(t *testing.T) {
	detail := make(chan struct{}, 1)
	summary := make(chan struct{}, 1)
	a := newApp(func(context.Context, int) ([]project, error) {
		t.Error("the automatic refresh example loaded the project directory")
		return nil, nil
	}, &reviewSource{wait: func(ctx context.Context, key string) error {
		gate := detail
		if key == reviewSummaryKey {
			gate = summary
		}
		select {
		case <-gate:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}})
	t.Cleanup(a.client.Close)
	tt := ui.NewTester(a.view, 860, 538)
	t.Cleanup(tt.Close)

	click(t, tt, "Open auto-refresh")
	assertText(t, tt, "Project details", "Review summary", "Loading")
	detail <- struct{}{}
	summary <- struct{}{}
	waitForReviewText(t, tt, "In review", "1")

	click(t, tt, "Approve project")
	waitForReviewText(t, tt, "Refreshing", "Refreshing", "In review", "1")
	detail <- struct{}{}
	waitForReviewText(t, tt, "Approved", "Refreshing", "1")
	summary <- struct{}{}
	waitForReviewText(t, tt, "Approved", "0", "Up to date", "Up to date")
	if loads := a.client.Stats().Loads; loads != 4 {
		t.Fatalf("started %d loads, want 2 initial loads and 2 automatic refreshes", loads)
	}

	click(t, tt, "Reopen review")
	waitForReviewText(t, tt, "Refreshing", "Refreshing", "Approved", "0")
	detail <- struct{}{}
	summary <- struct{}{}
	waitForReviewText(t, tt, "In review", "1", "Up to date", "Up to date")
}

// waitForReviewText pumps the UI until all expected text instances are rendered.
func waitForReviewText(t *testing.T, tt *ui.Tester, want ...string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		labels := tt.Texts()
		remaining := slices.Clone(labels)
		for _, label := range want {
			if index := slices.Index(remaining, label); index >= 0 {
				remaining = slices.Delete(remaining, index, index+1)
			}
		}
		if len(labels)-len(remaining) == len(want) {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("waiting for %v, got %v", want, labels)
		default:
			runtime.Gosched()
			tt.Frame()
		}
	}
}
