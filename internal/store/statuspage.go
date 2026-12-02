package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var statusSlugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,61}[a-z0-9])?$`)

type StatusPageSettings struct {
	ProjectID uuid.UUID `json:"-"`
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Enabled   bool      `json:"enabled"`
	UpdatedAt time.Time `json:"updated_at"`
}

type StatusComponent struct {
	ID             uuid.UUID       `json:"id"`
	Name           string          `json:"name"`
	Group          string          `json:"group"`
	Status         string          `json:"status"`
	ManualOverride *string         `json:"-"`
	Thresholds     json.RawMessage `json:"-"`
	UpdatedAt      time.Time       `json:"updated_at"`
	Uptime         *float64        `json:"uptime,omitempty"`
}

type StatusIncidentUpdate struct {
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type StatusIncident struct {
	ID          uuid.UUID              `json:"id,omitempty"`
	ComponentID *uuid.UUID             `json:"-"`
	Severity    string                 `json:"severity"`
	Title       string                 `json:"title"`
	Status      string                 `json:"status"`
	StartedAt   time.Time              `json:"started_at"`
	ResolvedAt  *time.Time             `json:"resolved_at,omitempty"`
	Updates     []StatusIncidentUpdate `json:"updates"`
}

type PublicStatusProjection struct {
	Page        StatusPageSettings `json:"page"`
	Overall     string             `json:"status"`
	Components  []StatusComponent  `json:"components"`
	Incidents   []StatusIncident   `json:"incidents"`
	Generated   time.Time          `json:"generated_at"`
	UptimeBasis string             `json:"uptime_basis"`
}

func (s *Store) ConfigureStatusPage(ctx context.Context, projectID uuid.UUID, slug, title string, enabled bool) (StatusPageSettings, error) {
	slug = strings.TrimSpace(strings.ToLower(slug))
	title = strings.TrimSpace(title)
	if !statusSlugPattern.MatchString(slug) {
		return StatusPageSettings{}, fmt.Errorf("slug must contain 3-63 lowercase letters, digits, or hyphens")
	}
	if title == "" || len(title) > 120 {
		return StatusPageSettings{}, fmt.Errorf("title must contain 1-120 characters")
	}
	var page StatusPageSettings
	err := s.Pool.QueryRow(ctx, `
INSERT INTO status_pages(project_id,slug,title,enabled,updated_at)
VALUES($1,$2,$3,$4,now())
ON CONFLICT(project_id) DO UPDATE SET slug=EXCLUDED.slug,title=EXCLUDED.title,enabled=EXCLUDED.enabled,updated_at=now()
RETURNING project_id,slug,title,enabled,updated_at`, projectID, slug, title, enabled).
		Scan(&page.ProjectID, &page.Slug, &page.Title, &page.Enabled, &page.UpdatedAt)
	return page, err
}

func (s *Store) StatusPageBySlug(ctx context.Context, slug string) (StatusPageSettings, error) {
	var page StatusPageSettings
	err := s.Pool.QueryRow(ctx, `
SELECT project_id,slug,title,enabled,updated_at FROM status_pages
WHERE slug=$1 AND enabled`, slug).
		Scan(&page.ProjectID, &page.Slug, &page.Title, &page.Enabled, &page.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StatusPageSettings{}, ErrNotFound
	}
	return page, err
}

func (s *Store) StatusPageForProject(ctx context.Context, projectID uuid.UUID) (StatusPageSettings, error) {
	var page StatusPageSettings
	err := s.Pool.QueryRow(ctx, `
SELECT project_id,slug,title,enabled,updated_at FROM status_pages WHERE project_id=$1`, projectID).
		Scan(&page.ProjectID, &page.Slug, &page.Title, &page.Enabled, &page.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StatusPageSettings{}, ErrNotFound
	}
	return page, err
}

func (s *Store) UpsertStatusComponent(ctx context.Context, projectID uuid.UUID, name, group, status string, thresholds any) (StatusComponent, error) {
	name = strings.TrimSpace(name)
	group = strings.TrimSpace(group)
	if name == "" || len(name) > 100 {
		return StatusComponent{}, fmt.Errorf("component name must contain 1-100 characters")
	}
	if group == "" {
		group = "Services"
	}
	if !validComponentStatus(status) {
		return StatusComponent{}, fmt.Errorf("invalid component status %q", status)
	}
	raw, err := json.Marshal(thresholds)
	if err != nil {
		return StatusComponent{}, err
	}
	var component StatusComponent
	err = s.Pool.QueryRow(ctx, `
