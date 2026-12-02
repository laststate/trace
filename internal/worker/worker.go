package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/laststate/trace/internal/analysis"
	"github.com/laststate/trace/internal/decode"
	"github.com/laststate/trace/internal/fingerprint"
	"github.com/laststate/trace/internal/lep"
	"github.com/laststate/trace/internal/metrics"
	"github.com/laststate/trace/internal/notify"
	"github.com/laststate/trace/internal/objects"
	"github.com/laststate/trace/internal/queue"
	"github.com/laststate/trace/internal/store"
	"github.com/laststate/trace/internal/symbolicate"
)

const SymbolizerVersion = 2

// DecodeError represents a failure to decode an event payload.
// It carries the error type so downstream consumers can distinguish
// decode failures from other processing failures.
type DecodeError struct {
	Inner error
}

func (e *DecodeError) Error() string { return e.Inner.Error() }
func (e *DecodeError) Unwrap() error { return e.Inner }

type Worker struct {
	Store  *store.Store
	Queue  queue.Jober
	Object *objects.Store
	Lease  time.Duration
	Log    *slog.Logger
	Now    func() time.Time
}

func (w *Worker) Run(ctx context.Context) {
	if w.Log == nil {
		w.Log = slog.Default()
	}
	if w.Lease <= 0 {
		w.Lease = 30 * time.Second
	}
	w.scheduleRecurringJobs(ctx, w.now())
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	scheduleTick := time.NewTicker(30 * time.Second)
	defer scheduleTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.tick(ctx)
		case <-scheduleTick.C:
			w.scheduleRecurringJobs(ctx, w.now())
		}
	}
}

func (w *Worker) now() time.Time {
	if w.Now != nil {
		return w.Now().UTC()
	}
	return time.Now().UTC()
}

func (w *Worker) scheduleRecurringJobs(ctx context.Context, at time.Time) {
	projects, err := w.Store.ListProjectsAll(ctx)
	if err != nil {
		w.Log.Error("list projects for recurring jobs", "err", err)
		return
	}
	digestKey := at.UTC().Format("2006-01-02")
	statusKey := at.UTC().Format("2006-01-02T15:04")
	digestEnd := time.Date(at.UTC().Year(), at.UTC().Month(), at.UTC().Day(), 0, 0, 0, 0, time.UTC)
	for _, project := range projects {
		if err := w.Store.EnqueueScheduledJob(ctx, project.ID, "build_digest", digestKey, map[string]any{
			"project_id": project.ID.String(), "schedule_key": digestKey,
			"window_hours": 24, "window_end": digestEnd.Format(time.RFC3339),
		}); err != nil {
			w.Log.Error("schedule daily digest", "project", project.ID, "err", err)
		}
		if err := w.Store.EnqueueScheduledJob(ctx, project.ID, "status_refresh", statusKey, map[string]any{
			"project_id": project.ID.String(), "schedule_key": statusKey,
		}); err != nil {
			w.Log.Error("schedule status refresh", "project", project.ID, "err", err)
		}
	}
}

// ProcessEventOnce runs process_event for tests and admin tools.
func (w *Worker) ProcessEventOnce(ctx context.Context, eventID uuid.UUID) error {
	return w.processEvent(ctx, eventID, nil)
}

// HandleJob exposes job handling for tests.
func (w *Worker) HandleJob(ctx context.Context, job queue.Job) error {
	return w.handle(ctx, job)
}

func (w *Worker) tick(ctx context.Context) {
	job, err := w.Queue.Claim(ctx, w.Lease)
	if errors.Is(err, pgx.ErrNoRows) {
		return
	}
	if err != nil {
		w.Log.Error("claim job", "err", err)
		return
	}

	// Renewal context: cancelled if Renew fails to prevent split-brain
	// (another worker claiming the same job while this one is still processing).
	parentCtx, cancel := context.WithCancel(ctx)
	renewDone := make(chan struct{})
	go func() {
		ren := time.NewTicker(w.Lease / 3)
		defer ren.Stop()
		for {
			select {
			case <-renewDone:
				return
			case <-parentCtx.Done():
				return
			case <-ren.C:
				if err := w.Queue.Renew(parentCtx, job.ID, job.Lease, w.Lease); err != nil {
					w.Log.Error("lease renew failed — aborting work to avoid split brain", "job", job.ID, "err", err)
					cancel()
					return
				}
			}
		}
	}()

	err = w.handle(parentCtx, job)
	close(renewDone)
	cancel()

	if err != nil {
		metrics.JobsFailed.Add(1)
		w.Log.Error("job failed", "id", job.ID, "type", job.Type, "err", err)
		if ferr := w.Queue.Fail(ctx, job.ID, job.Lease, err.Error(), time.Duration(job.Attempt+1)*time.Second, 20); ferr != nil {
			w.Log.Error("queue fail", "job", job.ID, "err", ferr)
		}
		return
	}

	// If Renew failed (context cancelled), the lease is invalid — mark job as failed
	// to prevent duplicate processing by another worker.
	if parentCtx.Err() != nil && !errors.Is(parentCtx.Err(), context.Canceled) {
		w.Log.Warn("lease invalid after handle — failing job to prevent duplicate processing", "job", job.ID, "err", parentCtx.Err())
		if ferr := w.Queue.Fail(ctx, job.ID, job.Lease, "lease_invalid: "+parentCtx.Err().Error(), time.Duration(job.Attempt+1)*time.Second, 20); ferr != nil {
			w.Log.Error("queue fail (lease invalid)", "job", job.ID, "err", ferr)
		}
		return
	}

	metrics.JobsCompleted.Add(1)
	if cerr := w.Queue.Complete(ctx, job.ID, job.Lease); cerr != nil {
		w.Log.Error("queue complete", "job", job.ID, "err", cerr)
	}
}

