package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync/atomic"

	"github.com/Waterkyuu/soroi"
)

const (
	// batchPath is the fixture's single bulk endpoint.
	batchPath = "/projects/batch"
	// maxRequestBytes bounds the memory spent reading a fixture request body.
	maxRequestBytes = 1 << 20
)

// project carries the two fields returned by the sample bulk endpoint.
type project struct {
	// Name identifies the project in the CLI output.
	Name string `json:"name"`
	// Status describes the project's current stage.
	Status string `json:"status"`
}

// newBatchEndpoint serves sample projects and traces the actual request body received over HTTP.
func newBatchEndpoint(trace *log.Logger, requests *atomic.Int32) http.Handler {
	projects := map[int]project{
		101: {Name: "Atlas", Status: "active"},
		102: {Name: "Beacon", Status: "in review"},
		103: {Name: "Canopy", Status: "active"},
		104: {Name: "Drift", Status: "planned"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+batchPath, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
		var ids []int
		if err != nil || json.Unmarshal(body, &ids) != nil {
			http.Error(w, "expected an array of project IDs", http.StatusBadRequest)
			return
		}
		trace.Printf("POST %s  ids=%s", r.URL.Path, bytes.TrimSpace(body))

		matches := make(map[int]project, len(ids))
		for _, id := range ids {
			if row, ok := projects[id]; ok {
				matches[id] = row
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(matches); err != nil {
			trace.Printf("write project response: %v", err)
		}
	})
	return mux
}

// projectLoader sends a single JSON request per soroi batch and maps response rows back to their IDs.
func projectLoader(client *http.Client, url string) soroi.BatchFunc[int, project] {
	return func(ctx context.Context, ids []int) (map[int]soroi.BatchResult[project], error) {
		payload, err := json.Marshal(ids)
		if err != nil {
			return nil, fmt.Errorf("encode project IDs: %w", err)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("create bulk request: %w", err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return nil, fmt.Errorf("load project batch: %w", err)
		}
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("project endpoint returned %s", response.Status)
		}
		projects := make(map[int]project, len(ids))
		if err := json.NewDecoder(response.Body).Decode(&projects); err != nil {
			return nil, fmt.Errorf("decode project response: %w", err)
		}
		results := make(map[int]soroi.BatchResult[project], len(ids))
		for _, id := range ids {
			if row, ok := projects[id]; ok {
				results[id] = soroi.BatchResult[project]{Data: row}
			} else {
				results[id] = soroi.BatchResult[project]{Err: errors.New("project not found")}
			}
		}
		return results, nil
	}
}
