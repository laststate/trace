package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/laststate/trace/internal/billing"
	"github.com/laststate/trace/internal/store"
)

// quotaTestIngest fakes the token -> org resolution used by the quota
// middleware. No live database is needed.
type quotaTestIngest struct {
	tok store.Token
	org uuid.UUID
	err error
}

func (q *quotaTestIngest) AuthIngestToken(ctx context.Context, secret string) (store.Token, error) {
	if q.err != nil {
		return store.Token{}, q.err
	}
	return q.tok, nil
}

func (q *quotaTestIngest) OrgIDForProject(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error) {
	if q.err != nil {
		return uuid.Nil, q.err
	}
	return q.org, nil
}

// quotaTestBilling fakes billing.Resolver with a fixed plan and usage counter.
type quotaTestBilling struct {
	org   uuid.UUID
	limit int64
	used  int64
}

func (q *quotaTestBilling) GetOrgSubscription(ctx context.Context, orgID uuid.UUID) (store.OrgSubscription, error) {
	return store.OrgSubscription{
		OrganizationID:     q.org,
		PlanTier:           "pro",
		SubscriptionStatus: billing.StatusActive,
	}, nil
}

func (q *quotaTestBilling) GetPlan(ctx context.Context, tier string) (store.PlanLimit, error) {
	return store.PlanLimit{Tier: tier, EventsPerMonth: q.limit, Active: true}, nil
}

func (q *quotaTestBilling) CurrentUsage(ctx context.Context, orgID uuid.UUID, kind string) (store.UsageCounter, error) {
	return store.UsageCounter{OrganizationID: orgID, Kind: kind, Counter: q.used, UpdatedAt: time.Now()}, nil
}

func newQuotaTestServer(org uuid.UUID, limit, used int64) (*Server, *bool) {
	hits := false
	s := &Server{
		// No session is resolvable: the fake returns a zero session, so the
		// middleware must take the token-authenticated path.
		testResolver: &fakeSessionResolver{},
		testIngestResolver: &quotaTestIngest{
			tok: store.Token{ID: uuid.New(), ProjectID: uuid.New(), Scopes: []string{"event:write"}},
			org: org,
		},
		testBillingResolver: &quotaTestBilling{org: org, limit: limit, used: used},
	}
	return s, &hits
}

func quotaRequest() *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/ingest", nil)
	r.Header.Set("Authorization", "Bearer lst_ingest_xxxxxxxxxxxxxxxx")
	return r
}

// Regression: a token-authenticated ingest must be checked against
// the organization that owns the token's project. The old middleware skipped
// quota checks whenever there was no browser session.
func TestQuotaMiddleware_TokenIngestEnforcesQuota(t *testing.T) {
	org := uuid.New()
	s, hits := newQuotaTestServer(org, 1, 1)
	h := s.quotaMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits = true
		w.WriteHeader(http.StatusAccepted)
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, quotaRequest())
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("quota exhausted: got %d want 429 body=%s", rr.Code, rr.Body.String())
	}
	if *hits {
		t.Fatal("handler must not run when the token's org is over quota")
	}
}

func TestQuotaMiddleware_TokenIngestBelowQuotaPasses(t *testing.T) {
	org := uuid.New()
	s, hits := newQuotaTestServer(org, 10, 1)
	h := s.quotaMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits = true
		w.WriteHeader(http.StatusAccepted)
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, quotaRequest())
	if rr.Code != http.StatusAccepted {
		t.Fatalf("got %d want 202 body=%s", rr.Code, rr.Body.String())
	}
	if !*hits {
		t.Fatal("handler should run below quota")
	}
}

// A client-supplied X-Org-ID must not redirect token quota to another org.
func TestQuotaMiddleware_TokenIgnoresClientOrgHeader(t *testing.T) {
	org := uuid.New()
	s, hits := newQuotaTestServer(org, 1, 1)
	h := s.quotaMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits = true
		w.WriteHeader(http.StatusAccepted)
	}))
	r := quotaRequest()
	r.Header.Set("X-Org-ID", uuid.New().String()) // different, unlimited org
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, r)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("X-Org-ID must not bypass the token's quota: got %d", rr.Code)
	}
	if *hits {
		t.Fatal("handler must not run")
	}
}

func TestQuotaMiddleware_NoAuthPassesThroughToHandler(t *testing.T) {
	s, hits := newQuotaTestServer(uuid.New(), 1, 1)
	h := s.quotaMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits = true
		w.WriteHeader(http.StatusUnauthorized)
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/ingest", nil))
	if rr.Code != http.StatusUnauthorized || !*hits {
		t.Fatalf("anonymous request should reach the handler: code=%d hits=%v", rr.Code, *hits)
	}
}