func (w *Worker) fireEscalationLevel(ctx context.Context, projectID, issueID, policyID uuid.UUID, level int, lvl map[string]any, payload map[string]any) {
	if w.Store.IsIssueSilenced(ctx, projectID, issueID) {
		return
	}
	if urls, ok := lvl["webhooks"].([]any); ok {
		for _, u := range urls {
			url, _ := u.(string)
			if url == "" {
				continue
			}
			res, _ := notify.DeliverWithRetry(ctx, "webhook", url, "", nil, payload, notify.Options{MaxAttempts: 3})
			if !res.Success {
				w.Log.Error("escalation webhook delivery failed", "url", url, "err", res.Error, "level", level)
			}
			pid := policyID
			w.Store.LogEscalationFire(ctx, projectID, &issueID, &pid, level, url, res.Success)
		}
	}
	if emails, ok := lvl["emails"].([]any); ok {
		for _, e := range emails {
			em, _ := e.(string)
			if em == "" {
				continue
			}
			cfg := map[string]any{"to": em}
			res, _ := notify.DeliverWithRetry(ctx, "email", "", "", cfg, payload, notify.Options{MaxAttempts: 2})
			if !res.Success {
				w.Log.Error("escalation email delivery failed", "to", em, "err", res.Error, "level", level)
			}
			pid := policyID
			w.Store.LogEscalationFire(ctx, projectID, &issueID, &pid, level, "email:"+em, res.Success)
		}
	}
}

