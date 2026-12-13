package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestLastBoard checks that a rejected checkout cannot change either the cached or authoritative count.
func TestLastBoard(t *testing.T) {
	s, err := newSale()
	if err != nil {
		t.Fatal(err)
	}
	defer s.client.Close()
	s.products["retro"].left = 1
	h := s.routes(readStock)
	for _, tc := range []struct {
		// method selects a lookup or a single-board checkout.
		method string
		// path identifies the SKU under test.
		path string
		// status distinguishes sold out from an unknown SKU.
		status int
		// body is the exact public response including the remaining stock.
		body string
	}{
		{method: "GET", path: "/stock/retro", status: 200, body: "1"},
		{method: "POST", path: "/buy/retro", status: 201, body: "0"},
		{method: "POST", path: "/buy/retro", status: 409, body: "sold out"},
		{method: "GET", path: "/stock/retro", status: 200, body: "0"},
		{method: "GET", path: "/stock/runner", status: 200, body: "25"},
		{method: "GET", path: "/stock/missing", status: 404, body: "unknown product"},
		{method: "POST", path: "/buy/missing", status: 404, body: "unknown product"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.body {
			t.Fatalf("%s %s returned %d %q", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
	if s.reads.Load() != 2 || s.client.Stats().CacheHits != 1 {
		t.Fatal("sale should update only retro without another source read")
	}
}

// TestSaleDuringRead lets checkout overtake an old stock lookup.
func TestSaleDuringRead(t *testing.T) {
	s, err := newSale()
	if err != nil {
		t.Fatal(err)
	}
	defer s.client.Close()
	started := make(chan struct{})
	h := s.routes(func(ctx context.Context, _ *product) (int, error) {
		close(started)
		<-ctx.Done()
		return 0, ctx.Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := make(chan string, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/stock/retro", nil).WithContext(ctx))
		result <- strings.TrimSpace(w.Body.String())
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/buy/retro", nil))
	if w.Code != http.StatusCreated {
		t.Fatal(w.Code)
	}
	select {
	case got := <-result:
		if got != "9" {
			t.Fatalf("interrupted read returned %q", got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

// TestReplay exercises the checkout and admission paths over a loopback HTTP connection.
func TestReplay(t *testing.T) {
	var out bytes.Buffer
	if err := replay(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"SKATEBOARD SALE",
		"100 requests   99 merged   1 source read",
		"2/2 slots busy",
		"HTTP 503   retry 200",
		"100 buyers   10 sold   90 declined",
		"0 left   100 cache hits   0 extra reads",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
}

// TestCanceledReplay ensures an interrupted run never reports a completed checkout.
func TestCanceledReplay(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := measure(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted measurement returned %v", err)
	}
	var out bytes.Buffer
	if err := replay(ctx, &out); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("got %v and output %q", err, out.String())
	}
}
