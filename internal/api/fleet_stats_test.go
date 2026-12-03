package api

import (
	"testing"

	"github.com/laststate/trace/internal/store"
)

// median must be a real median (not the mean) and rankings must be
// populated from the same snapshot.
func TestFleetStats_MedianAndRankings(t *testing.T) {
	scores := []store.HealthScore{
		{DeviceID: "a", Score: 10, Status: "critical"},
		{DeviceID: "b", Score: 20, Status: "degraded"},
		{DeviceID: "c", Score: 60, Status: "healthy"},
		{DeviceID: "d", Score: 100, Status: "healthy"},
	}
	avg, median, healthy, degraded, critical, top, bottom := fleetStats(scores, 2, 2)
	if avg != 47.5 {
		t.Fatalf("average = %v want 47.5", avg)
	}
	if median != 40 {
		t.Fatalf("median = %v want 40 (mean was incorrectly reported as median)", median)
	}
	if healthy != 2 || degraded != 1 || critical != 1 {
		t.Fatalf("counts = %d/%d/%d", healthy, degraded, critical)
	}
	if len(top) != 2 || top[0]["device_id"] != "d" {
		t.Fatalf("top_healthy = %+v", top)
	}
	if len(bottom) != 2 || bottom[0]["device_id"] != "a" {
		t.Fatalf("bottom_dead = %+v", bottom)
	}
}

func TestFleetStats_OddSampleMedian(t *testing.T) {
	scores := []store.HealthScore{
		{DeviceID: "a", Score: 10, Status: "healthy"},
		{DeviceID: "b", Score: 30, Status: "healthy"},
		{DeviceID: "c", Score: 80, Status: "healthy"},
	}
	_, median, _, _, _, _, _ := fleetStats(scores, 3, 3)
	if median != 30 {
		t.Fatalf("median = %v want 30", median)
	}
}
