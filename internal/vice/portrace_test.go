package vice

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// holdPort listens on a free loopback port and returns it. With accept the
// holder takes connections and never says a word (a process that is not
// VICE); without it nobody accepts.
func holdPort(t *testing.T, accept bool) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	if accept {
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				mu.Lock()
				conns = append(conns, c)
				mu.Unlock()
			}
		}()
	}
	t.Cleanup(func() {
		ln.Close()
		mu.Lock()
		for _, c := range conns {
			c.Close()
		}
		mu.Unlock()
	})
	return ln.Addr().(*net.TCPAddr).Port
}

// pickerOf makes pickPort return the ports in order, then free ones, and
// counts the calls.
func pickerOf(t *testing.T, ports ...int) *int {
	t.Helper()
	old := pickPort
	t.Cleanup(func() { pickPort = old })
	calls := 0
	pickPort = func() (int, error) {
		calls++
		if calls <= len(ports) {
			return ports[calls-1], nil
		}
		return old()
	}
	return &calls
}

// The first port is taken between the probe and VICE: the launch moves on.
func TestLaunchRetriesWhenThePortIsTaken(t *testing.T) {
	calls := pickerOf(t, holdPort(t, false))
	s, err := launchFake(t, "ok", Program{})
	if err != nil {
		t.Fatal(err)
	}
	if *calls != 2 {
		t.Fatalf("picked %d ports, want 2", *calls)
	}
	if Active() != s {
		t.Fatal("session not active")
	}
}

// The text monitor port is taken: VICE runs on without it and the launch is
// repeated on fresh ports.
func TestLaunchRetriesWhenTheTextPortIsTaken(t *testing.T) {
	// Attempt 1 gets a free binary port (0 = ask the OS) and a taken text
	// port.
	old := pickPort
	t.Cleanup(func() { pickPort = old })
	held := holdPort(t, false)
	calls := 0
	pickPort = func() (int, error) {
		calls++
		if calls == 2 {
			return held, nil
		}
		return old()
	}
	cfg := fakeConfig(t, "ok")
	cfg.TextMonitor = true
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if calls != 4 {
		t.Fatalf("picked %d ports, want 4", calls)
	}
	if strings.HasSuffix(s.TextAddr(), ":"+strconv.Itoa(held)) {
		t.Fatal("kept the taken text port")
	}
}

// A port held by something that accepts and never answers (not VICE): the
// ping times out and every attempt is used.
func TestLaunchGivesUpAfterThreeAttempts(t *testing.T) {
	old := pingTimeout
	pingTimeout = 200 * time.Millisecond
	t.Cleanup(func() { pingTimeout = old })
	// "silent" never listens, so the held port is what the dial reaches.
	held := holdPort(t, true)
	calls := pickerOf(t, held, held, held, held, held)
	cfg := fakeConfig(t, "silent")
	_, err := Launch(context.Background(), cfg, Program{})
	if err == nil {
		t.Fatal("no error")
	}
	if !errors.Is(err, errPortTaken) || !strings.Contains(err.Error(), "3 attempts") {
		t.Fatalf("got %v", err)
	}
	if *calls != maxLaunchAttempts {
		t.Fatalf("picked %d ports, want %d", *calls, maxLaunchAttempts)
	}
	if Active() != nil {
		t.Fatal("slot not released")
	}
}

// VICE says that it could not bind and runs on: no waiting for a monitor
// that will never come.
func TestLaunchNoticesABindFailureAtOnce(t *testing.T) {
	calls := pickerOf(t)
	cfg := fakeConfig(t, "nobind")
	cfg.StartTimeout = 20 * time.Second
	start := time.Now()
	_, err := Launch(context.Background(), cfg, Program{})
	if err == nil || !errors.Is(err, errPortTaken) {
		t.Fatalf("got %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("took %v", d)
	}
	if *calls != maxLaunchAttempts {
		t.Fatalf("picked %d ports, want %d", *calls, maxLaunchAttempts)
	}
	if !strings.Contains(err.Error(), "bind() failed") {
		t.Fatalf("emulator output missing: %v", err)
	}
}

// An emulator that dies for another reason is not retried.
func TestLaunchDoesNotRetryOtherFailures(t *testing.T) {
	calls := pickerOf(t)
	if _, err := launchFake(t, "die", Program{}); err == nil || errors.Is(err, errPortTaken) {
		t.Fatalf("got %v", err)
	}
	if *calls != 1 {
		t.Fatalf("picked %d ports, want 1", *calls)
	}
}

func TestTailBindFailure(t *testing.T) {
	var tl tail
	ch := tl.BindFailed()
	_, _ = tl.Write([]byte("Error - vice_network_server(): bind() fa"))
	select {
	case <-ch:
		t.Fatal("too early")
	default:
	}
	_, _ = tl.Write([]byte("iled: Address already in use\n"))
	select {
	case <-ch:
	default:
		t.Fatal("not closed")
	}
	if !tl.SawBindFailure() {
		t.Fatal("not seen")
	}
}