INSERT INTO status_components(project_id,name,component_group,current_status,thresholds,updated_at)
VALUES($1,$2,$3,$4,$5,now())
ON CONFLICT(project_id,name) DO UPDATE SET
    component_group=EXCLUDED.component_group,
    current_status=EXCLUDED.current_status,
    thresholds=EXCLUDED.thresholds,
    updated_at=now()
RETURNING id,name,component_group,current_status,manual_status,thresholds,updated_at`,
		projectID, name, group, status, raw).
		Scan(&component.ID, &component.Name, &component.Group, &component.Status, &component.ManualOverride, &component.Thresholds, &component.UpdatedAt)
	return component, err
}

func (s *Store) ListStatusComponents(ctx context.Context, projectID uuid.UUID) ([]StatusComponent, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT id,name,component_group,current_status,manual_status,thresholds,updated_at
FROM status_components WHERE project_id=$1 ORDER BY component_group,name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StatusComponent, 0)
	for rows.Next() {
		var component StatusComponent
		if err := rows.Scan(&component.ID, &component.Name, &component.Group, &component.Status,
			&component.ManualOverride, &component.Thresholds, &component.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, component)
	}
	return out, rows.Err()
}

func (s *Store) SetComponentStatus(ctx context.Context, projectID, componentID uuid.UUID, status string, manual bool) error {
	if !validComponentStatus(status) {
		return fmt.Errorf("invalid component status %q", status)
	}
	var rowsAffected int64
	if manual {
		tag, err := s.Pool.Exec(ctx, `
UPDATE status_components SET current_status=$3,manual_status=$3,updated_at=now()
WHERE project_id=$1 AND id=$2`, projectID, componentID, status)
		if err != nil {
			return err
		}
		rowsAffected = tag.RowsAffected()
	} else {
		tag, err := s.Pool.Exec(ctx, `
UPDATE status_components SET current_status=COALESCE(manual_status,$3),updated_at=now()
WHERE project_id=$1 AND id=$2`, projectID, componentID, status)
		if err != nil {
			return err
		}
		rowsAffected = tag.RowsAffected()
	}
	if rowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ClearComponentOverride(ctx context.Context, projectID, componentID uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `
