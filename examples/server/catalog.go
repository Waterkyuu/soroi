package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// listing holds the lightweight fields available in the recommendation index.
type listing struct {
	// SKU identifies the product page and its cache entry.
	SKU string `json:"sku"`
	// Name is the display name on a product card.
	Name string `json:"name"`
	// brandID links the card to the separate brand directory.
	brandID string
}

// productDetail adds the public specifications loaded on a catalog cache miss.
type productDetail struct {
	// listing supplies the same model identity used by the recommendation cards.
	listing
	// Description contains editorial copy, independent of checkout or visitor identity.
	Description string `json:"description"`
	// Width gives the deck width in inches.
	Width float64 `json:"width"`
}

// catalog owns one process-wide cache and a bounded budget for catalog reads.
type catalog struct {
	// products preserves the display order for recommendations.
	products []listing
	// brands maps internal IDs to public labels.
	brands map[string]string
	// load retrieves the full public description for a known SKU.
	load func(context.Context, listing) (productDetail, error)
	// client shares an in-flight read and its fresh result across HTTP handlers.
	client *soroi.Client
	// budget caps active and queued source callbacks across SKUs.
	budget *soroi.Executor
	// reads counts admitted product loads, excluding rejections and brand lookups.
	reads atomic.Uint64
}

// newCatalog creates a fixed local collection and a cache for its public details.
func newCatalog(load func(context.Context, listing) (productDetail, error)) (*catalog, error) {
	budget, err := soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: 2, MaxQueued: 1})
	if err != nil {
		return nil, fmt.Errorf("configure catalog budget: %w", err)
	}
	return &catalog{
		products: []listing{
			{SKU: "retro", Name: "Retro", brandID: "north"},
			{SKU: "runner", Name: "Runner", brandID: "arc"},
			{SKU: "court", Name: "Court", brandID: "field"},
			{SKU: "drift", Name: "Drift", brandID: "arc"},
			{SKU: "ridge", Name: "Ridge", brandID: "north"},
		},
		brands: map[string]string{"north": "North", "arc": "Arc", "field": "Field"},
		load:   load,
		budget: budget,
		client: soroi.NewClient(soroi.Options{StaleTime: time.Minute, Executor: budget}),
	}, nil
}

// readProduct models a catalog call that enriches a listing with full specifications.
func readProduct(ctx context.Context, p listing) (productDetail, error) {
	detail := productDetail{listing: p}
	switch p.SKU {
	case "retro":
		detail.Width = 8.25
		detail.Description = "A maple deck with a mellow concave for cruising city streets."
	case "runner":
		detail.Width = 8
		detail.Description = "A narrow, lightweight deck for quick turns in the park."
	case "court":
		detail.Width = 8.5
		detail.Description = "A wide platform and a generous nose for bowl sessions."
	case "drift":
		detail.Width = 8.125
		detail.Description = "A short wheelbase for tight corners and technical lines."
	case "ridge":
		detail.Width = 8.75
		detail.Description = "A stable directional shape for long rides on rough pavement."
	default:
		return productDetail{}, errors.New("missing product specifications")
	}
	return detail, ctx.Err()
}

// lookup rejects arbitrary keys before they can enter the shared cache.
func (c *catalog) lookup(sku string) (listing, bool) {
	for _, p := range c.products {
		if p.SKU == sku {
			return p, true
		}
	}
	return listing{}, false
}

// details shares only public product data. Personalized offers and stock belong to separate reads.
func (c *catalog) details(w http.ResponseWriter, r *http.Request) {
	p, ok := c.lookup(r.PathValue("sku"))
	if !ok {
		http.Error(w, "unknown product", http.StatusNotFound)
		return
	}
	item, err := soroi.Fetch(
		r.Context(),
		c.client,
		p.SKU,
		func(ctx context.Context) (productDetail, error) {
			c.reads.Add(1)
			return c.load(ctx, p)
		},
	)
	switch {
	case errors.Is(err, soroi.ErrQueueFull):
		w.Header().Set("Retry-After", "1")
		http.Error(w, "catalog busy", http.StatusServiceUnavailable)
	case err != nil:
		http.Error(w, "catalog unavailable", http.StatusBadGateway)
	default:
		writeJSON(w, item)
	}
}

// traffic combines cumulative product counters with the current execution budget.
type traffic struct {
	// Reads counts callbacks that actually reached the catalog.
	Reads uint64
	// Merged counts requests joining an in-flight product lookup.
	Merged uint64
	// Hits counts requests served from fresh cache entries.
	Hits uint64
	// Active counts occupied source slots.
	Active int
	// Queued counts distinct loads waiting for a slot.
	Queued int
	// Rejected counts work denied admission when the queue was full.
	Rejected uint64
}

// stats reports backend activity independently of HTTP request volume.
func (c *catalog) stats() traffic {
	s := c.client.Stats()
	slots := c.budget.Stats()
	return traffic{
		Reads:    c.reads.Load(),
		Merged:   s.MergedRequests,
		Hits:     s.CacheHits,
		Active:   slots.Active,
		Queued:   slots.Queued,
		Rejected: slots.Rejected,
	}
}

// routes exposes the product detail handler and its process-local counters.
func (c *catalog) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /products/{sku}", c.details)
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, c.stats()) })
	return mux
}

// writeJSON returns a server measurement or a public catalog response.
func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
