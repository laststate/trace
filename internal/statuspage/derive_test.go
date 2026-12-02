package statuspage

import (
	"testing"
	"time"
)

func TestDeriveStatusThresholds(t *testing.T) {
	tests := []struct {
		name    string
		signals Signals
		want    string
	}{
		{name: "healthy telemetry", signals: Signals{Ready: true, DurableRate: 100}, want: Operational},
		{name: "durability degraded", signals: Signals{Ready: true, DurableRate: 90}, want: Degraded},
		{name: "durability down", signals: Signals{Ready: true, DurableRate: 50}, want: Down},
		{name: "queue lag down", signals: Signals{Ready: true, DurableRate: 100, QueueLag: 5 * time.Minute}, want: Down},
		{name: "readiness down", signals: Signals{DurableRate: 100}, want: Down},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Derive(tt.signals, Thresholds{}); got != tt.want {
				t.Fatalf("Derive() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestDeriveRespectsConfiguredThresholds(t *testing.T) {
	got := Derive(Signals{Ready: true, DurableRate: 90}, Thresholds{
		DurableRateDegradedBelow: 92,
		DurableRateDownBelow:     70,
		QueueLagDegradedSeconds:  30,
		QueueLagDownSeconds:      300,
		CrashRateDegradedAbove:   2,
		CrashRateDownAbove:       5,
	})
	if got != Degraded {
		t.Fatalf("Derive() = %s, want %s", got, Degraded)
	}
}
