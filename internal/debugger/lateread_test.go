package debugger

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A read whose deadline passes while it waits for another operation (a
// loaded machine with several emulators: an MCP stop report reads with a
// one-second limit) fails on its own. Before, the monitor client closed the
// connection for the write that came after the deadline, the session ended
// (Exited) and the IDE closed VICE: "no emulator is running" after a pause.
func TestLateReadKeepsTheSession(t *testing.T) {
	s, f, _ := attach(t, Options{})
	f.stopPlain(0x0810)
	if _, err := s.WaitStopped(ctxT(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	s.opMu.Lock() // another operation is slow
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := s.ReadMemory(ctx, BankCPU, 0x0400, 2)
		done <- err
	}()
	time.Sleep(200 * time.Millisecond)
	s.opMu.Unlock()
	if err := <-done; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("late read: %v, want a deadline error", err)
	}
	time.Sleep(50 * time.Millisecond) // a closed connection would end the session by now
	if st := s.State(); st != Stopped {
		t.Fatalf("state %v after a late read, want stopped", st)
	}
	f.poke(0x0400, 0x12, 0x34)
	mv, err := s.ReadMemory(ctxT(t, 5*time.Second), BankCPU, 0x0400, 2)
	if err != nil || len(mv.Data) != 2 {
		t.Fatalf("next read: %v %v", mv.Data, err)
	}
}
