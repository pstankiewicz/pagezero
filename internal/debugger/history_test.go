package debugger

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// What VICE 3.10 printed for "chis 6" at a breakpoint, prompts included.
const sampleHistory = ".C:e13d  AE 0D 03    LDX $030D      A:00 X:61 Y:0d SP:f5 ..-B..Z.      5064155\n" +
	".C:e140  AC 0E 03    LDY $030E      A:00 X:00 Y:0d SP:f5 ..-B..Z.      5064159\n" +
	".C:e143  28          PLP            A:00 X:00 Y:00 SP:f5 ..-B..Z.      5064163\n" +
	".C:e144  6C 14 00    JMP ($0014)    A:00 X:00 Y:00 SP:f6 ..-.....      5064167\n" +
	".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      5064172\n" +
	".C:080f  20 1A 08    JSR $081A      A:00 X:00 Y:00 SP:f6 ..-...Z.      5064174\n" +
	"(C:$081a) "

func TestParseHistory(t *testing.T) {
	es, err := ParseHistory([]byte("(C:$081a) "+sampleHistory), 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 6 {
		t.Fatalf("%d entries", len(es))
	}
	e := es[3]
	if e.PC != 0xE144 || string(e.Bytes) != "\x6c\x14\x00" || e.Text != "JMP ($0014)" ||
		e.A != 0 || e.SP != 0xF6 || e.P != FlagU || e.Cycle != 5064167 || !e.HasCycle {
		t.Fatalf("%+v", e)
	}
	if es[0].P != FlagU|FlagB|FlagZ || es[0].X != 0x61 || es[0].Y != 0x0d {
		t.Fatalf("%+v", es[0])
	}
	if es[2].Text != "PLP" || len(es[2].Bytes) != 1 {
		t.Fatalf("%+v", es[2])
	}
	// The last line of the answer is a prompt, not an entry; an empty answer
	// is an empty history.
	if es, err := ParseHistory([]byte("(C:$081a) "), 8); err != nil || len(es) != 0 {
		t.Fatalf("%v %v", es, err)
	}
	// Without the cycle count (a VICE that does not print it) and with CRLF.
	es, err = ParseHistory([]byte(".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 NV-BDIZC\r\n"), 1)
	if err != nil || len(es) != 1 || es[0].HasCycle || es[0].P != 0xFF {
		t.Fatalf("%+v %v", es, err)
	}
	// Accumulator form.
	es, err = ParseHistory([]byte(".C:2000  0A          ASL A          A:01 X:00 Y:00 SP:ff ..-.....      7\n"), 1)
	if err != nil || es[0].Text != "ASL A" {
		t.Fatalf("%+v %v", es, err)
	}
}

func TestParseHistoryRejects(t *testing.T) {
	good := ".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100\n"
	bad := map[string]string{
		"error answer":      "ERROR -- Unexpected token:\n  chis x\n       ^\n",
		"stop banner":       ".C:081a  E8          INX            - A:00 X:03 Y:00 SP:f4 ..-.....    5101892\n",
		"short address":     ".C:80d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"address not hex":   ".C:08zd  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"no bytes":          ".C:080d  LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"four bytes":        ".C:080d  A2 00 00 00 LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"length mismatch":   ".C:080d  A2           LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"missing operand":   ".C:080d  A2 00       LDX            A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"stray operand":     ".C:080d  E8          INX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"bad operand":       ".C:080d  A2 00       LDX #$zz!      A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"bad mnemonic":      ".C:080d  A2 00       L#X #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100\n",
		"missing register":  ".C:080d  A2 00       LDX #$00       A:00 X:00 SP:f6 ..-.....      100\n",
		"register order":    ".C:080d  A2 00       LDX #$00       X:00 A:00 Y:00 SP:f6 ..-.....      100\n",
		"register value":    ".C:080d  A2 00       LDX #$00       A:000 X:00 Y:00 SP:f6 ..-.....      100\n",
		"short flags":       ".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-....      100\n",
		"wrong flag letter": ".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-..X..      100\n",
		"unused bit clear":  ".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ........      100\n",
		"bad cycle":         ".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      10x\n",
		"huge cycle":        ".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      99999999999999999999999\n",
		"trailing text":     ".C:080d  A2 00       LDX #$00       A:00 X:00 Y:00 SP:f6 ..-.....      100 x\n",
		"backwards cycles":  good + ".C:080f  20 1A 08    JSR $081A      A:00 X:00 Y:00 SP:f6 ..-...Z.      99\n",
		"too many lines":    good + good,
		"long line":         strings.Repeat("x", maxHistoryLine+1) + "\n",
	}
	for name, in := range bad {
		max := 1
		if name == "backwards cycles" {
			max = 4
		}
		if es, err := ParseHistory([]byte(in), max); !errors.Is(err, ErrHistoryBad) {
			t.Errorf("%s: %v %v", name, es, err)
		}
	}
	if _, err := ParseHistory(make([]byte, maxHistoryText+1), 1); !errors.Is(err, ErrHistoryBad) {
		t.Errorf("oversize: %v", err)
	}
}

// fakeTextMonitor stands in for VICE's text monitor: it greets nobody, writes
// a stop banner when a client connects (as VICE does at every stop), answers
// "stopwatch" and "chis N".
type fakeTextMonitor struct {
	t  *testing.T
	ln net.Listener

	mu      sync.Mutex
	clock   uint64
	cmds    []string
	conns   int
	history string // the answer to chis, before the prompt
	// onChis runs when chis arrives (the fake VICE can move the CPU there).
	onChis func()
	// onCmd runs for every command, before it is answered.
	onCmd func(line string)
	// answers are canned answers to other commands (the profiler's "prof"
	// commands), before the prompt.
	answers map[string]string
	// mode: "" ok, "silent" (never answers chis), "garbage", "moves" (the
	// second stopwatch differs), "huge" (endless output)
	mode string
}

func newFakeTextMonitor(t *testing.T) *fakeTextMonitor {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m := &fakeTextMonitor{t: t, ln: ln, clock: 5064180, history: sampleHistory[:strings.LastIndex(sampleHistory, "(C:")]}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			m.mu.Lock()
			m.conns++
			m.mu.Unlock()
			go m.serve(c)
		}
	}()
	return m
}

