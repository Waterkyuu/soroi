package main

import (
	"context"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// reviewDetailKey identifies the project's approval state.
	reviewDetailKey = "review/project/northstar"
	// reviewSummaryKey identifies the aggregate count of projects awaiting review.
	reviewSummaryKey = "review/pending-count"
	// reviewTag connects both projections to changes in the Northstar project.
	reviewTag = "project:northstar"
)

// reviewSource is the local backend for one project shared by the review queries.
type reviewSource struct {
	// approved is the saved approval state read by both background loaders.
	approved atomic.Bool
	// wait controls each query's simulated latency and allows tests to release reads independently.
	wait func(context.Context, string) error
}

// detail loads the project's current approval state.
func (s *reviewSource) detail(ctx context.Context) (bool, error) {
	if err := s.wait(ctx, reviewDetailKey); err != nil {
		return false, err
	}
	return s.approved.Load(), nil
}

// pending counts Northstar in the review queue until the project is approved.
func (s *reviewSource) pending(ctx context.Context) (int, error) {
	if err := s.wait(ctx, reviewSummaryKey); err != nil {
		return 0, err
	}
	if s.approved.Load() {
		return 0, nil
	}
	return 1, nil
}

// waitForReview gives the two projections different load times so their updates are visible.
func waitForReview(ctx context.Context, key string) error {
	delay := 900 * time.Millisecond
	if key == reviewSummaryKey {
		delay = 1750 * time.Millisecond
	}
	return waitForSource(ctx, delay)
}

// saveReview commits the change before invalidation schedules background refreshes.
func (a *app) saveReview(approved bool) error {
	a.review.approved.Store(approved)
	return a.client.Invalidate(soroi.QueryFilter{Tags: []string{reviewTag}})
}

// autoRefresh mounts two enabled subscriptions for different projections of the same project.
func (a *app) autoRefresh() {
	tags := []string{reviewTag}
	detail := soroi.Definition[bool]{Key: reviewDetailKey, Fetcher: a.review.detail, Tags: tags}.Query(a.client)
	summary := soroi.Definition[int]{Key: reviewSummaryKey, Fetcher: a.review.pending, Tags: tags}.Query(a.client)
	detailState := observeQuery(detail)
	summaryState := observeQuery(summary)
	message := ui.NewSignal("")

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
			ui.Text("Automatic refresh").Style(title)
			ui.Text("Save a project review to refresh both queries.").Style(small)
		})
		ui.Button("Back to home").OnClick(a.router.Back)
	})
	ui.Row().Style(panel, style.Width(style.Fill), style.Padding(16, 20), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
			ui.Text("Northstar review").
				Style(style.FontSize(16), style.FontWeight(style.Semibold), style.TextColor(ink))
			ui.Text("Shared tag: " + reviewTag).Style(small)
		})
		ui.Button(func() string {
			if detailState.Get().Data {
				return "Reopen review"
			}
			return "Approve project"
		}).Style(style.Height(38), style.Width(142), style.Background(softBlue), style.TextColor(blueInk)).
			Disabled(func() bool {
				details, totals := detailState.Get(), summaryState.Get()
				return !details.HasData || !totals.HasData || details.Fetching || totals.Fetching
			}).OnClick(func() {
			// Check live snapshots in case the update disabling the button is still queued.
			current := detail.Snapshot()
			if current.Fetching || summary.Snapshot().Fetching {
				return
			}
			message.Set("")
			if err := a.saveReview(!current.Data); err != nil {
				message.Set("Review saved. Could not invalidate queries: " + err.Error())
			}
		})
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
		refreshCard(
			"Project details",
			reviewDetailKey,
			"Northstar approval status",
			detailState,
			func(approved bool) string {
				if approved {
					return "Approved"
				}
				return "In review"
			},
		)
		refreshCard("Review summary", reviewSummaryKey, "Projects awaiting approval", summaryState, strconv.Itoa)
	})
	ui.Show(func() bool { return message.Get() != "" }, func() { ui.Text(message).Style(small) })
}

// refreshCard keeps the last result visible and adds a status while its own query reloads.
func refreshCard[V any](
	heading string,
	key string,
	label string,
	state *ui.Signal[*soroi.Snapshot[V]],
	value func(V) string,
) {
	ui.Column().
		Style(panel, style.Grow(1), style.Width(0), style.Height(216), style.Padding(20), style.Gap(8)).
		Children(func() {
			ui.Text(heading).Style(style.FontSize(19), style.FontWeight(style.Semibold), style.TextColor(ink))
			ui.Text(key).Style(small)
			ui.Box().Style(style.Grow(1))
			ui.Text(label).Style(small)
			ui.Show(func() bool { return state.Get().HasData }, func() {
				ui.Text(func() string { return value(state.Get().Data) }).Style(title, style.FontSize(30))
			}, func() {
				ui.Box().Style(style.Width(108), style.Height(37), style.Radius(6), style.Background(line))
			})
			ui.Text(func() string {
				snapshot := state.Get()
				switch {
				case snapshot.Fetching && snapshot.HasData:
					return "Refreshing"
				case snapshot.Fetching:
					return "Loading"
				case snapshot.Err != nil:
					return "Load failed"
				default:
					return "Up to date"
				}
			}).Style(style.AlignSelf(style.Start), style.FontSize(13), style.FontWeight(style.Semibold), style.Radius(7),
				style.Background(softBlue), style.TextColor(blueInk), style.Padding(5, 9))
		})
}
