package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Waterkyuu/soroi"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// view mounts the shell and scopes active subscriptions to the visible example.
func (a *app) view() {
	ui.Themed(desktopTheme()).Style(style.Size(style.Fill), style.Align(style.Center)).Children(func() {
		a.toolbar()
		a.router.View(func(route *ui.Route) {
			route.Page().Style(style.Align(style.Center), style.Justify(style.Center), style.Background(wash))
			ui.Column().Style(content, style.PaddingY(24), style.Gap(16)).Children(func() {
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
	})
}

// toolbar keeps navigation in the same place across all examples.
func (a *app) toolbar() {
	ui.Row().Style(horizontal, content, style.Height(64)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
			ui.Image(ribbon).Style(style.Size(32))
			ui.Text("soroi").Style(subheading, style.TextColor(purple))
		})
		ui.Box().Style(style.Size(1, 20), style.Background(line))
		ui.Text("Desktop examples").Style(caption, style.TextColor(ink), style.FontWeight(style.Medium))
		ui.Box().Style(style.Grow(1))
		ui.Show(func() bool { return a.router.Path() == "/" }, func() {
			ui.Row().Style(caption, style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(database).Style(style.Size(16))
				ui.Text("Local sample data")
			})
		}, func() {
			ui.ButtonBase().Label("Back to home").
				Style(secondary, style.Gap(8), style.Hover(style.Background(lavender))).
				OnClick(a.router.Back).Children(func() {
				ui.Icon(arrowLeft).Style(style.Size(16))
				ui.Text("Back to home")
			})
		})
	})
}

// home explains what each example demonstrates without preloading its data.
func (a *app) home() {
	ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text("Query playground").Style(
			title,
			style.FontSize(48),
			style.LineHeight(1.17),
			style.LetterSpacing(-1),
		)
		ui.Text("Explore how soroi loads, caches, and shares project data.").Style(body, style.TextColor(muted))
	})
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Width < 840 }
	ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.MarginTop(12)).Children(func() {
		for _, example := range []struct {
			path        string
			art         *ui.SVG
			name        string
			description string
			action      string
		}{
			{
				path: "/projects", art: pagesArt, name: "Project directory",
				description: "Revisit a page to see cached projects appear instantly.",
				action:      "Open projects",
			},
			{
				path: "/auto-refresh", art: refreshArt, name: "Automatic refresh",
				description: "Approve a project to refresh two related queries.",
				action:      "Open auto-refresh",
			},
			{
				path: "/request-merging", art: mergeArt, name: "Request merging",
				description: "Watch three views share a single source request.",
				action:      "Open request merging",
			},
		} {
			ui.ButtonBase().Label(example.action).Group().OnClick(func() { a.router.Push(example.path) }).Style(
				card,
				style.Direction(style.Vertical),
				style.Align(style.Stretch),
				style.Height(300),
				style.Cursor(style.CursorPointer),
				style.Hover(style.BorderColor(purple)),
				style.FocusVisible(style.BorderColor(purple)),
				style.When(compact, style.Padding(16)),
				style.Pressed(style.BorderColor(pressed)),
			).Children(func() {
				ui.Image(example.art).
					Style(style.Size(162, 104), style.AlignSelf(style.Center), style.TextColor(purple))
				ui.Text(example.name).Style(feature, style.MarginTop(8), style.When(compact, body))
				ui.Text(example.description).Style(caption)
				ui.Box().Style(style.Grow(1))
				ui.Row().Style(
					body,
					style.When(compact, small),
					style.Align(style.Center),
					style.Gap(8),
					style.FontWeight(style.Semibold),
					style.TextColor(purple),
					style.GroupHover(style.TextColor(hover)),
					style.GroupPressed(style.TextColor(pressed)),
				).Children(func() {
					ui.Text(example.action)
					ui.Icon(arrowRight).Style(style.Size(16))
				})
			})
		}
	})
}

