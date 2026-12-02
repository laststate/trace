package notify

import (
	"strings"
	"testing"
	"time"
)

func TestBuildDigest(t *testing.T) {
	d := BuildDigest(DigestData{
		Window:         24 * time.Hour,
		TopRegressions: []string{"HardFault in main", "WDT reset"},
		NewFatal:       3, TotalEvents: 120, FleetHealth: 82.5,
	})
	for _, want := range []string{"Digest", "24h0m0s", "HardFault in main", "WDT reset", "New fatal | 3", "Total events | 120", "Fleet health | 82.5"} {
		if !strings.Contains(d, want) {
			t.Fatalf("digest missing %q:\n%s", want, d)
		}
	}
}

func TestCrashRateAnomaly(t *testing.T) {
	if !CrashRateAnomaly(30, 10, 3.0) {
		t.Fatal("3x rate should be anomaly")
	}
	if CrashRateAnomaly(20, 10, 3.0) {
		t.Fatal("2x rate should not be anomaly at 3x threshold")
	}
	if CrashRateAnomaly(30, 0, 3.0) {
		t.Fatal("zero baseline should not divide by zero")
	}
}
