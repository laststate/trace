package worker

import (
	"testing"
	"time"
)

func TestDigestWindowFromConfig(t *testing.T) {
	tests := []struct {
		name     string
		config   map[string]any
		fallback time.Duration
		want     time.Duration
		wantErr  bool
	}{
		{name: "default", config: map[string]any{}, fallback: 24 * time.Hour, want: 24 * time.Hour},
		{name: "configured", config: map[string]any{"daily_digest_window_hours": float64(72)}, fallback: 24 * time.Hour, want: 72 * time.Hour},
		{name: "fraction rejected", config: map[string]any{"daily_digest_window_hours": 1.5}, fallback: 24 * time.Hour, wantErr: true},
		{name: "too large rejected", config: map[string]any{"daily_digest_window_hours": float64(169)}, fallback: 24 * time.Hour, wantErr: true},
		{name: "invalid default rejected", config: map[string]any{}, fallback: 30 * time.Minute, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := digestWindowFromConfig(tt.config, tt.fallback)
			if (err != nil) != tt.wantErr {
				t.Fatalf("digestWindowFromConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Fatalf("digestWindowFromConfig() = %s, want %s", got, tt.want)
			}
		})
	}
}
