package api

import (
	"bytes"
	"testing"
	"time"
)

func TestEventBusPublishSubscribe(t *testing.T) {
	bus := NewEventBus()
	ch, unsubscribe := bus.Subscribe()
	defer unsubscribe()

	bus.Publish("issue_update", map[string]any{"issue_id": "abc", "action": "ack"})
	select {
	case msg := <-ch:
		if !bytes.Contains(msg, []byte(`"issue_id":"abc"`)) || !bytes.Contains(msg, []byte(`event: issue_update`)) {
			t.Fatalf("unexpected SSE frame: %s", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("event was not delivered")
	}
}
