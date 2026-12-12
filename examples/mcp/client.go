package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/Waterkyuu/soroi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// newReviewer routes resource notifications to the session's local queries by exact URI.
func newReviewer(cache *soroi.Client, cancel context.CancelCauseFunc) *mcp.Client {
	return mcp.NewClient(&mcp.Implementation{Name: "reviewers", Version: "1.0.0"}, &mcp.ClientOptions{
		ResourceUpdatedHandler: func(_ context.Context, req *mcp.ResourceUpdatedNotificationRequest) {
			if err := cache.Invalidate(req.Params.URI, soroi.InvalidateOptions{RefetchAfterLoad: true}); err != nil {
				cancel(fmt.Errorf("invalidate resource: %w", err))
			}
		},
	})
}

// callTool reads the single text projection returned by a CI tool.
func callTool(ctx context.Context, session *mcp.ClientSession, name string) (string, error) {
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: toolInput{Number: 42}})
	if err != nil {
		return "", fmt.Errorf("call %s: %w", name, err)
	}
	if result.IsError || len(result.Content) != 1 {
		return "", fmt.Errorf("%s did not return a successful single result", name)
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		return "", fmt.Errorf("%s returned non-text content", name)
	}
	return content.Text, nil
}

// readStatus checks the example's one-text-resource contract before publication.
func readStatus(uri string, contents []*mcp.ResourceContents) (string, error) {
	if len(contents) != 1 || contents[0] == nil {
		return "", fmt.Errorf("expected one resource for %s", uri)
	}
	if contents[0].URI != uri || contents[0].Text == "" {
		return "", fmt.Errorf("invalid status for %s", uri)
	}
	return contents[0].Text, nil
}

// watch gives one consumer a handle while sharing the MCP read by URI within the session.
func watch(cache *soroi.Client, session *mcp.ClientSession, uri string) *soroi.QueryHandle[string] {
	return soroi.Query(cache, uri, func(ctx context.Context) (string, error) {
		result, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			return "", fmt.Errorf("read %s: %w", uri, err)
		}
		return readStatus(uri, result.Contents)
	})
}

// waitStatus skips retained stale data while a notification-triggered refresh is running.
func waitStatus(ctx context.Context, query *soroi.QueryHandle[string]) (string, error) {
	for {
		select {
		case <-ctx.Done():
			return "", context.Cause(ctx)
		case state, ok := <-query.Updates():
			if !ok {
				return "", errors.New("watcher closed before receiving a fresh status")
			}
			if state.Err != nil {
				return "", state.Err
			}
			if state.HasData && !state.Stale && !state.Fetching {
				return state.Data, nil
			}
		}
	}
}

// checkWatchers consumes an actual fresh delivery from every independent handle.
func checkWatchers(ctx context.Context, watchers []*soroi.QueryHandle[string], want string) error {
	for i, query := range watchers {
		got, err := waitStatus(ctx, query)
		if err != nil {
			return fmt.Errorf("watcher %d: %w", i, err)
		}
		if got != want {
			return fmt.Errorf(
				"watcher %d received %q, expected %q",
				i,
				got,
				want,
			)
		}
	}
	return nil
}
