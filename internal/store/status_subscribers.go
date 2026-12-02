package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type StatusSubscriber struct {
	ID    uuid.UUID
	Email string
}

type StatusAnnouncement struct {
	UpdateID   uuid.UUID
	IncidentID uuid.UUID
	PageSlug   string
	PageTitle  string
	Incident   string
	Status     string
	Message    string
	CreatedAt  time.Time
}

func (s *Store) CreateStatusSubscriber(ctx context.Context, projectID uuid.UUID, email, verificationHash, unsubscribeHash string, expiresAt time.Time) (bool, error) {
	var verified bool
	err := s.Pool.QueryRow(ctx, `
INSERT INTO status_subscribers(project_id,email,verification_token_hash,unsubscribe_token_hash,verification_expires_at)
VALUES($1,$2,$3,$4,$5)
ON CONFLICT(project_id,email) DO UPDATE SET
    verification_token_hash=CASE WHEN status_subscribers.verified_at IS NULL THEN EXCLUDED.verification_token_hash ELSE status_subscribers.verification_token_hash END,
    unsubscribe_token_hash=CASE WHEN status_subscribers.unsubscribe_token_hash='' THEN EXCLUDED.unsubscribe_token_hash ELSE status_subscribers.unsubscribe_token_hash END,
    verification_expires_at=CASE WHEN status_subscribers.verified_at IS NULL THEN EXCLUDED.verification_expires_at ELSE status_subscribers.verification_expires_at END
RETURNING verified_at IS NOT NULL`, projectID, email, verificationHash, unsubscribeHash, expiresAt).Scan(&verified)
	return verified, err
}

func (s *Store) VerifyStatusSubscriber(ctx context.Context, slug, verificationHash string) error {
	tag, err := s.Pool.Exec(ctx, `
UPDATE status_subscribers SET verified_at=now(),verification_token_hash='',verification_expires_at=NULL
WHERE verification_token_hash=$2 AND verification_expires_at > now()
  AND project_id=(SELECT project_id FROM status_pages WHERE slug=$1 AND enabled)`,
		slug, verificationHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UnsubscribeStatusSubscriber(ctx context.Context, slug, unsubscribeHash string) error {
	tag, err := s.Pool.Exec(ctx, `
DELETE FROM status_subscribers
WHERE unsubscribe_token_hash=$2
  AND project_id=(SELECT project_id FROM status_pages WHERE slug=$1 AND enabled)`,
		slug, unsubscribeHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListStatusSubscribers(ctx context.Context, projectID uuid.UUID) ([]StatusSubscriber, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT id,email FROM status_subscribers
WHERE project_id=$1 AND verified_at IS NOT NULL ORDER BY created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StatusSubscriber, 0)
	for rows.Next() {
		var subscriber StatusSubscriber
		if err := rows.Scan(&subscriber.ID, &subscriber.Email); err != nil {
			return nil, err
		}
		out = append(out, subscriber)
	}
	return out, rows.Err()
}

func (s *Store) StatusSubscriberDeliveryComplete(ctx context.Context, subscriberID, updateID uuid.UUID) (bool, error) {
	var complete bool
	err := s.Pool.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM status_subscriber_deliveries WHERE subscriber_id=$1 AND update_id=$2)`,
		subscriberID, updateID).Scan(&complete)
	return complete, err
}

func (s *Store) MarkStatusSubscriberDelivery(ctx context.Context, subscriberID, updateID uuid.UUID) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO status_subscriber_deliveries(subscriber_id,update_id)
VALUES($1,$2) ON CONFLICT DO NOTHING`, subscriberID, updateID)
	return err
}

func (s *Store) GetStatusAnnouncement(ctx context.Context, projectID, updateID uuid.UUID) (StatusAnnouncement, error) {
	var announcement StatusAnnouncement
	err := s.Pool.QueryRow(ctx, `
SELECT u.id,i.id,p.slug,p.title,i.title,u.status,u.message,u.created_at
FROM status_incident_updates u
JOIN status_incidents i ON i.id=u.incident_id
JOIN status_pages p ON p.project_id=i.project_id
WHERE p.project_id=$1 AND p.enabled AND u.id=$2`,
		projectID, updateID).
		Scan(&announcement.UpdateID, &announcement.IncidentID, &announcement.PageSlug, &announcement.PageTitle,
			&announcement.Incident, &announcement.Status, &announcement.Message, &announcement.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StatusAnnouncement{}, ErrNotFound
	}
	return announcement, err
}
