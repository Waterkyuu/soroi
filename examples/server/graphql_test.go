package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestStockBatch verifies that a missing SKU does not hide a real zero or a sibling result.
func TestStockBatch(t *testing.T) {
	s, err := newSale()
	if err != nil {
		t.Fatal(err)
	}
	defer s.client.Close()
	s.products["retro"].left = 0
	keys := []string{"retro", "unknown", "runner"}
	got, err := s.stockBatch(context.Background(), keys)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(keys) || got["unknown"].Err == nil {
		t.Fatalf("missing per-key error in %v", got)
	}
	for sku, want := range map[string]int{"retro": 0, "runner": 25} {
		if result, ok := got[sku]; !ok || result.Err != nil || result.Data != want {
			t.Errorf("%s returned %+v, want %d", sku, result, want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.stockBatch(ctx, keys); err != context.Canceled {
		t.Fatalf("canceled batch returned %v", err)
	}
}

// TestGraphQLStock exercises sibling field resolution, partial errors and request isolation over HTTP.
func TestGraphQLStock(t *testing.T) {
	s, err := newSale()
	if err != nil {
		t.Fatal(err)
	}
	defer s.client.Close()
	server := httptest.NewServer(dashboard(s))
	defer server.Close()

	query := `{"query":"query Stock($ids: [String!]!) { boards(skus: $ids) { sku stock } }",
		"variables":{"ids":["runner","retro","runner","court"]}}`
	for _, tc := range []struct {
		// body is a GraphQL request sent against the same live inventory.
		body string
		// data captures the expected order and selected fields.
		data string
		// keys counts distinct SKUs observed by the bulk callback.
		keys int
		// failures counts expected GraphQL errors.
		failures int
	}{
		{
			body: query, keys: 3,
			data: `{"boards":[{"sku":"runner","stock":25},{"sku":"retro","stock":10},` +
				`{"sku":"runner","stock":25},{"sku":"court","stock":40}]}`,
		},
		{body: `{"query":"{ boards(skus: [\"retro\"]) { sku } }"}`, data: `{"boards":[{"sku":"retro"}]}`},
		{body: `{"query":"{ boards(skus: []) { stock } }"}`, data: `{"boards":[]}`},
		{
			body: `{"query":"{ boards(skus: [\"unknown\", \"retro\"]) { stock } }"}`,
			data: `{"boards":[{"stock":null},{"stock":10}]}`, keys: 2, failures: 1,
		},
	} {
		got := postGraphQL(t, server, tc.body)
		if string(got.Data) != tc.data || len(got.Errors) != tc.failures {
			t.Fatalf("%s returned %s, errors %v", tc.body, got.Data, got.Errors)
		}
		want := 0
		if tc.keys > 0 {
			want = 1
		}
		if got.Extensions["keys"] != tc.keys || got.Extensions["batches"] != want {
			t.Fatalf("unexpected bulk work: %v", got.Extensions)
		}
	}
	if err := request(context.Background(), server, "POST /buy/retro").expect(http.StatusCreated, "9"); err != nil {
		t.Fatal(err)
	}
	after := postGraphQL(t, server, query)
	if !strings.Contains(string(after.Data), `"sku":"retro","stock":9`) || s.reads.Load() != 3 {
		t.Fatalf("expected fresh stock in a new batch, got %s (%d calls)", after.Data, s.reads.Load())
	}
}

// graphResponse captures the fields used by the replay and the field errors returned to callers.
type graphResponse struct {
	// Data holds the selected board fields.
	Data json.RawMessage
	// Extensions records the request's actual batch work.
	Extensions map[string]int
	// Errors contains one entry for each failed field.
	Errors []json.RawMessage
}

// postGraphQL uses the dashboard endpoint with the same JSON envelope as the browser.
func postGraphQL(t *testing.T, server *httptest.Server, body string) graphResponse {
	t.Helper()
	res, err := server.Client().Post(server.URL+"/graphql", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var got graphResponse
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	return got
}
