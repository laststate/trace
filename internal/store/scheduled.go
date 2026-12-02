package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// EnqueueScheduledJob inserts one job for a project and time slot. The unique
// schedule key makes scheduler ticks safe across replicas and process restarts.
func (s *Store) EnqueueScheduledJob(ctx context.Context, projectID uuid.UUID, task, scheduleKey string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
INSERT INTO worker_schedule_runs(project_id, task, schedule_key)
VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, projectID, task, scheduleKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO jobs(type,payload,status,available_at)
VALUES($1,$2,'ready',now())`, task, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ScheduledDeliveryComplete(ctx context.Context, projectID uuid.UUID, task, scheduleKey string, channelID uuid.UUID) (bool, error) {
	var complete bool
	err := s.Pool.QueryRow(ctx, `
SELECT EXISTS(
    SELECT 1 FROM scheduled_delivery_runs
    WHERE project_id=$1 AND task=$2 AND schedule_key=$3 AND channel_id=$4
)`, projectID, task, scheduleKey, channelID).Scan(&complete)
	return complete, err
}

func (s *Store) MarkScheduledDeliveryComplete(ctx context.Context, projectID uuid.UUID, task, scheduleKey string, channelID uuid.UUID) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO scheduled_delivery_runs(project_id,task,schedule_key,channel_id,delivered_at)
VALUES($1,$2,$3,$4,now()) ON CONFLICT DO NOTHING`, projectID, task, scheduleKey, channelID)
	return err
}

type DigestSnapshot struct {
	WindowStart    time.Time
	TopRegressions []string
	NewFatal       int
	TotalEvents    int
	FleetHealth    float64
}

func (s *Store) DigestSnapshot(ctx context.Context, projectID uuid.UUID, since, until time.Time, limit int) (DigestSnapshot, error) {
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	var result DigestSnapshot
	result.WindowStart = since
	err := s.Pool.QueryRow(ctx, `
SELECT COUNT(*), COUNT(*) FILTER (WHERE severity='fatal')
FROM events WHERE project_id=$1 AND received_at >= $2 AND received_at < $3`, projectID, since, until).
		Scan(&result.TotalEvents, &result.NewFatal)
	if err != nil {
		return DigestSnapshot{}, err
	}
	rows, err := s.Pool.Query(ctx, `
SELECT title FROM issues
WHERE project_id=$1 AND COALESCE(regression_count,0)>0 AND last_seen >= $2 AND last_seen < $3
ORDER BY regression_count DESC, last_seen DESC LIMIT $4`, projectID, since, until, limit)
	if err != nil {
		return DigestSnapshot{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return DigestSnapshot{}, err
		}
		result.TopRegressions = append(result.TopRegressions, title)
	}
	if err := rows.Err(); err != nil {
		return DigestSnapshot{}, err
	}
	err = s.Pool.QueryRow(ctx, `
SELECT COALESCE(
    100.0 * COUNT(*) FILTER (WHERE status NOT IN ('fatal','error')) / NULLIF(COUNT(*),0),
    0
)
FROM devices WHERE project_id=$1`, projectID).Scan(&result.FleetHealth)
	if err != nil {
		return DigestSnapshot{}, err
	}
	return result, nil
}
