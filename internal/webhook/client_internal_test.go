package webhook

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

// A host that validates as public must still be rejected at dial time if DNS
// now points at loopback. This is the DNS-rebinding hole the shared client
// exists to close.
func TestSafeDialRejectsReboundAddress(t *testing.T) {
	previous := lookupIPAddr
	defer func() { lookupIPAddr = previous }()
	lookupIPAddr = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	}

	_, err := safeDialContext(context.Background(), "tcp", "public.example:443")
	if err == nil {
		t.Fatal("expected blocked address at dial time")
	}
}

func TestNewClientIsHardened(t *testing.T) {
	c := NewClient()
	if c.Timeout != 10*time.Second {
		t.Fatalf("timeout = %v, want 10s", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", c.Transport)
	}
	if tr.DialContext == nil {
		t.Fatal("dialer is not hardened")
	}
	if c.CheckRedirect == nil {
		t.Fatal("redirects are not checked")
	}
}
