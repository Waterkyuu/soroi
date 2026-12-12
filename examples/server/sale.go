package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// product is the authoritative inventory record for one skateboard model.
type product struct {
	// mu serializes checkout through publication so an earlier sale cannot overwrite a later count.
	mu sync.Mutex
	// left counts boards available for purchase, independently of cache freshness.
	left int
}

// sale shares one read budget and cache across all HTTP requests.
type sale struct {
	// products maps public SKU names to records and stays fixed after startup.
	products map[string]*product
	// client owns the cached integer counts and in-flight reads.
	client *soroi.Client
	// budget limits distinct source reads, leaving cache hits and joiners free.
	budget *soroi.Executor
	// reads counts callbacks that actually reached the source.
	reads atomic.Uint64
}

// newSale starts a fresh drop with two read slots and no waiting queue.
func newSale() (*sale, error) {
	budget, err := soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: 2, MaxQueued: 0})
	if err != nil {
		return nil, fmt.Errorf("configure stock reads: %w", err)
	}
	return &sale{
		products: map[string]*product{"retro": {left: 10}, "runner": {left: 25}, "court": {left: 40}},
		client:   soroi.NewClient(soroi.Options{Executor: budget, StaleTime: time.Minute}),
		budget:   budget,
	}, nil
}

// readStock takes a snapshot of the in-memory record when a cache miss reaches the store.
func readStock(ctx context.Context, p *product) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.left, ctx.Err()
}

// routes uses the supplied stock source for both live traffic and controlled replay.
func (s *sale) routes(load func(context.Context, *product) (int, error)) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /stock/{sku}", func(w http.ResponseWriter, r *http.Request) {
		sku := r.PathValue("sku")
		p := s.products[sku]
		if p == nil {
			http.Error(w, "unknown product", http.StatusNotFound)
			return
		}
		left, err := soroi.Fetch(
			r.Context(),
			s.client,
			sku,
			func(ctx context.Context) (int, error) {
				s.reads.Add(1)
				return load(ctx, p)
			},
		)
		// A checkout can supersede a slow read with Set while the HTTP caller is still waiting.
		if errors.Is(err, context.Canceled) && r.Context().Err() == nil {
			if current, ok := soroi.Get[int](s.client, sku); ok {
				left, err = current, nil
			}
		}
		switch {
		case errors.Is(err, soroi.ErrQueueFull):
			w.Header().Set("Retry-After", "1")
			http.Error(w, "stock service busy", http.StatusServiceUnavailable)
		case err != nil:
			http.Error(w, "stock unavailable", http.StatusBadGateway)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(left)
		}
	})
	mux.HandleFunc("POST /buy/{sku}", s.buy)
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) {
		stats := s.client.Stats()
		slots := s.budget.Stats()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"source_reads": s.reads.Load(), "cache_hits": stats.CacheHits, "merged": stats.MergedRequests,
			"active": slots.Active, "rejected": slots.Rejected,
		})
	})
	return mux
}

// buy handles each checkout separately. Only reads can share work.
func (s *sale) buy(w http.ResponseWriter, r *http.Request) {
	sku := r.PathValue("sku")
	p := s.products[sku]
	if p == nil {
		http.Error(w, "unknown product", http.StatusNotFound)
		return
	}
	p.mu.Lock()
	if p.left == 0 {
		p.mu.Unlock()
		http.Error(w, "sold out", http.StatusConflict)
		return
	}
	// Both changes are local. Keep the previous count if publication fails.
	left := p.left - 1
	err := soroi.Set(s.client, sku, left)
	if err == nil {
		p.left = left
	}
	p.mu.Unlock()
	if err != nil {
		http.Error(w, "checkout unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(left)
}
