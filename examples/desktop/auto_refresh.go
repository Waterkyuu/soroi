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

	pageHeading("Automatic refresh", "Save a review to refresh both queries with the same tag.")
	ui.Row().Style(horizontal, panel, style.Padding(20, 24)).Children(func() {
		ui.Image(refreshArt).Style(style.Size(80, 52), style.TextColor(purple))
		ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
			ui.Text("Northstar review").Style(feature)
			ui.Text("Shared tag: " + reviewTag).Style(caption)
		})
		ui.Button(func() string {
			if detailState.Get().Data {
				return "Reopen review"
			}
			return "Approve project"
		}).Style(primary, style.Width(180)).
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
	ui.Row().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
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
		refreshCard(
			"Review summary",
			reviewSummaryKey,
			"Projects awaiting approval",
			summaryState,
			strconv.Itoa,
		)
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
	ui.Column().Style(card, style.Height(224)).Children(func() {
		ui.Text(heading).Style(feature)
		ui.Text(key).Style(caption)
		ui.Box().Style(style.Grow(1))
		ui.Text(label).Style(caption)
		ui.Show(func() bool { return state.Get().HasData }, func() {
			ui.Text(func() string { return value(state.Get().Data) }).Style(title)
		}, func() {
			ui.Box().Style(style.Size(120, 44), style.Radius(6), style.Background(line))
		})
		ui.Dynamic(func() {
			snapshot := state.Get()
			switch {
			case snapshot.Fetching && snapshot.HasData:
				ui.Text("Refreshing").Style(info)
			case snapshot.Fetching:
				ui.Text("Loading").Style(info)
			case snapshot.Err != nil:
				ui.Text("Load failed").Style(badge, style.Background(line))
			default:
				ui.Text("Up to date").Style(success)
			}
		})
	})
}
