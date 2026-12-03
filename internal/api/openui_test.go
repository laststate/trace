package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/laststate/trace/internal/config"
)

// the OpenUI allowlist must not expose tenant data APIs, and the escape
// hatch must be limited to loopback clients outside local mode.
func newOpenUITestServer() *Server {
	return &Server{
		Cfg:          config.Config{OpenUI: true}, // enterprise mode
		testResolver: &fakeSessionResolver{},      // no valid session
	}
}

func TestRequireUI_OpenUIExcludesSensitiveAPIs(t *testing.T) {
	for _, path := range []string{"/api/events", "/api/query/events", "/api/artifacts"} {
		if openUIEndpoints[path] {
			t.Fatalf("%s must not be in the public OpenUI allowlist", path)
		}
		s := newOpenUITestServer()
		h := s.requireUI(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}, "viewer")
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.RemoteAddr = "127.0.0.1:43210"
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("%s from loopback: got %d want 401", path, rr.Code)
		}
	}
}

func TestRequireUI_OpenUIAllowsOverviewOnLoopback(t *testing.T) {
	s := newOpenUITestServer()
	h := s.requireUI(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}, "viewer")
	r := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	r.RemoteAddr = "127.0.0.1:43210"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, r)
	if rr.Code != http.StatusOK {
		t.Fatalf("loopback overview: got %d want 200 body=%s", rr.Code, rr.Body.String())
	}
}

func TestRequireUI_OpenUIBlocksNonLoopback(t *testing.T) {
	s := newOpenUITestServer()
	h := s.requireUI(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}, "viewer")
	r := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	r.RemoteAddr = "203.0.113.10:43210"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, r)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("remote OpenUI request: got %d want 401", rr.Code)
	}
}
