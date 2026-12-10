package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Waterkyuu/soroi"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// pageCount is the number of pages in the sample directory.
	pageCount = 3
	// pageSize keeps the table and the loading skeleton at the same height.
	pageSize = 4
	// sourceDelay gives viewers time to see the skeleton on a cache miss.
	sourceDelay = 1700 * time.Millisecond
)

// project is one immutable row returned by the sample data source.
type project struct {
	// id identifies the project across directory pages.
	id int
	// name is the project's display name.
	name string
	// team owns the project.
	team string
	// status is the project's current stage.
	status string
}

// app owns the router and a cache that lives as long as the window.
type app struct {
	// router navigates between the home screen and the query examples.
	router *ui.Router
	// client keeps query results available after their views are disposed.
	client *soroi.Client
	// fetchPage is called by soroi when a page needs data from the source.
	fetchPage func(context.Context, int) ([]project, error)
	// review holds the sample backend shared by the review queries.
	review *reviewSource
}

// main runs the native desktop example with a cancellable local data source.
func main() {
	a := newApp(func(ctx context.Context, page int) ([]project, error) {
		return demoProjects(ctx, page, sourceDelay)
	}, &reviewSource{wait: waitForReview})
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title:          "soroi · Project directory",
			Width:          860,
			Height:         538,
			UseContentSize: true,
			MinWidth:       680,
			MinHeight:      538,
			Content:        ui.View(a.view),
		})
		window.OnClosed(mygo.App.Quit)
		mygo.App.Focus()
	})
	err := mygo.App.Run()
	a.client.Close()
	if err != nil {
		log.Fatal(err)
	}
}

// newApp gives each window its own router and a ten-minute fresh cache.
func newApp(fetchPage func(context.Context, int) ([]project, error), review *reviewSource) *app {
	router := ui.NewRouter("/")
	router.Transition = ui.PageNone
	return &app{
		router:    router,
		client:    soroi.NewClient(soroi.Options{StaleTime: 10 * time.Minute}),
		fetchPage: fetchPage,
		review:    review,
	}
}

// demoProjects mimics a paginated remote source with a cancellable delay.
func demoProjects(ctx context.Context, page int, delay time.Duration) ([]project, error) {
	if page < 1 || page > pageCount {
		return nil, fmt.Errorf("page %d is outside 1–%d", page, pageCount)
	}
	if err := waitForSource(ctx, delay); err != nil {
		return nil, err
	}
	pages := [pageCount][pageSize]project{
		{
			{id: 101, name: "Atlas", team: "Platform", status: "Active"},
			{id: 102, name: "Beacon", team: "Design", status: "In review"},
			{id: 103, name: "Canopy", team: "Engineering", status: "Active"},
			{id: 104, name: "Drift", team: "Operations", status: "Planned"},
		},
		{
			{id: 105, name: "Harbor", team: "Platform", status: "In review"},
			{id: 106, name: "Juniper", team: "Design", status: "Active"},
			{id: 107, name: "Meridian", team: "Operations", status: "Planned"},
			{id: 108, name: "Orchard", team: "Engineering", status: "Active"},
		},
		{
			{id: 109, name: "Ridgeline", team: "Design", status: "Planned"},
			{id: 110, name: "Sable", team: "Engineering", status: "Active"},
			{id: 111, name: "Tandem", team: "Operations", status: "In review"},
			{id: 112, name: "Waypoint", team: "Platform", status: "Active"},
		},
	}
	return pages[page-1][:], nil
}

// waitForSource simulates request latency while allowing the client to cancel the load.
func waitForSource(ctx context.Context, delay time.Duration) error {
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
	}
	return ctx.Err()
}
