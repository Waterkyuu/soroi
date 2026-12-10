package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Waterkyuu/soroi"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	canvas   = style.LightDark(style.Hex("#F2F5FB"), style.Hex("#151B2A"))
	paper    = style.LightDark(style.Hex("#FFFFFF"), style.Hex("#20293C"))
	ink      = style.LightDark(style.Hex("#1D2841"), style.Hex("#EFF3FF"))
	muted    = style.LightDark(style.Hex("#50607D"), style.Hex("#BEC9E1"))
	line     = style.LightDark(style.Hex("#DFE6F3"), style.Hex("#384660"))
	softBlue = style.LightDark(style.Hex("#DEE8FF"), style.Hex("#2E477C"))
	blueInk  = style.LightDark(style.Hex("#244DA1"), style.Hex("#D1E0FF"))
	navy     = style.Hex("#223763")
	white    = style.Hex("#F1F5FF")

	panel = style.Of(style.Background(paper), style.BorderColor(line), style.BorderWidth(1), style.Radius(14))
	row   = style.Of(style.Width(style.Fill), style.Height(52), style.PaddingX(18), style.Align(style.Center))
	title = style.Of(style.FontSize(34), style.FontWeight(style.Bold), style.TextColor(ink))
	small = style.Of(style.FontSize(13), style.TextColor(muted))
)

// view mounts the shell and scopes active subscriptions to the visible example.
func (a *app) view() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(canvas)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(54), style.PaddingX(30), style.Align(style.Center),
			style.Background(navy), style.Gap(14)).Children(func() {
			ui.Text("soroi").Style(style.FontSize(23), style.FontWeight(style.Bold), style.TextColor(white))
			ui.Text("Desktop examples").Style(style.FontSize(13), style.TextColor(style.Hex("#C9D8F7")))
		})
		a.router.View(func(route *ui.Route) {
			route.Page().Style(style.Padding(24, 30), style.Gap(16))
			// MyGo retains history pages. Dispose the query scope whenever its route is hidden.
			switch {
			case route.Match("/projects"):
				route.Title("Projects")
				ui.Show(func() bool { return a.router.Path() == "/projects" }, a.projects)
			case route.Match("/auto-refresh"):
				route.Title("Automatic refresh")
				ui.Show(func() bool { return a.router.Path() == "/auto-refresh" }, a.autoRefresh)
			case route.Match("/request-merging"):
				route.Title("Request merging")
				ui.Show(func() bool { return a.router.Path() == "/request-merging" }, a.requestMerging)
			default:
				route.Title("Home")
				a.home()
			}
		})
	})
}

// home shows the entry point without opening a query or preloading data.
func (a *app) home() {
	ui.Column().Style(panel, style.Width(style.Fill), style.MarginTop(36), style.Padding(44), style.Gap(18),
		style.Align(style.Start)).Children(func() {
		ui.Text("Project directory").Style(title, style.FontSize(44))
		ui.Text("Explore pagination caching, automatic refresh, and request merging.").Style(small, style.FontSize(17))
		ui.Row().Style(style.MarginTop(10), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Button("Open projects").Style(style.Height(42), style.PaddingX(18),
				style.Background(style.Hex("#AFC7FF")), style.BorderWidth(0), style.TextColor(navy),
				style.Hover(style.Background(style.Hex("#CBDAFF")))).OnClick(func() { a.router.Push("/projects") })
			ui.Button("Open auto-refresh").Style(style.Height(42), style.PaddingX(18)).OnClick(func() {
				a.router.Push("/auto-refresh")
			})
			ui.Button("Open request merging").Style(style.Height(42), style.PaddingX(18)).OnClick(func() {
				a.router.Push("/request-merging")
			})
		})
	})
}

// projects resets pagination each time the directory route becomes visible.
func (a *app) projects() {
	page := ui.NewSignal(1)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
			ui.Text("Projects").Style(title)
			ui.Textf("%d projects", pageCount*pageSize).Style(small)
		})
		ui.Button("Back to home").OnClick(a.router.Back)
	})
	ui.DynamicOn(page.Get, func(number int) { a.projectPage(number) })
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Textf("Page %d of %d", page, pageCount).Style(small)
		ui.Box().Style(style.Grow(1))
		ui.Button("Previous").Disabled(func() bool { return page.Get() == 1 }).OnClick(func() {
			page.Set(page.Peek() - 1)
		})
		for number := 1; number <= pageCount; number++ {
			ui.Button(strconv.Itoa(number)).Style(style.Width(38), style.Height(34), style.Dynamic(func() style.Attr {
				if page.Get() == number {
					return style.Of(style.Background(softBlue), style.TextColor(blueInk), style.FontWeight(style.Bold))
				}
				return style.Background(paper)
			})).OnClick(func() { page.Set(number) })
		}
		ui.Button("Next").Disabled(func() bool { return page.Get() == pageCount }).OnClick(func() {
			page.Set(page.Peek() + 1)
		})
	})
}

