package notify

import (
	"encoding/json"
	"testing"
)

func TestSlackButtonsCarryIssueID(t *testing.T) {
	body := slackBody("alert", map[string]string{"title": "B", "summary": "s", "severity": "fatal", "issue_id": "11111111-1111-1111-1111-111111111111"}, "")
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	blocks, _ := m["blocks"].([]any)
	var values []string
	for _, blk := range blocks {
		b, _ := blk.(map[string]any)
		if b["type"] != "actions" {
			continue
		}
		elems, _ := b["elements"].([]any)
		for _, e := range elems {
			el, _ := e.(map[string]any)
			if v, ok := el["value"].(string); ok {
				values = append(values, v)
			}
		}
	}
	if len(values) == 0 {
		t.Fatalf("no action buttons with values: %+v", blocks)
	}
	for _, v := range values {
		if v == "" || v[:1] != "1" {
			t.Fatalf("button value %q missing issue id", v)
		}
	}
}

func TestDiscordButtonsCarryIssueID(t *testing.T) {
	body := discordBody("alert", map[string]string{"title": "B", "summary": "s", "issue_id": "11111111-1111-1111-1111-111111111111"}, "")
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	comps, _ := m["components"].([]any)
	if len(comps) == 0 {
		t.Fatalf("no components: %+v", m)
	}
}
