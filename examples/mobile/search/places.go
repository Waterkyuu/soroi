package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// place includes the prefecture to distinguish towns with the same name.
type place struct {
	// Name is the localized destination name.
	Name string `json:"name"`
	// Region is the first administrative area in the geocoding response.
	Region string `json:"admin1"`
}

// lookup accepts a normalized term and obeys the lifetime of the query.
type lookup func(context.Context, string) ([]place, error)

// places searches Japanese destinations through the Open-Meteo geocoding endpoint.
func places(endpoint string) lookup {
	return func(ctx context.Context, term string) ([]place, error) {
		params := url.Values{"name": {term}, "countryCode": {"JP"}, "language": {"en"}, "count": {"10"}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
		if err != nil {
			return nil, fmt.Errorf("create place search: %w", err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("search places: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("search places: %s", resp.Status)
		}
		var response struct {
			// Results is omitted when there are no matches.
			Results []place `json:"results"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
			return nil, fmt.Errorf("decode places: %w", err)
		}
		return response.Results, nil
	}
}

// debounce delays only cache misses. Canceling the query also stops the wait.
func debounce(delay time.Duration, load lookup) lookup {
	return func(ctx context.Context, term string) ([]place, error) {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return load(ctx, term)
		}
	}
}
