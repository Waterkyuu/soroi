package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"

	"github.com/Waterkyuu/soroi"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Disk exposes folder IDs to the webview and keeps filesystem paths in Go.
type Disk struct {
	// app owns dialogs, windows and cross-window notifications.
	app *application.App
	// backend is shared across all windows.
	backend *inspector
	// mu protects folder registration and per-window handle replacement.
	mu sync.Mutex
	// folders starts with two samples and grows only through native directory selection.
	folders []string
	// watches holds one current query group per open window.
	watches map[uint]*soroi.QueriesHandle[view]
}

// open initializes a window with the same folder ID as its source.
func (d *Disk) open(id int) {
	d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Disk Inspector", URL: fmt.Sprintf("/?folder=%d", id),
		Width: 1120, Height: 760, MinWidth: 900, MinHeight: 660,
		BackgroundColour: application.NewRGB(19, 22, 29),
	})
}

// release stops forwarding updates when the native window closes.
func (d *Disk) release(id uint) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if group := d.watches[id]; group != nil {
		group.Close()
	}
	delete(d.watches, id)
}

// folder resolves a registered directory without accepting arbitrary webview paths.
func (d *Disk) folder(id int) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id < 0 || id >= len(d.folders) {
		return "", errors.New("unknown folder")
	}
	return d.folders[id], nil
}

// Folders lists display names for the two samples and user-selected locations.
func (d *Disk) Folders() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	names := make([]string, len(d.folders))
	for i, folder := range d.folders {
		names[i] = filepath.Base(folder)
	}
	return names
}

// Choose opens the native directory picker. Cancellation leaves the current selection intact.
func (d *Disk) Choose() (int, error) {
	path, err := d.app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).PromptForSingleSelection()
	if path == "" || err != nil {
		return -1, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if i := slices.Index(d.folders, path); i >= 0 {
		return i, nil
	}
	d.folders = append(d.folders, path)
	return len(d.folders) - 1, nil
}

// NewWindow starts another independent view backed by the same query cache.
func (d *Disk) NewWindow(id int) error {
	if _, err := d.folder(id); err != nil {
		return err
	}
	d.open(id)
	return nil
}

// Watch replaces the caller's group and routes snapshots to its new listener.
func (d *Disk) Watch(ctx context.Context, id int, token string) error {
	folder, err := d.folder(id)
	if err != nil {
		return err
	}
	window, ok := ctx.Value(application.WindowKey).(application.Window)
	if !ok {
		return errors.New("missing window")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	old, open := d.watches[window.ID()]
	if !open {
		return errors.New("window closed")
	}
	if old != nil {
		old.Close()
	}
	group := d.backend.watch(folder)
	d.watches[window.ID()] = group
	go func() {
		var sequence uint64
		for state := range group.Updates() {
			sequence++
			d.app.Event.Emit("report:"+token, state, sequence)
		}
	}()
	return nil
}

// Refresh requests one post-invalidation scan for the active folder.
func (d *Disk) Refresh(ctx context.Context, id int) error {
	path, err := d.folder(id)
	if err != nil {
		return err
	}
	_, err = d.backend.client.InvalidateAndWait(ctx, path)
	return err
}

// Generate reports a successful write separately from a failed refresh.
func (d *Disk) Generate(ctx context.Context, id int) (string, error) {
	path, err := d.folder(id)
	if err != nil {
		return "", err
	}
	result, err := d.backend.generate.Mutate(ctx, path)
	if err != nil {
		return "", err
	}
	if result.SyncErr != nil {
		return "File created. Refresh failed. Retry the scan.", nil
	}
	return "Added 100 MB to Studio", nil
}

// Simulate toggles the shared failure and refreshes observed folders in every window.
func (d *Disk) Simulate(enabled bool) error {
	d.backend.fail.Store(enabled)
	d.app.Event.Emit("simulation", enabled)
	return d.backend.client.Invalidate(soroi.QueryFilter{}, soroi.InvalidateOptions{RefetchAfterLoad: true})
}

// Simulating initializes a newly opened window's failure switch.
func (d *Disk) Simulating() bool { return d.backend.fail.Load() }

// trace keeps diagnostics independent of the report update stream.
func (d *Disk) trace(events <-chan soroi.Event) {
	for e := range events {
		if e.Kind == soroi.EventClientClosed {
			return
		}
		stats := d.backend.client.Stats()

		label := e.Kind.String()
		if e.Kind == soroi.EventLoadFinished {
			label = "success"
			if e.Err != nil {
				label = "failed"
			}
		}
		d.app.Event.Emit("trace", map[string]any{
			"seq": e.Sequence, "time": e.Time.Format("15:04:05"), "kind": label,
			"key": filepath.Base(fmt.Sprint(e.Key)), "ms": float64(e.Duration.Microseconds()) / 1000,
			"hits": stats.CacheHits, "merged": stats.MergedRequests, "retries": stats.Retries,
			"reads": stats.CacheHits + stats.CacheMisses, "scans": d.backend.scans.Load(),
		})
	}
}
