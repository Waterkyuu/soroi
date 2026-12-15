// Command server replays a skateboard sale or serves the same stock API on localhost.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"sync"
	"time"
)

// main runs a finite demonstration unless a listening port is requested.
func main() {
	port := flag.Uint("port", 0, "serve the local API on this port (default runs the replay)")
	flag.Parse()
	if err := run(*port); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run keeps the unauthenticated example on loopback and owns the cache until shutdown.
func run(port uint) error {
	if port == 0 {
		return replay(context.Background(), os.Stdout)
	}
	s, err := newSale()
	if err != nil {
		return err
	}
	defer s.client.Close()
	server := &http.Server{
		Addr:              fmt.Sprintf("127.0.0.1:%d", port),
		Handler:           dashboard(s),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf(
		"Open the skateboard sale replay at http://%s/\nGET /stock/retro   POST /buy/retro   GET /stats   POST /graphql\n",
		server.Addr,
	)
	return server.ListenAndServe()
}

// page contains all presentation assets so the replay works offline.
//
//go:embed web
var page embed.FS

// dashboard isolates replay traffic from purchases made through the persistent API.
func dashboard(s *sale) http.Handler {
	mux := s.routes(readStock)
	mux.Handle("POST /graphql", s.graphQL())
	files, err := fs.Sub(page, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(files))
	var running sync.Mutex
	mux.HandleFunc("POST /replay", func(w http.ResponseWriter, r *http.Request) {
		if !running.TryLock() {
			http.Error(w, "Another replay is running. Try again.", http.StatusTooManyRequests)
			return
		}
		defer running.Unlock()
		report, err := measure(r.Context())
		if err != nil {
			http.Error(w, "The replay did not finish. Try again.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(report)
	})
	return mux
}
