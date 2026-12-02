package notify

import "testing"

func TestWithEvidenceAttachesLEPHashAndHIL(t *testing.T) {
	payload := map[string]any{"type": "new_fatal_issue", "issue": map[string]any{"id": "x"}}
	ev := Evidence{LEPHash: "sha256:abc", HILReference: "hil://device/7/run/42"}
	got := WithEvidence(payload, ev)
	m, ok := got["evidence"].(Evidence)
	if !ok {
		t.Fatalf("evidence missing: %+v", got)
	}
	if m.LEPHash != "sha256:abc" || m.HILReference != "hil://device/7/run/42" {
		t.Fatalf("evidence = %+v", m)
	}
	// original payload must not be mutated
	if _, present := payload["evidence"]; present {
		t.Fatal("original payload mutated")
	}
}

func TestWithEvidenceOmitsEmptyEvidence(t *testing.T) {
	payload := map[string]any{"type": "new_issue"}
	got := WithEvidence(payload, Evidence{})
	if _, present := got["evidence"]; present {
		t.Fatalf("empty evidence should be omitted: %+v", got)
	}
}
