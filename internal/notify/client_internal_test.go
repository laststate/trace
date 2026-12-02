package notify

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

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
