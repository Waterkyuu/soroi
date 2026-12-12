package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/Waterkyuu/soroi"
)

// crowd is the number of HTTP callers in each wave.
const crowd = 100

// response preserves the HTTP outcome of one call for the replay checks.
type response struct {
	// status distinguishes a purchase from a sold-out or overloaded response.
	status int
	// body contains a stock count on success.
	body string
	// err records transport failures before or during the response.
	err error
}

// request sends one request to the same HTTP routes exposed by the persistent server.
func request(ctx context.Context, server *httptest.Server, pattern string) response {
	method, path, _ := strings.Cut(pattern, " ")
	req, err := http.NewRequestWithContext(
		ctx,
		method,
		server.URL+path,
		nil,
	)
	if err != nil {
		return response{err: err}
	}
	res, err := server.Client().Do(req)
	if err != nil {
		return response{err: err}
	}
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	return response{status: res.StatusCode, body: strings.TrimSpace(string(body)), err: err}
}

// wave buffers one response per shopper so early cancellation cannot strand senders.
func wave(ctx context.Context, server *httptest.Server, pattern string) <-chan response {
	replies := make(chan response, crowd)
	for range crowd {
		go func() { replies <- request(ctx, server, pattern) }()
	}
	return replies
}

// expect checks transport and application outcomes together.
func (r response) expect(status int, body string) error {
	if r.err != nil {
		return r.err
	}
	if r.status != status || r.body != body {
		return fmt.Errorf("unexpected HTTP %d %q", r.status, r.body)
	}
	return nil
}

// checkStock verifies that every reader received the expected count.
func checkStock(replies <-chan response, body string) error {
	for range crowd {
		if err := (<-replies).expect(http.StatusOK, body); err != nil {
			return err
		}
	}
	return nil
}

// replay holds the first two source reads open to reproduce contention without timing assumptions.
func replay(parent context.Context, out io.Writer) error {
	if err := parent.Err(); err != nil {
		return err
	}
	s, err := newSale()
	if err != nil {
		return err
	}
	defer s.client.Close()
	events, err := s.client.SubscribeEvents(soroi.EventOptions{Key: "retro", Buffer: crowd + 1})
	if err != nil {
		return err
	}
	defer events.Close()
	started := make(chan struct{})
	release := make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	server := httptest.NewServer(s.routes(func(ctx context.Context, p *product) (int, error) {
		select {
		case <-release:
			return readStock(ctx, p)
		case started <- struct{}{}:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
		select {
		case <-release:
			return readStock(ctx, p)
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}))
	defer server.Close()
	defer resume()
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()

	hot := wave(ctx, server, "GET /stock/retro")
	// Wait for all joiners before opening the second SKU. Only this replay pauses the source.
	var joined uint64
	for joined < crowd-1 {
		select {
		case event := <-events.Events():
			if event.Kind == soroi.EventLoadJoined {
				joined = event.Joined
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	events.Close()
	select {
	case <-started:
	case <-ctx.Done():
		return ctx.Err()
	}
	reads := s.reads.Load()
	merged := s.client.Stats().MergedRequests
	runner := make(chan response, 1)
	go func() { runner <- request(ctx, server, "GET /stock/runner") }()
	select {
	case <-started:
	case <-ctx.Done():
		return ctx.Err()
	}
	busy := request(ctx, server, "GET /stock/court")
	if err := busy.expect(http.StatusServiceUnavailable, "stock service busy"); err != nil {
		return err
	}
	active := s.budget.Stats().Active
	resume()
	if err := checkStock(hot, "10"); err != nil {
		return err
	}
	if err := (<-runner).expect(http.StatusOK, "25"); err != nil {
		return err
	}
	retry := request(ctx, server, "GET /stock/court")
	if err := retry.expect(http.StatusOK, "40"); err != nil {
		return err
	}

	sold, err := checkout(ctx, server)
	if err != nil {
		return err
	}
	before := s.reads.Load()
	hits := s.client.Stats().CacheHits
	if err := checkStock(wave(ctx, server, "GET /stock/retro"), "0"); err != nil {
		return err
	}
	_, err = fmt.Fprintf(
		out,
		`soroi  /  SNEAKER SALE                                    LOCAL HTTP
--------------------------------------------------------------------
RETRO     %d requests   %d merged   %d source read
RUNNER    Second SKU admitted   %d/2 slots busy
COURT     HTTP %d   retry %d after release
CHECKOUT  %d buyers   %d sold   %d declined
RETRO     0 left   %d cache hits   %d extra reads
`,
		crowd,
		merged,
		reads,
		active,
		busy.status,
		retry.status,
		crowd,
		sold,
		crowd-sold,
		s.client.Stats().CacheHits-hits,
		s.reads.Load()-before,
	)
	return err
}

// checkout counts independent successful purchases and rejects unexpected responses.
func checkout(ctx context.Context, server *httptest.Server) (int, error) {
	orders := wave(ctx, server, "POST /buy/retro")
	var sold int
	for range crowd {
		r := <-orders
		if r.err != nil {
			return 0, r.err
		}
		switch r.status {
		case http.StatusCreated:
			sold++
		case http.StatusConflict:
			continue
		default:
			return 0, fmt.Errorf("checkout returned HTTP %d", r.status)
		}
	}
	return sold, nil
}
