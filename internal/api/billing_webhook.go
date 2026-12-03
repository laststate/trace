package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/laststate/trace/internal/billing"
)

// billingWebhook handles POST /v1/billing/webhook — the realtime receiver for
// billing-service v2 outbound events (invoice.paid, subscription.canceled,
// usage.limit_exceeded, ...). It verifies X-LastState-Signature over the exact
// raw bytes and applies subscription changes through the same atomic,
// idempotent entitlement flow as the admin API. Telemetry-only events are
// acknowledged without touching state. A failed apply returns 5xx so the
// billing service retries instead of losing the change.
//
// Configure with TRACE_BILLING_HMAC_SECRET (must match the secret registered
// via POST billing-service /v1/webhook-endpoints).
func (s *Server) entitlementStore() billing.ApplyEntitlementsStore {
	if s.testEntitlementStore != nil {
		return s.testEntitlementStore
	}
	return s.Store
}

func (s *Server) billingWebhook(w http.ResponseWriter, r *http.Request) {
	secret := strings.TrimSpace(os.Getenv("TRACE_BILLING_HMAC_SECRET"))
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
		return
	}
	sig := r.Header.Get("X-LastState-Signature")
	// Prefer a timestamped signature when the producer supplies it, hardening
	// against replay. Fall back to raw-body signing for older producers;
	// idempotency on billing_event_id still prevents double-apply.
	if ts := r.Header.Get("X-LastState-Timestamp"); ts != "" {
		if err := billing.VerifyWebhookSignatureV2(secret, ts, raw, sig, time.Now()); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid signature"})
			return
		}
	} else if err := billing.VerifyWebhookSignature(secret, raw, sig); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid signature"})
		return
	}
	var evt billing.BillingEvent
	if err := json.Unmarshal(raw, &evt); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid event JSON"})
		return
	}
	if s.Log != nil {
		s.Log.Info("billing event received",
			"type", evt.Type,
			"org", evt.OrganizationID.String(),
			"event", r.Header.Get("X-LastState-Event"),
		)
	}
	applied := false
	req, applicable := billing.EntitlementRequestFromEvent(evt)
	if applicable {
		if s.Store == nil && s.testEntitlementStore == nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "entitlement store unavailable"})
			return
		}
		if _, err := billing.ApplyEntitlements(r.Context(), s.entitlementStore(), evt.OrganizationID, req); err != nil {
			if s.Log != nil {
				s.Log.Error("billing webhook: failed to apply entitlement", "type", evt.Type, "org", evt.OrganizationID.String(), "err", err)
			}
			// Non-2xx makes the billing service retry; the billing_event_id
			// idempotency key keeps retries safe.
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to apply entitlement"})
			return
		}
		applied = true
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"type":    evt.Type,
		"applied": applied,
	})
}
