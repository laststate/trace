package webhook

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"testing"
)

// Regression: validating the original URL is not enough. The dial
// must re-check the address actually resolved (DNS rebinding), and every
// redirect target must be revalidated before credentials are forwarded.
func TestSafeDialContextBlocksReboundPrivateIP(t *testing.T) {
	previous := lookupIPAddr
	defer func() { lookupIPAddr = previous }()

	// Simulate a host that was public during ValidateURL but now points to a
	// private address.
	lookupIPAddr = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("10.0.0.5")}}, nil
	}
	_, err := safeDialContext(context.Background(), "tcp", "public.example:443")
	if err == nil {
		t.Fatal("safe dialer must refuse a private address at connect time")
	}
}

func TestNewClientRejectsPrivateRedirect(t *testing.T) {
	c := NewClient()
	if c.CheckRedirect == nil {
		t.Fatal("hardened client has no redirect validation")
	}
	target, err := url.Parse("http://127.0.0.1/internal")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.CheckRedirect(&http.Request{URL: target}, nil); err == nil {
		t.Fatal("redirect to loopback must be rejected")
	}
}

func TestNewClientUsesSafeDialer(t *testing.T) {
	c := NewClient()
	tr, ok := c.Transport.(*http.Transport)
	if !ok || tr.DialContext == nil {
		t.Fatal("hardened client must use the SSRF-safe DialContext")
	}
}
