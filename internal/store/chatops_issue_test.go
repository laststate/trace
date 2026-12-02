package store

import "testing"

func TestChatFingerprint(t *testing.T) {
	a := chatFingerprint("HardFault in main")
	b := chatFingerprint("HardFault in main")
	if a == "" || a != b {
		t.Fatalf("fingerprint not stable: %q vs %q", a, b)
	}
	if chatFingerprint("x") == chatFingerprint("y") {
		t.Fatal("different titles must produce different fingerprints")
	}
}
