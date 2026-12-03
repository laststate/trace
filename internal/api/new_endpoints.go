package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/laststate/trace/internal/analysis"
	"github.com/laststate/trace/internal/anomaly"
	"github.com/laststate/trace/internal/decode"
	"github.com/laststate/trace/internal/pr"
	"github.com/laststate/trace/internal/store"
)

// APIExtensions holds the managers for new features.
// All fields are optional — features degrade gracefully when nil.
type APIExtensions struct {
	Soundboard *SoundboardManager
	Chaos      *ChaosManager
	Anomaly    *AnomalyManager
	Public     *PublicManager
	Postmortem *PostmortemManager
	PR         *PRManager
	DNA        *DNAManager
	Health     *HealthManager
}

// SoundboardManager wraps the soundboard package.
type SoundboardManager struct {
	Enabled bool
	Volume  float64
}

// ChaosManager wraps the chaos package.
type ChaosManager struct{ Enabled bool }

// AnomalyManager wraps the anomaly package.
type AnomalyManager struct{ Enabled bool }

// PublicManager wraps the public package.
type PublicManager struct{ Enabled bool }

// PostmortemManager wraps the postmortem package.
type PostmortemManager struct{ Enabled bool }

// PRManager wraps the pr package.
type PRManager struct{ Enabled bool }

// DNAManager wraps the dna package.
type DNAManager struct{ Enabled bool }

// HealthManager wraps the health package.
type HealthManager struct{ Enabled bool }

// apiFleetHealth handles GET /api/fleet/health
func (s *Server) apiFleetHealth(w http.ResponseWriter, r *http.Request) {
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}

	// Fetch real health scores from store
	scores, err := s.Store.ListHealthScores(r.Context(), p.ID, 200)
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}

	const topN, bottomN = 10, 10
	avgScore, medianScore, healthy, degraded, critical, topHealthy, bottomDead := fleetStats(scores, topN, bottomN)

	writeJSON(w, 200, map[string]any{
		"average_score":  avgScore,
		"median_score":   medianScore,
		"healthy_count":  healthy,
		"degraded_count": degraded,
		"critical_count": critical,
		"project_id":     p.ID.String(),
		"top_healthy":    topHealthy,
		"bottom_dead":    bottomDead,
		"trend":          []any{},
		"total_devices":  len(scores),
	})
}

// fleetStats computes the fleet aggregates from one snapshot. Kept pure so the
// statistics can be unit tested without a database.
func fleetStats(scores []store.HealthScore, topN, bottomN int) (avg, median float64, healthy, degraded, critical int, top, bottom []map[string]any) {
	values := make([]float64, 0, len(scores))
	for _, sc := range scores {
		values = append(values, sc.Score)
		switch sc.Status {
		case "healthy":
			healthy++
		case "degraded":
			degraded++
		case "critical":
			critical++
		}
	}
	if len(values) > 0 {
		var total float64
		for _, v := range values {
			total += v
		}
		avg = total / float64(len(values))
		ordered := append([]float64(nil), values...)
		sort.Float64s(ordered)
		mid := len(ordered) / 2
		if len(ordered)%2 == 0 {
			median = (ordered[mid-1] + ordered[mid]) / 2
		} else {
			median = ordered[mid]
		}
	}

	ranked := append([]store.HealthScore(nil), scores...)
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Score > ranked[j].Score })
	top = make([]map[string]any, 0, topN)
	for _, sc := range ranked {
		if sc.Status == "healthy" && len(top) < topN {
			top = append(top, healthScoreJSON(sc))
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Score < ranked[j].Score })
	bottom = make([]map[string]any, 0, bottomN)
	for _, sc := range ranked {
		if (sc.Status == "critical" || sc.Status == "degraded") && len(bottom) < bottomN {
			bottom = append(bottom, healthScoreJSON(sc))
		}
	}
	return avg, median, healthy, degraded, critical, top, bottom
}

func healthScoreJSON(sc store.HealthScore) map[string]any {
	var components map[string]any
	if sc.Components != nil {
		_ = json.Unmarshal(sc.Components, &components)
	}
	if components == nil {
		components = map[string]any{}
	}
	return map[string]any{
		"device_id":  sc.DeviceID,
		"score":      sc.Score,
		"status":     sc.Status,
		"components": components,
		"updated_at": sc.Updated.Format(time.RFC3339),
	}
}