func (m *fakeTextMonitor) addr() string { return m.ln.Addr().String() }

func (m *fakeTextMonitor) setMode(mode string) {
	m.mu.Lock()
	m.mode = mode
	m.mu.Unlock()
}

func (m *fakeTextMonitor) setClock(c uint64) {
	m.mu.Lock()
	m.clock = c
	m.mu.Unlock()
}

func (m *fakeTextMonitor) commands() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.cmds...)
}

const fakePrompt = "(C:$081a) "

func (m *fakeTextMonitor) serve(c net.Conn) {
	defer c.Close()
	// The banner VICE writes unasked.
	c.Write([]byte(fakePrompt + "#1 (Stop on  exec 081a)   25/$019,   0/$00\n" +
		".C:081a  E8          INX            - A:00 X:01 Y:00 SP:f4 ..-.....    4974543\n" + fakePrompt))
	sc := bufio.NewScanner(c)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		m.mu.Lock()
		m.cmds = append(m.cmds, line)
		mode, clock, hist, onChis, onCmd := m.mode, m.clock, m.history, m.onChis, m.onCmd
		if line == "stopwatch" && mode == "drift" {
			m.clock += 7 // every reading differs: the CPU ran
			clock = m.clock
		}
		if strings.HasPrefix(line, "stopwatch") && mode == "moves" && len(m.cmds) > 2 {
			m.clock += 1000
			clock = m.clock
		}
		m.mu.Unlock()
		if onCmd != nil {
			onCmd(line)
		}
		if mode == "silent" && len(m.commands()) > 1 {
			continue // answered the stopwatch sync, then nothing
		}
		switch {
		case line == "stopwatch reset":
			m.mu.Lock()
			m.clock = 0
			m.mu.Unlock()
			fmt.Fprint(c, fakePrompt)
		case line == "stopwatch":
			fmt.Fprintf(c, "Stopwatch: %10d\n%s", clock, fakePrompt)
		case strings.HasPrefix(line, "chis "):
			if _, err := strconv.Atoi(line[5:]); err != nil {
				fmt.Fprintf(c, "ERROR -- Unexpected token:\n  %s\n%s", line, fakePrompt)
				continue
			}
			if onChis != nil {
				onChis()
			}
			switch mode {
			case "silent":
			case "garbage":
				fmt.Fprintf(c, "this is not a history\n%s", fakePrompt)
			case "huge":
				for {
					if _, err := c.Write([]byte(strings.Repeat("x", 4096))); err != nil {
						return
					}
				}
			default:
				fmt.Fprintf(c, "%s%s", hist, fakePrompt)
			}
		default:
			m.mu.Lock()
			ans, ok := m.answers[line]
			m.mu.Unlock()
			if ok {
				fmt.Fprintf(c, "%s%s", ans, fakePrompt)
				continue
			}
			fmt.Fprintf(c, "ERROR -- Unknown command\n%s", fakePrompt)
		}
	}
}

