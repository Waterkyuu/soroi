package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/Waterkyuu/soroi"
)

const (
	// lightCount gives each simulated light an independent subscription.
	lightCount = 10_000
	// showKey identifies the one formation broadcast to the entire swarm.
	showKey = "stage/main"
)

// formation selects a set of three-dimensional target positions.
type formation int

const (
	// saturn surrounds a globe with a tilted ring.
	saturn formation = iota
	// helix winds two strands around a horizontal axis.
	helix
	// heart pulses around a heart-shaped outline.
	heart
	// vortex winds the lights into a spiral galaxy.
	vortex
)

// action identifies a single change to the simulated show.
type action int

const (
	// connect subscribes all lights before the first response arrives.
	connect action = iota
	// push publishes the next formation without a read.
	push
	// toggle attempts a refresh after cutting or restoring the source.
	toggle
	// race lets a new push overtake an older refresh.
	race
)

// report is the immutable result of one command, delivered to Bubble Tea.
type report struct {
	// shape is the formation acknowledged by the lights.
	shape formation
	// synced counts verified subscription updates in this round.
	synced int
	// loads counts shared loads, including failed and superseded ones.
	loads uint64
	// merged counts subscribers joining in-flight work.
	merged uint64
	// offline indicates that every light retained data after a failed refresh.
	offline bool
	// discards counts observed late replies rejected after a push.
	discards int
	// note explains the last transition on screen and in the replay.
	note string
}

// swarm owns a single simulated feed. Only one Bubble Tea command uses it at a time.
type swarm struct {
	// client belongs to the application and closes all handles on exit.
	client *soroi.Client
	// lights receive separate updates for the same query key.
	lights []*soroi.QueryHandle[formation]
	// plan is the current authoritative formation at the source.
	plan formation
	// outage is the simulated refresh failure, or nil while online.
	outage error
	// discards accumulates confirmed result_discarded events across races.
	discards int
	// started signals that a loader has captured the old formation.
	started chan struct{}
	// release holds the response during startup and the controlled race.
	release chan struct{}
}

// newSwarm leaves subscription setup to the first asynchronous command.
func newSwarm(client *soroi.Client) *swarm {
	return &swarm{client: client, lights: make([]*soroi.QueryHandle[formation], lightCount)}
}

// load snapshots the plan before allowing a newer push to overtake its response.
func (s *swarm) load(ctx context.Context) (formation, error) {
	plan := s.plan
	if s.started != nil {
		close(s.started)
		// Simulate a backend that cannot retract an already prepared reply.
		<-s.release
		return plan, nil
	}
	return plan, errors.Join(s.outage, ctx.Err())
}

// step performs one action and checks delivery before reporting success to the UI.
func (s *swarm) step(ctx context.Context, a action) (report, error) {
	if err := ctx.Err(); err != nil {
		return report{}, err
	}
	var note string
	switch a {
	case connect:
		s.started, s.release = make(chan struct{}), make(chan struct{})
		for i := range s.lights {
			if err := ctx.Err(); err != nil {
				close(s.release)
				return report{}, err
			}
			s.lights[i] = soroi.Query(s.client, showKey, s.load)
		}
		close(s.release)
		note = "Cold start  /  10,000 lights shared one load"
	case push:
		if err := s.advance(); err != nil {
			return report{}, err
		}
		note = "Set  /  New formation, zero extra loads"
	case toggle:
		if s.outage == nil {
			s.outage = errors.New("feed offline")
			note = "Signal lost  /  All lights kept the last plan"
		} else {
			s.outage = nil
			note = "Reconnected  /  One refresh restored the swarm"
		}
		_, err := s.client.InvalidateAndWait(ctx, showKey)
		if err == nil && s.outage != nil {
			return report{}, errors.New("offline refresh unexpectedly succeeded")
		}
		if !errors.Is(err, s.outage) {
			return report{}, fmt.Errorf("refresh formation: %w", err)
		}
	case race:
		if err := s.overtake(ctx); err != nil {
			return report{}, err
		}
		note = "Late reply discarded  /  The newer push won"
	}

	stats := s.client.Stats()
	result := report{loads: stats.Loads, merged: stats.MergedRequests, note: note, discards: s.discards}
	for _, light := range s.lights {
		state, err := settled(ctx, light)
		if err != nil {
			return report{}, err
		}
		valid := state.HasData && state.Data == s.plan
		expected := errors.Is(state.Err, s.outage) && state.Stale == (s.outage != nil)
		if !valid || !expected {
			return report{}, fmt.Errorf("light %d out of sync: %+v", result.synced, state)
		}
		result.shape, result.offline = state.Data, state.Stale
		result.synced++
	}
	s.started = nil
	return result, nil
}

// settled skips intermediate fetching snapshots and keeps recoverable errors with their data.
func settled(ctx context.Context, light *soroi.QueryHandle[formation]) (soroi.Snapshot[formation], error) {
	for {
		select {
		case <-ctx.Done():
			return soroi.Snapshot[formation]{}, ctx.Err()
		case state, ok := <-light.Updates():
			if !ok {
				return state, soroi.ErrQueryClosed
			}
			if !state.Fetching {
				return state, nil
			}
		}
	}
}

// advance commits a new plan at the source before publishing it locally.
func (s *swarm) advance() error {
	s.plan = (s.plan + 1) % (vortex + 1)
	return soroi.Set(s.client, showKey, s.plan)
}

// overtake observes only this race, avoiding the burst of join events at startup.
func (s *swarm) overtake(ctx context.Context) error {
	events, err := s.client.SubscribeEvents(soroi.EventOptions{Key: showKey})
	if err != nil {
		return err
	}
	defer events.Close()
	s.started, s.release = make(chan struct{}), make(chan struct{})
	if err := s.client.Invalidate(showKey); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		close(s.release)
		return ctx.Err()
	case <-s.started:
	}
	err = s.advance()
	close(s.release)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case event, ok := <-events.Events():
			if !ok {
				return soroi.ErrClosed
			}
			if event.Kind == soroi.EventResultDiscarded && event.Reason == soroi.ReasonSet {
				s.discards++
				return nil
			}
		}
	}
}
