package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestScan checks recursive logical sizes, ordering, duplicate candidates and cancellation.
func TestScan(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"one/a.png", "two/a.png", "movie.mp4"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(filepath.Base(name)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	report, err := scan(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if report.Bytes != 19 || report.Files != 3 || report.Folders != 2 {
		t.Fatalf("unexpected totals %+v", report)
	}
	if report.Largest[0].Path != "movie.mp4" || len(report.Candidates) != 2 || report.Categories[0].Bytes != 10 {
		t.Fatalf("unexpected breakdown %+v", report)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := scan(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled scan returned %v", err)
	}
}

// TestSharedWindows follows a real directory through caching, mutation, failure and recovery.
func TestSharedWindows(t *testing.T) {
	root := t.TempDir()
	backend := newInspector(root, scan, 0)
	defer backend.close()
	first := backend.watch(root)
	defer first.Close()
	initial := settled(t, first.Updates())
	if !initial.HasData || initial.Error != "" || initial.Report.Bytes != 0 {
		t.Fatalf("empty folder = %+v", initial)
	}
	if s := backend.client.Stats(); s.Loads != 1 || s.MergedRequests != 4 {
		t.Fatalf("cold start = %+v", s)
	}
	second := backend.watch(root)
	defer second.Close()
	settled(t, second.Updates())
	if s := backend.client.Stats(); s.CacheHits != 5 || backend.scans.Load() != 1 {
		t.Fatalf("warm window = %+v", s)
	}
	other := t.TempDir()
	if _, err := backend.generate.Mutate(t.Context(), other); err == nil {
		t.Fatal("wrote outside the demo workspace")
	}
	if _, err := backend.generate.Mutate(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	for _, updates := range []<-chan view{first.Updates(), second.Updates()} {
		if got := settled(t, updates); got.Report.Bytes != 100_000_000 || got.Report.Files != 1 {
			t.Fatalf("after write = %+v", got)
		}
	}
	if backend.scans.Load() != 2 {
		t.Fatal("expected one rescan for both windows")
	}
	backend.fail.Store(true)
	if _, err := backend.client.InvalidateAndWait(t.Context(), root); err == nil {
		t.Fatal("expected simulated failure")
	}
	failed := settled(t, first.Updates())
	if !failed.Stale || failed.Error == "" || failed.Report.Bytes != 100_000_000 {
		t.Fatalf("failed refresh = %+v", failed)
	}
	if backend.client.Stats().Retries != 3 || backend.scans.Load() != 2 {
		t.Fatal("simulated retries must not walk the disk")
	}
	backend.fail.Store(false)
	if _, err := backend.client.InvalidateAndWait(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if got := settled(t, first.Updates()); got.Stale || got.Error != "" || backend.scans.Load() != 3 {
		t.Fatalf("after recovery = %+v", got)
	}
}

// settled waits for the next completed subscription state with a deadlock guard.
func settled(t *testing.T, updates <-chan view) view {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case state, ok := <-updates:
			if !ok {
				t.Fatal("subscription closed")
			}
			if !state.Fetching {
				return state
			}
		case <-timeout:
			t.Fatal("no completed scan")
		}
	}
}
