// Package events delivers typed network events.
// Durable handlers run inline and must not drop the event.
// Buffered subscribers drop the newest event when they are full so a slow
// client cannot stall discovery.
package events

import (
	"fmt"
	"sync"
	"time"
)

// Event is one recorded change. ID and Timestamp are filled by Publish when empty.
type Event struct {
	ID        string
	Type      string
	DeviceID  string
	Timestamp time.Time
	Metadata  map[string]string
}

// Bus fans an event out to durable handlers and buffered subscribers.
type Bus struct {
	mu      sync.Mutex
	next    int64
	durable []func(Event)
	subs    []*subscriber
	dropped int64
}

type subscriber struct {
	ch chan Event
}

// NewBus returns an empty bus.
func NewBus() *Bus {
	return &Bus{}
}

// SubscribeDurable registers a handler that runs before Publish returns.
func (b *Bus) SubscribeDurable(fn func(Event)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	b.durable = append(b.durable, fn)
	b.mu.Unlock()
}

// Subscribe returns a buffered channel. A full buffer drops the new event.
// Cancel removes the subscriber so a disconnected client is not retained.
func (b *Bus) Subscribe(buffer int) (<-chan Event, func()) {
	if buffer < 1 {
		buffer = 1
	}
	sub := &subscriber{ch: make(chan Event, buffer)}
	cancel := func() {}
	if b == nil {
		return sub.ch, cancel
	}
	b.mu.Lock()
	b.subs = append(b.subs, sub)
	b.mu.Unlock()
	cancel = func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		kept := b.subs[:0]
		for _, item := range b.subs {
			if item != sub {
				kept = append(kept, item)
			}
		}
		b.subs = kept
	}
	return sub.ch, cancel
}

// Publish copies the event, assigns an id when needed, and delivers it.
func (b *Bus) Publish(event Event) Event {
	if b == nil {
		return event
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if event.ID == "" {
		b.next++
		event.ID = fmt.Sprintf("evt_%d", b.next)
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	} else {
		event.Timestamp = event.Timestamp.UTC()
	}
	if event.Metadata != nil {
		copied := make(map[string]string, len(event.Metadata))
		for key, value := range event.Metadata {
			copied[key] = value
		}
		event.Metadata = copied
	}
	for _, fn := range b.durable {
		fn(event)
	}
	for _, sub := range b.subs {
		select {
		case sub.ch <- event:
		default:
			b.dropped++
		}
	}
	return event
}

// Dropped counts events that missed a full subscriber buffer.
func (b *Bus) Dropped() int64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dropped
}
