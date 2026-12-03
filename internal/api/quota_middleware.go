package api

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/laststate/trace/internal/auth"
	"github.com/laststate/trace/internal/billing"
	"github.com/laststate/trace/internal/store"
)

// ingestTokenResolver is the subset of the store needed to resolve which
// organization is responsible for a token-authenticated ingest request.
// API tokens are project-scoped, so the org is derived from the token's
// project — never from a client-controlled X-Org-ID header.
type ingestTokenResolver interface {
	AuthIngestToken(ctx context.Context, secret string) (store.Token, error)
	OrgIDForProject(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error)
}

// quotaBillingResolver mirrors billing.Resolver so unit tests can fake it.
type quotaBillingResolver interface {
	GetOrgSubscription(ctx context.Context, orgID uuid.UUID) (store.OrgSubscription, error)
	GetPlan(ctx context.Context, tier string) (store.PlanLimit, error)
	CurrentUsage(ctx context.Context, orgID uuid.UUID, kind string) (store.UsageCounter, error)
}

func (s *Server) ingestResolver() ingestTokenResolver {
	if s.testIngestResolver != nil {
		return s.testIngestResolver
	}
	return s.Store
}

func (s *Server) quotaBillingResolver() quotaBillingResolver {
	if s.testBillingResolver != nil {
		return s.testBillingResolver
	}
	return s.Store
}

// quotaMiddleware is the middleware that enforces billing quotas on the ingest
// path. It checks the org's subscription state and event count before allowing
// the request through.
//
// If the org is suspended or past due (without grace period), the middleware
// returns 429 with a Retry-After header. If the org has exceeded its monthly
// event quota, the middleware returns 429 with the remaining headroom in the
// response body.
//
// Both session-authenticated and API-token-authenticated ingest requests are
// checked. For tokens the org is derived from the token's project, never from
// headers. The middleware is installed on /v1/ingest and /v1/events but NOT on
// /v1/artifacts (which has separate storage quotas) or /v1/relay/heartbeat
// (which is control-plane traffic).
func (s *Server) quotaMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Local deployment mode: everything unlocked — no quotas, no billing.
		if s.Cfg.IsLocal() {
			next.ServeHTTP(w, r)
			return
		}
		var orgID uuid.UUID
		if _, hasSession := sessionFrom(s, r); hasSession {
			tenant, ok := orgFrom(r)
			if !ok || tenant.OrgID == uuid.Nil {
				next.ServeHTTP(w, r)
				return
			}
			orgID = tenant.OrgID
		} else {
			// Token-authenticated ingest: no browser session exists,
			// so the old code skipped quota checks entirely. Authenticate the
			// bearer token and resolve its organization from the token's
			// project, then apply exactly the same billing check as a session.
			// Client-provided X-Org-ID is deliberately ignored here.
			secret, err := auth.Bearer(r.Header.Get("Authorization"))
			if err != nil || secret == "" || s.ingestResolver() == nil {
				// Let the ingest handler produce the canonical auth error.
				next.ServeHTTP(w, r)
				return
			}
			tok, err := s.ingestResolver().AuthIngestToken(r.Context(), secret)
			if err != nil || !store.TokenHasScope(tok, "event:write") {
				// Let the ingest handler reject invalid/under-scoped tokens.
				next.ServeHTTP(w, r)
				return
			}
			orgID, err = s.ingestResolver().OrgIDForProject(r.Context(), tok.ProjectID)
			if err != nil || orgID == uuid.Nil {
				// Fail closed: an unresolvable org must not mean "unlimited".
				writeErr(w, http.StatusInternalServerError, "internal", "could not resolve token organization", true)
				return
			}
		}
		if err := billing.CheckEvents(r.Context(), s.quotaBillingResolver(), orgID, time.Now()); err != nil {
			if billing.IsQuotaExceeded(err) {
				writeErr(w, 429, "quota_exceeded", err.Error(), false)
				return
			}
			// Other billing errors (e.g. unknown plan tier) are treated as
			// 500 to surface operational issues.
			writeErr(w, 500, "internal", err.Error(), true)
			return
		}
		next.ServeHTTP(w, r)
	})
}
