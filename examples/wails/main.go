package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// assets contains the webview bundle built by pnpm.
//
//go:embed all:frontend/dist
var assets embed.FS

// main reports startup failures after releasing the sample repository.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run creates one disposable working tree and one shared Go service.
func run() (err error) {
	dir, err := os.MkdirTemp("", "soroi-git-*")
	if err != nil {
		return err
	}
	backend := newBackend(git)
	cleanup := sync.OnceValue(func() error { backend.close(); return os.RemoveAll(dir) })
	defer func() { err = errors.Join(err, cleanup()) }()
	repo, err := sample(context.Background(), dir)
	if err != nil {
		return fmt.Errorf("prepare local repository: %w", err)
	}
	service := &Git{backend: backend, windows: make(map[uint]*pane)}
	app := application.New(application.Options{
		Name:     "Soroi Git",
		Services: []application.Service{application.NewService(service)},
		Assets:   application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	service.app = app
	// The native macOS event loop can exit without returning to the caller.
	app.OnShutdown(func() {
		if err := cleanup(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	})
	service.open(repo, nil)
	return app.Run()
}
