package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type RouteStateData struct {
	Last  map[string]time.Time
	First map[string]time.Time
	Acked map[string]time.Time
}

// UpdateRouteState serializes route evaluation per issue across worker
// processes and persists the resulting cooldown/escalation state atomically.
func (s *Store) UpdateRouteState(
	ctx context.Context,
	projectID, issueID uuid.UUID,
	update func(RouteStateData) (RouteStateData, error),
) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	lockKey := projectID.String() + ":" + issueID.String()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey); err != nil {
		return err
	}

	state := RouteStateData{
		Last:  map[string]time.Time{},
		First: map[string]time.Time{},
		Acked: map[string]time.Time{},
	}
	var last, first, acked []byte
	err = tx.QueryRow(ctx, `
SELECT last_fired, first_seen, acked
FROM notification_route_state WHERE project_id=$1 AND issue_id=$2 FOR UPDATE`,
		projectID, issueID).Scan(&last, &first, &acked)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(last, &state.Last); err != nil {
			return fmt.Errorf("decode route last_fired state: %w", err)
		}
		if err := json.Unmarshal(first, &state.First); err != nil {
			return fmt.Errorf("decode route first_seen state: %w", err)
		}
		if err := json.Unmarshal(acked, &state.Acked); err != nil {
			return fmt.Errorf("decode route acked state: %w", err)
		}
		if state.Last == nil {
			state.Last = map[string]time.Time{}
		}
		if state.First == nil {
			state.First = map[string]time.Time{}
		}
		if state.Acked == nil {
			state.Acked = map[string]time.Time{}
		}
	}

	state, err = update(state)
	if err != nil {
		return err
	}
	last, err = json.Marshal(state.Last)
	if err != nil {
		return err
	}
	first, err = json.Marshal(state.First)
	if err != nil {
		return err
	}
	acked, err = json.Marshal(state.Acked)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO notification_route_state(project_id, issue_id, last_fired, first_seen, acked, updated_at)
VALUES($1,$2,$3,$4,$5,now())
ON CONFLICT(project_id, issue_id) DO UPDATE SET
    last_fired=EXCLUDED.last_fired,
    first_seen=EXCLUDED.first_seen,
    acked=EXCLUDED.acked,
    updated_at=now()`, projectID, issueID, last, first, acked); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
