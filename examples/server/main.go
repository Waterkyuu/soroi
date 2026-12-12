// Command server replays a sneaker sale or serves the same stock API on localhost.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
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
		Handler:           s.routes(readStock),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("Sneaker sale at http://%s\nGET /stock/retro   POST /buy/retro   GET /stats\n", server.Addr)
	return server.ListenAndServe()
}
