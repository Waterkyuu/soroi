package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// gatedTransport holds each response until the test allows one executor slot to turn over.
type gatedTransport chan struct{}

// RoundTrip returns an empty run list without using a socket or wall-clock sleeps.
func (g gatedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-g:
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"workflow_runs":[]}`)),
		}, nil
	}
}

// TestExecutorDisplay checks actual admission, queue handoff and the final idle display.
func TestExecutorDisplay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := make(gatedTransport)
		api := github{http: &http.Client{Transport: gate}, base: "https://example.test"}
		m, err := newMonitor(api, []string{"a/one", "a/two", "a/three", "a/four", "a/five"}, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer m.close()
		m.Update(tea.WindowSizeMsg{Width: 96, Height: 34})
		for done := 0; done <= 5; done++ {
			if done > 0 {
				gate <- struct{}{}
			}
			synctest.Wait()
			view := ansi.Strip(m.View().Content)
			active, waiting := min(3, 5-done), max(0, 2-done)
			if !strings.Contains(view, fmt.Sprintf("Active %d/3", active)) ||
				!strings.Contains(view, fmt.Sprintf("Queued %d", waiting)) {
				t.Fatalf("after %d responses: %s", done, view)
			}
			if strings.Count(view, "Reading GitHub") != active || strings.Count(view, "Waiting for slot") != waiting {
				t.Fatalf("unexpected row states after %d responses: %s", done, view)
			}
		}
	})
}

// TestDefaultWatchlist checks language labels, distinct keys and visibility at the recording size.
func TestDefaultWatchlist(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := make(gatedTransport)
		api := github{http: &http.Client{Transport: gate}, base: "https://example.test"}
		m, err := newMonitor(api, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer m.close()
		synctest.Wait()
		m.Update(tea.WindowSizeMsg{Width: 96, Height: 34})
		text := ansi.Strip(m.View().Content)
		if !strings.Contains(text, "Active 3/3") || !strings.Contains(text, "Queued 9") {
			t.Fatal(text)
		}
		rows, _, _ := strings.Cut(text, "LATEST PUSH")
		counts := map[string]int{}
		for _, repo := range m.repos {
			counts[repo.language]++
			if strings.Count(rows, " "+repo.name+" ") != 1 {
				t.Errorf("expected a unique visible row for %q", repo.name)
			}
		}
		if counts["Go"] != 6 || counts["Rust"] != 6 || len(counts) != 2 {
			t.Fatal(counts)
		}
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		text = ansi.Strip(m.View().Content)
		if !strings.Contains(text, "Queued 9") || !strings.Contains(text, "quit") || strings.Count(text, "\n") >= 24 {
			t.Fatal(text)
		}
	})
}
