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

// TestDemoProjects checks the sample data source's page boundaries and cancellation.
func TestDemoProjects(t *testing.T) {
	for page := 1; page <= pageCount; page++ {
		rows, err := demoProjects(t.Context(), page, 0)
		if err != nil || len(rows) != pageSize || rows[0].id != 101+(page-1)*pageSize {
			t.Fatalf("page %d = %v, %v", page, rows, err)
		}
	}
	for _, page := range []int{0, pageCount + 1} {
		if _, err := demoProjects(t.Context(), page, 0); err == nil {
			t.Fatalf("page %d should be out of range", page)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := demoProjects(ctx, 1, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled fetch returned %v", err)
	}
}

// TestProjectsNavigation drives the native controls through cold and cached visits.
func TestProjectsNavigation(t *testing.T) {
	started := make(chan int, pageCount)
	release := make(chan struct{})
	app := newApp(func(ctx context.Context, page int) ([]project, error) {
		started <- page
		select {
		case <-release:
			return demoProjects(ctx, page, 0)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}, &reviewSource{wait: waitForReview})
	t.Cleanup(app.client.Close)
	tt := ui.NewTester(app.view, 860, 584)
	t.Cleanup(tt.Close)

	assertText(t, tt, "Project directory")
	click(t, tt, "Open projects")
	expectLoad(t, tt, started, release, 1, "Atlas")
	click(t, tt, "2")
	expectLoad(t, tt, started, release, 2, "Harbor")

	click(t, tt, "Previous")
	assertText(t, tt, "Atlas", "soroi cache hit", "Source requests: 2")
	click(t, tt, "Back to home")
	assertText(t, tt, "Project directory")
	click(t, tt, "Open projects")
	assertText(t, tt, "Atlas", "soroi cache hit", "Source requests: 2")

	stats := app.client.Stats()
	if stats.Loads != 2 || stats.CacheHits != 2 {
		t.Fatalf("navigation recorded %d source requests and %d hits, want 2 of each", stats.Loads, stats.CacheHits)
	}
}

// click activates a visible named control or reports the page's visible content.
func click(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("click %q: %v (visible texts: %v)", name, err, tt.Texts())
	}
}

// assertText checks the current frame without waiting for any background result.
func assertText(t *testing.T, tt *ui.Tester, labels ...string) {
	t.Helper()
	texts := tt.Texts()
	for _, label := range labels {
		if !slices.Contains(texts, label) {
			t.Fatalf("missing %q in %v", label, texts)
		}
	}
}

// expectLoad holds the source until the skeleton is visible, then waits for the UI callback.
func expectLoad(t *testing.T, tt *ui.Tester, started <-chan int, release chan<- struct{}, page int, firstRow string) {
	t.Helper()
	assertText(t, tt, "Loading projects")
	if slices.Contains(tt.Texts(), firstRow) {
		t.Fatalf("page %d has data before the source completed", page)
	}

	deadline := time.After(5 * time.Second)
	select {
	case got := <-started:
		if got != page {
			t.Fatalf("started page %d, want %d", got, page)
		}
	case <-deadline:
		t.Fatalf("page %d never started loading", page)
	}
	release <- struct{}{}

	for !slices.Contains(tt.Texts(), firstRow) {
		select {
		case <-deadline:
			t.Fatalf("page %d never displayed data: %v", page, tt.Texts())
		default:
			runtime.Gosched()
			tt.Frame()
		}
	}
	assertText(t, tt, "Loaded from source")
}
