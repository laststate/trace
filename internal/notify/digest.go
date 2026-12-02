package notify

import (
	"fmt"
	"strings"
	"time"
)

// DigestData is the minimal shape a periodic summary needs.
type DigestData struct {
	Window         time.Duration
	TopRegressions []string
	NewFatal       int
	TotalEvents    int
	FleetHealth    float64
}

// BuildDigest renders a digest message body (e.g. daily Slack digest).
func BuildDigest(d DigestData) string {
	var b strings.Builder
	fmt.Fprintf(&b, "*Digest — last %s*\n", d.Window)
	if len(d.TopRegressions) == 0 {
		b.WriteString("No regressions.\n")
	} else {
		b.WriteString("Top regressions:\n")
		for _, r := range d.TopRegressions {
			fmt.Fprintf(&b, "• %s\n", r)
		}
	}
	fmt.Fprintf(&b, "\n| Metric | Value |\n|---|---|\n")
	fmt.Fprintf(&b, "| New fatal | %d |\n", d.NewFatal)
	fmt.Fprintf(&b, "| Total events | %d |\n", d.TotalEvents)
	fmt.Fprintf(&b, "| Fleet health | %.1f |\n", d.FleetHealth)
	return b.String()
}

// CrashRateAnomaly reports whether the current rate is `factor`x the baseline.
// A zero/negative baseline is never an anomaly on its own.
func CrashRateAnomaly(current, baseline, factor float64) bool {
	if baseline <= 0 || factor <= 0 {
		return false
	}
	return current >= factor*baseline
}
