package discovery

import "sync/atomic"

// Bus is a bounded observation queue. Publish never blocks. When the queue
// is full the newest observation is dropped and counted.
type Bus struct {
	ch        chan Observation
	dropped   atomic.Uint64
	published atomic.Uint64
}

// NewBus returns a bus that holds size observations. A non-positive size
// becomes 1 so a worker can still make progress.
func NewBus(size int) *Bus {
	if size < 1 {
		size = 1
	}
	return &Bus{ch: make(chan Observation, size)}
}

// Publish enqueues obs. It returns false when obs was dropped.
func (b *Bus) Publish(obs Observation) bool {
	if b == nil || b.ch == nil {
		return false
	}
	select {
	case b.ch <- obs:
		b.published.Add(1)
		return true
	default:
		b.dropped.Add(1)
		return false
	}
}

// C receives accepted observations. The channel stays open for the process.
func (b *Bus) C() <-chan Observation {
	if b == nil {
		return nil
	}
	return b.ch
}

// Dropped reports how many observations were discarded.
func (b *Bus) Dropped() uint64 {
	if b == nil {
		return 0
	}
	return b.dropped.Load()
}

// Published reports how many observations were queued.
func (b *Bus) Published() uint64 {
	if b == nil {
		return 0
	}
	return b.published.Load()
}
