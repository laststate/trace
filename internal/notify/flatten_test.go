package notify

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/laststate/trace/internal/store"
)

func TestFlattenPayloadHandlesStoreIssue(t *testing.T) {
	id := uuid.New()
	payload := map[string]any{
		"type": "new_fatal_issue",
		"issue": store.Issue{
			ID: id, Title: "HardFault in main", Severity: "fatal", Fingerprint: "fp",
			EventCount: 9, ProbableCause: "null deref", Status: "open",
			FirstSeen: time.Now(), LastSeen: time.Now(),
		},
	}
	m := flattenPayload(payload)
	if m["title"] != "HardFault in main" {
		t.Fatalf("title = %q", m["title"])
	}
	if m["severity"] != "fatal" {
		t.Fatalf("severity = %q", m["severity"])
	}
	if m["summary"] != "null deref" {
		t.Fatalf("summary = %q, want probable_cause", m["summary"])
	}
	if m["issue_id"] != id.String() {
		t.Fatalf("issue_id = %q, want %s", m["issue_id"], id.String())
	}
}
