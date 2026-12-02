package notify

import (
	"testing"
	"time"
)

func TestResolveRoutesMatchesSeverityAndType(t *testing.T) {
	routes := []Route{
		{Name: "fatal", Match: RouteMatch{Severities: []string{"fatal"}}, Channel: "slack"},
		{Name: "regression", Match: RouteMatch{Types: []string{"regression"}}, Channel: "discord"},
		{Name: "other", Match: RouteMatch{Severities: []string{"info"}}, Channel: "email"},
	}
	got := ResolveRoutes(routes, Event{Severity: "fatal", Type: "regression", At: time.Now()}, &RouteState{})
	if len(got) != 2 || got[0].Name != "fatal" || got[1].Name != "regression" {
		t.Fatalf("routes = %+v, want fatal + regression", got)
	}
}

func TestResolveRoutesSkipsQuietHours(t *testing.T) {
	routes := []Route{{
		Name: "quiet", Channel: "slack",
		QuietHours: []HourWindow{{Start: 22, End: 7}},
	}}
	night := time.Date(2026, 12, 1, 23, 0, 0, 0, time.UTC)
	if got := ResolveRoutes(routes, Event{At: night}, &RouteState{}); len(got) != 0 {
		t.Fatalf("expected no route at 23h, got %+v", got)
	}
	day := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	if got := ResolveRoutes(routes, Event{At: day}, &RouteState{}); len(got) != 1 {
		t.Fatalf("expected route at 12h, got %+v", got)
	}
}

func TestResolveRoutesCooldownAndEscalation(t *testing.T) {
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	routes := []Route{{
		Name: "primary", Channel: "slack", Cooldown: 10 * time.Minute,
		EscalateAfter: 5 * time.Minute, EscalateChannel: "pagerduty", EscalateTarget: "oncall",
	}}
	state := &RouteState{}
	first := ResolveRoutes(routes, Event{Severity: "fatal", At: at}, state)
	if len(first) != 1 || first[0].Channel != "slack" {
		t.Fatalf("first = %+v", first)
	}
	second := ResolveRoutes(routes, Event{Severity: "fatal", At: at.Add(2 * time.Minute)}, state)
	if len(second) != 0 {
		t.Fatalf("cooldown should suppress second delivery: %+v", second)
	}
	late := ResolveRoutes(routes, Event{Severity: "fatal", At: at.Add(20 * time.Minute)}, state)
	if len(late) != 2 || late[1].Channel != "pagerduty" {
		t.Fatalf("expected escalation route, got %+v", late)
	}
}
