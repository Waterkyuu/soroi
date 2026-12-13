package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/Waterkyuu/soroi"
)

// subscribers holds one independent score subscription per viewer.
type subscribers []*soroi.QueryHandle[score]

// receive consumes the completed update for each viewer before the next event.
func (audience subscribers) receive(ctx context.Context, wantErr error) error {
	for i, viewer := range audience {
		state, err := nextScore(ctx, viewer)
		if err != nil {
			return err
		}
		valid := state.HasData && state.Data.Match == i%matches+1
		expected := errors.Is(state.Err, wantErr) && state.Stale == (wantErr != nil)
		if !valid || !expected {
			return fmt.Errorf("unexpected score for viewer %d: %+v", i+1, state)
		}
	}
	return nil
}

// nextScore skips transient fetching notifications and keeps refresh errors in the snapshot.
func nextScore(ctx context.Context, viewer *soroi.QueryHandle[score]) (soroi.Snapshot[score], error) {
	for {
		select {
		case <-ctx.Done():
			return soroi.Snapshot[score]{}, ctx.Err()
		case state, ok := <-viewer.Updates():
			if !ok {
				return soroi.Snapshot[score]{}, soroi.ErrQueryClosed
			}
			if !state.Fetching {
				return state, nil
			}
		}
	}
}

// countGoal checks which update channels received the synchronous Set publication.
func (audience subscribers) countGoal(goal score) (int, error) {
	var updated int
	for i, viewer := range audience {
		select {
		case state := <-viewer.Updates():
			if i%matches+1 != goal.Match || state.Data != goal {
				return 0, fmt.Errorf("unexpected goal update for viewer %d: %+v", i+1, state)
			}
			updated++
		default:
			if i%matches+1 == goal.Match {
				return 0, fmt.Errorf("viewer %d missed the goal", i+1)
			}
		}
	}
	return updated, nil
}
