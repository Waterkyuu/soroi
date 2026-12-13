// Command mcp replays a CI status change through an in-memory MCP connection.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Waterkyuu/soroi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// main bounds the replay so a missing notification cannot leave the command waiting forever.
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err := replay(ctx, os.Stdout)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// replay uses separate caches so only MCP messages carry state between the two endpoints.
func replay(ctx context.Context, out io.Writer) error {
	ci := newCI()
	defer ci.cache.Close()
	server := ci.server()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		return fmt.Errorf("connect server: %w", err)
	}
	defer func() { _ = ss.Close() }()

	cache := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer cache.Close()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	client := newReviewer(cache, cancel)
	session, err := client.Connect(ctx, ct, nil)
	if err != nil {
		return fmt.Errorf("connect client: %w", err)
	}
	defer func() { _ = session.Close() }()

	run := ci.runs[42]
	var status, failures string
	// rounds represents reviewers that each request both views of the same CI report.
	const rounds = 20
	for range rounds {
		status, err = callTool(ctx, session, "get_pr_checks")
		if err != nil {
			return err
		}
		failures, err = callTool(ctx, session, "get_failed_jobs")
		if err != nil {
			return err
		}
	}
	toolLoads := run.loads.Load()

	// Subscribe once per URI before starting local watchers. Closing the session releases both subscriptions.
	for _, number := range []int{42, 43} {
		if err := session.Subscribe(ctx, &mcp.SubscribeParams{URI: checksURI(number)}); err != nil {
			return fmt.Errorf("subscribe to PR #%d: %w", number, err)
		}
	}
	other := watch(cache, session, checksURI(43))
	defer other.Close()
	if err := checkWatchers(ctx, []*soroi.QueryHandle[string]{other}, "RUNNING"); err != nil {
		return err
	}
	watchers := make([]*soroi.QueryHandle[string], 100)
	for i := range watchers {
		watchers[i] = watch(cache, session, checksURI(42))
		defer watchers[i].Close()
	}
	if err := checkWatchers(ctx, watchers, status); err != nil {
		return err
	}
	initial := run.reads.Load()
	otherInitial := ci.runs[43].reads.Load()

	// The external CI job completes. Expire the server result before inviting clients to read again.
	run.current.Store(&report{status: "PASSED"})
	if err := ci.cache.Invalidate(42); err != nil {
		return fmt.Errorf("expire CI report: %w", err)
	}
	if err := server.ResourceUpdated(ctx, &mcp.ResourceUpdatedNotificationParams{URI: checksURI(42)}); err != nil {
		return fmt.Errorf("notify watchers: %w", err)
	}
	if err := checkWatchers(ctx, watchers, "PASSED"); err != nil {
		return err
	}
	select {
	case <-other.Updates():
		return fmt.Errorf("unrelated PR #43 received an update")
	default:
	}
	_, err = fmt.Fprintf(
		out,
		`soroi  /  PR MISSION CONTROL                       LOCAL MCP
------------------------------------------------------------
SERVER  PR #42   %d calls across 2 tools   %d CI read
CHECKS  PR #42   %s   %s
CLIENT  PR #42   %d watchers   %d resources/read
UPDATE  PR #42   PASSED   %d refresh   %d watchers updated
OTHER   PR #43   %d refreshes
`,
		rounds*2,
		toolLoads,
		status,
		failures,
		len(watchers),
		initial,
		run.reads.Load()-initial,
		len(watchers),
		ci.runs[43].reads.Load()-otherInitial,
	)
	return err
}
