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
	st, ct := mcp.NewInMemoryTransports()
	ss, err := ci.server.Connect(ctx, st, nil)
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

	uri := checksURI(42)
	if err := session.Subscribe(ctx, &mcp.SubscribeParams{URI: uri}); err != nil {
		return fmt.Errorf("subscribe to PR #42: %w", err)
	}
	panel := watch(cache, session, uri)
	defer panel.Close()
	initial, err := waitStatus(ctx, panel)
	if err != nil {
		return err
	}
	readiness, err := callTool(ctx, session, "get_merge_readiness")
	if err != nil {
		return err
	}
	details, err := callTool(ctx, session, "get_failed_checks")
	if err != nil {
		return err
	}
	run := ci.runs[42]
	diagnosisReads := run.loads.Load()
	rerun, err := callTool(ctx, session, "rerun_failed_checks")
	if err != nil {
		return err
	}
	running, err := waitStatus(ctx, panel)
	if err != nil {
		return err
	}

	// The follow-up task joins the panel's existing query for the duration of the rerun.
	task := watch(cache, session, uri)
	defer task.Close()
	beforeCompletion := run.reads.Load()

	// Simulate the CI completion webhook once the panel has observed the rerun.
	run.current.Store(&report{status: "PASSED"})
	if err := ci.notify(ctx, 42); err != nil {
		return err
	}
	final, err := waitStatus(ctx, panel)
	if err != nil {
		return err
	}
	verdict, err := reviewAfterChecks(ctx, session, task)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(
		out,
		`PR #42 | Why is this pull request blocked?
Panel    %s
Review   %s
Details  %s

The database is back. Rerun the failed check and tell me when I can merge.
CI       %s
Panel    %s
Panel    %s
Review   %s

CI report reads: %d (%d during diagnosis)
MCP resource reads: %d (%d on completion)
`,
		initial,
		readiness,
		details,
		rerun,
		running,
		final,
		verdict,
		run.loads.Load(),
		diagnosisReads,
		run.reads.Load(),
		run.reads.Load()-beforeCompletion,
	)
	return err
}