// projectPage subscribes to one cache key and paints its initial snapshot in the same frame.
func (a *app) projectPage(page int) {
	key := fmt.Sprintf("projects/page/%d", page)
	before := a.client.Stats()
	handle := soroi.Query(a.client, key, func(ctx context.Context) ([]project, error) {
		return a.fetchPage(ctx, page)
	})
	after := a.client.Stats()
	state := observeQuery(handle)

	cached := after.CacheHits > before.CacheHits
	statusStyle := style.Of(style.Background(line), style.TextColor(ink))
	if cached {
		statusStyle = style.Of(style.Background(softBlue), style.TextColor(blueInk))
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Text(func() string {
			snapshot := state.Get()
			switch {
			case snapshot.Err != nil:
				return "Load failed"
			case snapshot.Fetching:
				return "Loading projects"
			case cached:
				return "soroi cache hit"
			default:
				return "Loaded from source"
			}
		}).Style(statusStyle, style.FontWeight(style.Semibold), style.FontSize(13),
			style.Padding(6, 11), style.Radius(8))
		ui.Box().Style(style.Grow(1))
		ui.Textf("Source requests: %d", after.Loads).Style(small)
	})
	ui.Column().Style(panel, style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
		ui.Row().Style(row, style.Height(38), style.Background(canvas)).Children(func() {
			ui.Text("Project").Style(small, style.Grow(1))
			ui.Text("Team").Style(small, style.Width(180))
			ui.Text("Status").Style(small, style.Width(105))
		})
		ui.Dynamic(func() {
			snapshot := state.Get()
			switch {
			case snapshot.HasData:
				for _, project := range snapshot.Data {
					projectRow(project)
				}
			case snapshot.Err != nil:
				ui.Text(snapshot.Err.Error()).Style(row, small)
			default:
				for index := range pageSize {
					skeletonRow(index)
				}
			}
		})
	})
}

// observeQuery renders the current snapshot immediately and posts updates until the view is disposed.
func observeQuery[V any](handle *soroi.QueryHandle[V]) *ui.Signal[*soroi.Snapshot[V]] {
	initial := handle.Snapshot()
	state := ui.NewSignal(&initial)
	view := ui.Current()
	active := true
	ui.OnCleanup(func() {
		active = false
		handle.Close()
	})
	go func() {
		for snapshot := range handle.Updates() {
			view.Post(func() {
				if active {
					state.Set(&snapshot)
				}
			})
		}
	}()
	return state
}

// projectRow lays out the project name, owning team, and status in table columns.
func projectRow(project project) {
	ui.Row().Style(row, style.BorderWidth(1, 0, 0), style.BorderColor(line)).Children(func() {
		ui.Row().Style(style.Grow(1), style.Align(style.Center), style.Gap(12)).Children(func() {
			ui.Textf("%d", project.id).Style(small, style.Background(canvas), style.Radius(6), style.Padding(4, 7))
			ui.Text(project.name).Style(style.TextColor(ink), style.FontSize(15), style.FontWeight(style.Semibold))
		})
		ui.Text(project.team).Style(small, style.Width(180))
		ui.Text(project.status).Style(small, style.Width(105))
	})
}

// skeletonRow uses the same row and column geometry as the loaded table.
func skeletonRow(index int) {
	bar := style.Of(style.Background(line), style.Height(11), style.Radius(5))
	ui.Row().Style(row, style.BorderWidth(1, 0, 0), style.BorderColor(line)).Children(func() {
		ui.Row().Style(style.Grow(1), style.Align(style.Center), style.Gap(12)).Children(func() {
			ui.Box().Style(bar, style.Width(34), style.Height(24))
			ui.Box().Style(bar, style.Width(84+index%3*17))
		})
		ui.Box().Style(style.Width(180)).Children(func() { ui.Box().Style(bar, style.Width(72)) })
		ui.Box().Style(style.Width(105)).Children(func() { ui.Box().Style(bar, style.Width(55)) })
	})
}
