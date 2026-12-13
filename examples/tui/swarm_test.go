package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
)

// TestSwarm checks the actual subscriber deliveries and source work across a complete show.
func TestSwarm(t *testing.T) {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	s := newSwarm(client)
	for _, tc := range []struct {
		// action selects one transition in the same live session.
		action action
		// shape identifies the plan every subscriber must retain.
		shape formation
		// loads includes failed and detached refreshes.
		loads uint64
		// offline requires stale data plus a source error on every handle.
		offline bool
		// discards counts late responses superseded by Set.
		discards int
	}{
		{action: connect, shape: saturn, loads: 1},
		{action: push, shape: helix, loads: 1},
		{action: toggle, shape: helix, loads: 2, offline: true},
		{action: toggle, shape: helix, loads: 3},
		{action: race, shape: heart, loads: 4, discards: 1},
		{action: race, shape: vortex, loads: 5, discards: 2},
		{action: push, shape: saturn, loads: 5, discards: 2},
	} {
		got, err := s.step(t.Context(), tc.action)
		if err != nil {
			t.Fatal(err)
		}
		if got.synced != 10_000 || got.merged != 9_999 || got.loads != tc.loads {
			t.Fatalf("unexpected fan-out: %+v", got)
		}
		if got.shape != tc.shape || got.offline != tc.offline || got.discards != tc.discards {
			t.Fatalf("unexpected formation: %+v", got)
		}
		for i, light := range s.lights {
			state := light.Snapshot()
			if !state.HasData || state.Data != tc.shape || state.Stale != tc.offline ||
				(state.Err != nil) != tc.offline {
				t.Fatalf("light %d: %+v", i, state)
			}
		}
	}
}

// TestCanceledShow ensures a canceled command cannot start a new load.
func TestCanceledShow(t *testing.T) {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := newSwarm(client).step(ctx, connect)
	if !errors.Is(err, context.Canceled) || client.Stats().Loads != 0 {
		t.Fatalf("canceled startup returned %v, stats %+v", err, client.Stats())
	}
}
