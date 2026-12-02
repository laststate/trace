package notify

import (
	"context"
	"strings"
	"testing"
)

func TestNtfyTargetValidatesConfig(t *testing.T) {
	r := Deliver(context.Background(), "ntfy", "", "", map[string]any{}, map[string]any{"type": "x"})
	if r.Success || strings.Contains(r.Error, "unknown channel") || r.Error == "" {
		t.Fatalf("ntfy should be a known channel with config error, got %+v", r)
	}
	r = Deliver(context.Background(), "pushover", "", "", map[string]any{}, map[string]any{"type": "x"})
	if r.Success || strings.Contains(r.Error, "unknown channel") || r.Error == "" {
		t.Fatalf("pushover should be a known channel with config error, got %+v", r)
	}
}
