package store

import "testing"

func TestMatchRunbook(t *testing.T) {
	if !runbookMatches("fp-123", "fp-123") {
		t.Fatal("exact fingerprint should match")
	}
	if !runbookMatches("fp-*", "fp-123") {
		t.Fatal("prefix glob should match")
	}
	if !runbookMatches("*", "anything") {
		t.Fatal("catch-all should match")
	}
	if runbookMatches("other", "fp-123") {
		t.Fatal("non-matching pattern should not match")
	}
}
