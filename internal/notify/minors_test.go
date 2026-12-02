package notify

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateRuneSafe(t *testing.T) {
	s := strings.Repeat("é", 300) + strings.Repeat("x", 50)
	got := truncate(s, 250)
	if utf8.RuneCountInString(got) != 250 {
		t.Fatalf("truncate produced %d runes, want 250", utf8.RuneCountInString(got))
	}
	if !utf8.ValidString(got) {
		t.Fatal("truncate produced invalid UTF-8")
	}
}

func TestStringsLowerRemoved(t *testing.T) {
	// mapSeverityPD must lowercase without a custom helper.
	if mapSeverityPD("FATAL") != "critical" {
		t.Fatalf("mapSeverityPD(FATAL) = %q", mapSeverityPD("FATAL"))
	}
}
