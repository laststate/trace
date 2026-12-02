package notify

import (
	"encoding/json"
	"testing"
)

func TestSlackBodyIncludesThreadTS(t *testing.T) {
	body := slackBody("alert", map[string]string{"title": "Boom", "summary": "fatal", "severity": "fatal"}, "123.456")
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got["thread_ts"] != "123.456" {
		t.Fatalf("thread_ts = %v, want 123.456", got["thread_ts"])
	}
}

func TestDiscordBodyIncludesMessageReference(t *testing.T) {
	body := discordBody("alert", map[string]string{"title": "Boom", "summary": "fatal"}, "999")
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	ref, ok := got["message_reference"].(map[string]any)
	if !ok || ref["message_id"] != "999" {
		t.Fatalf("message_reference = %v, want message_id 999", got["message_reference"])
	}
}