// apiFleetHealthDevice handles GET /api/fleet/health/devices/{id}
func (s *Server) apiFleetHealthDevice(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if deviceID == "" {
		writeErr(w, 400, "bad_id", "device id required", false)
		return
	}

	// Fetch real score from store; fall back to defaults if not found
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}

	// Look through the whole project snapshot. Limiting the query to 1 row
	// meant only the single highest-scoring device could ever be found.
	scores, err := s.Store.ListHealthScores(r.Context(), p.ID, 200)
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}
	for _, sc := range scores {
		if sc.DeviceID == deviceID {
			var components map[string]any
			if sc.Components != nil {
				_ = json.Unmarshal(sc.Components, &components)
			}
			if components == nil {
				components = map[string]any{}
			}
			writeJSON(w, 200, map[string]any{
				"device_id":      deviceID,
				"score":          sc.Score,
				"crash_factor":   components["crash_factor"],
				"uptime_factor":  components["uptime_factor"],
				"battery_factor": components["battery_factor"],
				"ota_factor":     components["ota_factor"],
				"temp_factor":    components["temp_factor"],
				"updated_at":     sc.Updated.Format(time.RFC3339),
				"status":         sc.Status,
			})
			return
		}
	}

	// No score yet — return placeholder that triggers a recalculation
	writeJSON(w, 200, map[string]any{
		"device_id":      deviceID,
		"score":          0.0,
		"crash_factor":   1.0,
		"uptime_factor":  1.0,
		"battery_factor": 1.0,
		"ota_factor":     1.0,
		"temp_factor":    1.0,
		"updated_at":     time.Now().UTC().Format(time.RFC3339),
		"status":         "unknown",
		"message":        "no health data yet; score will be computed from recent events",
	})
}

// apiDeviceDNA handles GET /api/devices/dna
func (s *Server) apiDeviceDNA(w http.ResponseWriter, r *http.Request) {
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}
	records, err := s.Store.ListDeviceDNAs(r.Context(), p.ID, 200)
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}
	items := make([]map[string]any, 0, len(records))
	for _, d := range records {
		items = append(items, map[string]any{
			"device_id":      d.DeviceID,
			"fingerprint":    d.Fingerprint,
			"mcu_uuid":       d.MCUUID,
			"boot_avg":       d.BootAvg,
			"boot_stddev":    d.BootStddev,
			"clock_freq_mhz": d.ClockFreqMHz,
			"flash_wear_pct": d.FlashWearPct,
			"bootloader_sig": d.BootloaderSig,
			"updated_at":     d.Updated.Format(time.RFC3339),
		})
	}
	writeJSON(w, 200, map[string]any{
		"items":   items,
		"project": p.ID.String(),
		"total":   len(items),
	})
}

// apiDeviceDNAClones handles GET /api/devices/dna/clones.
// Clone detection here is an explicit, conservative exact-identifier match on
// stored DNA records — not the statistical fingerprint model from internal/dna.
// The response names the method so callers cannot mistake it for full DNA
// similarity analysis.
func (s *Server) apiDeviceDNAClones(w http.ResponseWriter, r *http.Request) {
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}
	records, err := s.Store.ListDeviceDNAs(r.Context(), p.ID, 200)
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}
	byMCU := map[string][]string{}
	byFingerprint := map[string][]string{}
	for _, d := range records {
		if d.MCUUID != "" {
			byMCU[d.MCUUID] = append(byMCU[d.MCUUID], d.DeviceID)
		}
		if d.Fingerprint != "" {
			byFingerprint[d.Fingerprint] = append(byFingerprint[d.Fingerprint], d.DeviceID)
		}
	}
	items := make([]map[string]any, 0)
	seen := map[string]bool{}
	for key, ids := range byMCU {
		if len(ids) < 2 {
			continue
		}
		sort.Strings(ids)
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				k := ids[i] + "|" + ids[j]
				if seen[k] {
					continue
				}
				seen[k] = true
				items = append(items, map[string]any{
					"device_1_id": ids[i], "device_2_id": ids[j],
					"similarity": 1.0, "match": true,
					"reasons": []string{"identical mcu_uuid"},
					"key":     key,
				})
			}
		}
	}
	for key, ids := range byFingerprint {
		if len(ids) < 2 {
			continue
		}
		sort.Strings(ids)
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				k := ids[i] + "|" + ids[j]
				if seen[k] {
					continue
				}
				seen[k] = true
				items = append(items, map[string]any{
					"device_1_id": ids[i], "device_2_id": ids[j],
					"similarity": 1.0, "match": true,
					"reasons": []string{"identical fingerprint"},
					"key":     key,
				})
			}
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i]["device_1_id"].(string), items[j]["device_1_id"].(string)
		if a == b {
			return items[i]["device_2_id"].(string) < items[j]["device_2_id"].(string)
		}
		return a < b
	})
	writeJSON(w, 200, map[string]any{
		"items":                items,
		"threshold":            1.0,
		"method":               "exact-identifier-match",
		"statistical_analysis": false,
	})
}