func TestTextMonitorReadHistory(t *testing.T) {
	m := newFakeTextMonitor(t)
	tm, err := NewTextMonitor(m.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer tm.Close()
	ctx := ctxT(t, 10*time.Second)
	for i := 0; i < 2; i++ {
		raw, err := tm.ReadHistory(ctx, 6)
		if err != nil {
			t.Fatal(err)
		}
		if raw.Before != 5064180 || raw.After != 5064180 {
			t.Fatalf("clock %d %d", raw.Before, raw.After)
		}
		es, err := ParseHistory(raw.Text, 6)
		if err != nil || len(es) != 6 {
			t.Fatalf("%d entries, %v\n%q", len(es), err, raw.Text)
		}
	}
	// One connection for both reads: closing it would let VICE run the CPU.
	m.mu.Lock()
	conns := m.conns
	m.mu.Unlock()
	if conns != 1 {
		t.Fatalf("%d connections", conns)
	}
	want := []string{"stopwatch", "chis 6", "stopwatch", "stopwatch", "chis 6", "stopwatch"}
	if got := m.commands(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("commands %q", got)
	}
	if _, err := tm.ReadHistory(ctx, 0); err == nil {
		t.Fatal("n=0 accepted")
	}
	if _, err := tm.ReadHistory(ctx, MaxHistory+1); err == nil {
		t.Fatal("n above the maximum accepted")
	}
	if _, err := NewTextMonitor("example.com:80"); err == nil {
		t.Fatal("a remote address was accepted")
	}
}

func TestTextMonitorMisbehaviour(t *testing.T) {
	cases := []struct {
		mode string
		max  time.Duration
	}{{"silent", 3 * time.Second}, {"huge", 3 * time.Second}}
	for _, c := range cases {
		m := newFakeTextMonitor(t)
		m.setMode(c.mode)
		tm, _ := NewTextMonitor(m.addr())
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		start := time.Now()
		_, err := tm.ReadHistory(ctx, 10)
		cancel()
		if err == nil || time.Since(start) > c.max {
			t.Errorf("%s: %v after %v", c.mode, err, time.Since(start))
		}
		// The next read starts over on a new connection.
		m.setMode("")
		if _, err := tm.ReadHistory(ctxT(t, 5*time.Second), 6); err != nil {
			t.Errorf("%s: after the failure: %v", c.mode, err)
		}
		tm.Close()
	}
	// Nothing listens.
	ln, _ := net.Listen("tcp4", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	tm, _ := NewTextMonitor(addr)
	if _, err := tm.ReadHistory(ctxT(t, 5*time.Second), 6); err == nil {
		t.Error("no monitor, no error")
	}
	// A monitor that hangs up.
	ln, _ = net.Listen("tcp4", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			c.Close()
		}
	}()
	tm, _ = NewTextMonitor(ln.Addr().String())
	if _, err := tm.ReadHistory(ctxT(t, 5*time.Second), 6); err == nil {
		t.Error("hang-up, no error")
	}
}

func historyStop(t *testing.T, opt Options) (*Session, *fakeVICE) {
	t.Helper()
	s, f, _ := attach(t, opt)
	ctx := ctxT(t, 10*time.Second)
	f.setReg(rPC, 0x081A)
	f.setReg(rX, 0)
	f.stopPlain(0x081A)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	return s, f
}

func TestSessionHistory(t *testing.T) {
	m := newFakeTextMonitor(t)
	tm, _ := NewTextMonitor(m.addr())
	s, _ := historyStop(t, Options{History: tm})
	ctx := ctxT(t, 10*time.Second)
	h, err := s.History(ctx, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Entries) != 6 || h.Seq != s.LastStop().Seq || h.Cycle != 5064180 {
		t.Fatalf("%+v", h)
	}
	if h.Entries[5].PC != 0x080F || h.Entries[4].PC != 0x080D {
		t.Fatalf("%+v", h.Entries)
	}
	if _, err := s.History(ctx, 0); err == nil {
		t.Fatal("n=0")
	}
	// A short history is fine.
	if h, err := s.History(ctx, 100); err != nil || len(h.Entries) != 6 {
		t.Fatalf("%d %v", len(h.Entries), err)
	}
	s.Close() // closes the monitor connection
	m.mu.Lock()
	conns := m.conns
	m.mu.Unlock()
	if conns != 1 {
		t.Fatalf("%d connections", conns)
	}
}

func TestSessionHistoryNeedsAStopAndASource(t *testing.T) {
	s, _, _ := attach(t, Options{})
	ctx := ctxT(t, 10*time.Second)
	if _, err := s.History(ctx, 5); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
	m := newFakeTextMonitor(t)
	tm, _ := NewTextMonitor(m.addr())
	s, _, _ = attach(t, Options{History: tm})
	// Running: the monitor is not touched.
	if _, err := s.History(ctx, 5); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("%v", err)
	}
	if len(m.commands()) != 0 {
		t.Fatalf("commands while running: %q", m.commands())
	}
}

