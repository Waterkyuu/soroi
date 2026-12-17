package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"github.com/Waterkyuu/soroi"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Git binds the calling Wails window to a repository selected on the native side.
type Git struct {
	// app owns the native directory picker and the window manager.
	app *application.App
	// backend shares query state between related windows.
	backend *backend
	// mu protects the window registry during calls and close events.
	mu sync.Mutex
	// windows maps a native ID to its repository and live subscription.
	windows map[uint]*pane
}

// pane owns a single workspace or history subscription until window close.
type pane struct {
	// window routes results to this webview only.
	window application.Window
	// repo is the trusted working tree root.
	repo string
	// history limits write operations to the workspace.
	history bool
	// group is installed by Watch after the frontend has registered listeners.
	group *soroi.QueriesHandle[snapshot]
}

// open starts a workspace or positions a companion history window beside its owner.
func (g *Git) open(repo string, owner application.Window) {
	options := application.WebviewWindowOptions{
		Title: "Changes — " + filepath.Base(repo), URL: "/", Width: 650, Height: 716, MinWidth: 530, MinHeight: 560,
		BackgroundColour: application.NewRGB(250, 250, 252),
	}
	if owner != nil {
		options.Title = "History — " + filepath.Base(repo)
		options.URL = "/?history=1"
		options.Width, options.MinWidth = 460, 400
		x, y := owner.Position()
		if screen, err := owner.GetScreen(); err == nil && screen != nil {
			area := screen.WorkArea
			x = max(area.X, min(x, area.X+area.Width-owner.Width()-options.Width-20))
			owner.SetPosition(x, y)
			options.InitialPosition = application.WindowXY
			options.X = min(x+owner.Width()+20, area.X+area.Width-options.Width)
			options.Y = y
		}
	}
	w := g.app.Window.NewWithOptions(options)
	g.mu.Lock()
	g.windows[w.ID()] = &pane{window: w, repo: repo, history: owner != nil}
	g.mu.Unlock()
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		g.mu.Lock()
		p := g.windows[w.ID()]
		delete(g.windows, w.ID())
		g.mu.Unlock()
		if p != nil && p.group != nil {
			p.group.Close()
		}
	})
}

// caller resolves the native window identity rather than accepting a path from JavaScript.
func (g *Git) caller(ctx context.Context) (*pane, error) {
	w, ok := ctx.Value(application.WindowKey).(application.Window)
	if !ok {
		return nil, errors.New("missing window")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	p := g.windows[w.ID()]
	if p == nil {
		return nil, errors.New("window closed")
	}
	copy := *p
	return &copy, nil
}

// Choose opens a separate workspace for a local repository selected by the user.
func (g *Git) Choose(ctx context.Context) error {
	path, err := g.app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).PromptForSingleSelection()
	if err != nil || path == "" {
		return err
	}
	root, err := rootPath(ctx, path)
	if err != nil {
		return err
	}
	if _, err = g.backend.readStatus(ctx, root); err != nil {
		return err
	}
	g.open(root, nil)
	return nil
}

// History opens another native window on the same working tree.
func (g *Git) History(ctx context.Context) error {
	p, err := g.caller(ctx)
	if err != nil {
		return err
	}
	g.open(p.repo, p.window)
	return nil
}

// Watch starts the subscription only after React is listening for snapshots.
func (g *Git) Watch(ctx context.Context, token string) (string, error) {
	p, err := g.caller(ctx)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	current := g.windows[p.window.ID()]
	if current == nil {
		return "", errors.New("window closed")
	}
	if current.group != nil {
		current.group.Close()
	}
	group := g.backend.watch(p.repo, p.history)
	current.group = group
	go func() {
		var seq uint64
		for state := range group.Updates() {
			seq++
			p.window.EmitEvent("git:"+token, state, seq)
		}
	}()
	return filepath.Base(p.repo), nil
}

// Refresh reloads observed queries after an external Git command.
func (g *Git) Refresh(ctx context.Context) error {
	p, err := g.caller(ctx)
	if err != nil {
		return err
	}
	_, err = g.backend.client.InvalidateAndWait(ctx, []any{p.repo + "/status", p.repo + "/index", p.repo + "/history"})
	return err
}

// Apply checks the displayed version and publishes only refresh receipts to sibling windows.
// The file list and commits always come from each window's own subscription.
func (g *Git) Apply(ctx context.Context, verb, path, message, version string) error {
	p, err := g.caller(ctx)
	if err != nil {
		return err
	}
	if p.history || p.group == nil {
		return errors.New("open the workspace to edit the index")
	}
	seen := p.group.Snapshot()
	if seen.Version != version {
		return errors.New("repository changed, refresh and review again")
	}
	op := operation{repo: p.repo, verb: verb, path: path, message: message, seen: seen}
	result, err := g.backend.write.Mutate(ctx, op)
	if err != nil {
		return err
	}
	notice := *result.Data
	if result.SyncErr != nil {
		notice.Warning = "Git succeeded. Refresh to retry the failed reads."
	}
	g.mu.Lock()
	targets := []application.Window{}
	for _, other := range g.windows {
		if other.repo == p.repo {
			targets = append(targets, other.window)
		}
	}
	g.mu.Unlock()
	for _, target := range targets {
		target.EmitEvent("refreshed", verb, notice)
	}
	return nil
}