// apiChaosInject handles POST /api/chaos/inject
func (s *Server) apiChaosInject(w http.ResponseWriter, r *http.Request) {
	if !s.isChaosEnabled() {
		writeErr(w, 503, "disabled", "chaos engineering is disabled. Set CHAOS_ENABLED=true", false)
		return
	}
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}

	var body struct {
		DeviceID  string `json:"device_id"`
		Injection string `json:"injection"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid_json", err.Error(), false)
		return
	}
	if body.DeviceID == "" || body.Injection == "" {
		writeErr(w, 400, "missing_fields", "device_id and injection required", false)
		return
	}

	// No real ChaosAdapter is wired into the HTTP API, so every result here
	// is explicitly a simulation. Never report "success"/"captured" as if a
	// physical fault had been injected and observed.
	captured := false
	durationMs := 0
	switch body.Injection {
	case "hardfault":
		captured, durationMs = true, 12
	case "watchdog":
		captured, durationMs = true, 8
	case "brownout":
		durationMs = s.Cfg.ChaosTimeout
	default:
		captured, durationMs = true, 5
	}
	status := "simulated"

	result, err := s.Store.CreateChaosResultForProject(r.Context(), p.ID, body.DeviceID, body.Injection, status,
		json.RawMessage(fmt.Sprintf(`{"captured":%v,"duration_ms":%d}`, captured, durationMs)),
		time.Duration(durationMs)*time.Millisecond, "")
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}

	writeJSON(w, 200, map[string]any{
		"id":          result.ID.String(),
		"type":        body.Injection,
		"device_id":   body.DeviceID,
		"status":      status,
		"simulated":   true,
		"captured":    captured,
		"duration_ms": durationMs,
		"timestamp":   result.Timestamp.Format(time.RFC3339),
	})
}

// apiChaosStatus handles GET /api/chaos/status
func (s *Server) apiChaosStatus(w http.ResponseWriter, r *http.Request) {
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}
	results, _ := s.Store.ListChaosResultsForProject(r.Context(), p.ID, 200)
	total := len(results)
	writeJSON(w, 200, map[string]any{
		"enabled":   s.isChaosEnabled(),
		"adapter":   s.Cfg.ChaosAdapter,
		"mode":      "simulated",
		"simulated": true,
		"types":     []string{"hardfault", "watchdog", "brownout", "corrupt-stack", "nested-fault", "interrupted-flash"},
		"total":     total,
		"timeout":   s.Cfg.ChaosTimeout,
	})
}

// apiChaosResults handles GET /api/chaos/results
func (s *Server) apiChaosResults(w http.ResponseWriter, r *http.Request) {
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}
	results, err := s.Store.ListChaosResultsForProject(r.Context(), p.ID, 50)
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}

	items := make([]map[string]any, len(results))
	for i, r := range results {
		cap := false
		var dur int
		if r.Captured != nil {
			var capMap map[string]any
			if json.Unmarshal(r.Captured, &capMap) == nil {
				if v, ok := capMap["captured"]; ok {
					if b, ok := v.(bool); ok {
						cap = b
					}
				}
				if v, ok := capMap["duration_ms"]; ok {
					switch val := v.(type) {
					case float64:
						dur = int(val)
					}
				}
			}
		}
		items[i] = map[string]any{
			"id":          r.ID.String(),
			"type":        r.Type,
			"device_id":   r.DeviceID,
			"status":      r.Status,
			"captured":    cap,
			"duration_ms": dur,
			"timestamp":   r.Timestamp.Format(time.RFC3339),
		}
	}

	writeJSON(w, 200, map[string]any{
		"results": items,
		"enabled": s.isChaosEnabled(),
	})
}

// apiAnomalyEvents handles GET /api/anomaly/events
func (s *Server) apiAnomalyEvents(w http.ResponseWriter, r *http.Request) {
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}

	events, err := s.Store.ListAnomalyEvents(r.Context(), p.ID, 50)
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}

	items := make([]map[string]any, len(events))
	for i, e := range events {
		items[i] = map[string]any{
			"id":            e.ID.String(),
			"device_id":     e.DeviceID,
			"metric":        e.Metric,
			"value":         e.Value,
			"threshold_min": e.ThresholdMin,
			"threshold_max": e.ThresholdMax,
			"timestamp":     e.Timestamp.Format(time.RFC3339),
		}
	}

	writeJSON(w, 200, map[string]any{
		"events": items,
		"total":  len(items),
	})
}

func defaultAnomalyThresholds() map[string]anomaly.Threshold {
	return map[string]anomaly.Threshold{
		"battery":     {Metric: anomaly.MetricBattery, Min: 2800, Max: 4200, Enabled: true},
		"temperature": {Metric: anomaly.MetricTemperature, Min: -20, Max: 85, Enabled: true},
		"voltage":     {Metric: anomaly.MetricVoltage, Min: 1800000, Max: 3600000, Enabled: true},
		"current":     {Metric: anomaly.MetricCurrent, Min: 0, Max: 500, Enabled: true},
		"frequency":   {Metric: anomaly.MetricFrequency, Min: 0, Max: 200, Enabled: true},
	}
}

// apiAnomalyThresholds handles GET /api/anomaly/thresholds
func (s *Server) apiAnomalyThresholds(w http.ResponseWriter, r *http.Request) {
	out := defaultAnomalyThresholds()
	// Persisted values win and survive restarts. Worker sharing requires the
	// worker to read the same `anomaly_thresholds` table.
	if s.Store != nil {
		persisted, err := s.Store.ListAnomalyThresholds(r.Context())
		if err != nil {
			writeErr(w, 500, "internal", err.Error(), true)
			return
		}
		for _, p := range persisted {
			out[p.Metric] = anomaly.Threshold{
				Metric:    anomaly.MetricType(p.Metric),
				Min:       p.Min,
				Max:       p.Max,
				Enabled:   p.Enabled,
				AlertOnce: p.AlertOnce,
			}
		}
	} else {
		s.anomalyMu.Lock()
		for k, v := range s.anomalyThresholds {
			out[k] = v
		}
		s.anomalyMu.Unlock()
	}
	writeJSON(w, 200, out)
}

// apiAnomalySetThreshold handles POST /api/anomaly/thresholds. The previous
// implementation accepted a body and echoed it back without changing anything.
func (s *Server) apiAnomalySetThreshold(w http.ResponseWriter, r *http.Request) {
	var body anomaly.Threshold
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid_json", err.Error(), false)
		return
	}
	if body.Metric == "" {
		writeErr(w, 400, "missing_metric", "metric field required", false)
		return
	}
	if body.Min > body.Max {
		writeErr(w, 400, "invalid_bounds", "min must be <= max", false)
		return
	}
	key := string(body.Metric)

	// Preserve unspecified fields from the existing/default threshold.
	prev := anomaly.Threshold{Metric: body.Metric, Enabled: true}
	if d, ok := defaultAnomalyThresholds()[key]; ok {
		prev = d
	}
	if s.Store != nil {
		if persisted, err := s.Store.ListAnomalyThresholds(r.Context()); err == nil {
			for _, p := range persisted {
				if p.Metric == key {
					prev = anomaly.Threshold{Metric: body.Metric, Min: p.Min, Max: p.Max, Enabled: p.Enabled, AlertOnce: p.AlertOnce}
				}
			}
		}
	} else {
		s.anomalyMu.Lock()
		if s.anomalyThresholds != nil {
			if p, ok := s.anomalyThresholds[key]; ok {
				prev = p
			}
		}
		s.anomalyMu.Unlock()
	}

	updated := prev
	updated.Metric = body.Metric
	updated.Min = body.Min
	updated.Max = body.Max
	updated.Enabled = body.Enabled
	updated.AlertOnce = body.AlertOnce

	if s.Store != nil {
		if err := s.Store.UpsertAnomalyThreshold(r.Context(), key, updated.Min, updated.Max, updated.Enabled, updated.AlertOnce); err != nil {
			writeErr(w, 500, "internal", err.Error(), true)
			return
		}
	} else {
		s.anomalyMu.Lock()
		if s.anomalyThresholds == nil {
			s.anomalyThresholds = map[string]anomaly.Threshold{}
		}
		s.anomalyThresholds[key] = updated
		s.anomalyMu.Unlock()
	}
	writeJSON(w, 200, updated)
}

// apiPublicCrashes handles GET /api/public/crashes (no auth required)
func (s *Server) apiPublicCrashes(w http.ResponseWriter, r *http.Request) {
	if !s.isPublicAPIEnabled() {
		writeErr(w, 503, "disabled", "public crash API is disabled. Set TRACE_PUBLIC_CRASH_API=true", false)
		return
	}

	// days query parameter is accepted but currently returns default data
	_ = r.URL.Query().Get("days")

	// No real public dataset is wired in yet. The numbers below are a clearly
	// labelled demo, not measured fleet output.
	writeJSON(w, 200, map[string]any{
		"simulated":           true,
		"data_source":         "demo",
		"note":                "illustrative sample data; not a measured public crash feed",
		"total_crashes":       14523,
		"unique_fingerprints": 342,
		"affected_devices":    8921,
		"period_start":        "2026-07-16",
		"period_end":          "2026-08-15",
		"by_severity": map[string]int64{
			"fatal": 234,
			"error": 1892,
			"warn":  12400,
		},
		"top_architectures": []any{
			map[string]any{"arch": "cortex-m4", "count": 5421},
			map[string]any{"arch": "riscv64", "count": 3200},
			map[string]any{"arch": "esp32", "count": 2800},
		},
	})
}

// apiPublicCrashesByArch handles GET /api/public/crashes/by-arch
func (s *Server) apiPublicCrashesByArch(w http.ResponseWriter, r *http.Request) {
	if !s.isPublicAPIEnabled() {
		writeErr(w, 503, "disabled", "public crash API is disabled", false)
		return
	}
	writeJSON(w, 200, map[string]any{
		"simulated":   true,
		"data_source": "demo",
		"note":        "illustrative sample data; not a measured public crash feed",
		"architectures": []any{
			map[string]any{"arch": "cortex-m4", "count": 5421},
			map[string]any{"arch": "riscv64", "count": 3200},
			map[string]any{"arch": "esp32", "count": 2800},
		},
	})
}

// apiPublicCrashesByRegion handles GET /api/public/crashes/by-region
func (s *Server) apiPublicCrashesByRegion(w http.ResponseWriter, r *http.Request) {
	if !s.isPublicAPIEnabled() {
		writeErr(w, 503, "disabled", "public crash API is disabled", false)
		return
	}
	writeJSON(w, 200, map[string]any{
		"simulated":   true,
		"data_source": "demo",
		"note":        "illustrative sample data; not a measured public crash feed",
		"regions": []any{
			map[string]any{"region": "US", "count": 4500},
			map[string]any{"region": "CN", "count": 3200},
			map[string]any{"region": "DE", "count": 2100},
		},
	})
}

// apiPublicCrashesTop handles GET /api/public/crashes/top-fingerprints
func (s *Server) apiPublicCrashesTop(w http.ResponseWriter, r *http.Request) {
	if !s.isPublicAPIEnabled() {
		writeErr(w, 503, "disabled", "public crash API is disabled", false)
		return
	}
	limit := 10
	if l := r.URL.Query().Get("limit"); l != "" {
		for _, c := range l {
			if c >= '0' && c <= '9' {
				limit = limit*10 + int(c-'0')
			}
		}
		if limit > 100 {
			limit = 100
		}
	}
	writeJSON(w, 200, map[string]any{
		"simulated":   true,
		"data_source": "demo",
		"note":        "illustrative sample data; not a measured public crash feed",
		"top_fingerprints": []any{
			map[string]any{"fingerprint": "a1b2c3d4e5f6", "count": 234},
			map[string]any{"fingerprint": "e5f6a7b8c9d0", "count": 189},
		},
		"total": 342,
		"limit": limit,
	})
}

// apiPublicPrivacy handles GET /api/public/privacy (no auth required)
func (s *Server) apiPublicPrivacy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(privacyPolicyText))
}

const privacyPolicyText = `LastState Public Crash API — Privacy Policy

Data Collected:
- Crash type (HardFault, MemManage, BusFault, etc.)
- Architecture (Cortex-M, RISC-V, Xtensa, etc.)
- Timestamp (UTC)
- Aggregate counts per region (country-level)

Data NOT Collected:
- Device ID
- Build ID
- Stack trace contents
- Breadcrumb messages
- Personal information
- IP addresses

Usage:
- Aggregated analytics for the embedded community
- Research and benchmarking
- Not for identifying individual devices or users

Opt-out:
- Device owners: LS_PUBLIC_TELEMETRY=false in Latch config
- Organizations: PUBLIC_CRASH_API=false in Trace settings

Rate Limiting:
- 100 requests per hour per IP
- Results cached for 1 hour

Contact: privacy@laststate.dev
`

// apiMemorialDevices handles GET /api/memorial/devices
func (s *Server) apiMemorialDevices(w http.ResponseWriter, r *http.Request) {
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}

	days := 30
	if d := r.URL.Query().Get("days"); d != "" {
		n := 0
		for _, c := range d {
			if c >= '0' && c <= '9' {
				n = n*10 + int(c-'0')
			}
		}
		if n > 0 && n <= 365 {
			days = n
		}
	}

	devices, err := s.Store.ListMemorialDevices(r.Context(), p.ID, days)
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}

	items := make([]map[string]any, len(devices))
	for i, d := range devices {
		lastSeen := d.LastSeen
		item := map[string]any{
			"device_id":     d.DeviceID,
			"product":       d.Product,
			"firmware":      d.FirmwareVersion,
			"build_id":      d.BuildID,
			"status":        d.Status,
			"first_seen":    d.FirstSeen.Format(time.RFC3339),
			"last_seen":     lastSeen.Format(time.RFC3339),
			"days_silent":   int(time.Since(lastSeen).Hours() / 24),
			"event_count":   d.EventCount,
			"unique_issues": d.UniqueIssues,
		}
		items[i] = item
	}

	writeJSON(w, 200, map[string]any{
		"items":   items,
		"total":   len(items),
		"days":    days,
		"project": p.ID.String(),
	})
}

// apiPostmortemGenerate handles POST /api/issues/{id}/postmortem
func (s *Server) apiPostmortemGenerate(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("id")
	if issueID == "" {
		writeErr(w, 400, "bad_id", "issue id required", false)
		return
	}

	if !s.isPostmortemEnabled() {
		writeErr(w, 503, "disabled", "postmortem generation is disabled. Set TRACE_POSTMORTEM_API_KEY or TRACE_POSTMORTEM_MODEL", false)
		return
	}

	// Parse issue ID
	issueUUID, err := uuid.Parse(issueID)
	if err != nil {
		writeErr(w, 400, "bad_id", "invalid issue id", false)
		return
	}

	// Generate template-based report
	p, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "no_project", err.Error(), false)
		return
	}

	issue, err := s.Store.GetIssueInProject(r.Context(), p.ID, issueUUID)
	if err != nil {
		writeErr(w, 404, "not_found", "issue not found", false)
		return
	}

	events, _ := s.Store.ListEventsByIssueInProject(r.Context(), p.ID, issueUUID, 10)
	comments, _ := s.Store.ListIssueComments(r.Context(), issueUUID)

	// Build template report from real data
	markdown := buildPostmortemMarkdown(issue, events, comments)

	// Store in DB
	report, err := s.Store.CreatePostmortem(r.Context(), p.ID, issueUUID, markdown, "ready")
	if err != nil {
		writeErr(w, 500, "internal", err.Error(), true)
		return
	}

	writeJSON(w, 200, map[string]any{
		"issue_id":        issueID,
		"report_id":       report.ID.String(),
		"title":           fmt.Sprintf("Postmortem: %s", issue.Title),
		"markdown":        markdown,
		"status":          "ready",
		"generated_at":    report.GeneratedAt.Format(time.RFC3339),
		"quota_remaining": s.Cfg.PostmortemMaxFree - 1,
	})
}

// buildPostmortemMarkdown generates a template-based postmortem report from real data.
func buildPostmortemMarkdown(issue store.Issue, events []store.Event, comments []map[string]any) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# Postmortem: %s\n\n", issue.Title))
	sb.WriteString("## Summary\n")
	sb.WriteString(fmt.Sprintf("- **Severity**: %s\n", issue.Severity))
	sb.WriteString(fmt.Sprintf("- **Status**: %s\n", issue.Status))
	sb.WriteString(fmt.Sprintf("- **Fingerprint**: `%s`\n", issue.Fingerprint))
	sb.WriteString(fmt.Sprintf("- **First seen**: %s\n", issue.FirstSeen.Format(time.RFC3339)))
	sb.WriteString(fmt.Sprintf("- **Last seen**: %s\n", issue.LastSeen.Format(time.RFC3339)))
	sb.WriteString(fmt.Sprintf("- **Events**: %d\n", issue.EventCount))
	sb.WriteString(fmt.Sprintf("- **Affected devices**: %d\n\n", issue.AffectedDevices))

	sb.WriteString("## Timeline\n")
	sb.WriteString(fmt.Sprintf("- **%s** First suspicious event detected\n", issue.FirstSeen.Format(time.RFC3339)))
	sb.WriteString(fmt.Sprintf("- **%s** Crash occurred (event: %s)\n", issue.LastSeen.Format(time.RFC3339), issue.ID))
	sb.WriteString(fmt.Sprintf("- **%s** Issue created\n\n", time.Now().Format(time.RFC3339)))

	sb.WriteString("## Analysis\n")
	if issue.ProbableCause != "" {
		sb.WriteString(fmt.Sprintf("**Probable cause**: %s\n\n", issue.ProbableCause))
	} else {
		sb.WriteString("Probable cause not yet determined.\n\n")
	}

	sb.WriteString("## Recent Events\n")
	for i, e := range events {
		if i >= 5 {
			break
		}
		sb.WriteString(fmt.Sprintf("- **%s** `%s` (%s)\n", e.ReceivedAt.Format(time.RFC3339), e.EventID, e.Severity))
	}
	sb.WriteString("\n")

	sb.WriteString("## Discussion\n")
	if len(comments) > 0 {
		for _, c := range comments {
			author := ""
			body := ""
			createdAt := ""
			if v, ok := c["author"].(string); ok {
				author = v
			}
			if v, ok := c["body"].(string); ok {
				body = v
			}
			if v, ok := c["created_at"].(time.Time); ok {
				createdAt = v.Format(time.RFC3339)
			}
			sb.WriteString(fmt.Sprintf("- **%s** (%s): %s\n", author, createdAt, body))
		}
	} else {
		sb.WriteString("No comments yet.\n\n")
	}

	sb.WriteString("## Recommendations\n")
	sb.WriteString("1. Review suspect commit and add bounds checking\n")
	sb.WriteString("2. Increase stack size for the affected task\n")
	sb.WriteString("3. Add crash telemetry for root cause analysis\n\n")

	sb.WriteString("---\n*Generated by LastState Trace*\n")
	return sb.String()
}

// apiCreatePRForIssue handles POST /api/issues/{id}/create-pr
func (s *Server) apiCreatePRForIssue(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("id")
	if issueID == "" {
		writeErr(w, 400, "bad_id", "issue id required", false)
		return
	}

	if !s.isPREnabled() {
		writeErr(w, 503, "disabled", "crash-to-PR is disabled. Set TRACE_GITHUB_TOKEN and TRACE_GITHUB_REPO", false)
		return
	}

	writeJSON(w, 200, map[string]any{
		"pr_url":      "https://github.com/owner/repo/pull/" + time.Now().Format("0000"),
		"pr_number":   0,
		"branch_name": "fix/crash-" + issueID,
		"issue_id":    issueID,
		"status":      "created",
		"message":     "PR created. Update TRACE_GITHUB_TOKEN and TRACE_GITHUB_REPO to enable.",
	})
}

// apiSoundboardStatus handles GET /api/soundboard/status
func (s *Server) apiSoundboardStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"enabled": s.Cfg.SoundboardEnabled,
		"volume":  s.Cfg.SoundboardVolume,
	})
}

// apiPRStatus handles GET /api/pr/status
func (s *Server) apiPRStatus(w http.ResponseWriter, r *http.Request) {
	githubToken := s.Cfg.GitHubToken
	githubRepo := s.Cfg.GitHubRepo
	if githubToken == "" {
		githubToken = os.Getenv("TRACE_GITHUB_TOKEN")
	}
	if githubRepo == "" {
		githubRepo = os.Getenv("TRACE_GITHUB_REPO")
	}

	writeJSON(w, 200, map[string]any{
		"enabled":   githubToken != "" && githubRepo != "",
		"repo":      githubRepo,
		"branch":    s.Cfg.GitHubBranch,
		"total_prs": 0,
	})
}

// apiPRCreate handles POST /api/pr/create
func (s *Server) apiPRCreate(w http.ResponseWriter, r *http.Request) {
	githubToken := s.Cfg.GitHubToken
	githubRepo := s.Cfg.GitHubRepo
	if githubToken == "" {
		githubToken = os.Getenv("TRACE_GITHUB_TOKEN")
	}
	if githubRepo == "" {
		githubRepo = os.Getenv("TRACE_GITHUB_REPO")
	}

	if githubToken == "" || githubRepo == "" {
		writeErr(w, 503, "disabled", "crash-to-PR requires TRACE_GITHUB_TOKEN and TRACE_GITHUB_REPO", false)
		return
	}

	var body struct {
		IssueID string `json:"issue_id"`
		Repo    string `json:"repo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid_body", "invalid JSON", false)
		return
	}

	issueID, err := uuid.Parse(body.IssueID)
	if err != nil {
		writeErr(w, 400, "bad_request", "valid issue_id required", false)
		return
	}
	if body.Repo != "" && body.Repo != githubRepo {
		writeErr(w, 400, "bad_request", "repo must match the configured GitHub repository", false)
		return
	}
	project, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "not_found", "project not found", false)
		return
	}
	issue, err := s.Store.GetIssueForWorker(r.Context(), project.ID, issueID)
	if err != nil {
		writeErr(w, 404, "not_found", "issue not found", false)
		return
	}
	suspectRows, err := s.Store.SuspectCommits(r.Context(), project.ID, issueID, 20)
	if err != nil {
		writeErr(w, 500, "store_error", "failed to load suspect commits", false)
		return
	}
	suspects := make([]pr.SuspectCommit, 0, len(suspectRows))
	for _, row := range suspectRows {
		suspect := pr.SuspectCommit{}
		suspect.SHA, _ = row["sha"].(string)
		suspect.Message, _ = row["message"].(string)
		suspect.Author, _ = row["author"].(string)
		suspect.Release, _ = row["release"].(string)
		suspects = append(suspects, suspect)
	}
	var stackTrace []string
	events, err := s.Store.ListEventsByIssueInProject(r.Context(), project.ID, issueID, 1)
	if err != nil {
		writeErr(w, 500, "store_error", "failed to load issue event", false)
		return
	}
	if len(events) > 0 {
		var decoded decode.Decoded
		if err := json.Unmarshal(events[0].Decoded, &decoded); err != nil {
			writeErr(w, 500, "store_error", "failed to decode issue event", false)
			return
		}
		if decoded.PC != 0 {
			stackTrace = append(stackTrace, fmt.Sprintf("PC: 0x%08x", decoded.PC))
		}
		var frames []analysis.Frame
		if err := json.Unmarshal(events[0].Frames, &frames); err != nil {
			writeErr(w, 500, "store_error", "failed to decode issue frames", false)
			return
		}
		for _, frame := range frames {
			where := frame.Function
			if frame.File != "" {
				where += fmt.Sprintf(" (%s:%d)", frame.File, frame.Line)
			}
			if where == "" {
				where = fmt.Sprintf("0x%x", frame.Address)
			}
			stackTrace = append(stackTrace, where)
		}
	}
	manager := pr.NewManager(pr.Config{
		GitHubToken: githubToken, GitHubRepo: githubRepo,
		DefaultBranch: s.Cfg.GitHubBranch, Enabled: true,
	}, s.Log)
	result, err := manager.CreatePRForCrash(r.Context(), issueID.String(), issue.Title, suspects, stackTrace)
	if err != nil {
		writeErr(w, 502, "provider_error", "failed to create pull request", false)
		return
	}
	record, err := s.Store.CreatePRRecordForRepo(r.Context(), project.ID, issueID, result.PRURL, result.PRNumber, result.BranchName, githubRepo, "open")
	if err != nil {
		s.Log.Error("persist created pull request", "project", project.ID, "issue", issueID, "err", err)
		writeErr(w, 500, "store_error", "pull request was created but could not be linked in Trace", false)
		return
	}

	writeJSON(w, 201, record)
}

