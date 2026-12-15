package main

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestReplay checks observed reads and deliveries across a real MCP connection.
func TestReplay(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var out bytes.Buffer
	if err := replay(ctx, &out); err != nil {
		t.Fatal(err)
	}
	// want distinguishes upstream CI reads from requests served over MCP.
	const want = `PR #42 | Why is this pull request blocked?
Panel    FAILED
Review   Blocked by a failed required check.
Details  integration: timed out connecting to the test database

The database is back. Rerun the failed check and tell me when I can merge.
CI       Rerun accepted.
Panel    RUNNING
Panel    PASSED
Review   Approved, no conflicts, all required checks passed. Ready to merge.

CI report reads: 3 (1 during diagnosis)
MCP resource reads: 3 (1 on completion)
`
	if out.String() != want {
		t.Fatalf("unexpected replay:\n%s", out.String())
	}
}

// TestReportLookup separates pull requests and rejects unknown numbers on a warm cache.
func TestReportLookup(t *testing.T) {
	ci := newCI()
	defer ci.cache.Close()
	for _, number := range []int{42, 43, 42} {
		if _, err := ci.fetch(t.Context(), number); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ci.fetch(t.Context(), 404); err == nil {
		t.Fatal("unknown PR returned a report")
	}
	for number, run := range ci.runs {
		if got := run.loads.Load(); got != 1 {
			t.Errorf("PR #%d loaded %d times", number, got)
		}
	}
}

// TestReadStatus rejects missing or mismatched content before it can enter the client cache.
func TestReadStatus(t *testing.T) {
	uri := checksURI(42)
	for _, contents := range [][]*mcp.ResourceContents{
		{}, {nil}, {{URI: checksURI(43), Text: "PASSED"}}, {{URI: uri}},
	} {
		if _, err := readStatus(uri, contents); err == nil {
			t.Errorf("accepted invalid contents %v", contents)
		}
	}
}

// TestWaitCancellation releases a watcher even when no fresh result will arrive.
func TestWaitCancellation(t *testing.T) {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()
	query := soroi.Query(
		client,
		checksURI(42),
		func(context.Context) (string, error) { return "", errors.New("unexpected load") },
		soroi.QueryOptions{Disable: true},
	)
	defer query.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := waitStatus(ctx, query); !errors.Is(err, context.Canceled) {
		t.Fatalf("wait error = %v", err)
	}
}

// TestRerunInvalidation verifies that a write replaces a warm failure and cannot restart a running job.
func TestRerunInvalidation(t *testing.T) {
	ci := newCI()
	defer ci.cache.Close()
	ctx := t.Context()
	if _, err := ci.fetch(ctx, 42); err != nil {
		t.Fatal(err)
	}
	if err := ci.rerun(ctx, 42); err != nil {
		t.Fatal(err)
	}
	for _, number := range []int{42, 43, 404} {
		if err := ci.rerun(ctx, number); err == nil {
			t.Errorf("unexpected rerun for PR #%d", number)
		}
	}
	r, err := ci.fetch(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	if r.status != "RUNNING" || r.failure != "" {
		t.Fatalf("report after rerun = %+v", r)
	}
	if got := ci.runs[42].loads.Load(); got != 2 {
		t.Fatalf("report reads = %d, want 2", got)
	}
}

// TestReadiness requires approval and a clean merge even after CI passes.
func TestReadiness(t *testing.T) {
	run := &pipeline{}
	if got := run.readiness("PASSED"); got != "Waiting for review approval." {
		t.Fatal(got)
	}
	run.approved = true
	run.conflicts = true
	if got := run.readiness("PASSED"); got != "Resolve merge conflicts first." {
		t.Fatal(got)
	}
	run.conflicts = false
	if got := run.readiness("RUNNING"); got != "Waiting for required checks." {
		t.Fatal(got)
	}
}

// TestSharedReads exercises repeated tool calls and many local consumers without adding them to the replay.
func TestSharedReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ci := newCI()
	defer ci.cache.Close()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := ci.server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cache := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer cache.Close()
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	session, err := newReviewer(cache, stop).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for range 20 {
		for _, name := range []string{"get_merge_readiness", "get_failed_checks"} {
			if _, err := callTool(ctx, session, name); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, number := range []int{42, 43} {
		if err := session.Subscribe(ctx, &mcp.SubscribeParams{URI: checksURI(number)}); err != nil {
			t.Fatal(err)
		}
	}
	other := watch(cache, session, checksURI(43))
	defer other.Close()
	if got, err := waitStatus(ctx, other); err != nil || got != "RUNNING" {
		t.Fatalf("PR #43 = %q, err = %v", got, err)
	}
	watchers := make([]*soroi.QueryHandle[string], 100)
	for i := range watchers {
		watchers[i] = watch(cache, session, checksURI(42))
		defer watchers[i].Close()
	}
	run := ci.runs[42]
	// A failed run sends the reviewer to diagnostics, even if the PR is already approved.
	task := watch(cache, session, checksURI(42))
	defer task.Close()
	details, err := reviewAfterChecks(ctx, session, task)
	if err != nil || details != run.current.Load().failure {
		t.Fatalf("failure diagnostics = %q, err = %v", details, err)
	}
	for i, want := range []string{"FAILED", "RUNNING"} {
		if want == "RUNNING" {
			if _, err := callTool(ctx, session, "rerun_failed_checks"); err != nil {
				t.Fatal(err)
			}
		}
		for _, q := range watchers {
			if got, err := waitStatus(ctx, q); err != nil || got != want {
				t.Fatalf(
					"PR #42 = %q, want %q, err = %v",
					got,
					want,
					err,
				)
			}
		}
		if run.loads.Load() != int64(i+1) || run.reads.Load() != int64(i+1) {
			t.Fatalf(
				"unexpected reads after %s: CI %d, MCP %d",
				want,
				run.loads.Load(),
				run.reads.Load(),
			)
		}
	}
	if _, err := callTool(ctx, session, "rerun_failed_checks"); err == nil {
		t.Fatal("second rerun succeeded")
	}
	if got := ci.runs[43].reads.Load(); got != 1 {
		t.Fatalf("PR #43 received %d reads", got)
	}
	select {
	case <-other.Updates():
		t.Fatal("unrelated PR received an update")
	default:
	}
}
