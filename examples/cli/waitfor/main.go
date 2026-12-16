// Command waitfor lets a shell script wait for an HTTP service before running its next step.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main keeps stdout available for the next command's output and fails the shell chain on errors.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	status, err := run(ctx, os.Args[1:], readinessOptions())
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "Ready:", status)
}

// readinessOptions gives all attempts and the pauses between them one shared deadline.
func readinessOptions() soroi.Options {
	return soroi.Options{
		Timeout:    30 * time.Second,
		Retry:      30,
		RetryIf:    retryable,
		RetryDelay: func(int) time.Duration { return time.Second },
	}
}

// run probes the supplied endpoint until it returns a 2xx response or the retry policy stops.
func run(ctx context.Context, args []string, opts soroi.Options) (string, error) {
	if len(args) != 1 {
		return "", errors.New("usage: waitfor URL")
	}
	url := args[0]
	// A redirect to a login page must not count as a successful readiness check.
	httpClient := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	probe := func(ctx context.Context) (string, error) {
		// The caller selects the target directly on the command line. No server accepts input here.
		request, err := http.NewRequestWithContext( // #nosec G704
			ctx,
			http.MethodGet,
			url,
			nil,
		)
		if err != nil {
			return "", fmt.Errorf("create readiness probe: %w", err)
		}
		resp, err := httpClient.Do(request) // #nosec G704 -- Probe the explicit CLI target without redirects.
		if err != nil {
			return "", fmt.Errorf("probe service: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", statusError(resp.StatusCode)
		}
		return resp.Status, nil
	}

	client := soroi.NewClient(opts)
	defer client.Close()
	status, err := soroi.Fetch(
		ctx,
		client,
		url,
		probe,
	)
	if err != nil {
		return "", fmt.Errorf("wait for service: %w", err)
	}
	return status, nil
}

// statusError preserves the HTTP status for the retry decision and the final diagnostic.
type statusError int

// Error includes the numeric response code even if the server uses a nonstandard status.
func (s statusError) Error() string {
	return fmt.Sprintf("HTTP %d %s", s, http.StatusText(int(s)))
}

// retryable covers a closed port and temporary gateway or service unavailability during startup.
func retryable(err error) bool {
	var status statusError
	if !errors.As(err, &status) {
		return errors.Is(err, syscall.ECONNREFUSED)
	}
	switch status {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}
