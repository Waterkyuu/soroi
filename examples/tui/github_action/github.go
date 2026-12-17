package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// github scopes credentials to a single API endpoint and client lifetime.
type github struct {
	// base is fixed to api.github.com outside local HTTP tests.
	base string
	// http bounds request duration for every repository.
	http *http.Client
	// token is optional for public repositories.
	token string
}

// run contains the latest push workflow and the identity used for its jobs query.
type run struct {
	// ID is stable across reruns of a workflow.
	ID int64
	// Attempt distinguishes reruns that reuse a run ID.
	Attempt int `json:"run_attempt"`
	// Number is the workflow's human-readable sequence.
	Number int `json:"run_number"`
	// Name labels the workflow in the overview.
	Name string
	// Branch identifies the pushed ref.
	Branch string `json:"head_branch"`
	// Status reports the current execution phase.
	Status string
	// Conclusion is populated when the workflow finishes.
	Conclusion string
	// SHA identifies the tested revision.
	SHA string `json:"head_sha"`
	// Updated is the last change reported by GitHub.
	Updated time.Time `json:"updated_at"`
}

// job is a single check in the latest attempt of a run.
type job struct {
	// Name includes any matrix parameters.
	Name string
	// Status identifies queued and running jobs.
	Status string
	// Conclusion reports the completed job's outcome.
	Conclusion string
}

// get performs a read-only request without including credentials or response bodies in diagnostics.
func (g github) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.base+"/repos/"+path, nil)
	if err != nil {
		return fmt.Errorf("prepare request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	res, err := g.http.Do(req)
	if err != nil {
		return fmt.Errorf("GitHub: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub HTTP %d %s", res.StatusCode, http.StatusText(res.StatusCode))
	}
	if err = json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("decode GitHub response: %w", err)
	}
	return nil
}

// latest limits the overview to one push run per repository, excluding scheduled housekeeping.
func (g github) latest(ctx context.Context, repo string) (run, error) {
	var result struct {
		Runs []run `json:"workflow_runs"`
	}
	if err := g.get(ctx, repo+"/actions/runs?event=push&per_page=1", &result); err != nil {
		return run{}, err
	}
	if len(result.Runs) == 0 {
		return run{}, nil
	}
	return result.Runs[0], nil
}

// jobs fetches up to 100 checks only when their run is expanded.
func (g github) jobs(ctx context.Context, repo string, id int64) ([]job, error) {
	var result struct{ Jobs []job }
	path := repo + "/actions/runs/" + strconv.FormatInt(id, 10) + "/jobs?per_page=100"
	if err := g.get(ctx, path, &result); err != nil {
		return nil, err
	}
	return result.Jobs, nil
}