func (w *Worker) handle(ctx context.Context, job queue.Job) error {
	switch job.Type {
	case "notify_escalation":
		var p struct {
			ProjectID string `json:"project_id"`
			IssueID   string `json:"issue_id"`
			PolicyID  string `json:"policy_id"`
			Level     int    `json:"level"`
		}
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return err
		}
		// Validate required fields
		if p.ProjectID == "" || p.IssueID == "" || p.PolicyID == "" {
			return fmt.Errorf("notify_escalation: missing required fields (project_id, issue_id, policy_id)")
		}
		pid, err := uuid.Parse(p.ProjectID)
		if err != nil {
			return fmt.Errorf("notify_escalation: invalid project_id: %w", err)
		}
		iid, err := uuid.Parse(p.IssueID)
		if err != nil {
			return fmt.Errorf("notify_escalation: invalid issue_id: %w", err)
		}
		pol, err := uuid.Parse(p.PolicyID)
		if err != nil {
			return fmt.Errorf("notify_escalation: invalid policy_id: %w", err)
		}
		issue, err := w.Store.GetIssueForWorker(ctx, pid, iid)
		if err != nil {
			return err
		}
		if issue.Status == "resolved" || issue.AcknowledgedAt != nil || w.Store.IsIssueSilenced(ctx, pid, iid) {
			return nil
		}
		policy, err := w.Store.GetEscalationPolicy(ctx, pid, pol)
		if err != nil {
			return err
		}
		if !policy.Enabled {
			return nil
		}
		var levels []map[string]any
		if err := json.Unmarshal(policy.Levels, &levels); err != nil {
			return fmt.Errorf("notify_escalation: invalid current policy levels: %w", err)
		}
		if p.Level < 0 || p.Level >= len(levels) {
			return nil
		}
		payload, _, err := w.buildIssueNotification(ctx, pid, iid, "escalation", uuid.Nil)
		if err != nil {
			return err
		}
		w.fireEscalationLevel(ctx, pid, iid, pol, p.Level, levels[p.Level], payload)
		return nil
	case "process_event":
		var p struct {
			EventID   string `json:"event_id"`
			ProjectID string `json:"project_id"`
		}
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return err
		}
		id, err := uuid.Parse(p.EventID)
		if err != nil {
			return err
		}
		var wantProject *uuid.UUID
		if p.ProjectID != "" {
			pid, err := uuid.Parse(p.ProjectID)
			if err != nil {
				return err
			}
			wantProject = &pid
		}
		return w.processEvent(ctx, id, wantProject)
	case "notify_issue":
		var p struct {
			ProjectID string `json:"project_id"`
			IssueID   string `json:"issue_id"`
			EventID   string `json:"event_id"`
			Kind      string `json:"kind"`
			Dedupe    string `json:"dedupe"`
		}
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return err
		}
		pid, err := uuid.Parse(p.ProjectID)
		if err != nil {
			return err
		}
		iid, err := uuid.Parse(p.IssueID)
		if err != nil {
			return err
		}
		key := fmt.Sprintf("notify:%s:%s:%s:%s", pid, iid, p.Kind, p.Dedupe)
		first, err := w.Store.TryDedupeJob(ctx, key, "notify_issue")
		if err != nil {
			return err
		}
		if !first {
			w.Store.LogAlertSkip(ctx, pid, &iid, nil, p.Kind, "dedupe", key)
			return nil
		}
		var eventID uuid.UUID
		if p.EventID != "" {
			eventID, err = uuid.Parse(p.EventID)
			if err != nil {
				return fmt.Errorf("notify_issue: invalid event_id: %w", err)
			}
		}
		return w.notifyIssue(ctx, pid, iid, p.Kind, eventID)
	case "build_digest":
		var p struct {
			ProjectID   string `json:"project_id"`
			ScheduleKey string `json:"schedule_key"`
			WindowHours int    `json:"window_hours"`
			WindowEnd   string `json:"window_end"`
		}
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return err
		}
		pid, err := uuid.Parse(p.ProjectID)
		if err != nil {
			return fmt.Errorf("build_digest: invalid project_id: %w", err)
		}
		if p.ScheduleKey == "" {
			return errors.New("build_digest: missing schedule_key")
		}
		if p.WindowHours <= 0 || p.WindowHours > 168 {
			p.WindowHours = 24
		}
		windowEnd, err := time.Parse(time.RFC3339, p.WindowEnd)
		if err != nil {
			return fmt.Errorf("build_digest: invalid window_end: %w", err)
		}
		return w.buildAndDeliverDigest(ctx, pid, p.ScheduleKey, windowEnd, time.Duration(p.WindowHours)*time.Hour)
	case "status_refresh":
		var p struct {
			ProjectID string `json:"project_id"`
		}
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return err
		}
		pid, err := uuid.Parse(p.ProjectID)
		if err != nil {
			return fmt.Errorf("status_refresh: invalid project_id: %w", err)
		}
		return w.refreshStatusPage(ctx, pid)
	case "status_announcement":
		var p struct {
			ProjectID string `json:"project_id"`
			UpdateID  string `json:"update_id"`
		}
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return err
		}
		pid, err := uuid.Parse(p.ProjectID)
		if err != nil {
			return fmt.Errorf("status_announcement: invalid project_id: %w", err)
		}
		updateID, err := uuid.Parse(p.UpdateID)
		if err != nil {
			return fmt.Errorf("status_announcement: invalid update_id: %w", err)
		}
		return w.deliverStatusAnnouncement(ctx, pid, updateID)
	case "reprocess_stale":
		var p struct {
			ProjectID string `json:"project_id"`
		}
		_ = json.Unmarshal(job.Payload, &p)
		return nil // batch reprocess is API-driven; reserved job type
	default:
		return errors.New("unknown job type: " + job.Type)
	}
}

func (w *Worker) processEvent(ctx context.Context, id uuid.UUID, wantProject *uuid.UUID) error {
	done, err := w.Store.MarkEventProcessing(ctx, id)
	if err != nil {
		return err
	}
	if done {
		return nil
	}

	ev, err := w.Store.GetEventByID(ctx, id)
	if err != nil {
		return err
	}
	// Multi-tenant: job project_id must match event.project_id when provided.
	if wantProject != nil && ev.ProjectID != *wantProject {
		return fmt.Errorf("project_id mismatch: job=%s event=%s", wantProject, ev.ProjectID)
	}

	raw, err := w.Object.Get(ev.RawObjectKey)
	if err != nil {
		return err
	}
	dec, err := decode.Envelope(raw)
	if err != nil {
		// Use a typed decode error so downstream consumers can distinguish
		// decode failures from other processing failures.
		errMsg, _ := json.Marshal(map[string]string{"error_type": "decode_error", "message": err.Error()})
		return w.Store.FinalizeEvent(ctx, id, nil, nil, nil, nil, "failed", "decode_error", errMsg, json.RawMessage(`{}`), json.RawMessage(`[]`))
	}

	pipeline := ev.Pipeline
	if pipeline == "" {
		pipeline = pipelineForType(dec.Header.Type)
	}

	// Non-issue pipelines
	switch pipeline {
	case "health", "log", "metric", "boot":
		return w.processTelemetry(ctx, ev, dec, pipeline)
	}

	return w.processIssueEvent(ctx, ev, dec)
}

