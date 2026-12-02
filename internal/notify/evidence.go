package notify

// Evidence is the proof attached to an alert: the hash of the LEP envelope
// and, where available, a reference to the hardware-in-the-loop capture.
type Evidence struct {
	LEPHash      string `json:"lep_hash,omitempty"`
	HILReference string `json:"hil_reference,omitempty"`
	EventID      string `json:"event_id,omitempty"`
}

func (e Evidence) present() bool {
	return e.LEPHash != "" || e.HILReference != "" || e.EventID != ""
}

// WithEvidence returns a copy of payload with `evidence` attached when there
// is any. The original map is never mutated.
func WithEvidence(payload map[string]any, ev Evidence) map[string]any {
	out := make(map[string]any, len(payload)+1)
	for k, v := range payload {
		out[k] = v
	}
	if ev.present() {
		out["evidence"] = ev
	}
	return out
}
