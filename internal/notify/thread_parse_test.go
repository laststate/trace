package notify

import "testing"

func TestParseThreadID(t *testing.T) {
	if got := ParseThreadID("slack", `{"ok":true,"ts":"1700000000.000100"}`); got != "1700000000.000100" {
		t.Fatalf("slack thread = %q", got)
	}
	if got := ParseThreadID("discord", `{"id":"987654321"}`); got != "987654321" {
		t.Fatalf("discord message = %q", got)
	}
	if got := ParseThreadID("telegram", `{"result":{"message_id":42}}`); got != "" {
		t.Fatalf("unsupported channel should have no thread id, got %q", got)
	}
}
