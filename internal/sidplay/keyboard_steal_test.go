package sidplay

import (
	"testing"
	"time"

	"pagezero/internal/sidregs"
)

// voiceSeen records what a voice's control and frequency registers showed in
// the snapshots of successive frames.
type voiceSeen struct {
	gate []bool
	freq []uint16
}

func (k *Keyboard) watch(voice int, d time.Duration) voiceSeen {
	var out voiceSeen
	last := -1
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		s := k.Snapshot()
		if len(s.SIDs) == 1 && s.Frame != last {
			last = s.Frame
			v := sidregs.Decode(s.SIDs[0].Regs, 0, 0).Voices[voice]
			out.gate = append(out.gate, v.Gate)
			out.freq = append(out.freq, v.Freq)
		}
		time.Sleep(time.Millisecond)
	}
	return out
}

func TestStolenVoiceRestartsTheEnvelope(t *testing.T) {
	k, _ := newKeyboard(t)
	now := time.Now()
	k.NoteOn("Z", now) // voice 1
	k.NoteOn("C", now) // voice 2
	k.NoteOn("B", now) // voice 3
	waitFor(t, "three voices", func() bool {
		r := k.Snapshot().SIDs
		return len(r) == 1 && r[0].Regs[0] != 0 && r[0].Regs[7] != 0 && r[0].Regs[14] != 0
	})
	time.Sleep(60 * time.Millisecond)
	old := k.Snapshot().SIDs[0].Regs[0]
	// The oldest note (voice 1) is stolen by a new one.
	done := make(chan voiceSeen)
	go func() { done <- k.watch(0, 400*time.Millisecond) }()
	time.Sleep(20 * time.Millisecond)
	k.NoteOn("X", now)
	seen := <-done
	want := sidregs.FreqFor(48+2, sidregs.ClockPAL)
	// The gate goes low in one frame, with the old pitch or the new one not
	// yet written, and high in a later one with the new pitch.
	low, high := -1, -1
	for i, g := range seen.gate {
		if !g && low < 0 {
			low = i
		}
		if g && low >= 0 && seen.freq[i] == want {
			high = i
			break
		}
	}
	if low < 0 || high < 0 || high <= low {
		t.Fatalf("no gate-off frame followed by a gate-on frame with the new pitch %#x (old %#x): gate %v freq %x", want, old, seen.gate, seen.freq)
	}
	for i := low; i < high; i++ {
		if seen.gate[i] && seen.freq[i] == want {
			t.Errorf("the new note started before the gate had been seen low")
		}
	}
}

func TestStolenVoiceRestartIsCancelledByARelease(t *testing.T) {
	k, _ := newKeyboard(t)
	now := time.Now()
	k.NoteOn("Z", now)
	k.NoteOn("C", now)
	k.NoteOn("B", now)
	waitFor(t, "three voices", func() bool {
		r := k.Snapshot().SIDs
		return len(r) == 1 && r[0].Regs[0] != 0 && r[0].Regs[7] != 0 && r[0].Regs[14] != 0
	})
	k.NoteOn("X", now)  // steals voice 1 ...
	k.NoteOff("X", now) // ... and is let go before its gate went on
	time.Sleep(80 * time.Millisecond)
	seen := k.watch(0, 200*time.Millisecond)
	for i, g := range seen.gate {
		if g {
			t.Fatalf("the gate of the stolen voice went on after the key was released (frame %d): %v", i, seen.gate)
		}
	}
	if len(k.Held()) != 2 {
		t.Errorf("held %v", k.Held())
	}
}
