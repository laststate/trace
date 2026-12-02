package postmortem

import "fmt"

// MinimalMarkdown builds a postmortem from what Trace already knows, without
// needing an external LLM. Used as a fallback and as the core of auto-resolve
// summaries; richer reports can be generated later via Manager.
func MinimalMarkdown(in IssueData) string {
	return fmt.Sprintf(`# %s

| Field | Value |
|---|---|
| Status | resolved |
| Severity | %s |
| Fingerprint | %s |
| Events | %d |
| Affected devices | %d |
| First seen | %s |
| Last seen | %s |

## Summary

Incident `+"`%s`"+` was resolved. No external LLM is configured; this is a
timeline-based summary generated from Trace events.

## Timeline

- %s — first event
- %s — last event
- resolved via Trace

## Evidence

Fingerprint `+"`%s`"+`, %d events across %d affected devices.
`, in.Title, in.Severity, in.Fingerprint, in.EventCount, in.AffectedDevices,
		in.FirstSeen, in.LastSeen, in.ID, in.FirstSeen, in.LastSeen, in.Fingerprint, in.EventCount, in.AffectedDevices)
}
