package main

import (
	"context"
	"errors"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/Waterkyuu/soroi"
)

// TestBookingFeed verifies that a failed station check cannot replace the issued pass.
func TestBookingFeed(t *testing.T) {
	load := demoFeed(0)
	ctx := context.Background()
	first, err := load(ctx)
	if err != nil || first.platform != "16" || len(first.code) == 0 {
		t.Fatalf("missing initial ticket: %v", err)
	}
	if _, err := load(ctx); err == nil {
		t.Fatal("expected a failed platform check")
	}
	next, err := load(ctx)
	if err != nil || next.platform != "18" || next.reference != first.reference {
		t.Fatalf("unexpected replacement: %v", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := load(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled check returned %v", err)
	}
}

// TestTicketJourney drives the real Fyne actions through a failed refresh and a platform change.
func TestTicketJourney(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	trip := newJourney(demoFeed(0))
	defer trip.client.Close()
	window := app.NewWindow("Ticket")
	trip.render = func() { window.SetContent(trip.screen()) }
	trip.render()
	window.Show()
	defer window.Close()
	settle := func() soroi.Snapshot[booking] {
		t.Helper()
		for state := range trip.query.Updates() {
			if !state.Fetching {
				trip.render()
				return state
			}
		}
		t.Fatal("subscription ended before the check completed")
		return soroi.Snapshot[booking]{}
	}
	first := settle()
	if !first.HasData || first.Data.platform != "16" || trip.action.label != "Show ticket" {
		t.Fatal("expected a confirmed trip")
	}
	test.Tap(trip.action)
	offline := settle()
	if !trip.ticket || offline.Err == nil || !offline.HasData || offline.Data.platform != "16" {
		t.Fatal("ticket was lost during the outage")
	}
	if trip.action.label != "Retry connection" {
		t.Fatal("the rider cannot retry the failed platform check")
	}
	if len(offline.Data.code) == 0 || !offline.UpdatedAt.Equal(first.UpdatedAt) {
		t.Fatal("the saved ticket changed during the outage")
	}
	test.Tap(trip.action)
	updated := settle()
	if updated.Err != nil || updated.Data.platform != "18" || trip.action.label != "Back to trip" {
		t.Fatal("recovery did not publish the platform change")
	}
	test.Tap(trip.action)
	if trip.ticket || trip.query.Snapshot().Data.platform != "18" || trip.client.Stats().Loads != 3 {
		t.Fatal("returning to the trip should reuse the new platform without reloading")
	}
}

// TestMissingTicket requires a successful load before the UI can offer a boarding pass.
func TestMissingTicket(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	trip := newJourney(func(context.Context) (booking, error) {
		return booking{}, errors.New("unreachable")
	})
	defer trip.client.Close()
	for state := range trip.query.Updates() {
		if state.Fetching {
			continue
		}
		trip.screen()
		if state.HasData || trip.action.label != "Try again" {
			t.Fatal("a cold failure must not offer a ticket")
		}
		return
	}
	t.Fatal("missing failure notification")
}
