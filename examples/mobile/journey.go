package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"time"

	"github.com/Waterkyuu/soroi"
)

// bookingKey identifies one passenger's reservation across the trip and ticket screens.
const bookingKey = "booking/K7V2H9"

// sampleCode encodes only SOROI-DEMO:K7V2H9 and cannot be used for travel.
//
//go:embed pass.png
var sampleCode []byte

// booking is the last complete response for an issued rail pass.
type booking struct {
	// reference identifies the reservation at the gate.
	reference string
	// code is the immutable ticket image supplied by the booking service.
	code []byte
	// platform is the departure track known at the last successful check.
	platform string
	// previous is the superseded track when the service announces a change.
	previous string
}

// demoFeed replays one interruption at the station, followed by a platform reassignment.
// Only the single booking query calls this loader, serially.
func demoFeed(delay time.Duration) soroi.Fetcher[booking] {
	var checks int
	return func(ctx context.Context) (booking, error) {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return booking{}, ctx.Err()
		case <-timer.C:
		}
		if err := ctx.Err(); err != nil {
			return booking{}, err
		}

		checks++
		pass := booking{reference: "K7V2H9", code: sampleCode, platform: "16"}
		switch checks {
		case 1:
			return pass, nil
		case 2:
			return booking{}, errors.New("station connection unavailable")
		default:
			pass.previous, pass.platform = pass.platform, "18"
			return pass, nil
		}
	}
}

// journey owns one subscription for the lifetime of the passenger's trip.
type journey struct {
	// client retains the booking in memory until the app closes.
	client *soroi.Client
	// query delivers both the saved pass and the result of the latest check.
	query *soroi.QueryHandle[booking]
	// ticket selects the scannable pass instead of the trip overview.
	ticket bool
	// action opens the ticket, retries a failed check or returns to the trip.
	action *button
	// render updates the active screen on the Fyne event thread.
	render func()
}

// newJourney starts loading the reservation before the passenger needs the code.
func newJourney(load soroi.Fetcher[booking]) *journey {
	client := soroi.NewClient(soroi.Options{})
	j := &journey{client: client, query: soroi.Query(client, bookingKey, load)}
	j.action = newButton(j.advance)
	return j
}

// advance keeps the pass visible during revalidation and never reloads just to go back.
func (j *journey) advance() {
	state := j.query.Snapshot()
	if state.Fetching {
		return
	}
	if j.ticket && state.Err == nil {
		j.ticket = false
		j.render()
		return
	}
	j.ticket = state.HasData
	if err := j.client.Invalidate(bookingKey); err != nil {
		log.Printf("refresh booking: %v", err)
	}
	j.render()
}
