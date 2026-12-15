package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// report is an immutable CI snapshot shared by read tools and the resource.
type report struct {
	// status is the overall result shown to watchers.
	status string
	// failure contains the failing job and its diagnostic summary, if any.
	failure string
}

// pipeline models one pull request in the local CI service.
type pipeline struct {
	// approved records whether the required review has been granted.
	approved bool
	// conflicts indicates whether the branch needs a manual merge.
	conflicts bool
	// current holds the source result independently of either soroi cache.
	current atomic.Pointer[report]
	// loads counts calls that reach the simulated CI service.
	loads atomic.Int64
	// reads counts resources/read requests arriving at the MCP server.
	reads atomic.Int64
}

// ci owns the server cache for a single public repository.
type ci struct {
	// server publishes status changes to subscribed MCP sessions.
	server *mcp.Server
	// cache shares reports across tools and resource handlers by PR number.
	cache *soroi.Client
	// runs is fixed at startup so concurrent readers can look up a pipeline safely.
	runs map[int]*pipeline
}

// newCI resets both pipelines for each replay.
func newCI() *ci {
	runs := map[int]*pipeline{42: {approved: true}, 43: {}}
	runs[42].current.Store(&report{status: "FAILED", failure: "integration: timed out connecting to the test database"})
	runs[43].current.Store(&report{status: "RUNNING"})
	c := &ci{cache: soroi.NewClient(soroi.Options{StaleTime: time.Minute}), runs: runs}
	c.server = c.newServer()
	return c
}

// fetch shares only the underlying read. Each tool still produces its own response.
func (c *ci) fetch(ctx context.Context, number int) (report, error) {
	run := c.runs[number]
	if run == nil {
		return report{}, fmt.Errorf("unknown PR #%d", number)
	}
	return soroi.Fetch(
		ctx,
		c.cache,
		number,
		func(ctx context.Context) (report, error) {
			run.loads.Add(1)
			return *run.current.Load(), ctx.Err()
		},
	)
}

// readiness combines the CI result with the repository's review and merge requirements.
func (p *pipeline) readiness(status string) string {
	switch {
	case p.conflicts:
		return "Resolve merge conflicts first."
	case !p.approved:
		return "Waiting for review approval."
	case status == "FAILED":
		return "Blocked by a failed required check."
	case status == "PASSED":
		return "Approved, no conflicts, all required checks passed. Ready to merge."
	default:
		return "Waiting for required checks."
	}
}

// rerun asks the simulated CI service to restart a failed job once, even for competing requests.
func (c *ci) rerun(ctx context.Context, number int) error {
	run := c.runs[number]
	if run == nil {
		return fmt.Errorf("unknown PR #%d", number)
	}
	prior := run.current.Load()
	if prior.status != "FAILED" || !run.current.CompareAndSwap(prior, &report{status: "RUNNING"}) {
		return fmt.Errorf("no failed checks to rerun for PR #%d", number)
	}
	return c.notify(ctx, number)
}

// notify expires the old report before subscribers can request the new status.
func (c *ci) notify(ctx context.Context, number int) error {
	if err := c.cache.Invalidate(number); err != nil {
		return fmt.Errorf("expire CI report: %w", err)
	}
	if err := c.server.ResourceUpdated(
		ctx,
		&mcp.ResourceUpdatedNotificationParams{URI: checksURI(number)},
	); err != nil {
		return fmt.Errorf("notify subscribers: %w", err)
	}
	return nil
}

// checksURI identifies a pull request's status in this repository.
func checksURI(number int) string {
	return fmt.Sprintf("ci://soroi/pr/%d/checks", number)
}

// toolInput is the shared MCP input schema for PR tools.
type toolInput struct {
	// Number selects a pull request in the example repository.
	Number int `json:"number"`
}

// toolText returns one human-readable result for a successful MCP tool call.
func toolText(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// newServer registers the review tools and one subscribable status resource per PR.
func (c *ci) newServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "ci", Version: "1.0.0"}, &mcp.ServerOptions{
		// The SDK tracks subscriptions after the handler accepts the URI.
		SubscribeHandler: func(_ context.Context, req *mcp.SubscribeRequest) error {
			for number := range c.runs {
				if checksURI(number) == req.Params.URI {
					return nil
				}
			}
			return fmt.Errorf("unknown resource %q", req.Params.URI)
		},
		UnsubscribeHandler: func(context.Context, *mcp.UnsubscribeRequest) error { return nil },
	})
	for name, describe := range map[string]func(*pipeline, report) string{
		"get_merge_readiness": func(p *pipeline, r report) string { return p.readiness(r.status) },
		"get_failed_checks": func(_ *pipeline, r report) string {
			if r.failure == "" {
				return "No failed checks."
			}
			return r.failure
		},
	} {
		mcp.AddTool(server, &mcp.Tool{Name: name, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
			func(ctx context.Context, _ *mcp.CallToolRequest, in toolInput) (*mcp.CallToolResult, any, error) {
				r, err := c.fetch(ctx, in.Number)
				if err != nil {
					return nil, nil, err
				}
				return toolText(describe(c.runs[in.Number], r)), nil, nil
			})
	}
	mcp.AddTool(server, &mcp.Tool{Name: "rerun_failed_checks", Description: "Restart failed CI jobs for this PR."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in toolInput) (*mcp.CallToolResult, any, error) {
			if err := c.rerun(ctx, in.Number); err != nil {
				return nil, nil, err
			}
			return toolText("Rerun accepted."), nil, nil
		})
	for number, run := range c.runs {
		uri := checksURI(number)
		server.AddResource(&mcp.Resource{URI: uri, Name: fmt.Sprintf("PR #%d checks", number)},
			func(ctx context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				run.reads.Add(1)
				r, err := c.fetch(ctx, number)
				if err != nil {
					return nil, err
				}
				return &mcp.ReadResourceResult{
					Contents: []*mcp.ResourceContents{{URI: uri, Text: r.status}},
				}, nil
			})
	}
	return server
}
