package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/laststate/trace/internal/webhook"
)

const telegramLimit = 4096

// Telegram allows one message per second per chat. The limiter is per chat so
// one busy incident does not throttle unrelated ones.
var telegramInterval = time.Second
var telegramLimiter = struct {
	sync.Mutex
	last map[string]time.Time
}{last: make(map[string]time.Time)}

func resetTelegramLimiter() {
	telegramLimiter.Lock()
	defer telegramLimiter.Unlock()
	telegramLimiter.last = make(map[string]time.Time)
}

func waitForChat(ctx context.Context, chat string) error {
	telegramLimiter.Lock()
	now := time.Now()
	wait := telegramInterval - now.Sub(telegramLimiter.last[chat])
	if wait > 0 {
		telegramLimiter.last[chat] = now.Add(wait)
	} else {
		telegramLimiter.last[chat] = now
	}
	telegramLimiter.Unlock()
	if wait <= 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(wait):
		return nil
	}
}

func telegramText(payload any) string {
	f := flattenPayload(payload)
	text := fmt.Sprintf("<b>%s</b> [%s]\n%s", html.EscapeString(f["title"]), html.EscapeString(f["severity"]), html.EscapeString(f["summary"]))
	if utf8.RuneCountInString(text) > telegramLimit {
		text = string([]rune(text)[:telegramLimit])
	}
	return text
}

func sendTelegram(ctx context.Context, config map[string]any, payload any) Result {
	token := str(config, "bot_token", "")
	chat := str(config, "chat_id", "")
	if token == "" || chat == "" {
		return Result{Channel: "telegram", Error: "bot_token and chat_id required"}
	}
	api := str(config, "api_url", "")
	if api == "" {
		api = "https://api.telegram.org/bot" + url.PathEscape(token) + "/sendMessage"
	}
	if err := webhook.ValidateURL(api); err != nil {
		return Result{Channel: "telegram", Error: err.Error()}
	}
	if err := waitForChat(ctx, chat); err != nil {
		return Result{Channel: "telegram", Error: err.Error()}
	}

	body, err := json.Marshal(map[string]any{
		"chat_id":    chat,
		"text":       telegramText(payload),
		"parse_mode": "HTML",
	})
	if err != nil {
		return Result{Channel: "telegram", Error: err.Error()}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api, bytes.NewReader(body))
	if err != nil {
		return Result{Channel: "telegram", Error: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return Result{Channel: "telegram", Error: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	return Result{
		Channel: "telegram", StatusCode: resp.StatusCode, Body: string(b),
		Success:    resp.StatusCode >= 200 && resp.StatusCode < 300,
		RetryAfter: parseRetryAfter(resp.Header),
	}
}
