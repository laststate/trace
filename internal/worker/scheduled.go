package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/laststate/trace/internal/notify"
	"github.com/laststate/trace/internal/statuspage"
	"github.com/laststate/trace/internal/store"
	"github.com/laststate/trace/internal/webhook"
)

func (w *Worker) buildAndDeliverDigest(ctx context.Context, projectID uuid.UUID, scheduleKey string, windowEnd time.Time, window time.Duration) error {
	windowEnd = windowEnd.UTC()
	channels, err := w.Store.ListChannels(ctx, projectID)
	if err != nil {
		return fmt.Errorf("list digest channels: %w", err)
	}
	var failures []string
	for _, channel := range channels {
		enabled, _ := channel["enabled"].(bool)
		if !enabled {
			continue
		}
		id, err := channelID(channel["id"])
		if err != nil {
			return fmt.Errorf("digest channel id: %w", err)
		}
		kind, _, secret, rawConfig, err := w.Store.GetChannel(ctx, projectID, id)
		if err != nil {
			return fmt.Errorf("load digest channel %s: %w", id, err)
		}
		var config map[string]any
		if err := json.Unmarshal(rawConfig, &config); err != nil {
			return fmt.Errorf("decode digest channel %s config: %w", id, err)
		}
		if config == nil {
			config = map[string]any{}
		}
		digestEnabled, _ := config["daily_digest"].(bool)
		if !digestEnabled {
			continue
		}
		channelWindow, err := digestWindowFromConfig(config, window)
		if err != nil {
			return fmt.Errorf("digest channel %s window: %w", id, err)
		}
		snapshot, err := w.Store.DigestSnapshot(ctx, projectID, windowEnd.Add(-channelWindow), windowEnd, 5)
		if err != nil {
			return fmt.Errorf("build digest data for channel %s: %w", id, err)
		}
		body := notify.BuildDigest(notify.DigestData{
			Window:         channelWindow,
			TopRegressions: snapshot.TopRegressions,
			NewFatal:       snapshot.NewFatal,
			TotalEvents:    snapshot.TotalEvents,
			FleetHealth:    snapshot.FleetHealth,
		})
		done, err := w.Store.ScheduledDeliveryComplete(ctx, projectID, "build_digest", scheduleKey, id)
		if err != nil {
			return fmt.Errorf("check digest delivery %s: %w", id, err)
		}
		if done {
			continue
		}
		payload := map[string]any{
			"type": "daily_digest", "project_id": projectID.String(),
			"schedule_key": scheduleKey, "digest": body,
		}
		target := stringConfig(config, "webhook_url")
		result, history := notify.DeliverWithRetry(ctx, strings.ToLower(kind), target, secret, config, payload, notify.Options{
			MaxAttempts: 4, BaseDelay: 500 * time.Millisecond, MaxDelay: 8 * time.Second,
			Template: stringConfig(config, "template"),
		})
		if err := w.Store.RecordNotifyDelivery(ctx, projectID, kind, target, result.Success, result.StatusCode, len(history), result.Error); err != nil {
			w.Log.Warn("record digest delivery", "project", projectID, "channel", id, "err", err)
		}
		if !result.Success {
			failures = append(failures, fmt.Sprintf("channel %s: %s", id, result.Error))
			continue
		}
		if err := w.Store.MarkScheduledDeliveryComplete(ctx, projectID, "build_digest", scheduleKey, id); err != nil {
			failures = append(failures, fmt.Sprintf("channel %s: record completion: %v", id, err))
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("daily digest delivery incomplete: %s", strings.Join(failures, "; "))
	}
	return nil
}

func digestWindowFromConfig(config map[string]any, fallback time.Duration) (time.Duration, error) {
	value, configured := config["daily_digest_window_hours"]
	if !configured {
		if fallback < time.Hour || fallback > 168*time.Hour || fallback%time.Hour != 0 {
			return 0, fmt.Errorf("default window must be a whole number of hours between 1 and 168")
		}
		return fallback, nil
	}
	var hours int
	switch value := value.(type) {
	case float64:
		if value != float64(int(value)) {
			return 0, fmt.Errorf("window must be a whole number of hours")
		}
		hours = int(value)
	case int:
		hours = value
	default:
		return 0, fmt.Errorf("window must be an integer number of hours")
	}
	if hours < 1 || hours > 168 {
		return 0, fmt.Errorf("window must be between 1 and 168 hours")
	}
	return time.Duration(hours) * time.Hour, nil
}

func channelID(value any) (uuid.UUID, error) {
	switch v := value.(type) {
	case uuid.UUID:
		if v == uuid.Nil {
			return uuid.Nil, fmt.Errorf("empty channel id")
		}
		return v, nil
	case string:
		id, err := uuid.Parse(v)
		if err != nil {
			return uuid.Nil, err
		}
		return id, nil
	default:
		return uuid.Nil, fmt.Errorf("unsupported channel id type %T", value)
	}
}

func stringConfig(config map[string]any, key string) string {
	value, _ := config[key].(string)
	return value
}

func (w *Worker) refreshStatusPage(ctx context.Context, projectID uuid.UUID) error {
	page, err := w.Store.StatusPageForProject(ctx, projectID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load status page settings: %w", err)
	}
	if !page.Enabled {
		return nil
	}
	signals, err := w.Store.StatusSignals(ctx, projectID, w.now().Add(-time.Hour))
	if err != nil {
		return fmt.Errorf("load status signals: %w", err)
	}
	components, err := w.Store.ListStatusComponents(ctx, projectID)
	if err != nil {
		return fmt.Errorf("list status components: %w", err)
	}
	derivedSignals := statuspage.Signals{
		DurableRate: signals.DurableRate,
		QueueLag:    signals.QueueLag,
		CrashRate:   signals.CrashRate,
		Ready:       signals.Ready,
	}
	for _, component := range components {
		thresholds := statuspage.Thresholds{}
		if len(component.Thresholds) > 0 {
			if err := json.Unmarshal(component.Thresholds, &thresholds); err != nil {
				return fmt.Errorf("decode thresholds for component %q: %w", component.Name, err)
			}
		}
		derived := statuspage.Derive(derivedSignals, thresholds)
		if _, err := w.Store.ApplyDerivedComponentStatus(ctx, projectID, component.ID, derived); err != nil {
			return fmt.Errorf("apply derived status to component %q: %w", component.Name, err)
		}
	}
	if err := w.Store.RefreshPublicStatusPage(ctx); err != nil {
		return fmt.Errorf("refresh public crash projection: %w", err)
	}
	return nil
}

func (w *Worker) deliverStatusAnnouncement(ctx context.Context, projectID, updateID uuid.UUID) error {
	announcement, err := w.Store.GetStatusAnnouncement(ctx, projectID, updateID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load status announcement: %w", err)
	}
	payload := map[string]any{
		"type": "status_update", "title": announcement.Incident,
		"severity": announcement.Status, "summary": announcement.Message,
		"url":         "/status/" + announcement.PageSlug,
		"status_page": announcement.PageTitle, "updated_at": announcement.CreatedAt,
	}
	subscribers, err := w.Store.ListStatusSubscribers(ctx, projectID)
	if err != nil {
		return fmt.Errorf("list status subscribers: %w", err)
	}
	channels, err := w.Store.ListChannels(ctx, projectID)
	if err != nil {
		return fmt.Errorf("list status announcement channels: %w", err)
	}
	var emailChannel *statusChannel
	type selectedChannel struct {
		id     uuid.UUID
		kind   string
		secret string
		config map[string]any
	}
	selected := make([]selectedChannel, 0)
	for _, row := range channels {
		enabled, _ := row["enabled"].(bool)
		if !enabled {
			continue
		}
		id, err := channelID(row["id"])
		if err != nil {
			return fmt.Errorf("status announcement channel id: %w", err)
		}
		kind, _, secret, rawConfig, err := w.Store.GetChannel(ctx, projectID, id)
		if err != nil {
			return fmt.Errorf("load status announcement channel %s: %w", id, err)
		}
		var config map[string]any
		if err := json.Unmarshal(rawConfig, &config); err != nil {
			return fmt.Errorf("decode status announcement channel %s config: %w", id, err)
		}
		if config == nil {
			config = map[string]any{}
		}
		if strings.EqualFold(kind, "email") && emailChannel == nil {
			emailChannel = &statusChannel{id: id, secret: secret, config: config}
		}
		statusEnabled, _ := config["status_announcements"].(bool)
		if statusEnabled {
			selected = append(selected, selectedChannel{id: id, kind: strings.ToLower(kind), secret: secret, config: config})
		}
	}
	if len(subscribers) > 0 && emailChannel == nil {
		return fmt.Errorf("status subscribers exist but no enabled email channel is configured")
	}
	var failures []string
	for _, subscriber := range subscribers {
		done, err := w.Store.StatusSubscriberDeliveryComplete(ctx, subscriber.ID, updateID)
		if err != nil {
			return fmt.Errorf("check subscriber delivery: %w", err)
		}
		if done {
			continue
		}
		config := cloneConfig(emailChannel.config)
		config["to"] = subscriber.Email
		if emailChannel.secret != "" {
			config["password"] = emailChannel.secret
		}
		result, history := notify.DeliverWithRetry(ctx, "email", "", "", config, payload, notify.Options{MaxAttempts: 3})
		if err := w.Store.RecordNotifyDelivery(ctx, projectID, "email", subscriber.Email, result.Success, result.StatusCode, len(history), result.Error); err != nil {
			w.Log.Warn("record status subscriber delivery", "project", projectID, "err", err)
		}
		if !result.Success {
			failures = append(failures, fmt.Sprintf("subscriber %s: %s", subscriber.ID, result.Error))
			continue
		}
		if err := w.Store.MarkStatusSubscriberDelivery(ctx, subscriber.ID, updateID); err != nil {
			failures = append(failures, fmt.Sprintf("subscriber %s: record completion: %v", subscriber.ID, err))
		}
	}
	deliveryKey := updateID.String()
	for _, channel := range selected {
		done, err := w.Store.ScheduledDeliveryComplete(ctx, projectID, "status_announcement", deliveryKey, channel.id)
		if err != nil {
			return fmt.Errorf("check status channel delivery: %w", err)
		}
		if done {
			continue
		}
		target := stringConfig(channel.config, "webhook_url")
		var success bool
		var statusCode int
		var deliveryErr error
		if channel.kind == "webhook" {
			result, err := webhook.Send(ctx, target, channel.secret, payload)
			deliveryErr = err
			success, statusCode = result.Success, result.StatusCode
			if err == nil && !success {
				deliveryErr = fmt.Errorf("webhook returned HTTP %d", statusCode)
			}
		} else {
			result, history := notify.DeliverWithRetry(ctx, channel.kind, target, channel.secret, channel.config, payload, notify.Options{
				MaxAttempts: 3, BaseDelay: 500 * time.Millisecond, MaxDelay: 8 * time.Second,
			})
			success, statusCode, deliveryErr = result.Success, result.StatusCode, nil
			if !result.Success {
				deliveryErr = fmt.Errorf("%s", result.Error)
			}
			if err := w.Store.RecordNotifyDelivery(ctx, projectID, channel.kind, target, result.Success, result.StatusCode, len(history), result.Error); err != nil {
				w.Log.Warn("record status announcement channel", "channel", channel.id, "err", err)
			}
		}
		if deliveryErr != nil || !success {
			failures = append(failures, fmt.Sprintf("channel %s: %v", channel.id, deliveryErr))
			continue
		}
		if err := w.Store.MarkScheduledDeliveryComplete(ctx, projectID, "status_announcement", deliveryKey, channel.id); err != nil {
			failures = append(failures, fmt.Sprintf("channel %s: record completion: %v", channel.id, err))
		}
		if channel.kind == "webhook" {
			if err := w.Store.RecordNotifyDelivery(ctx, projectID, channel.kind, target, success, statusCode, 1, ""); err != nil {
				w.Log.Warn("record status webhook delivery", "channel", channel.id, "err", err)
			}
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("status announcement incomplete: %s", strings.Join(failures, "; "))
	}
	return nil
}

type statusChannel struct {
	id     uuid.UUID
	secret string
	config map[string]any
}

func cloneConfig(in map[string]any) map[string]any {
	out := make(map[string]any, len(in)+2)
	for key, value := range in {
		out[key] = value
	}
	return out
}
