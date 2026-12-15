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
	ui.Row().Style(horizontal).Children(func() {
		pageHeading("Request merging", "Shared key: "+mergedProjectKey)
		ui.Button("Run again").Style(primary).OnClick(func() {
			run.Set(run.Peek() + 1)
		})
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
	metric := style.Of(body, style.FontWeight(style.Semibold))
	ui.Row().Style(
		panel,
		horizontal,
		style.Justify(style.SpaceBetween),
		style.Padding(24),
	).Children(func() {
		ui.Textf("View requests: %d", len(handles)).Style(metric)
		ui.Icon(arrowRight).Style(style.Size(20), style.TextColor(purple))
		ui.Textf("Merged requests: %d", stats.MergedRequests).Style(metric)
		ui.Icon(arrowRight).Style(style.Size(20), style.TextColor(purple))
		ui.Textf("Source loads: %d", stats.Loads).Style(info, metric, style.AlignSelf(style.Center))
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		mergedProjectCard("Overview", observeQuery(handles[0]), func(rows []project) {
			for _, item := range rows {
				ui.Row().Style(horizontal, style.Gap(8)).Children(func() {
					ui.Text(item.name).Style(caption, style.TextColor(ink), style.Grow(1))
					projectStatus(item.status)
				})
			}
		})
		mergedProjectCard("Project picker", observeQuery(handles[1]), func(rows []project) {
			for index, item := range rows {
				ui.Row().Style(horizontal, style.Height(24)).Children(func() {
					ui.Textf("#%d", item.id).Style(small)
					ui.Text(item.name).Style(
						caption,
						style.When(index == 0, style.TextColor(purple), style.FontWeight(style.Semibold)),
					)
				})
			}
		})
		mergedProjectCard("Quick preview", observeQuery(handles[2]), func(rows []project) {
			if len(rows) == 0 {
				return
			}
			first := rows[0]
			ui.Text(first.name).Style(subheading)
			ui.Textf("#%d · %s", first.id, first.team).Style(caption)
			projectStatus(first.status)
		})
	})
}

// mergedProjectCard keeps the heading and count stable while each view waits for its own snapshot.
func mergedProjectCard(name string, state *ui.Signal[*soroi.Snapshot[[]project]], show func([]project)) {
	ui.Column().Style(card, style.Height(244)).Children(func() {
		ui.Text(name).Style(feature)
		ui.Dynamic(func() {
			snapshot := state.Get()
			if snapshot.Err != nil && !snapshot.HasData {
				ui.Text("Load failed").Style(caption)
				return
			}
			divider := style.Of(style.Height(1), style.Width(style.Fill), style.Background(line))
			if snapshot.HasData {
				ui.Textf("%d projects", len(snapshot.Data)).Style(caption)
				ui.Box().Style(divider)
				show(snapshot.Data)
				return
			}
			ui.Text("Loading").Style(caption)
			ui.Box().Style(divider)
			for index := range pageSize {
				ui.Box().Style(style.Size(88+index%3*24, 12), style.MarginY(6), style.Radius(6), style.Background(line))
			}
		})
	})
}
