package notify

import "encoding/json"

// ParseThreadID extracts the id needed to reply inside an existing thread.
// Unsupported channels return an empty string; callers then post to the
// channel as before.
func ParseThreadID(channel, body string) string {
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		return ""
	}
	key := "ts"
	if channel == "discord" {
		key = "id"
	} else if channel != "slack" {
		return ""
	}
	var id string
	if err := json.Unmarshal(m[key], &id); err != nil {
		return ""
	}
	return id
}
