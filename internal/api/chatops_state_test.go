package api

import (
	"testing"
	"time"
)

func TestParseSilenceDuration(t *testing.T) {
	d, err := parseSilenceDuration("2h")
	if err != nil || d != 2*time.Hour {
		t.Fatalf("got %v, %v; want 2h", d, err)
	}
	if _, err := parseSilenceDuration("not-a-duration"); err == nil {
		t.Fatal("expected error for invalid duration")
	}
}

func TestChatActionPayloadCarriesSilenceValue(t *testing.T) {
	// Discord encodes optional duration after the second colon; parsing must
	// not mistake it for part of the issue id.
	a, err := parseDiscordAction([]byte(`{"type":3,"data":{"custom_id":"silence:11111111-1111-1111-1111-111111111111:2h"}}`))
	if err != nil {
		t.Fatal(err)
	}
	const want = "11111111-1111-1111-1111-111111111111"
	if a.IssueID != want {
		t.Fatalf("issue id = %q, want %q", a.IssueID, want)
	}
	if a.Option != "2h" {
		t.Fatalf("option = %q, want 2h", a.Option)
	}
}
