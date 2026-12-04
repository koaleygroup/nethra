package events

import "testing"

func TestDurableHandlerSeesEveryEvent(t *testing.T) {
	bus := NewBus()
	var got []Event
	bus.SubscribeDurable(func(event Event) { got = append(got, event) })
	first := bus.Publish(Event{Type: "device.joined", DeviceID: "aa"})
	second := bus.Publish(Event{Type: "device.left", DeviceID: "aa"})
	if first.ID == "" || second.ID == first.ID || len(got) != 2 {
		t.Fatalf("ids %s %s got %d", first.ID, second.ID, len(got))
	}
}

func TestFullSubscriberDropsNewest(t *testing.T) {
	bus := NewBus()
	_, _ = bus.Subscribe(1)
	bus.Publish(Event{Type: "device.joined"})
	bus.Publish(Event{Type: "device.left"})
	if bus.Dropped() != 1 {
		t.Fatalf("dropped = %d", bus.Dropped())
	}
}
