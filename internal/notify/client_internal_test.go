package notify

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// every HTTP notification channel must share the hardened transport
// (safe dialer + redirect revalidation), not a plain http.Client.
func TestHTTPClientIsHardened(t *testing.T) {
	tr, ok := httpClient.Transport.(*http.Transport)
	if !ok || tr.DialContext == nil {
		t.Fatalf("notification client is not using the SSRF-safe transport: %T", httpClient.Transport)
	}
	if httpClient.CheckRedirect == nil {
		t.Fatal("notification client has no redirect validation")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPostJSONUsesSharedClient(t *testing.T) {
	previous := httpClient
	defer func() { httpClient = previous }()

	var calls int
	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader("ok")),
			Header:     make(http.Header),
		}, nil
	})}

	r := postJSON(context.Background(), "slack", "http://example.invalid/hook", []byte(`{"x":1}`))
	if !r.Success {
		t.Fatalf("unexpected result: %+v", r)
	}
	if calls != 1 {
		t.Fatalf("shared client calls = %d, want 1", calls)
	}
}