UPDATE status_components SET manual_status=NULL,updated_at=now()
WHERE project_id=$1 AND id=$2`, projectID, componentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func validComponentStatus(status string) bool {
	switch status {
	case "operational", "degraded", "down", "maintenance":
		return true
	default:
		return false
	}
}

func validIncidentStatus(status string) bool {
	switch status {
	case "investigating", "identified", "monitoring", "resolved":
		return true
	default:
		return false
	}
}

func (s *Store) OpenStatusIncident(ctx context.Context, projectID uuid.UUID, componentID *uuid.UUID, fingerprint, severity, title, message string) (uuid.UUID, uuid.UUID, bool, error) {
	if severity != "info" && severity != "warning" && severity != "error" && severity != "fatal" {
		return uuid.Nil, uuid.Nil, false, fmt.Errorf("invalid incident severity %q", severity)
	}
	title = strings.TrimSpace(title)
	message = strings.TrimSpace(message)
	if title == "" || message == "" {
		return uuid.Nil, uuid.Nil, false, fmt.Errorf("incident title and message are required")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, uuid.Nil, false, err
	}
	defer tx.Rollback(ctx)

	if componentID != nil {
		var exists bool
		if err := tx.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM status_components WHERE project_id=$1 AND id=$2)`,
			projectID, *componentID).Scan(&exists); err != nil {
			return uuid.Nil, uuid.Nil, false, err
		}
		if !exists {
			return uuid.Nil, uuid.Nil, false, ErrNotFound
		}
	}

	var id uuid.UUID
	var updateID uuid.UUID
	var created bool
	if fingerprint != "" {
		err = tx.QueryRow(ctx, `
INSERT INTO status_incidents(project_id,component_id,fingerprint,severity,title,status)
VALUES($1,$2,$3,$4,$5,'investigating')
ON CONFLICT(project_id,fingerprint) WHERE resolved_at IS NULL AND fingerprint <> ''
DO NOTHING RETURNING id`, projectID, componentID, fingerprint, severity, title).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `
SELECT id FROM status_incidents WHERE project_id=$1 AND fingerprint=$2 AND resolved_at IS NULL
FOR UPDATE`, projectID, fingerprint).Scan(&id)
		} else if err == nil {
			created = true
		}
	} else {
		err = tx.QueryRow(ctx, `
INSERT INTO status_incidents(project_id,component_id,fingerprint,severity,title,status)
VALUES($1,$2,'',$3,$4,'investigating') RETURNING id`,
			projectID, componentID, severity, title).Scan(&id)
		created = err == nil
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, false, err
	}
	if created {
		if err := tx.QueryRow(ctx, `
INSERT INTO status_incident_updates(incident_id,status,message)
VALUES($1,'investigating',$2) RETURNING id`, id, message).Scan(&updateID); err != nil {
			return uuid.Nil, uuid.Nil, false, err
		}
		if err := enqueueStatusAnnouncementTx(ctx, tx, projectID, updateID); err != nil {
			return uuid.Nil, uuid.Nil, false, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
UPDATE status_incidents SET title=$2,severity=$3,updated_at=now() WHERE id=$1`,
			id, title, severity); err != nil {
			return uuid.Nil, uuid.Nil, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, uuid.Nil, false, err
	}
	return id, updateID, created, nil
}

func (s *Store) AddStatusIncidentUpdate(ctx context.Context, projectID, incidentID uuid.UUID, status, message string) (uuid.UUID, error) {
	if !validIncidentStatus(status) {
		return uuid.Nil, fmt.Errorf("invalid incident status %q", status)
	}
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 2000 {
		return uuid.Nil, fmt.Errorf("update message must contain 1-2000 characters")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	var current string
	if err := tx.QueryRow(ctx, `
SELECT status FROM status_incidents WHERE project_id=$1 AND id=$2 FOR UPDATE`,
		projectID, incidentID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, err
	}
	if current == "resolved" && status != "resolved" {
		return uuid.Nil, fmt.Errorf("resolved status incidents cannot be reopened")
	}
	if !validIncidentTransition(current, status) {
		return uuid.Nil, fmt.Errorf("invalid incident transition %s -> %s", current, status)
	}
	var updateID uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO status_incident_updates(incident_id,status,message) VALUES($1,$2,$3)
RETURNING id`, incidentID, status, message).Scan(&updateID); err != nil {
		return uuid.Nil, err
	}
	if err := enqueueStatusAnnouncementTx(ctx, tx, projectID, updateID); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `
UPDATE status_incidents SET status=$3,
    resolved_at=CASE WHEN $3='resolved' THEN COALESCE(resolved_at,now()) ELSE NULL END,
    updated_at=now()
WHERE project_id=$1 AND id=$2`, projectID, incidentID, status); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return updateID, nil
}

func validIncidentTransition(from, to string) bool {
	switch from {
	case "investigating":
		return to == "investigating" || to == "identified" || to == "monitoring" || to == "resolved"
	case "identified":
		return to == "identified" || to == "monitoring" || to == "resolved"
	case "monitoring":
		return to == "monitoring" || to == "investigating" || to == "identified" || to == "resolved"
	case "resolved":
		return to == "resolved"
	default:
		return false
	}
}

func (s *Store) ResolveStatusIncident(ctx context.Context, projectID, incidentID uuid.UUID, message string) (uuid.UUID, error) {
	return s.AddStatusIncidentUpdate(ctx, projectID, incidentID, "resolved", message)
}

