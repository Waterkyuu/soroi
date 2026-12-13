package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// report is an immutable CI snapshot shared by both tools and the resource.
type report struct {
	// status is the overall result shown to watchers.
	status string
	// failures lists the job names requested by the diagnostic tool.
	failures string
}

// pipeline models one pull request in the local CI service.
type pipeline struct {
	// current holds the source result independently of either soroi cache.
	current atomic.Pointer[report]
	// loads counts calls that reach the simulated CI service.
	loads atomic.Int64
	// reads counts resources/read requests arriving at the MCP server.
	reads atomic.Int64
}

// ci owns the server cache for a single public repository.
type ci struct {
	// cache shares reports across tools and resource handlers by PR number.
	cache *soroi.Client
	// runs is fixed at startup so concurrent readers can look up a pipeline safely.
	runs map[int]*pipeline
}

// newCI resets both pipelines for each replay.
func newCI() *ci {
	runs := map[int]*pipeline{42: {}, 43: {}}
	runs[42].current.Store(&report{status: "FAILED", failures: "lint, unit"})
	runs[43].current.Store(&report{status: "RUNNING"})
	return &ci{cache: soroi.NewClient(soroi.Options{StaleTime: time.Minute}), runs: runs}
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

// checksURI identifies a pull request's status in this repository.
func checksURI(number int) string {
	return fmt.Sprintf("ci://soroi/pr/%d/checks", number)
}

// toolInput is the shared MCP input schema for read-only PR tools.
type toolInput struct {
	// Number selects a pull request in the example repository.
	Number int `json:"number"`
}

// server exposes two projections of the same report and one resource per PR.
func (c *ci) server() *mcp.Server {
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
	for name, project := range map[string]func(report) string{
		"get_pr_checks":   func(r report) string { return r.status },
		"get_failed_jobs": func(r report) string { return r.failures },
	} {
		mcp.AddTool(server, &mcp.Tool{Name: name, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
			func(ctx context.Context, _ *mcp.CallToolRequest, in toolInput) (*mcp.CallToolResult, any, error) {
				r, err := c.fetch(ctx, in.Number)
				if err != nil {
					return nil, nil, err
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: project(r)}}}, nil, nil
			})
	}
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
