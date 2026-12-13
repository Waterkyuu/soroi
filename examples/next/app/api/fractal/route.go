package route

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/Waterkyuu/soroi"
)

// Next.js owns the Go process. Bind one client for its lifetime, across requests.
var serveFractal = newHandler(soroi.NewClient(soroi.Options{StaleTime: time.Minute}))

// GET serves a Julia set through the Next.js App Router.
func GET(w http.ResponseWriter, r *http.Request) {
	serveFractal(w, r)
}

// newHandler binds the PNG cache to the route and exposes cumulative client counters.
func newHandler(client *soroi.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		preset := r.URL.Query().Get("preset")
		c, ok := map[string]complex128{
			"spiral": -0.8 + 0.156i,
			"coral":  -0.4 + 0.6i,
			"lace":   -0.74543 + 0.11301i,
		}[preset]
		if !ok {
			http.Error(w, "expected preset=spiral, coral or lace", http.StatusBadRequest)
			return
		}

		data, err := soroi.Fetch(
			r.Context(),
			client,
			preset,
			func(ctx context.Context) ([]byte, error) {
				return render(ctx, c)
			},
		)
		if err != nil {
			if r.Context().Err() == nil {
				http.Error(w, "render failed", http.StatusInternalServerError)
			}
			return
		}

		stats := client.Stats()
		w.Header().Set("X-Soroi-Loads", strconv.FormatUint(stats.Loads, 10))
		w.Header().Set("X-Soroi-Hits", strconv.FormatUint(stats.CacheHits, 10))
		w.Header().Set("X-Soroi-Merged", strconv.FormatUint(stats.MergedRequests, 10))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(data) // #nosec G705 -- Only PNG bytes from the fixed presets reach the response.
	}
}
