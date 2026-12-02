package api_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/laststate/trace/internal/api"
)

func TestMockDeliveryLog(t *testing.T) {
	s := api.NewMockServer("", slog.New(slog.NewTextHandler(io.Discard, nil)))
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/deliveries?limit=5", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rr.Code, rr.Body.String())
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) == 0 {
		t.Fatal("expected at least one recorded delivery")
	}
	row := body.Items[0]
	for _, key := range []string{"channel", "success", "status_code", "attempts"} {
		if _, ok := row[key]; !ok {
			t.Fatalf("delivery row missing %q: %+v", key, row)
		}
	}
}