func pipelineForType(t uint8) string {
	switch t {
	case lep.TypeHealth:
		return "health"
	case lep.TypeLog, lep.TypeMessage:
		return "log"
	case lep.TypePeripheral:
		return "metric"
	case lep.TypeReset:
		return "boot"
	default:
		return "issue"
	}
}

func (w *Worker) processTelemetry(ctx context.Context, ev store.Event, dec decode.Decoded, pipeline string) error {
	severity := "info"
	if pipeline == "health" {
		severity = "health"
	}
	device, err := w.Store.UpsertDevice(ctx, ev.ProjectID, dec.Identity.DeviceID, dec.Identity.Product, dec.Identity.HardwareRevision, dec.Identity.FirmwareVersion, dec.Identity.BuildID, severity)
	if err != nil {
		return fmt.Errorf("upsert device: %w", err)
	}
	did := device.ID
	if err := w.Store.MarkDeviceHealth(ctx, did, severity); err != nil {
		// Critical for health pipeline — non-critical for others
		if pipeline == "health" {
			return fmt.Errorf("mark device health: %w", err)
		}
		w.Log.Warn("mark device health", "err", err, "device", did)
	}
	if err := w.Store.RecordFirmwareHistory(ctx, ev.ProjectID, did, dec.Identity.FirmwareVersion, dec.Identity.BuildID); err != nil {
		w.Log.Warn("record firmware history", "err", err, "device", did)
	}
	if dec.BootID != "" || dec.Identity.BootID != "" {
		boot := dec.BootID
		if boot == "" {
			boot = dec.Identity.BootID
		}
		if err := w.Store.UpsertBootSession(ctx, ev.ProjectID, &did, boot); err != nil {
			w.Log.Warn("upsert boot session", "err", err, "device", did, "boot", boot)
		}
	}

	eid := ev.ID
	switch pipeline {
	case "health":
		if err := w.Store.InsertHealthSample(ctx, ev.ProjectID, &did, &eid, map[string]any{"identity": dec.Identity, "header": dec.Header}); err != nil {
			w.Log.Warn("insert health sample", "err", err, "device", did)
		}
	case "log":
		msg := dec.Assert
		if msg == "" {
			msg = lep.EventTypeName(dec.Header.Type)
		}
		if err := w.Store.InsertLogEntry(ctx, ev.ProjectID, &did, &eid, "info", msg); err != nil {
			w.Log.Warn("insert log entry", "err", err, "device", did)
		}
	case "metric":
		if err := w.Store.InsertMetric(ctx, ev.ProjectID, &did, &eid, "peripheral", float64(dec.Header.Sequence)); err != nil {
			w.Log.Warn("insert metric", "err", err, "device", did)
		}
	case "boot":
		if err := w.Store.UpsertBootSession(ctx, ev.ProjectID, &did, fmt.Sprintf("reset-%d", dec.Header.Sequence)); err != nil {
			w.Log.Warn("upsert boot session (reset)", "err", err, "device", did)
		}
	}

	decodedJSON, _ := json.Marshal(dec)
	return w.Store.FinalizeEvent(ctx, ev.ID, &did, nil, nil, nil, "ready", "", decodedJSON, json.RawMessage(`{}`), json.RawMessage(`[]`))
}

