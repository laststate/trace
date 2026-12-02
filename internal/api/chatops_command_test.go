package api

import "testing"

func TestParseSlackCommand(t *testing.T) {
	tests := []struct {
		name, cmd, text, wantAction, wantID, wantOption string
	}{
		{"issue", "/trace", "issue 11111111-1111-1111-1111-111111111111", "issue", "11111111-1111-1111-1111-111111111111", ""},
		{"silence", "/trace", "silence fp-123 2h", "silence", "fp-123", "2h"},
		{"oncall", "/trace", "oncall", "oncall", "", ""},
		{"fleet", "/trace", "fleet v1.2.3", "fleet", "", "v1.2.3"},
		{"silence-default", "/trace", "silence fp-123", "silence", "fp-123", "1h"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := parseSlackCommand(tc.cmd, tc.text, "U1", "C1")
			if a.Action != tc.wantAction || a.IssueID != tc.wantID || a.Option != tc.wantOption {
				t.Fatalf("got %+v, want action=%s id=%s option=%s", a, tc.wantAction, tc.wantID, tc.wantOption)
			}
		})
	}
}
