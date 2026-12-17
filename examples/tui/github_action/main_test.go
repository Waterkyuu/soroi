package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi"
	"github.com/charmbracelet/x/ansi"
)

// TestWatchRepositories exercises the real HTTP adapter, query group and keyboard-driven job subscription.
func TestWatchRepositories(t *testing.T) {
	var jobs atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local-test" {
			t.Error("missing token")
		}
		switch r.URL.Path {
		case "/repos/acme/tools/actions/runs":
			if r.URL.Query().Get("event") != "push" {
				t.Error("expected push filter")
			}
			fmt.Fprint(
				w,
				`{"workflow_runs":[{"id":42,"name":"Build","run_number":8,"head_branch":"main","status":"completed","conclusion":"failure"}]}`,
			)
		case "/repos/acme/tools/actions/runs/42/jobs":
			jobs.Add(1)
			fmt.Fprint(w, `{"jobs":[{"name":"unit tests","conclusion":"failure"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	api := github{base: server.URL, http: server.Client(), token: "local-test"}
	m := newMonitor(client, api, []string{"acme/tools", "acme/missing"}, 0)
	defer m.close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	for states := range m.runs.Updates() {
		if states[0].HasData && states[1].Err != nil {
			break
		}
	}
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "Build") || !strings.Contains(view, "404") || jobs.Load() != 0 {
		t.Fatal(view)
	}
	for range 2 {
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.jobs == nil {
			t.Fatal("missing jobs subscription")
		}
		for s := range m.jobs.Updates() {
			if s.Err != nil {
				t.Fatal(s.Err)
			}
			if s.HasData {
				break
			}
		}
		if !strings.Contains(ansi.Strip(m.View().Content), "unit tests") {
			t.Fatal(m.View().Content)
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
		if m.jobs != nil {
			t.Fatal("jobs still subscribed")
		}
	}
	if jobs.Load() != 1 {
		t.Fatalf("job loads %d", jobs.Load())
	}
}

// TestRunErrors covers an empty repository and a canceled request without a live service.
func TestRunErrors(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"workflow_runs":[]}`) }),
	)
	defer server.Close()
	api := github{http: server.Client(), base: server.URL}
	result, err := api.latest(context.Background(), "a/b")
	if err != nil || result.ID != 0 {
		t.Fatalf("empty repo: %v %v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = api.latest(ctx, "a/b"); err == nil {
		t.Fatal("expected cancellation")
	}
}
