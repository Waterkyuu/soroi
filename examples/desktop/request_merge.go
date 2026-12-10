package main

import (
	"context"

	"github.com/Waterkyuu/soroi"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// mergedViewCount is the number of views issuing independent requests per run.
	mergedViewCount = 3
	// mergedProjectKey is the common key the views use to read the first directory page.
	mergedProjectKey = "projects/page/1"
)

// startMergedQueries gives each view its own handle to the same in-flight load.
func startMergedQueries(
	client *soroi.Client,
	load soroi.Fetcher[[]project],
) [mergedViewCount]*soroi.QueryHandle[[]project] {
	ready := make(chan struct{})
	fetch := func(ctx context.Context) ([]project, error) {
		select {
		case <-ready:
			return load(ctx)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	// Register all views before the sample source responds, even if it is instantaneous.
	var handles [mergedViewCount]*soroi.QueryHandle[[]project]
	for index := range handles {
		handles[index] = soroi.Query(client, mergedProjectKey, fetch)
	}
	close(ready)
	return handles
}

// requestMerging opens the demonstration and lets the user repeat it with a fresh cache.
func (a *app) requestMerging() {
	run := ui.NewSignal(1)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
			ui.Text("Request merging").Style(title)
			ui.Text("Shared key: " + mergedProjectKey).Style(small)
		})
		ui.Button("Run again").Style(style.Background(softBlue), style.TextColor(blueInk)).OnClick(func() {
			run.Set(run.Peek() + 1)
		})
		ui.Button("Back to home").OnClick(a.router.Back)
	})
	ui.DynamicOn(run.Get, func(int) { a.mergedRun() })
}

// mergedRun shares one client among the views and releases it on repeat or navigation.
func (a *app) mergedRun() {
	client := soroi.NewClient(soroi.Options{})
	ui.OnCleanup(client.Close)
	handles := startMergedQueries(client, func(ctx context.Context) ([]project, error) {
		return a.fetchPage(ctx, 1)
	})
	stats := client.Stats()
	metric := style.Of(style.FontSize(15), style.FontWeight(style.Semibold), style.TextColor(ink))
	ui.Row().Style(panel, style.Width(style.Fill), style.Padding(16, 20), style.Align(style.Center),
		style.Justify(style.SpaceBetween)).Children(func() {
		ui.Textf("View requests: %d", len(handles)).Style(metric)
		ui.Textf("Merged requests: %d", stats.MergedRequests).Style(metric)
		ui.Textf("Source loads: %d", stats.Loads).Style(metric, style.Background(softBlue), style.TextColor(blueInk),
			style.Radius(7), style.Padding(7, 10))
	})
	names := [mergedViewCount]string{"Overview", "Project picker", "Quick preview"}
	ui.Row().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
		for index, handle := range handles {
			mergedProjectCard(names[index], observeQuery(handle))
		}
	})
}

// mergedProjectCard renders one view's independently observed loading state and shared result.
func mergedProjectCard(name string, state *ui.Signal[*soroi.Snapshot[[]project]]) {
	ui.Column().
		Style(panel, style.Grow(1), style.Width(0), style.Height(198), style.Padding(20), style.Gap(9)).
		Children(func() {
			ui.Text(name).Style(style.FontSize(19), style.FontWeight(style.Semibold), style.TextColor(ink))
			ui.Box().Style(style.Grow(1))
			ui.Dynamic(func() {
				snapshot := state.Get()
				switch {
				case snapshot.HasData:
					if len(snapshot.Data) > 0 {
						ui.Text(snapshot.Data[0].name).Style(title, style.FontSize(26))
					}
					ui.Textf("%d projects", len(snapshot.Data)).Style(small)
				case snapshot.Err != nil:
					ui.Text("Load failed").Style(small)
				default:
					ui.Box().Style(style.Width(108), style.Height(30), style.Radius(6), style.Background(line))
					ui.Text("Loading").Style(small)
				}
			})
		})
}
