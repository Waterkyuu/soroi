package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/Waterkyuu/soroi"
)

// TestTimetable checks that every cursor continues where the previous page ended.
func TestTimetable(t *testing.T) {
	ctx := context.Background()
	load := timetable(0)
	first, err := load(ctx, 0)
	if err != nil || first.next == 0 {
		t.Fatalf("first page: %v", err)
	}
	next, err := load(ctx, first.next)
	if err != nil || first.trains[len(first.trains)-1].depart >= next.trains[0].depart {
		t.Fatalf("out of order departures: %v", err)
	}
	last, err := load(ctx, next.next)
	if err != nil || last.next != 0 || len(last.trains) != 5 {
		t.Fatalf("last page = %v, err = %v", last, err)
	}
	if _, err := load(ctx, 14); err == nil {
		t.Fatal("unexpected partial page cursor")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := load(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled page: %v", err)
	}
}

// settled waits for the latest page without relying on rendering or network timing.
func settled(t *testing.T, j *journey, pages int) soroi.InfiniteSnapshot[page, int] {
	t.Helper()
	for state := range j.query.Updates() {
		if !state.Fetching && (state.Err != nil || len(state.Data.Pages) >= pages) {
			return state
		}
	}
	t.Fatal("closed departure list")
	return soroi.InfiniteSnapshot[page, int]{}
}

// TestBrowseAndSave drives the list, detail page and saved filter through actual touch targets.
func TestBrowseAndSave(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	window := app.NewWindow("Kumo Rail")
	defer window.Close()
	window.SetPadded(false)
	window.Resize(fyne.NewSize(360, 720))
	var calls atomic.Int32
	load := timetable(0)
	j := newJourney(func(ctx context.Context, cursor int) (page, error) {
		calls.Add(1)
		return load(ctx, cursor)
	}, saveTrain(0))
	defer j.client.Close()
	done := make(chan func(), 1)
	j.dispatch = func(fn func()) { done <- fn }
	j.render = func() { j.show(window) }
	first := settled(t, j, 1)
	j.render()
	window.Show()
	// The navigation bar must stay light when the passenger opens a train.
	checkCanvas := func() {
		t.Helper()
		r, g, b, _ := window.Canvas().Capture().At(4, 4).RGBA()
		if r != 0xffff || g != 0xffff || b != 0xffff {
			t.Fatalf("expected a white navigation bar, got %04x %04x %04x", r, g, b)
		}
	}
	checkCanvas()
	j.scroll.ScrollToBottom()
	offset := j.scroll.Offset.Y
	if offset <= 0 {
		t.Fatal("first page should scroll")
	}
	second := settled(t, j, 2)
	j.render()
	if second.Err != nil || len(second.Data.Pages) != 2 || j.scroll.Offset.Y != offset {
		t.Fatalf(
			"append: %v, pages=%d, offset=%g, want %g",
			second.Err,
			len(second.Data.Pages),
			j.scroll.Offset.Y,
			offset,
		)
	}
	tap := func(x, y float32) { test.TapCanvas(window.Canvas(), fyne.NewPos(x, y)) }
	j.scroll.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DY: offset - 4*rowHeight}})
	offset = j.scroll.Offset.Y
	tap(140, 483)
	if j.selected == nil || *j.selected != second.Data.Pages[1].trains[0] {
		t.Fatal("missing departure detail")
	}
	checkCanvas()
	chosen := *j.selected
	tap(180, 645)
	if j.pending == nil || !j.saved(chosen) {
		t.Fatal("save should appear before confirmation")
	}
	tap(8, 42)
	if j.selected != nil || j.scroll.Offset.Y != offset {
		t.Fatal("lost the list position on return")
	}
	(<-done)()
	tap(256, 315)
	if !j.onlySaved || !j.saved(chosen) || j.saved(first.Data.Pages[0].trains[0]) {
		t.Fatal("saved filter should show only the chosen departure")
	}
	tap(310, 396)
	(<-done)()
	if j.saved(chosen) {
		t.Fatal("tapping the star should remove the saved departure")
	}
	tap(85, 315)
	if j.scroll.Offset.Y != offset || calls.Load() != 2 {
		t.Fatal("returning to all departures should reuse both pages and the scroll position")
	}
}

// TestSaveRollback ensures a rejected change restores the confirmed state even after leaving details.
func TestSaveRollback(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	j := newJourney(timetable(0), func(context.Context, bookmark) (bool, error) {
		return false, errors.New("write rejected")
	})
	defer j.client.Close()
	done := make(chan func(), 1)
	j.dispatch = func(fn func()) { done <- fn }
	j.render = func() {}
	item := settled(t, j, 1).Data.Pages[0].trains[0]
	j.toggle(item)
	if !j.saved(item) {
		t.Fatal("no optimistic save")
	}
	(<-done)()
	if j.saved(item) || j.pending != nil || j.saveErr == nil {
		t.Fatal("failed write should restore the previous state and surface the error")
	}
}

// TestSheetInsets checks that a wider preview keeps the same margins as the navigation bar.
func TestSheetInsets(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	for _, size := range []fyne.Size{fyne.NewSize(360, 720), fyne.NewSize(414, 680)} {
		s := &sheet{}
		s.block(parchment, 20, 0, 320, 44, 22)
		s.Layout(s.items, size)
		tab := s.items[0]
		left := tab.Position().X
		right := size.Width - left - tab.Size().Width
		if left != 20 || right != 20 {
			t.Errorf("size %v: got insets %g and %g, want 20 on both sides", size, left, right)
		}
	}
}
