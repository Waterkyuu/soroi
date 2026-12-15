package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
)

// testCatalog gives each test a private read budget and cache.
func testCatalog(t *testing.T, load func(context.Context, listing) (productDetail, error)) *catalog {
	t.Helper()
	c, err := newCatalog(load)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.client.Close)
	return c
}

// TestProductDetails checks that unknown SKUs cannot start work and a later visitor reuses public data.
func TestProductDetails(t *testing.T) {
	c := testCatalog(t, readProduct)
	h := c.routes()
	for _, sku := range []string{"missing", "retro", "retro", "runner"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/products/"+sku, nil))
		if sku == "missing" {
			if w.Code != http.StatusNotFound {
				t.Fatal(w.Code)
			}
			continue
		}
		var got productDetail
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		valid := got.SKU == sku && got.Description != ""
		if w.Code != http.StatusOK || !valid {
			t.Fatalf("%s returned %d %+v", sku, w.Code, got)
		}
	}
	if got := c.stats(); got.Reads != 2 || got.Hits != 1 {
		t.Fatalf("unexpected catalog work: %+v", got)
	}
}

// TestProductTraffic holds two source calls open to verify sharing, queuing and HTTP backpressure.
func TestProductTraffic(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	started := make(chan string, 4)
	release := make(chan struct{})
	c := testCatalog(t, func(ctx context.Context, p listing) (productDetail, error) {
		started <- p.SKU
		select {
		case <-ctx.Done():
			return productDetail{}, ctx.Err()
		case <-release:
			return readProduct(ctx, p)
		}
	})
	events, err := c.client.SubscribeEvents(soroi.EventOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	server := httptest.NewServer(c.routes())
	defer server.Close()
	defer cancel()
	replies := make(chan int, 6)
	visit := func(sku string) {
		req, err := http.NewRequestWithContext(
			ctx,
			"GET",
			server.URL+"/products/"+sku,
			nil,
		)
		if err != nil {
			t.Error(err)
			replies <- 0
			return
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Error(err)
			replies <- 0
			return
		}
		defer res.Body.Close()
		if res.StatusCode == 503 && res.Header.Get("Retry-After") == "" {
			t.Error("missing retry guidance")
		}
		replies <- res.StatusCode
	}
	for _, sku := range []string{"retro", "runner"} {
		go visit(sku)
		select {
		case got := <-started:
			if got != sku {
				t.Fatal(got)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	go visit("retro")
	for {
		select {
		case e := <-events.Events():
			if e.Kind != soroi.EventLoadJoined {
				continue
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		break
	}
	go visit("court")
	go visit("drift")
	select {
	case code := <-replies:
		if code != 503 {
			t.Fatal(code)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	got := c.stats()
	atCapacity := got.Active == 2 && got.Queued == 1
	sharedAndRejected := got.Merged == 1 && got.Rejected == 1
	if !atCapacity || !sharedAndRejected {
		t.Fatalf("unexpected contention: %+v", got)
	}
	close(release)
	for range 4 {
		if code := <-replies; code != 200 {
			t.Fatal(code)
		}
	}
	if got := c.stats(); got.Reads != 3 || got.Active != 0 {
		t.Fatalf("unexpected completed work: %+v", got)
	}
}

// TestProductFailure checks that a failed catalog call does not poison the next visit.
func TestProductFailure(t *testing.T) {
	c := testCatalog(t, func(context.Context, listing) (productDetail, error) {
		return productDetail{}, errors.New("offline")
	})
	h := c.routes()
	for range 2 {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/products/retro", nil))
		if w.Code != http.StatusBadGateway {
			t.Fatal(w.Code)
		}
	}
	if got := c.stats().Reads; got != 2 {
		t.Fatal(got)
	}
}