func (w *Worker) processIssueEvent(ctx context.Context, ev store.Event, dec decode.Decoded) error {
	report := analysis.FromDecoded(dec)

	severity := "error"
	if dec.Event != nil {
		severity = decode.SeverityName(dec.Event.Severity)
	} else if dec.Header.Type == lep.TypeCrash || dec.Header.Type == lep.TypeCoredump {
		severity = "fatal"
	}

	device, err := w.Store.UpsertDevice(ctx, ev.ProjectID, dec.Identity.DeviceID, dec.Identity.Product, dec.Identity.HardwareRevision, dec.Identity.FirmwareVersion, dec.Identity.BuildID, severity)
	if err != nil {
		return err
	}
	deviceID := device.ID
	if err := w.Store.MarkDeviceHealth(ctx, deviceID, severity); err != nil {
		w.Log.Warn("mark device health", "err", err, "device", deviceID)
	}
	if err := w.Store.RecordFirmwareHistory(ctx, ev.ProjectID, deviceID, dec.Identity.FirmwareVersion, dec.Identity.BuildID); err != nil {
		w.Log.Warn("record firmware history", "err", err, "device", deviceID)
	}
	if dec.BootID != "" || dec.Identity.BootID != "" {
		boot := dec.BootID
		if boot == "" {
			boot = dec.Identity.BootID
		}
		if err := w.Store.UpsertBootSession(ctx, ev.ProjectID, &deviceID, boot); err != nil {
			w.Log.Warn("upsert boot session (issue)", "err", err, "device", deviceID)
		}
	}

	var releaseID *uuid.UUID
	rel, err := w.Store.UpsertRelease(ctx, ev.ProjectID, dec.Identity.FirmwareVersion, dec.Identity.BuildID, dec.Identity.GitCommit, "")
	if err != nil {
		return err
	}
	if rel.ID != uuid.Nil {
		releaseID = &rel.ID
	}

	var artifactID *uuid.UUID
	archName := lep.ArchName(dec.Header.Architecture)
	if dec.Identity.BuildID != "" {
		if art, err := w.Store.FindArtifactMatch(ctx, ev.ProjectID, dec.Identity.BuildID, archName, dec.Identity.FirmwareVersion); err == nil {
			artifactID = &art.ID
			path := w.Object.Path(art.ObjectKey)
			addrs := make([]uint64, 0, len(report.Frames))
			for _, f := range report.Frames {
				addrs = append(addrs, f.Address)
			}
			if len(addrs) == 0 && report.PC != 0 {
				addrs = append(addrs, uint64(report.PC&^1))
				if report.LR != 0 {
					addrs = append(addrs, uint64(report.LR&^1))
				}
			}
			frames, warns, err := symbolicate.Resolve(path, addrs)
			report.Warnings = append(report.Warnings, warns...)
			if err != nil {
				report.Warnings = append(report.Warnings, "symbolication: "+err.Error())
			} else if len(frames) > 0 {
				report.Frames = toAnalysisFrames(frames)
				if report.Confidence < 0.9 {
					report.Confidence += 0.15
					if report.Confidence > 1 {
						report.Confidence = 1
					}
				}
			}
		}
	}

	fp := fingerprint.Compute(dec, report)
	title := fingerprint.Title(dec, report)

	issue, err := w.Store.LinkEventToIssue(ctx, ev.ProjectID, ev.ID, fp, title, severity, report.ProbableCause, &deviceID)
	if err != nil {
		return err
	}
	issueID := issue.ID

	decodedJSON, _ := json.Marshal(dec)
	analysisJSON, _ := json.Marshal(report)
	framesJSON, _ := json.Marshal(report.Frames)

	if err := w.Store.FinalizeEvent(ctx, ev.ID, &deviceID, releaseID, artifactID, &issueID, "ready", fp, decodedJSON, analysisJSON, framesJSON); err != nil {
		return err
	}
	if err := w.Store.SetEventAnalyzerVersion(ctx, ev.ID, analysis.AnalyzerVersion, SymbolizerVersion); err != nil {
		w.Log.Warn("set event analyzer version", "err", err, "event", ev.ID)
	}

	if issue.IsNew || issue.IsRegression {
		kind := "new_issue"
		if severity == "fatal" {
			kind = "new_fatal_issue"
		}
		dedupe := "new"
		if issue.IsRegression {
			dedupe = fmt.Sprintf("reg-%d", issue.RegressionCount)
		}
		if err := w.Store.EnqueueJob(ctx, "notify_issue", map[string]string{
			"project_id": ev.ProjectID.String(),
			"issue_id":   issueID.String(),
			"event_id":   ev.ID.String(),
			"kind":       kind,
			"dedupe":     dedupe,
		}); err != nil {
			w.Log.Warn("enqueue notify issue", "err", err, "issue", issueID)
		}
	}
	return nil
}

