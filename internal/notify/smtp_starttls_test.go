package notify

import "testing"

func TestStartTLSRequiredWhenAuthSet(t *testing.T) {
	if err := requireStartTLS("user", false); err == nil {
		t.Fatal("auth without STARTTLS must be rejected")
	}
	if err := requireStartTLS("user", true); err != nil {
		t.Fatalf("auth with STARTTLS rejected: %v", err)
	}
	if err := requireStartTLS("", false); err != nil {
		t.Fatalf("no auth should not require STARTTLS: %v", err)
	}
}
