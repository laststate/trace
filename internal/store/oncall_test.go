package store

import (
	"testing"
	"time"
)

func TestShiftCoversUsesTimezoneAndOvernightBoundary(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{
			name: "shift starts on scheduled local weekday",
			at:   time.Date(2026, 12, 7, 6, 30, 0, 0, time.UTC),
			want: true,
		},
		{
			name: "overnight shift continues into next weekday",
			at:   time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC),
			want: true,
		},
		{
			name: "shift ends exclusively",
			at:   time.Date(2026, 12, 7, 10, 30, 0, 0, time.UTC),
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shiftCovers(tt.at, loc, int(time.Sunday), 22*60, 2*60); got != tt.want {
				t.Fatalf("shiftCovers() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestShiftCoversRespectsDaylightSavingTimezone(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 7, 6, 13, 30, 0, 0, time.UTC)
	if !shiftCovers(at, loc, int(time.Monday), 9*60, 10*60) {
		t.Fatal("expected 09:30 local time to be covered during daylight saving time")
	}
}
