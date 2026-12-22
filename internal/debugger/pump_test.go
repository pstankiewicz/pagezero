package debugger

import (
	"testing"
)

// drainPump closes the pump and returns everything it still delivers.
func drainPump(p *pump) []Event {
	p.close()
	var out []Event
	for ev := range p.out {
		out = append(out, ev)
	}
	return out
}

// stateKinds lists the kinds of the state events, in order.
func stateKinds(evs []Event) []EventKind {
	var k []EventKind
	for _, ev := range evs {
		if isStateEvent(ev) {
			k = append(k, ev.Kind)
		}
	}
	return k
}

// A flood of log lines behind a stalled consumer never pushes out a stop or a
// resume (audit 47, A47-R1).
func TestPumpKeepsStateEventsUnderALogFlood(t *testing.T) {
	p := newPump()
	p.push(Event{Kind: EventResumed, State: Running})
	for range 2 * maxQueued {
		p.push(Event{Kind: EventLog, Message: "x"})
	}
	p.push(Event{Kind: EventStopped, State: Stopped, Stop: &Stop{PC: 0x1234}})
	p.push(Event{Kind: EventPointsChanged, State: Stopped})
	for range 2 * maxQueued {
		p.push(Event{Kind: EventError})
	}
	p.mu.Lock()
	if len(p.q) > maxQueued {
		t.Errorf("queue %d over %d", len(p.q), maxQueued)
	}
	p.mu.Unlock()
	got := stateKinds(drainPump(p))
	want := []EventKind{EventResumed, EventStopped, EventPointsChanged}
	if len(got) != len(want) {
		t.Fatalf("state events %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("state events %v, want %v", got, want)
		}
	}
}

// When state events alone fill the queue they are coalesced: the consumer
// still ends on the last state, and the last stop keeps its data.
func TestPumpCoalescesAFloodOfStateEvents(t *testing.T) {
	p := newPump()
	for i := range 3 * maxQueued {
		p.push(Event{Kind: EventResumed, State: Running})
		p.push(Event{Kind: EventStopped, State: Stopped, Stop: &Stop{Seq: uint64(i)}})
		if i == 10 {
			p.push(Event{Kind: EventPointsChanged, State: Stopped})
		}
	}
	p.mu.Lock()
	if len(p.q) > maxQueued {
		t.Errorf("queue %d over %d", len(p.q), maxQueued)
	}
	if p.dropped == 0 {
		t.Error("nothing counted as coalesced")
	}
	p.mu.Unlock()
	evs := drainPump(p)
	var points bool
	var last Event
	for _, ev := range evs {
		if ev.Kind == EventPointsChanged {
			points = true
			continue
		}
		last = ev
	}
	if last.Kind != EventStopped || last.Stop == nil || last.Stop.Seq != 3*maxQueued-1 {
		t.Fatalf("last event %+v", last)
	}
	if !points {
		t.Fatal("the points change was lost")
	}
}
