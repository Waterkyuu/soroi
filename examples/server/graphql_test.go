package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBrandBatch keeps a missing brand local to the affected recommendation.
func TestBrandBatch(t *testing.T) {
	c := testCatalog(t, readProduct)
	keys := []string{"arc", "missing"}
	rows, err := c.brandBatch(context.Background(), keys)
	if err != nil || rows["arc"].Data != "Arc" || rows["missing"].Err == nil {
		t.Fatal(rows, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.brandBatch(ctx, keys); err != context.Canceled {
		t.Fatal(err)
	}
}

// TestRecommendations checks ordering, shared brand IDs, selection and request isolation over HTTP.
func TestRecommendations(t *testing.T) {
	c := testCatalog(t, readProduct)
	server := httptest.NewServer(dashboard(c))
	defer server.Close()
	query := `{"query":"query Cards($id: String!) { related(sku: $id) { sku brand } }","variables":{"id":"retro"}}`
	for range 2 {
		got := postGraphQL(t, server, query)
		want := `{"related":[{"brand":"Arc","sku":"runner"},{"brand":"Field","sku":"court"},` +
			`{"brand":"Arc","sku":"drift"},{"brand":"North","sku":"ridge"}]}`
		if string(got.Data) != want || len(got.Errors) != 0 {
			t.Fatalf("%s %s", got.Data, got.Errors)
		}
		if got.Extensions["keys"] != 3 || got.Extensions["batches"] != 1 {
			t.Fatal(got.Extensions)
		}
	}
	plain := postGraphQL(t, server, `{"query":"{ related(sku: \"retro\") { name } }"}`)
	if plain.Extensions["batches"] != 0 || !strings.Contains(string(plain.Data), "Runner") {
		t.Fatal(plain)
	}
	invalid := postGraphQL(t, server, `{"query":"{ related(sku: \"unknown\") { brand } }"}`)
	if len(invalid.Errors) != 1 || invalid.Extensions["batches"] != 0 {
		t.Fatal(invalid)
	}
	delete(c.brands, "field")
	partial := postGraphQL(t, server, query)
	hasMissing := strings.Contains(string(partial.Data), `"brand":null`)
	hasArc := strings.Contains(string(partial.Data), `"brand":"Arc"`)
	partialResult := hasMissing && hasArc
	if len(partial.Errors) != 1 || !partialResult {
		t.Fatal(partial)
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