func (s *Store) PublicProjection(ctx context.Context, slug string, now time.Time) (PublicStatusProjection, error) {
	page, err := s.StatusPageBySlug(ctx, slug)
	if err != nil {
		return PublicStatusProjection{}, err
	}
	components, err := s.ListStatusComponents(ctx, page.ProjectID)
	if err != nil {
		return PublicStatusProjection{}, err
	}
	incidents, err := s.listPublicStatusIncidents(ctx, page.ProjectID, 30)
	if err != nil {
		return PublicStatusProjection{}, err
	}
	overall := "unknown"
	for _, component := range components {
		if component.Status == "down" {
			overall = "down"
			break
		}
		if component.Status == "degraded" && (overall == "operational" || overall == "unknown") {
			overall = "degraded"
		}
		if component.Status == "maintenance" && (overall == "operational" || overall == "unknown") {
			overall = "maintenance"
		}
		if component.Status == "operational" && overall == "unknown" {
			overall = "operational"
		}
	}
	for _, incident := range incidents {
		if incident.ResolvedAt != nil {
			continue
		}
		if incident.Severity == "fatal" || incident.Severity == "error" {
			overall = "down"
			break
		}
		if incident.Severity == "warning" && (overall == "operational" || overall == "unknown") {
			overall = "degraded"
		}
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	sampleCount, err := s.HealthSampleCount(ctx, page.ProjectID, now.Add(-30*24*time.Hour), now)
	if err != nil {
		return PublicStatusProjection{}, err
	}
	if sampleCount > 0 {
		for i := range components {
			componentID := components[i].ID
			uptime, err := s.UptimeWindow(ctx, page.ProjectID, &componentID, now.Add(-30*24*time.Hour), now)
			if err != nil {
				return PublicStatusProjection{}, err
			}
			components[i].Uptime = &uptime
		}
	}
	return PublicStatusProjection{
		Page: page, Overall: overall, Components: components,
		Incidents: incidents, Generated: now.UTC(), UptimeBasis: "incident-duration; telemetry-presence-checked",
	}, nil
}

func (s *Store) listPublicStatusIncidents(ctx context.Context, projectID uuid.UUID, limit int) ([]StatusIncident, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT id,component_id,severity,title,status,started_at,resolved_at
FROM status_incidents WHERE project_id=$1
ORDER BY started_at DESC LIMIT $2`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StatusIncident, 0)
	for rows.Next() {
		var incident StatusIncident
		if err := rows.Scan(&incident.ID, &incident.ComponentID, &incident.Severity, &incident.Title,
			&incident.Status, &incident.StartedAt, &incident.ResolvedAt); err != nil {
			return nil, err
		}
		incident.Updates = make([]StatusIncidentUpdate, 0)
		out = append(out, incident)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		updates, err := s.Pool.Query(ctx, `
SELECT status,message,created_at FROM status_incident_updates
WHERE incident_id=$1 ORDER BY created_at ASC`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for updates.Next() {
			var update StatusIncidentUpdate
			if err := updates.Scan(&update.Status, &update.Message, &update.CreatedAt); err != nil {
				updates.Close()
				return nil, err
			}
			out[i].Updates = append(out[i].Updates, update)
		}
		if err := updates.Err(); err != nil {
			updates.Close()
			return nil, err
		}
		updates.Close()
	}
	return out, nil
}

type uptimeInterval struct {
	start time.Time
	end   time.Time
}

func (s *Store) UptimeWindow(ctx context.Context, projectID uuid.UUID, componentID *uuid.UUID, from, to time.Time) (float64, error) {
	if !from.Before(to) {
		return 0, fmt.Errorf("uptime window must have positive duration")
	}
	rows, err := s.Pool.Query(ctx, `
SELECT started_at,COALESCE(resolved_at,$3)
FROM status_incidents
WHERE project_id=$1 AND (component_id=$2 OR component_id IS NULL)
  AND severity IN ('error','fatal')
  AND started_at < $3 AND COALESCE(resolved_at,$3) > $4`,
		projectID, componentID, to, from)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	intervals := make([]uptimeInterval, 0)
	for rows.Next() {
		var interval uptimeInterval
		if err := rows.Scan(&interval.start, &interval.end); err != nil {
			return 0, err
		}
		if interval.start.Before(from) {
			interval.start = from
		}
		if interval.end.After(to) {
			interval.end = to
		}
		intervals = append(intervals, interval)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	sort.Slice(intervals, func(i, j int) bool { return intervals[i].start.Before(intervals[j].start) })
	var downtime time.Duration
	var current *uptimeInterval
	for i := range intervals {
		if current == nil {
			interval := intervals[i]
			current = &interval
			continue
		}
		if intervals[i].start.After(current.end) {
			downtime += current.end.Sub(current.start)
			interval := intervals[i]
			current = &interval
			continue
		}
		if intervals[i].end.After(current.end) {
			current.end = intervals[i].end
		}
	}
	if current != nil {
		downtime += current.end.Sub(current.start)
	}
	window := to.Sub(from)
	uptime := 100 * (1 - float64(downtime)/float64(window))
	if uptime < 0 {
		uptime = 0
	}
	return uptime, nil
}

func (s *Store) HealthSampleCount(ctx context.Context, projectID uuid.UUID, from, to time.Time) (int64, error) {
	var count int64
	err := s.Pool.QueryRow(ctx, `
SELECT COUNT(*) FROM health_samples
WHERE project_id=$1 AND received_at >= $2 AND received_at < $3`,
		projectID, from, to).Scan(&count)
	return count, err
}

// ApplyDerivedComponentStatus applies a telemetry-derived state, respecting a
// manual override and keeping its public incident transition in the same tx.
func (s *Store) ApplyDerivedComponentStatus(ctx context.Context, projectID, componentID uuid.UUID, derived string) (uuid.UUID, error) {
	if !validComponentStatus(derived) {
		return uuid.Nil, fmt.Errorf("invalid component status %q", derived)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	var name, previous string
	var manual *string
	err = tx.QueryRow(ctx, `
SELECT name,current_status,manual_status FROM status_components
WHERE project_id=$1 AND id=$2 FOR UPDATE`, projectID, componentID).Scan(&name, &previous, &manual)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	next := derived
	if manual != nil {
		next = *manual
	}
	if next == previous {
		if err := tx.Commit(ctx); err != nil {
			return uuid.Nil, err
		}
		return uuid.Nil, nil
	}
	if _, err := tx.Exec(ctx, `
UPDATE status_components SET current_status=$3,updated_at=now()
WHERE project_id=$1 AND id=$2`, projectID, componentID, next); err != nil {
		return uuid.Nil, err
	}
	var updateID uuid.UUID
	if manual == nil {
		fingerprint := "component:" + componentID.String()
		if next == "down" || next == "degraded" {
			severity, statusText := "warning", "degraded"
			if next == "down" {
				severity, statusText = "fatal", "down"
			}
			title := name + " is " + statusText
			var incidentID uuid.UUID
			err := tx.QueryRow(ctx, `
INSERT INTO status_incidents(project_id,component_id,fingerprint,severity,title,status)
VALUES($1,$2,$3,$4,$5,'investigating')
ON CONFLICT(project_id,fingerprint) WHERE resolved_at IS NULL AND fingerprint <> ''
DO NOTHING RETURNING id`, projectID, componentID, fingerprint, severity, title).Scan(&incidentID)
			if errors.Is(err, pgx.ErrNoRows) {
				err = tx.QueryRow(ctx, `
SELECT id FROM status_incidents WHERE project_id=$1 AND fingerprint=$2 AND resolved_at IS NULL
FOR UPDATE`, projectID, fingerprint).Scan(&incidentID)
			}
			if err != nil {
				return uuid.Nil, err
			}
			if _, err := tx.Exec(ctx, `
UPDATE status_incidents SET severity=$2,title=$3,updated_at=now() WHERE id=$1`,
				incidentID, severity, title); err != nil {
				return uuid.Nil, err
			}
			message := fmt.Sprintf("Telemetry changed component state from %s to %s.", previous, next)
			if err := tx.QueryRow(ctx, `
INSERT INTO status_incident_updates(incident_id,status,message)
VALUES($1,'investigating',$2) RETURNING id`, incidentID, message).Scan(&updateID); err != nil {
				return uuid.Nil, err
			}
			if err := enqueueStatusAnnouncementTx(ctx, tx, projectID, updateID); err != nil {
				return uuid.Nil, err
			}
		} else if next == "operational" {
			rows, err := tx.Query(ctx, `
SELECT id FROM status_incidents
WHERE project_id=$1 AND component_id=$2 AND resolved_at IS NULL
FOR UPDATE`, projectID, componentID)
			if err != nil {
				return uuid.Nil, err
			}
			var incidentIDs []uuid.UUID
			for rows.Next() {
				var id uuid.UUID
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return uuid.Nil, err
				}
				incidentIDs = append(incidentIDs, id)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return uuid.Nil, err
			}
			rows.Close()
			for _, id := range incidentIDs {
				if _, err := tx.Exec(ctx, `
UPDATE status_incidents SET status='resolved',resolved_at=now(),updated_at=now() WHERE id=$1`, id); err != nil {
					return uuid.Nil, err
				}
				err := tx.QueryRow(ctx, `
INSERT INTO status_incident_updates(incident_id,status,message)
VALUES($1,'resolved','Telemetry recovered; component is operational.') RETURNING id`, id).Scan(&updateID)
				if err != nil {
					return uuid.Nil, err
				}
				if err := enqueueStatusAnnouncementTx(ctx, tx, projectID, updateID); err != nil {
					return uuid.Nil, err
				}
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return updateID, nil
}

func enqueueStatusAnnouncementTx(ctx context.Context, tx pgx.Tx, projectID, updateID uuid.UUID) error {
	raw, err := json.Marshal(map[string]string{
		"project_id": projectID.String(),
		"update_id":  updateID.String(),
	})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO jobs(type,payload,status,available_at)
SELECT 'status_announcement',$1,'ready',now()
WHERE EXISTS (SELECT 1 FROM status_pages WHERE project_id=$2 AND enabled)`, raw, projectID)
	return err
}

