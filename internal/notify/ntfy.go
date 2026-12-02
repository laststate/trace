package notify

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/laststate/trace/internal/webhook"
)

func sendNtfy(ctx context.Context, config map[string]any, payload any) Result {
	topic := str(config, "topic", "")
	if topic == "" {
		return Result{Channel: "ntfy", Error: "topic required"}
	}
	server := strings.TrimRight(str(config, "server", "https://ntfy.sh"), "/")
	api := server + "/" + topic
	if err := webhook.ValidateURL(api); err != nil {
		return Result{Channel: "ntfy", Error: err.Error()}
	}
	flat := flattenPayload(payload)
	body := []byte(truncate(flat["summary"], 4000))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api, bytes.NewReader(body))
	if err != nil {
		return Result{Channel: "ntfy", Error: err.Error()}
	}
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Title", truncate(flat["title"], 250))
	req.Header.Set("Priority", ntfyPriority(flat["severity"]))
	if tags := flat["severity"]; tags != "" {
		req.Header.Set("Tags", tags)
	}
	if token := str(config, "token", ""); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return Result{Channel: "ntfy", Error: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	return Result{Channel: "ntfy", StatusCode: resp.StatusCode, Body: string(b), Success: resp.StatusCode >= 200 && resp.StatusCode < 300, RetryAfter: parseRetryAfter(resp.Header)}
}

func ntfyPriority(severity string) string {
	switch severity {
	case "fatal", "critical":
		return "urgent"
	case "error":
		return "high"
	case "info", "debug":
		return "low"
	default:
		return "default"
	}
}

func sendPushover(ctx context.Context, config map[string]any, payload any) Result {
	token := str(config, "token", "")
	user := str(config, "user", "")
	if token == "" || user == "" {
		return Result{Channel: "pushover", Error: "token and user required"}
	}
	api := "https://api.pushover.net/1/messages.json"
	if err := webhook.ValidateURL(api); err != nil {
		return Result{Channel: "pushover", Error: err.Error()}
	}
	flat := flattenPayload(payload)
	form := url.Values{
		"token":   {token},
		"user":    {user},
		"message": {truncate(flat["summary"], 1024)},
		"title":   {truncate(flat["title"], 250)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api, strings.NewReader(form.Encode()))
	if err != nil {
		return Result{Channel: "pushover", Error: err.Error()}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := httpClient.Do(req)
	if err != nil {
		return Result{Channel: "pushover", Error: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	return Result{Channel: "pushover", StatusCode: resp.StatusCode, Body: string(b), Success: resp.StatusCode >= 200 && resp.StatusCode < 300, RetryAfter: parseRetryAfter(resp.Header)}
}
