package notify

import "time"

// RouteMatch is a set of optional filters. An empty list means "any".
type RouteMatch struct {
	Severities   []string
	Types        []string
	DeviceGroups []string
	Releases     []string
}

// HourWindow is an inclusive-start, exclusive-end UTC hour range. Windows may
// wrap midnight (Start > End).
type HourWindow struct {
	Start int
	End   int
}

// Route sends matching events to a channel, with optional deduplication and
// escalation when an incident has not been acknowledged.
type Route struct {
	ID              string
	Name            string
	Match           RouteMatch
	Channel         string
	Target          string
	Cooldown        time.Duration
	QuietHours      []HourWindow
	EscalateAfter   time.Duration
	EscalateChannel string
	EscalateTarget  string
}

// Event is the minimal shape routing needs.
type Event struct {
	Severity    string
	Type        string
	DeviceGroup string
	Release     string
	Acked       bool
	At          time.Time
}

// RouteState carries dedup and acknowledgment state between evaluations.
type RouteState struct {
	Last  map[string]time.Time
	First map[string]time.Time
	Acked map[string]time.Time
}

func oneOf(want []string, got string) bool {
	if len(want) == 0 {
		return true
	}
	for _, w := range want {
		if w == got {
			return true
		}
	}
	return false
}

func routeStateKey(route Route) string {
	if route.ID != "" {
		return route.ID
	}
	return route.Name
}

func inQuietHours(windows []HourWindow, at time.Time) bool {
	h := at.UTC().Hour()
	for _, w := range windows {
		if w.Start <= w.End {
			if h >= w.Start && h < w.End {
				return true
			}
		} else if h >= w.Start || h < w.End {
			return true
		}
	}
	return false
}

// HasMatchingRoute reports whether any route's event filters match, regardless
// of quiet hours or cooldown suppression.
func HasMatchingRoute(routes []Route, ev Event) bool {
	for _, route := range routes {
		if routeMatches(route, ev) {
			return true
		}
	}
	return false
}

func routeMatches(route Route, ev Event) bool {
	return oneOf(route.Match.Severities, ev.Severity) && oneOf(route.Match.Types, ev.Type) &&
		oneOf(route.Match.DeviceGroups, ev.DeviceGroup) && oneOf(route.Match.Releases, ev.Release)
}

// ResolveRoutes returns the routes that should fire for ev, in order. It does
// not send anything; callers hand each result to DeliverWithRetry.
func ResolveRoutes(routes []Route, ev Event, state *RouteState) []Route {
	if state == nil {
		state = &RouteState{}
	}
	if state.Last == nil {
		state.Last = make(map[string]time.Time)
	}
	if state.Acked == nil {
		state.Acked = make(map[string]time.Time)
	}

	out := make([]Route, 0, len(routes))
	for _, r := range routes {
		if !routeMatches(r, ev) {
			continue
		}
		if inQuietHours(r.QuietHours, ev.At) {
			continue
		}
		key := routeStateKey(r)
		last, seen := state.Last[key]
		cooldownSuppress := seen && r.Cooldown > 0 && ev.At.Sub(last) < r.Cooldown
		if !cooldownSuppress {
			out = append(out, r)
			state.Last[key] = ev.At
		}
		if r.EscalateAfter > 0 && r.EscalateChannel != "" {
			// Track time-since-first, not last event, so a steady stream can't
			// reset the escalation clock. Cooldown suppression doesn't block it.
			if state.First == nil {
				state.First = make(map[string]time.Time)
			}
			since, ok := state.First[key]
			if !ok {
				state.First[key] = ev.At
				since = ev.At
			}
			acked := false
			if ev.Acked {
				state.Acked[key] = ev.At
				acked = true
			} else if ack, ok := state.Acked[key]; ok && ev.At.Sub(ack) < r.EscalateAfter {
				acked = true
			}
			if !acked && ev.At.Sub(since) >= r.EscalateAfter {
				out = append(out, Route{ID: key + ":escalation", Name: r.Name + "-escalation", Channel: r.EscalateChannel, Target: r.EscalateTarget})
			}
		}
	}
	return out
}
