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
	const want = `soroi  /  PR MISSION CONTROL                       LOCAL MCP
------------------------------------------------------------
SERVER  PR #42   40 calls across 2 tools   1 CI read
CHECKS  PR #42   FAILED   lint, unit
CLIENT  PR #42   100 watchers   1 resources/read
UPDATE  PR #42   PASSED   1 refresh   100 watchers updated
OTHER   PR #43   0 refreshes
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
