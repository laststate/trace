package api

import (
	"encoding/json"
	"fmt"
	"sync"
)

// EventBus fans short-lived UI events out to SSE subscribers. It is in-memory
// on purpose: a restart just means clients fall back to the polling snapshot.
type EventBus struct {
	mu   sync.RWMutex
	subs map[chan []byte]struct{}
}

func NewEventBus() *EventBus {
	return &EventBus{subs: make(map[chan []byte]struct{})}
}

func (b *EventBus) Subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 16)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subs, ch)
			b.mu.Unlock()
			close(ch)
		})
	}
}

func (b *EventBus) Publish(name string, payload any) {
	bts, err := json.Marshal(payload)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", name, bts))
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.subs {
		select {
		case ch <- frame:
		default: // a slow client must never block an incident update
		}
	}
}
