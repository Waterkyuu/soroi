package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestDashboard checks the entry point and ensures a traffic sample cannot warm the live catalog.
func TestDashboard(t *testing.T) {
	c := testCatalog(t, readProduct)
	h := dashboard(c)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "graphql.html") {
		t.Fatal("missing link to the GraphQL demo")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/replay", nil))
	frames := []frame{}
	if err := json.Unmarshal(w.Body.Bytes(), &frames); err != nil || len(frames) == 0 {
		t.Fatal(w.Body.String())
	}
	last := frames[len(frames)-1]
	idle := last.Active == 0 && last.Queued == 0
	if last.Completed != len(sampleVisits()) || !idle {
		t.Fatalf("unfinished replay: %+v", last)
	}
	if c.stats().Reads != 0 {
		t.Fatal("sample warmed live catalog")
	}
}

// TestCanceledReplay verifies cancellation before any traffic starts.
func TestCanceledReplay(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := measure(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
