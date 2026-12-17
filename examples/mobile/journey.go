package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"github.com/Waterkyuu/soroi"
)

// train identifies a departure by its minute of the day on the sample route.
type train struct {
	// depart is the local departure time at Fujisawa in minutes after midnight.
	depart int
}

// at formats a stop time relative to departure from Fujisawa.
func (t train) at(minutes int) string {
	m := t.depart + minutes
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

// page contains a slice of the timetable and the next server cursor.
type page struct {
	// trains are ordered by departure time.
	trains []train
	// next is zero for the last page.
	next int
}

// timetable provides three local pages without requiring a transit API or account.
func timetable(delay time.Duration) func(context.Context, int) (page, error) {
	return func(ctx context.Context, cursor int) (page, error) {
		if err := wait(ctx, delay); err != nil {
			return page{}, err
		}
		// pageSize is the fixed number of departures per request.
		const pageSize = 5
		// total is the number of trains in the sample timetable.
		const total = 3 * pageSize
		if cursor < 0 || cursor >= total || cursor%pageSize != 0 {
			return page{}, errors.New("invalid timetable cursor")
		}
		rows := make([]train, pageSize)
		for i := range rows {
			rows[i] = train{depart: 8*60 + (cursor+i)*12}
		}
		next := cursor + len(rows)
		if next >= total {
			next = 0
		}
		return page{trains: rows, next: next}, nil
	}
}

// bookmark describes the user's requested state for one departure.
type bookmark struct {
	// train is the departure to add or remove.
	train train
	// saved is the new absolute state, so a repeated request is idempotent.
	saved bool
}

// saveTrain simulates a successful write without persisting passenger data.
func saveTrain(delay time.Duration) soroi.Mutator[bookmark, bool] {
	return func(ctx context.Context, change bookmark) (bool, error) {
		return change.saved, wait(ctx, delay)
	}
}

// wait models cancelable service latency. Tests pass zero to run immediately.
func wait(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// journey holds the route subscription and the UI state shared by the two screens.
type journey struct {
	// client owns both the timetable and the confirmed bookmarks for this session.
	client *soroi.Client
	// query keeps the loaded pages available while details are open.
	query *soroi.InfiniteQueryHandle[page, int]
	// write commits one bookmark change at a time.
	write *soroi.MutationHandle[bookmark, bool]
	// pending previews a change without altering the last confirmed value.
	pending *bookmark
	// saveErr describes a failed write until the next interaction.
	saveErr error
	// selected is nil on the timetable screen.
	selected *train
	// onlySaved filters loaded departures without replacing the query.
	onlySaved bool
	// scroll owns the current list viewport.
	scroll *container.Scroll
	// offset stores the full list's scroll position in design points.
	offset float32
	// render draws the current state on the UI thread.
	render func()
	// dispatch schedules completion of a write on the UI thread.
	dispatch func(func())
}

// newJourney binds the example to the supplied services without starting any writes.
func newJourney(load func(context.Context, int) (page, error), save soroi.Mutator[bookmark, bool]) *journey {
	client := soroi.NewClient(soroi.Options{StaleTime: 5 * time.Minute})
	list := soroi.InfiniteQuery(
		client,
		"enoden/fujisawa/kamakura/saturday",
		0,
		load,
		func(p soroi.PageContext[page, int]) (int, bool) {
			return p.LastPage.next, p.LastPage.next != 0
		},
	)
	write := soroi.Mutation(client, save, func(_ context.Context, saved bool, change bookmark) error {
		return soroi.Set(client, change.train, saved)
	})
	return &journey{client: client, query: list, write: write, dispatch: fyne.Do}
}

// saved applies the optimistic change on top of the confirmed cache in both views.
func (j *journey) saved(t train) bool {
	if j.pending != nil && j.pending.train == t {
		return j.pending.saved
	}
	saved, _ := soroi.Get[bool](j.client, t)
	return saved
}

// toggle immediately redraws the star. Removing the preview on failure reveals the old value.
func (j *journey) toggle(t train) {
	if j.pending != nil {
		return
	}
	change := bookmark{train: t, saved: !j.saved(t)}
	j.pending, j.saveErr = &change, nil
	j.render()
	go func() {
		result, err := j.write.Mutate(context.Background(), change)
		j.dispatch(func() {
			j.pending, j.saveErr = nil, errors.Join(err, result.SyncErr)
			j.render()
		})
	}()
}

// more waits off the UI thread. The query's updates include append failures and retained pages.
func (j *journey) more() {
	state := j.query.Snapshot()
	if state.Fetching || (!state.HasNextPage && state.HasData) {
		return
	}
	go func() {
		_, _ = j.query.FetchNextPage(context.Background())
	}()
}