func TestSessionHistoryRefusesWhenTheCPUMoved(t *testing.T) {
	ctx := ctxT(t, 10*time.Second)
	// The stopwatch differs after the read.
	m := newFakeTextMonitor(t)
	m.setMode("moves")
	tm, _ := NewTextMonitor(m.addr())
	s, _ := historyStop(t, Options{History: tm})
	if _, err := s.History(ctx, 6); !errors.Is(err, ErrHistoryMoved) {
		t.Fatalf("stopwatch: %v", err)
	}
	// The registers differ afterwards (the fake VICE runs the CPU on when the
	// monitor is asked, as it did when the connection was closed).
	m2 := newFakeTextMonitor(t)
	tm2, _ := NewTextMonitor(m2.addr())
	s2, f2 := historyStop(t, Options{History: tm2})
	m2.mu.Lock()
	m2.onChis = func() { f2.setReg(rX, 1) }
	m2.mu.Unlock()
	if _, err := s2.History(ctx, 6); !errors.Is(err, ErrHistoryMoved) {
		t.Fatalf("registers: %v", err)
	}
	// Garbage is no history.
	m3 := newFakeTextMonitor(t)
	m3.setMode("garbage")
	tm3, _ := NewTextMonitor(m3.addr())
	s3, _ := historyStop(t, Options{History: tm3})
	if _, err := s3.History(ctx, 6); !errors.Is(err, ErrHistoryBad) {
		t.Fatalf("garbage: %v", err)
	}
	// A history that ends after the stopwatch cannot belong to this stop.
	m4 := newFakeTextMonitor(t)
	m4.setClock(5000000)
	tm4, _ := NewTextMonitor(m4.addr())
	s4, _ := historyStop(t, Options{History: tm4})
	if _, err := s4.History(ctx, 6); !errors.Is(err, ErrHistoryBad) {
		t.Fatalf("clock: %v", err)
	}
}

// TestTextMonitorCloseLetsVICEWrite plays VICE 3.10 at the moment the client
// leaves while a stop is under way: VICE writes the stop and its prompt
// before it reads again, and only a read tells it that the client is gone. A
// failed write instead makes VICE leave the monitor without reading, at
// every frame from then on, and the binary monitor is never served again
// (see hangUp). Close must therefore leave the connection readable until
// VICE has closed its side.
func TestTextMonitorCloseLetsVICEWrite(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	served := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			served <- err
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		for i := 0; i < 2; i++ { // the two readings of ReadClock
			if _, err := r.ReadString('\n'); err != nil {
				served <- err
				return
			}
			fmt.Fprintf(c, "Stopwatch: 5\n%s", fakePrompt)
		}
		// The client has gone (end of input) ...
		if _, err := r.ReadByte(); err == nil {
			served <- errors.New("a command after the readings")
			return
		}
		// ... and VICE, unaware, writes the stop and the prompt first. The
		// prompt is repeated: after a plain close the peer resets the
		// connection on the first write, and a later write fails.
		ws := []string{".C:081b  60          RTS            - A:00 X:01 Y:00 SP:f4 ..-.....    4974545\n"}
		for i := 0; i < 1000; i++ {
			ws = append(ws, fakePrompt)
		}
		for _, s := range ws {
			if _, err := c.Write([]byte(s)); err != nil {
				served <- fmt.Errorf("VICE's write after the client left: %w", err)
				return
			}
		}
		served <- nil
	}()
	tm, err := NewTextMonitor(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tm.ReadClock(ctxT(t, 10*time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := tm.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-served:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not finish")
	}
}
