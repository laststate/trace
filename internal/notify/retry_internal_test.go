package notify

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestParseRetryAfterSecondsAndDate(t *testing.T) {
	h := make(http.Header)
	h.Set("Retry-After", "2")
	if got := parseRetryAfter(h); got != 2*time.Second {
		t.Fatalf("seconds: got %v, want 2s", got)
	}

	h.Set("Retry-After", time.Now().UTC().Add(time.Hour).Format(http.TimeFormat))
	if got := parseRetryAfter(h); got < 50*time.Minute {
		t.Fatalf("date: got %v, want about 1h", got)
	}

	h.Set("Retry-After", "not-a-date")
	if got := parseRetryAfter(h); got != 0 {
		t.Fatalf("invalid: got %v, want 0", got)
	}
}

func TestRetryAfterOverridesBackoff(t *testing.T) {
	opts := Options{MaxAttempts: 2, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	start := time.Now()
	calls := 0
	r, hist := deliverWithRetryFn(context.Background(), opts, "", func(context.Context) Result {
		calls++
		if calls == 1 {
			return Result{StatusCode: 429, RetryAfter: 120 * time.Millisecond}
		}
		return Result{StatusCode: 200, Success: true}
	})
	if !r.Success || calls != 2 || len(hist) != 2 {
		t.Fatalf("result=%+v calls=%d history=%d", r, calls, len(hist))
	}
	if elapsed := time.Since(start); elapsed < 110*time.Millisecond {
		t.Fatalf("elapsed %v, expected Retry-After to be honored", elapsed)
	}
}
