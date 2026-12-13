package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Waterkyuu/soroi"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// assets holds the production webview bundle built by pnpm.
//
//go:embed all:frontend/dist
var assets embed.FS

// main reports startup failures after the demo directory has been cleaned up.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run owns the private samples, the shared query client and the native event loop.
func run() (err error) {
	root, err := os.MkdirTemp("", "soroi-disk-*")
	if err != nil {
		return err
	}
	cleanup := sync.OnceValue(func() error { return os.RemoveAll(root) })
	defer func() { err = errors.Join(err, cleanup()) }()
	if err := seed(root); err != nil {
		return fmt.Errorf("create demo files: %w", err)
	}
	studio := filepath.Join(root, "Studio")
	backend := newInspector(studio, scan, 700*time.Millisecond)
	defer backend.close()
	stream, err := backend.client.SubscribeEvents(soroi.EventOptions{})
	if err != nil {
		return err
	}
	defer stream.Close()
	disk := &Disk{
		backend: backend,
		folders: []string{studio, filepath.Join(root, "Archive")},
		watches: make(map[uint]*soroi.QueriesHandle[view]),
	}
	app := application.New(application.Options{
		Name:     "Disk Inspector",
		Services: []application.Service{application.NewService(disk)},
		Assets:   application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	// macOS may terminate inside the native event loop before Run returns.
	app.OnShutdown(func() {
		backend.close()
		if err := cleanup(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	})
	disk.app = app
	app.Window.OnCreate(func(w application.Window) {
		w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
			w.Focus()
		})
		disk.mu.Lock()
		disk.watches[w.ID()] = nil
		disk.mu.Unlock()
		w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			disk.release(w.ID())
		})
	})
	go disk.trace(stream.Events())
	disk.open(0)
	return app.Run()
}