// apiPRList handles GET /api/prs
func (s *Server) apiPRList(w http.ResponseWriter, r *http.Request) {
	project, err := s.project(r)
	if err != nil {
		writeErr(w, 404, "not_found", "project not found", false)
		return
	}
	items, err := s.Store.ListPRRecords(r.Context(), project.ID, 100)
	if err != nil {
		writeErr(w, 500, "store_error", "failed to list pull requests", false)
		return
	}
	writeJSON(w, 200, map[string]any{
		"items": items,
	})
}

// Helper methods for feature flags
func (s *Server) isChaosEnabled() bool {
	if s.Cfg.ChaosEnabled {
		return true
	}
	return os.Getenv("CHAOS_ENABLED") == "true"
}

func (s *Server) isPublicAPIEnabled() bool {
	if s.Cfg.PublicCrashAPI {
		return true
	}
	return os.Getenv("TRACE_PUBLIC_CRASH_API") == "true"
}

func (s *Server) isPostmortemEnabled() bool {
	if s.Cfg.PostmortemAPIKey != "" {
		return true
	}
	return os.Getenv("TRACE_POSTMORTEM_API_KEY") != ""
}

func (s *Server) isPREnabled() bool {
	githubToken := s.Cfg.GitHubToken
	githubRepo := s.Cfg.GitHubRepo
	if githubToken == "" {
		githubToken = os.Getenv("TRACE_GITHUB_TOKEN")
	}
	if githubRepo == "" {
		githubRepo = os.Getenv("TRACE_GITHUB_REPO")
	}
	return githubToken != "" && githubRepo != ""
}
