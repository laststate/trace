package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/laststate/trace/internal/store"
)

type webhookEntitlementStore struct {
	subs map[uuid.UUID]store.OrgSubscription
	fail bool
}

func (f *webhookEntitlementStore) ApplyEntitlementsAtomically(ctx context.Context, orgID uuid.UUID, billingEventID, tier, status string, graceEndsAt *time.Time, customerRef, subscriptionRef, actor, reason string, payload json.RawMessage) (store.OrgSubscription, bool, error) {
	if f.fail {
		return store.OrgSubscription{}, false, store.ErrNotFound
	}
	if _, ok := f.subs[orgID]; !ok {
		return store.OrgSubscription{}, false, store.ErrNotFound
	}
	next := store.OrgSubscription{OrganizationID: orgID, PlanTier: tier, SubscriptionStatus: status, GracePeriodEndsAt: graceEndsAt}
	f.subs[orgID] = next
	return next, true, nil
}

func signedBillingRequest(t *testing.T, secret string, body []byte, valid bool) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/billing/webhook", bytes.NewReader(body))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !valid {
		sig = "sha256=00"
	}
	req.Header.Set("X-LastState-Signature", sig)
	return req
}

// receiving the notification must actually update the subscription.
func TestBillingWebhook_AppliesEntitlement(t *testing.T) {
	secret := "webhook-secret"
	t.Setenv("TRACE_BILLING_HMAC_SECRET", secret)
	org := uuid.New()
	st := &webhookEntitlementStore{subs: map[uuid.UUID]store.OrgSubscription{
		org: {OrganizationID: org, PlanTier: "free", SubscriptionStatus: "active"},
	}}
	s := &Server{testEntitlementStore: st}
	body := []byte(`{"id":"evt_1","type":"customer.subscription.updated","organization_id":"` + org.String() + `","data":{"status":"active","plan_tier":"pro"}}`)
	rr := httptest.NewRecorder()
	s.billingWebhook(rr, signedBillingRequest(t, secret, body, true))
	if rr.Code != http.StatusAccepted {
		t.Fatalf("got %d want 202 body=%s", rr.Code, rr.Body.String())
	}
	if st.subs[org].PlanTier != "pro" {
		t.Fatalf("webhook did not apply entitlement: %+v", st.subs[org])
	}
	var resp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["applied"] != true {
		t.Fatalf("response should report applied=true: %s", rr.Body.String())
	}
}

func TestBillingWebhook_RejectsBadSignature(t *testing.T) {
	secret := "webhook-secret"
	t.Setenv("TRACE_BILLING_HMAC_SECRET", secret)
	org := uuid.New()
	st := &webhookEntitlementStore{subs: map[uuid.UUID]store.OrgSubscription{
		org: {OrganizationID: org, PlanTier: "free", SubscriptionStatus: "active"},
	}}
	s := &Server{testEntitlementStore: st}
	body := []byte(`{"id":"evt_2","type":"invoice.paid","organization_id":"` + org.String() + `","data":{"status":"active","plan_tier":"pro"}}`)
	rr := httptest.NewRecorder()
	s.billingWebhook(rr, signedBillingRequest(t, secret, body, false))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("got %d want 401", rr.Code)
	}
	if st.subs[org].PlanTier != "free" {
		t.Fatal("unsigned event must not change entitlement")
	}
}

func TestBillingWebhook_TelemetryDoesNotMutate(t *testing.T) {
	secret := "webhook-secret"
	t.Setenv("TRACE_BILLING_HMAC_SECRET", secret)
	org := uuid.New()
	st := &webhookEntitlementStore{subs: map[uuid.UUID]store.OrgSubscription{
		org: {OrganizationID: org, PlanTier: "free", SubscriptionStatus: "active"},
	}}
	s := &Server{testEntitlementStore: st}
	body := []byte(`{"id":"evt_3","type":"usage.limit_exceeded","organization_id":"` + org.String() + `","data":{"plan_tier":"pro"}}`)
	rr := httptest.NewRecorder()
	s.billingWebhook(rr, signedBillingRequest(t, secret, body, true))
	if rr.Code != http.StatusAccepted {
		t.Fatalf("got %d want 202", rr.Code)
	}
	if st.subs[org].PlanTier != "free" {
		t.Fatal("telemetry event must not change entitlement")
	}
}

// A failed apply must return non-2xx so the billing service retries.
func TestBillingWebhook_FailedApplyReturnsServerError(t *testing.T) {
	secret := "webhook-secret"
	t.Setenv("TRACE_BILLING_HMAC_SECRET", secret)
	org := uuid.New()
	st := &webhookEntitlementStore{subs: map[uuid.UUID]store.OrgSubscription{
		org: {OrganizationID: org, PlanTier: "free", SubscriptionStatus: "active"},
	}, fail: true}
	s := &Server{testEntitlementStore: st}
	body := []byte(`{"id":"evt_4","type":"invoice.paid","organization_id":"` + org.String() + `","data":{"status":"active","plan_tier":"pro"}}`)
	rr := httptest.NewRecorder()
	s.billingWebhook(rr, signedBillingRequest(t, secret, body, true))
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("got %d want 500 so billing retries body=%s", rr.Code, rr.Body.String())
	}
}
