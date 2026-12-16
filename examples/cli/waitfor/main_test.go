package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// TestRetryable distinguishes startup failures from errors that need operator attention.
func TestRetryable(t *testing.T) {
	for err, want := range map[error]bool{
		syscall.ECONNREFUSED: true,
		statusError(502):     true,
		statusError(503):     true,
		statusError(504):     true,
		statusError(401):     false,
		statusError(404):     false,
		context.Canceled:     false,
	} {
		if retryable(err) != want {
			t.Errorf("unexpected retry decision for %v", err)
		}
	}
}

// TestWaitFor exercises the command against a local HTTP server without waiting between attempts.
func TestWaitFor(t *testing.T) {
	for _, tc := range []struct {
		name      string
		first     int
		wantCalls int32
		wantErr   string
	}{
		{name: "ready", first: 204, wantCalls: 1},
		{name: "starting", first: 503, wantCalls: 2},
		{name: "wrong path", first: 404, wantCalls: 1, wantErr: "404 Not Found"},
		{name: "login redirect", first: 302, wantCalls: 1, wantErr: "302 Found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/ready" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if calls.Add(1) == 1 {
					w.Header().Set("Location", "/login")
					w.WriteHeader(tc.first)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()

			opts := readinessOptions()
			opts.RetryDelay = func(int) time.Duration { return 0 }
			status, err := run(context.Background(), []string{server.URL + "/ready"}, opts)
			if tc.wantErr == "" {
				if err != nil || status != "204 No Content" {
					t.Fatalf("status = %q, err = %v", status, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want %q in error, got %v", tc.wantErr, err)
			}
			if got := calls.Load(); got != tc.wantCalls {
				t.Fatalf("requests = %d, want %d", got, tc.wantCalls)
			}
		})
	}
}

// TestWaitForStops rejects invalid arguments and respects cancellation before probing.
func TestWaitForStops(t *testing.T) {
	for _, args := range [][]string{{}, {"one", "two"}, {"invalid"}} {
		if _, err := run(context.Background(), args, readinessOptions()); err == nil {
			t.Errorf("accepted invalid arguments %q", args)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := run(ctx, []string{"http://127.0.0.1/"}, readinessOptions()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled command returned %v", err)
	}
}

// TestWaitForInterrupt cancels an in-flight probe and verifies the HTTP request also stops.
func TestWaitForInterrupt(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()
	if _, err := run(ctx, []string{server.URL}, readinessOptions()); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted probe returned %v", err)
	}
}
