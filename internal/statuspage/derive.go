package statuspage

import "time"

const (
	Operational = "operational"
	Degraded    = "degraded"
	Down        = "down"
	Maintenance = "maintenance"
)

type Signals struct {
	DurableRate float64
	QueueLag    time.Duration
	CrashRate   float64
	Ready       bool
}

type Thresholds struct {
	DurableRateDegradedBelow float64 `json:"durable_rate_degraded_below"`
	DurableRateDownBelow     float64 `json:"durable_rate_down_below"`
	QueueLagDegradedSeconds  int     `json:"queue_lag_degraded_seconds"`
	QueueLagDownSeconds      int     `json:"queue_lag_down_seconds"`
	CrashRateDegradedAbove   float64 `json:"crash_rate_degraded_above"`
	CrashRateDownAbove       float64 `json:"crash_rate_down_above"`
}

func DefaultThresholds() Thresholds {
	return Thresholds{
		DurableRateDegradedBelow: 98,
		DurableRateDownBelow:     80,
		QueueLagDegradedSeconds:  30,
		QueueLagDownSeconds:      300,
		CrashRateDegradedAbove:   2,
		CrashRateDownAbove:       5,
	}
}

func Derive(signals Signals, thresholds Thresholds) string {
	defaults := DefaultThresholds()
	if thresholds.DurableRateDegradedBelow <= 0 {
		thresholds.DurableRateDegradedBelow = defaults.DurableRateDegradedBelow
	}
	if thresholds.DurableRateDownBelow <= 0 {
		thresholds.DurableRateDownBelow = defaults.DurableRateDownBelow
	}
	if thresholds.QueueLagDegradedSeconds <= 0 {
		thresholds.QueueLagDegradedSeconds = defaults.QueueLagDegradedSeconds
	}
	if thresholds.QueueLagDownSeconds <= 0 {
		thresholds.QueueLagDownSeconds = defaults.QueueLagDownSeconds
	}
	if thresholds.CrashRateDegradedAbove <= 0 {
		thresholds.CrashRateDegradedAbove = defaults.CrashRateDegradedAbove
	}
	if thresholds.CrashRateDownAbove <= 0 {
		thresholds.CrashRateDownAbove = defaults.CrashRateDownAbove
	}

	if !signals.Ready ||
		signals.DurableRate < thresholds.DurableRateDownBelow ||
		signals.QueueLag >= time.Duration(thresholds.QueueLagDownSeconds)*time.Second ||
		(signals.CrashRate > 0 && signals.CrashRate >= thresholds.CrashRateDownAbove) {
		return Down
	}
	if signals.DurableRate < thresholds.DurableRateDegradedBelow ||
		signals.QueueLag >= time.Duration(thresholds.QueueLagDegradedSeconds)*time.Second ||
		(signals.CrashRate > 0 && signals.CrashRate >= thresholds.CrashRateDegradedAbove) {
		return Degraded
	}
	return Operational
}
