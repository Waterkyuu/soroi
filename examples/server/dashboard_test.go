package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestDashboardReplay checks the browser contract and verifies isolation from manual purchases.
func TestDashboardReplay(t *testing.T) {
	s, err := newSale()
	if err != nil {
		t.Fatal(err)
	}
	defer s.client.Close()
	h := dashboard(s)
	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Play sale") {
		t.Fatal("missing replay controls")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/replay", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("replay failed: %s", w.Body.String())
	}
	var got saleReport
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := saleReport{
		Requests:   100,
		Merged:     99,
		Reads:      1,
		Active:     2,
		Busy:       503,
		Retry:      200,
		CourtStock: "40",
		Sold:       10,
		Declined:   90,
		Hits:       100,
		Extra:      0,
		Remaining:  0,
	}
	if got != want {
		t.Fatalf("unexpected replay %+v", got)
	}
	if s.products["retro"].left != 10 || s.client.Stats().Loads != 0 {
		t.Fatal("replay affected public API")
	}
}
