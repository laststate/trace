package api

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/laststate/trace/internal/config"
)

func TestPublicStatusRouteDoesNotRequireAuthentication(t *testing.T) {
	server := &Server{
		Cfg: config.Config{Deployment: "enterprise", RateLimitPerMin: 1000, MaxConnsPerIP: 100},
		Log: slog.Default(),
	}
	request := httptest.NewRequest(http.MethodGet, "/public/status/no-such-page", nil)
	request.RemoteAddr = "192.0.2.111:12345"
	response := httptest.NewRecorder()

	server.Handler().ServeHTTP(response, request)

	if response.Code == http.StatusUnauthorized || response.Code == http.StatusForbidden {
		t.Fatalf("public status endpoint unexpectedly required authentication: %d", response.Code)
	}
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected unavailable response without a store, got %d: %s", response.Code, response.Body.String())
	}
}

func TestStatusSubscriptionLinksRequireExplicitPost(t *testing.T) {
	server := &Server{
		Cfg: config.Config{Deployment: "enterprise", RateLimitPerMin: 1000, MaxConnsPerIP: 100},
		Log: slog.Default(),
	}
	token := strings.Repeat("a", 64)
	routes := []string{
		"/public/status/trace/subscribe/verify?token=" + token,
		"/public/status/trace/unsubscribe?token=" + token,
	}
	for index, route := range routes {
		request := httptest.NewRequest(http.MethodGet, route, nil)
		request.RemoteAddr = []string{"192.0.2.1:12345", "192.0.2.2:12345"}[index]
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, request)

		if response.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d: %s", route, response.Code, response.Body.String())
		}
		if !strings.Contains(response.Body.String(), `method="post"`) {
			t.Fatalf("GET %s did not require a separate POST confirmation", route)
		}
	}
}

func TestStatusAdminRouteRequiresAuthentication(t *testing.T) {
	for index, deployment := range []string{"enterprise", "local"} {
		server := &Server{
			Cfg: config.Config{Deployment: deployment, RateLimitPerMin: 1000, MaxConnsPerIP: 100},
			Log: slog.Default(),
		}
		request := httptest.NewRequest(http.MethodGet, "/api/status/admin", nil)
		request.RemoteAddr = []string{"192.0.2.112:12345", "192.0.2.113:12345"}[index]
		response := httptest.NewRecorder()

		server.Handler().ServeHTTP(response, request)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf("deployment %q: expected unauthenticated admin request to return 401, got %d: %s",
				deployment, response.Code, response.Body.String())
		}
	}
}