func (s *Store) ResolveStatusIncidentByFingerprint(ctx context.Context, projectID uuid.UUID, fingerprint, message string) error {
	message = strings.TrimSpace(message)
	if message == "" {
		return fmt.Errorf("incident resolution message is required")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var incidentID uuid.UUID
	err = tx.QueryRow(ctx, `
SELECT id FROM status_incidents
WHERE project_id=$1 AND fingerprint=$2 AND resolved_at IS NULL
FOR UPDATE`, projectID, fingerprint).Scan(&incidentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var updateID uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO status_incident_updates(incident_id,status,message)
VALUES($1,'resolved',$2) RETURNING id`, incidentID, message).Scan(&updateID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
UPDATE status_incidents SET status='resolved',resolved_at=now(),updated_at=now()
WHERE project_id=$1 AND id=$2`, projectID, incidentID); err != nil {
		return err
	}
	if err := enqueueStatusAnnouncementTx(ctx, tx, projectID, updateID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type StatusSignals struct {
	DurableRate float64
	QueueLag    time.Duration
	Ready       bool
	CrashRate   float64 // Percent of fatal events among project events in the last hour.
}

func (s *Store) StatusSignals(ctx context.Context, projectID uuid.UUID, since time.Time) (StatusSignals, error) {
	var signals StatusSignals
	var received, durable int64
	err := s.Pool.QueryRow(ctx, `
SELECT COUNT(*),COUNT(*) FILTER (WHERE state='ready')
FROM events WHERE project_id=$1 AND received_at >= $2`, projectID, since).Scan(&received, &durable)
	if err != nil {
		return signals, err
	}
	if received > 0 {
		signals.DurableRate = 100 * float64(durable) / float64(received)
	} else {
		signals.DurableRate = 100
	}
	var oldest *time.Time
	err = s.Pool.QueryRow(ctx, `
SELECT MIN(created_at) FROM jobs WHERE status IN ('ready','retry')`).Scan(&oldest)
	if err != nil {
		return signals, err
	}
	if oldest != nil {
		signals.QueueLag = time.Since(*oldest)
	}
	var currentFatal, currentTotal int64
	err = s.Pool.QueryRow(ctx, `
SELECT COUNT(*) FILTER (WHERE severity='fatal'), COUNT(*)
FROM events WHERE project_id=$1 AND received_at >= now()-interval '1 hour'`, projectID).Scan(&currentFatal, &currentTotal)
	if err != nil {
		return signals, err
	}
	if currentTotal > 0 {
		signals.CrashRate = 100 * float64(currentFatal) / float64(currentTotal)
	}
	signals.Ready = true
	return signals, nil
}