func (w *Worker) notifyIssue(ctx context.Context, projectID, issueID uuid.UUID, kind string, eventID uuid.UUID) error {
	if w.Store.IsIssueSilenced(ctx, projectID, issueID) {
		return nil
	}
	payload, routeEvent, err := w.buildIssueNotification(ctx, projectID, issueID, kind, eventID)
	if err != nil {
		return err
	}
	issue, err := w.Store.GetIssueForWorker(ctx, projectID, issueID)
	if err != nil {
		return err
	}
	if issue.Severity == "fatal" {
		page, err := w.Store.StatusPageForProject(ctx, projectID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err == nil && page.Enabled {
			_, _, _, err := w.Store.OpenStatusIncident(
				ctx, projectID, nil, "issue:"+issue.Fingerprint, "fatal",
				"Critical crash event detected",
				"LastState Trace detected a fatal crash signal; investigation is ongoing.",
			)
			if err != nil {
				return fmt.Errorf("publish critical issue to status page: %w", err)
			}
		}
	}
	kinds := []string{kind}
	if kind == "new_fatal_issue" {
		kinds = append(kinds, "new_issue")
	}

	routes, err := w.Store.LoadRoutes(ctx, projectID)
	if err != nil {
		return fmt.Errorf("load notification routes: %w", err)
	}
	selectedRoutes := make([]notify.Route, 0)
	routesMatched := false
	if len(routes) > 0 {
		routeDefs := make([]notify.Route, 0, len(routes))
		for _, row := range routes {
			quietHours := make([]notify.HourWindow, 0, len(row.QuietHours))
			for _, h := range row.QuietHours {
				quietHours = append(quietHours, notify.HourWindow{Start: h.Start, End: h.End})
			}
			routeDefs = append(routeDefs, notify.Route{
				ID: row.ID.String(), Name: row.Name,
				Match: notify.RouteMatch{
					Severities: row.MatchSeverities, Types: row.MatchTypes,
					DeviceGroups: row.MatchDeviceGroups, Releases: row.MatchReleases,
				},
				Channel: row.Channel, Target: row.Target,
				Cooldown:        time.Duration(row.CooldownSeconds) * time.Second,
				QuietHours:      quietHours,
				EscalateAfter:   time.Duration(row.EscalateAfterSeconds) * time.Second,
				EscalateChannel: row.EscalateChannel, EscalateTarget: row.EscalateTarget,
			})
		}
		routesMatched = notify.HasMatchingRoute(routeDefs, routeEvent)
		err = w.Store.UpdateRouteState(ctx, projectID, issueID, func(saved store.RouteStateData) (store.RouteStateData, error) {
			state := &notify.RouteState{Last: saved.Last, First: saved.First, Acked: saved.Acked}
			selectedRoutes = notify.ResolveRoutes(routeDefs, routeEvent, state)
			return store.RouteStateData{Last: state.Last, First: state.First, Acked: state.Acked}, nil
		})
		if err != nil {
			return fmt.Errorf("evaluate notification routes: %w", err)
		}
	}
	for _, route := range selectedRoutes {
		w.notifyRoute(ctx, projectID, issueID, kind, route, payload)
	}

	// Legacy alert_rules are the next fallback after configured route rules.
	legacyConfigured := false
	if !routesMatched {
		for _, k := range kinds {
			rules, err := w.Store.RulesForKind(ctx, projectID, k)
			if err != nil {
				return err
			}
			legacyConfigured = legacyConfigured || len(rules) > 0
			for _, rule := range rules {
				channel := rule.Channel
				if channel == "" {
					channel = "webhook"
				}
				target := rule.TargetURL
				cfg := map[string]any{}
				if rule.ChannelID != nil {
					if ck, _, secret, conf, err := w.Store.GetChannel(ctx, projectID, *rule.ChannelID); err == nil {
						channel = ck
						_ = json.Unmarshal(conf, &cfg)
						if secret != "" {
							rule.Secret = secret
						}
						if u, ok := cfg["webhook_url"].(string); ok && target == "" {
							target = u
						}
					}
				}
				if !rule.Enabled {
					rid := rule.ID
					w.Store.LogAlertSkip(ctx, projectID, &issueID, &rid, kind, "disabled", rule.Name)
					continue
				}
				attempts := rule.MaxRetries
				if attempts <= 0 {
					attempts = 4
				}
				tmpl := strCfg(cfg, "template")
				last, history := notify.DeliverWithRetry(ctx, channel, target, rule.Secret, cfg, payload, notify.Options{
					MaxAttempts: attempts,
					BaseDelay:   time.Second,
					MaxDelay:    8 * time.Second,
					Template:    tmpl,
				})
				rid := rule.ID
				if err := w.Store.RecordWebhook(ctx, projectID, &rid, kind, target, last.StatusCode, last.Success, last.Body+last.Error, payload); err != nil {
					w.Log.Warn("record webhook", "err", err, "rule", rid)
				}
				if err := w.Store.RecordNotifyDelivery(ctx, projectID, channel, target, last.Success, last.StatusCode, len(history), last.Error); err != nil {
					w.Log.Warn("record notify delivery", "err", err, "channel", channel)
				}
				if last.Success {
					if err := w.Store.MarkAlertFired(ctx, rule.ID); err != nil {
						w.Log.Warn("mark alert fired", "err", err, "rule", rid)
					}
				} else {
					w.Store.LogAlertSkip(ctx, projectID, &issueID, &rid, kind, "error", last.Error)
				}
			}
		}
	}

	if !routesMatched && !legacyConfigured {
		w.notifyChannelsForIssue(ctx, projectID, issueID, kind, payload, "")
	}

	// On-call: annotate payload and page whoever is on shift.
	oncall, oncallErr := w.Store.WhoIsOnCall(ctx, projectID, time.Now().UTC())
	if oncallErr != nil {
		w.Log.Warn("resolve on-call recipients", "project", projectID, "err", oncallErr)
	}
	if oncallErr == nil && len(oncall) > 0 {
		payload["oncall"] = oncall
		// Prefer project email channel config for SMTP
		var smtpCfg map[string]any
		if chs, err := w.Store.ListChannels(ctx, projectID); err != nil {
			w.Log.Warn("list channels for on-call notification", "project", projectID, "err", err)
		} else if chs != nil {
			for _, ch := range chs {
				if k, _ := ch["kind"].(string); strings.EqualFold(k, "email") {
					if id, ok := ch["id"].(uuid.UUID); ok {
						if _, _, secret, conf, err := w.Store.GetChannel(ctx, projectID, id); err == nil {
							_ = json.Unmarshal(conf, &smtpCfg)
							if smtpCfg == nil {
								smtpCfg = map[string]any{}
							}
							if secret != "" {
								smtpCfg["password"] = secret
							}
						} else {
							w.Log.Warn("load email channel for on-call notification", "project", projectID, "channel", id, "err", err)
						}
					}
				}
			}
		}
		for _, email := range oncall {
			ok := false
			if smtpCfg != nil {
				cfg := map[string]any{}
				for k, v := range smtpCfg {
					cfg[k] = v
				}
				cfg["to"] = email
				res, _ := notify.DeliverWithRetry(ctx, "email", "", "", cfg, payload, notify.Options{MaxAttempts: 2})
				ok = res.Success
			}
			w.Store.LogEscalationFire(ctx, projectID, &issueID, nil, 0, "oncall:"+email, ok)
		}
	}

	// Escalation policies: level 0 immediate webhooks from policy levels JSON.
	policies, policiesErr := w.Store.ListEscalationPolicies(ctx, projectID)
	if policiesErr != nil {
		w.Log.Warn("list escalation policies", "project", projectID, "err", policiesErr)
	} else {
		for _, pol := range policies {
			if !pol.Enabled {
				continue
			}
			// Validate policy ID
			if pol.ID == uuid.Nil {
				w.Log.Warn("skipping escalation policy with nil ID", "policy", pol.ID)
				continue
			}
			var levels []map[string]any
			if err := json.Unmarshal(pol.Levels, &levels); err != nil {
				w.Log.Warn("invalid escalation policy levels JSON", "policy", pol.ID, "err", err)
				continue
			}
			for li, lvl := range levels {
				delay := 0
				if d, ok := lvl["delay_sec"].(float64); ok {
					delay = int(d)
					if delay < 0 {
						w.Log.Warn("skipping escalation level with negative delay", "policy", pol.ID, "level", li)
						continue
					}
				}
				// Validate level_cfg has at least webhooks or emails
				if _, hasWebhooks := lvl["webhooks"]; !hasWebhooks {
					if _, hasEmails := lvl["emails"]; !hasEmails {
						w.Log.Warn("skipping escalation level without webhooks or emails", "policy", pol.ID, "level", li)
						continue
					}
				}
				if delay > 0 {
					// schedule delayed escalation step
					step := map[string]any{
						"project_id": projectID.String(),
						"issue_id":   issueID.String(),
						"policy_id":  pol.ID.String(),
						"level":      li,
					}
					if err := w.Store.EnqueueJobDelayed(ctx, "notify_escalation", step, time.Duration(delay)*time.Second); err != nil {
						w.Log.Warn("enqueue delayed escalation", "err", err, "delay", delay)
					}
					continue
				}
				w.fireEscalationLevel(ctx, projectID, issueID, pol.ID, li, lvl, payload)
			}
		}
	}
	return nil
}

func (w *Worker) buildIssueNotification(ctx context.Context, projectID, issueID uuid.UUID, kind string, eventID uuid.UUID) (map[string]any, notify.Event, error) {
	issue, err := w.Store.GetIssueForWorker(ctx, projectID, issueID)
	if err != nil {
		return nil, notify.Event{}, err
	}
	var event *store.Event
	if eventID != uuid.Nil {
		e, err := w.Store.GetEventByID(ctx, eventID)
		if err != nil {
			return nil, notify.Event{}, err
		}
		if e.ProjectID != projectID || e.IssueID == nil || *e.IssueID != issueID {
			return nil, notify.Event{}, fmt.Errorf("notification event does not belong to issue")
		}
		event = &e
	} else {
		events, err := w.Store.ListEventsByIssueInProject(ctx, projectID, issueID, 1)
		if err != nil {
			return nil, notify.Event{}, err
		}
		if len(events) > 0 {
			event = &events[0]
		}
	}

	evidence := notify.Evidence{}
	routeEvent := notify.Event{
		Severity: issue.Severity,
		Type:     kind,
		Acked:    issue.AcknowledgedAt != nil,
		At:       time.Now().UTC(),
	}
	if event != nil {
		evidence.EventID = event.ID.String()
		evidence.LEPHash = event.RawHash
		var decoded decode.Decoded
		if err := json.Unmarshal(event.Decoded, &decoded); err != nil {
			return nil, notify.Event{}, fmt.Errorf("decode issue event for notification: %w", err)
		}
		routeEvent.DeviceGroup = decoded.Identity.Product
		routeEvent.Release = decoded.Identity.FirmwareVersion
		if routeEvent.Release == "" {
			routeEvent.Release = decoded.Identity.BuildID
		}
	}

	payload := notify.WithEvidence(map[string]any{
		"type":       kind,
		"issue":      issue,
		"project_id": projectID.String(),
	}, evidence)
	if owner, runbookURL, ok := w.Store.MatchRunbook(ctx, projectID, issue.Fingerprint); ok {
		payload["owner"] = owner
		payload["runbook_url"] = runbookURL
	}
	return payload, routeEvent, nil
}

func (w *Worker) notifyRoute(ctx context.Context, projectID, issueID uuid.UUID, kind string, route notify.Route, payload map[string]any) {
	if w.Store.IsIssueSilenced(ctx, projectID, issueID) {
		return
	}
	if route.Target != "" {
		result, history := notify.DeliverWithRetry(ctx, route.Channel, route.Target, "", nil, payload, notify.Options{MaxAttempts: 4, BaseDelay: 500 * time.Millisecond})
		if err := w.Store.RecordNotifyDelivery(ctx, projectID, route.Channel, route.Target, result.Success, result.StatusCode, len(history), result.Error); err != nil {
			w.Log.Warn("record route delivery", "err", err, "route", route.Name)
		}
		if !result.Success {
			w.Log.Error("route delivery failed", "route", route.Name, "channel", route.Channel, "err", result.Error)
		}
		return
	}
	w.notifyChannelsForIssue(ctx, projectID, issueID, kind, payload, route.Channel)
}

// notifyChannelsForIssue fans out notifications to all enabled notification_channels
// for the given issue kind. This is separated from notifyIssue to allow error handling
// at the ListChannels call site.
func (w *Worker) notifyChannelsForIssue(ctx context.Context, projectID, issueID uuid.UUID, kind string, payload map[string]any, onlyChannel string) {
	if w.Store.IsIssueSilenced(ctx, projectID, issueID) {
		return
	}
	channels, err := w.Store.ListChannels(ctx, projectID)
	if err != nil {
		w.Log.Error("list notification channels", "project", projectID, "err", err)
		return
	}
	for _, ch := range channels {
		if en, _ := ch["enabled"].(bool); !en {
			continue
		}
		id, _ := ch["id"].(uuid.UUID)
		if id == uuid.Nil {
			if s, ok := ch["id"].(string); ok {
				id, _ = uuid.Parse(s)
			}
		}
		if id == uuid.Nil {
			continue
		}
		kindCh, _, secret, conf, err := w.Store.GetChannel(ctx, projectID, id)
		kindCh = strings.ToLower(kindCh)
		if err != nil {
			w.Log.Warn("get channel failed", "channel", id, "err", err)
			continue
		}
		if onlyChannel != "" && kindCh != strings.ToLower(onlyChannel) {
			continue
		}
		var cfg map[string]any
		if err := json.Unmarshal(conf, &cfg); err != nil {
			w.Log.Warn("decode notification channel config", "project", projectID, "channel", id, "err", err)
			continue
		}
		if cfg == nil {
			cfg = map[string]any{}
		}
		thread, err := w.Store.GetNotifyThread(ctx, projectID, issueID, kindCh)
		if err != nil {
			w.Log.Warn("get notify thread", "err", err, "channel", kindCh)
		}
		switch kindCh {
		case "slack":
			if thread != "" {
				cfg["thread_ts"] = thread
			}
		case "discord":
			if thread != "" {
				cfg["message_id"] = thread
			}
		}
		res, hist := notify.DeliverWithRetry(ctx, kindCh, strCfg(cfg, "webhook_url"), secret, cfg, payload, notify.Options{
			MaxAttempts: 4,
			BaseDelay:   500 * time.Millisecond,
			Template:    strCfg(cfg, "template"),
		})
		if res.Success {
			if threadID := notify.ParseThreadID(kindCh, res.Body); threadID != "" {
				if err := w.Store.SaveNotifyThread(ctx, projectID, issueID, kindCh, threadID); err != nil {
					w.Log.Warn("save notify thread", "err", err, "channel", kindCh)
				}
			}
		}
		if err := w.Store.RecordWebhook(ctx, projectID, nil, kind, kindCh, res.StatusCode, res.Success, res.Body+res.Error, payload); err != nil {
			w.Log.Warn("record webhook (channel)", "err", err, "channel", kindCh)
		}
		if err := w.Store.RecordNotifyDelivery(ctx, projectID, kindCh, strCfg(cfg, "webhook_url"), res.Success, res.StatusCode, len(hist), res.Error); err != nil {
			w.Log.Warn("record notify delivery (channel)", "err", err, "channel", kindCh)
		}
	}
}

func strCfg(m map[string]any, k string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}

func toAnalysisFrames(in []symbolicate.Frame) []analysis.Frame {
	out := make([]analysis.Frame, len(in))
	for i, f := range in {
		out[i] = analysis.Frame{Address: f.Address, Function: f.Function, File: f.File, Line: f.Line, Inline: f.Inline}
	}
	return out
}