// pageHeading keeps the current example and its explanation aligned with the working area.
func pageHeading(name, description string) {
	ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
		ui.Text(name).Style(title)
		ui.Text(description).Style(caption)
	})
}

// projects resets pagination each time the directory route becomes visible.
func (a *app) projects() {
	page := ui.NewSignal(1)
	ui.DynamicOn(page.Get, func(number int) { a.projectPage(number) })
	ui.Row().Style(horizontal, style.Gap(8)).Children(func() {
		ui.Textf("Page %d of %d", page, pageCount).Style(caption)
		ui.Box().Style(style.Grow(1))
		ui.Button("Previous").Style(secondary).Disabled(func() bool { return page.Get() == 1 }).OnClick(func() {
			page.Set(page.Peek() - 1)
		})
		for number := 1; number <= pageCount; number++ {
			current := func() bool { return page.Get() == number }
			ui.Button(strconv.Itoa(number)).Selected(current).Style(
				secondary,
				style.Width(36),
				style.When(
					current,
					primary,
					style.Height(36),
					style.PaddingX(0),
				),
			).OnClick(func() { page.Set(number) })
		}
		ui.Button("Next").Style(secondary).Disabled(func() bool { return page.Get() == pageCount }).OnClick(func() {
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
	ui.Row().Style(horizontal).Children(func() {
		pageHeading("Project directory", fmt.Sprintf("%d projects across %d pages", pageSize*pageCount, pageCount))
		ui.Column().Style(style.Align(style.End), style.Gap(4)).Children(func() {
			ui.Dynamic(func() {
				snapshot := state.Get()
				switch {
				case snapshot.Err != nil:
					ui.Text("Load failed").Style(badge, style.Background(line), style.AlignSelf(style.End))
				case snapshot.Fetching:
					ui.Text("Loading projects").Style(info, style.AlignSelf(style.End))
				case cached:
					ui.Text("soroi cache hit").Style(success, style.AlignSelf(style.End))
				default:
					ui.Text("Loaded from source").Style(info, style.AlignSelf(style.End))
				}
			})
			ui.Textf("Source requests: %d", after.Loads).Style(caption)
		})
	})
	ui.Column().Style(panel, style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
		ui.Row().Style(row, style.Height(44), style.FontWeight(style.Semibold)).Children(func() {
			ui.Text("Project").Style(caption, style.Grow(1))
			ui.Text("Team").Style(caption, style.Width(200))
			ui.Text("Status").Style(caption, style.Width(120))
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
			ui.Textf("#%d", project.id).Style(small, style.Width(40))
			ui.Text(project.name).Style(body, style.FontWeight(style.Semibold))
		})
		ui.Text(project.team).Style(caption, style.Width(200))
		ui.Column().Style(style.Width(120)).Children(func() { projectStatus(project.status) })
	})
}

// projectStatus gives each stage a distinct label independent of the query state.
func projectStatus(status string) {
	switch status {
	case "Active":
		ui.Text(status).Style(success)
	case "In review":
		ui.Text(status).Style(info)
	default:
		ui.Text(status).Style(badge, style.Background(wash), style.TextColor(muted))
	}
}

// skeletonRow uses the same row and column geometry as the loaded table.
func skeletonRow(index int) {
	bar := style.Of(style.Background(line), style.Height(12), style.Radius(6))
	ui.Row().Style(row, style.BorderWidth(1, 0, 0), style.BorderColor(line)).Children(func() {
		ui.Row().Style(style.Grow(1), style.Align(style.Center), style.Gap(12)).Children(func() {
			ui.Box().Style(bar, style.Width(40))
			ui.Box().Style(bar, style.Width(84+index%3*17))
		})
		ui.Box().Style(style.Width(200)).Children(func() { ui.Box().Style(bar, style.Width(72)) })
		ui.Box().Style(style.Width(120)).Children(func() { ui.Box().Style(bar, style.Width(64), style.Height(24)) })
	})
}
