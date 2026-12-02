package postmortem

import "testing"

func TestMinimalMarkdown(t *testing.T) {
	md := MinimalMarkdown(IssueData{
		ID: "abc", Title: "HardFault in main", Severity: "fatal", Fingerprint: "fp1",
		EventCount: 9, AffectedDevices: 2, FirstSeen: "2026-12-01T10:00:00Z", LastSeen: "2026-12-01T11:00:00Z",
	})
	for _, want := range []string{"# HardFault in main", "fatal", "fp1", "Events | 9", "Affected devices | 2", "2026-12-01T10:00:00Z"} {
		if !contains(md, want) {
			t.Fatalf("postmortem missing %q:\n%s", want, md)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
