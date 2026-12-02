package notify

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestTelegramValidatesConfig(t *testing.T) {
	r := Deliver(context.Background(), "telegram", "", "", map[string]any{}, map[string]any{"type": "new_issue"})
	if r.Success || r.Error == "" {
		t.Fatalf("expected config error, got %+v", r)
	}
}

func TestTelegramTextTruncates4096Runes(t *testing.T) {
	text := telegramText(map[string]any{
		"type":    "new_issue",
		"summary": strings.Repeat("é", 5000),
	})
	if got := utf8.RuneCountInString(text); got > 4096 {
		t.Fatalf("text has %d runes, want <= 4096", got)
	}
}

func TestTelegramThrottleIsPerChat(t *testing.T) {
	previous := telegramInterval
	telegramInterval = 40 * time.Millisecond
	defer func() { telegramInterval = previous }()
	resetTelegramLimiter()

	ctx := context.Background()
	start := time.Now()
	_ = waitForChat(ctx, "chat-a")
	_ = waitForChat(ctx, "chat-a")
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Fatalf("same chat did not throttle: %v", elapsed)
	}

	resetTelegramLimiter()
	start = time.Now()
	_ = waitForChat(ctx, "chat-a")
	_ = waitForChat(ctx, "chat-b")
	if elapsed := time.Since(start); elapsed > 20*time.Millisecond {
		t.Fatalf("different chats should not wait: %v", elapsed)
	}
}
