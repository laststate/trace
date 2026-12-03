package billing

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// EntitlementRequestFromEvent turns a signed billing webhook event into the
// canonical entitlement update. Only subscription-changing events are
// applicable; telemetry (usage.limit_exceeded, meter reports) is acknowledged
// without touching state.
//
// The billing_event_id is the original event ID, so the admin API path and the
// webhook path share one idempotency key: whichever arrives first applies the
// change, the retry is a no-op.
func EntitlementRequestFromEvent(evt BillingEvent) (ApplyEntitlementsRequest, bool) {
	if evt.OrganizationID == uuid.Nil {
		return ApplyEntitlementsRequest{}, false
	}
	eventID := evt.ID
	if eventID == "" {
		eventID = dataString(evt.Data, "id", "event_id")
	}
	if eventID == "" {
		return ApplyEntitlementsRequest{}, false // no idempotency key: never mutate
	}

	t := strings.ToLower(evt.Type)
	relevant := strings.Contains(t, "subscription") || strings.Contains(t, "invoice") ||
		strings.Contains(t, "checkout") || strings.Contains(t, "entitlement") || strings.Contains(t, "plan")
	if !relevant {
		return ApplyEntitlementsRequest{}, false
	}

	status := dataString(evt.Data, "subscription_status", "status")
	if status == "" {
		status = statusFromEventType(t)
	}
	tier := dataString(evt.Data, "plan_tier", "tier")
	if tier == "" {
		if nested, ok := evt.Data["plan"].(map[string]any); ok {
			tier = dataString(nested, "tier", "plan_tier", "id")
		}
	}
	if tier == "" || status == "" {
		return ApplyEntitlementsRequest{}, false // insufficient data: fail closed
	}
	switch status {
	case StatusActive, StatusTrialing, StatusPastDue, StatusSuspended, StatusCanceled:
	default:
		return ApplyEntitlementsRequest{}, false
	}

	req := ApplyEntitlementsRequest{
		BillingEventID:         eventID,
		PlanTier:               tier,
		SubscriptionStatus:     status,
		BillingCustomerRef:     dataString(evt.Data, "customer_ref", "customer_id"),
		BillingSubscriptionRef: dataString(evt.Data, "subscription_ref", "subscription_id"),
		Reason:                 evt.Type,
	}
	if grace := dataString(evt.Data, "grace_period_ends_at"); grace != "" {
		if parsed, err := time.Parse(time.RFC3339, grace); err == nil {
			req.GracePeriodEndsAt = &parsed
		}
	}
	return req, true
}

func statusFromEventType(t string) string {
	switch {
	case strings.Contains(t, "cancel"), strings.Contains(t, "deleted"):
		return StatusCanceled
	case strings.Contains(t, "past_due"), strings.Contains(t, "payment_failed"):
		return StatusPastDue
	case strings.Contains(t, "suspend"):
		return StatusSuspended
	case strings.Contains(t, "trial"):
		return StatusTrialing
	case strings.Contains(t, "paid"), strings.Contains(t, "active"),
		strings.Contains(t, "renew"), strings.Contains(t, "completed"):
		return StatusActive
	}
	return ""
}

func dataString(data map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := data[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}
