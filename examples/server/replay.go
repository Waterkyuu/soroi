package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"time"
)

// sampleVisits mixes traffic from a featured link with ordinary catalog browsing.
func sampleVisits() []string {
	return []string{"retro", "retro", "retro", "runner", "retro", "court", "drift", "retro",
		"retro", "ridge", "runner", "retro", "runner", "retro", "court", "retro"}
}

// frame records server measurements alongside HTTP progress for the browser timeline.
type frame struct {
	// traffic captures the catalog and executor counters at this sample.
	traffic
	// Requests counts product requests issued so far.
	Requests int
	// Completed counts HTTP responses received, including overload responses.
	Completed int
	// Busy counts HTTP 503 responses rather than rejected source callbacks.
	Busy int
	// SKU names the most recently requested page.
	SKU string
}

// visit makes a real product request through the same handler as the live dashboard.
func visit(ctx context.Context, server *httptest.Server, sku string) (int, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		server.URL+"/products/"+sku,
		nil,
	)
	if err != nil {
		return 0, err
	}
	res, err := server.Client().Do(req)
	if err != nil {
		return 0, err
	}
	_, err = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	return res.StatusCode, err
}

// measure samples mixed traffic against an isolated cache. Only this fixture adds catalog latency.
func measure(parent context.Context) ([]frame, error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	c, err := newCatalog(func(ctx context.Context, p listing) (productDetail, error) {
		timer := time.NewTimer(500 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return productDetail{}, ctx.Err()
		case <-timer.C:
			return readProduct(ctx, p)
		}
	})
	if err != nil {
		return nil, err
	}
	defer c.client.Close()
	server := httptest.NewServer(c.routes())
	defer server.Close()
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	visits := sampleVisits()
	replies := make(chan int, len(visits))
	failures := make(chan error, len(visits))
	ticker := time.NewTicker(65 * time.Millisecond)
	defer ticker.Stop()
	frames := []frame{}
	var current frame
	for current.Completed < len(visits) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case err := <-failures:
			return nil, fmt.Errorf("visit product: %w", err)
		case status := <-replies:
			switch status {
			case http.StatusServiceUnavailable:
				current.Busy++
			case http.StatusOK:
			default:
				return nil, fmt.Errorf("unexpected product status %d", status)
			}
			current.Completed++
		case <-ticker.C:
			current.traffic = c.stats()
			if current.Requests > 0 {
				frames = append(frames, current)
			}
			if current.Requests < len(visits) {
				sku := visits[current.Requests]
				current.SKU = sku
				current.Requests++
				go func() {
					status, err := visit(ctx, server, sku)
					if err != nil {
						failures <- err
						return
					}
					replies <- status
				}()
			}
		}
	}
	current.traffic = c.stats()
	return append(frames, current), nil
}

// replay prints the observed workload without assuming a particular HTTP arrival order.
func replay(ctx context.Context, out io.Writer) error {
	frames, err := measure(ctx)
	if err != nil {
		return err
	}
	last := frames[len(frames)-1]
	var active, queued int
	for _, f := range frames {
		active = max(active, f.Active)
		queued = max(queued, f.Queued)
	}
	_, err = fmt.Fprintf(
		out,
		"Product details   %d requests   %d catalog reads   %d merged   %d cache hits\n"+
			"Peak sampled      %d active   %d queued   %d HTTP 503 responses\n",
		last.Requests,
		last.Reads,
		last.Merged,
		last.Hits,
		active,
		queued,
		last.Busy,
	)
	return err
}
