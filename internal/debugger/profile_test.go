package debugger

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

func profFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "profiler", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b[:strings.LastIndex(string(b), "(C:")]) // the fake adds the prompt
}

func profSession(t *testing.T) (*Session, *fakeVICE, *fakeTextMonitor) {
	t.Helper()
	m := newFakeTextMonitor(t)
	tm, err := NewTextMonitor(m.addr())
	if err != nil {
		t.Fatal(err)
	}
	m.answers = map[string]string{
		"prof on":          "Profiling restarted.\n",
		"prof off":         "Profiling stopped.\n",
		"prof flat 1000":   profFixture(t, "flat_en.txt"),
		"prof disass 083f": profFixture(t, "disass_logic_en.txt"),
		"prof disass ff48": profFixture(t, "disass_irq_en.txt"),
		"prof disass a7ed": "",
	}
	s, f, _ := attach(t, Options{Text: tm, History: tm})
	return s, f, m
}

func TestProfileStartAndCollect(t *testing.T) {
	s, f, m := profSession(t)
	ctx := ctxT(t, 10*time.Second)
	if err := s.ProfileStart(ctx); err != nil {
		t.Fatal(err)
	}
	// The hold was not a stop anyone sees, and the program runs on.
	waitFor(t, "the program runs", f.isRunning)
	if s.State() != Running {
		t.Fatalf("state %v", s.State())
	}
	p, err := s.ProfileCollect(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Funcs) == 0 || p.Funcs[0].Addr != 0x083F || len(p.Instrs) == 0 {
		t.Fatalf("%+v", p)
	}
	waitFor(t, "the program runs again", f.isRunning)
	cmds := strings.Join(m.commands(), "|")
	for _, want := range []string{"prof on", "prof flat 1000", "prof disass 083f", "prof off"} {
		if !strings.Contains(cmds, want) {
			t.Errorf("%q was not sent: %s", want, cmds)
		}
	}
	if m.conns != 1 {
		t.Errorf("%d connections", m.conns)
	}
	// Without stop the profiler is left on.
	m.mu.Lock()
	m.cmds = nil
	m.mu.Unlock()
	if _, err := s.ProfileCollect(ctx, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(m.commands(), "|"), "prof off") {
		t.Fatal("the profiler was stopped")
	}
}

// A hold that does not use the text monitor still reads the stop banner that
// VICE wrote to the open connection (a real VICE whose profiler was used does
// not quit in time otherwise), and never opens a connection for it.
func TestHoldSyncsAnOpenTextMonitor(t *testing.T) {
	s, f, m := profSession(t)
	ctx := ctxT(t, 10*time.Second)
	if _, err := s.ReadMemory(ctx, BankCPU, 0x0314, 2); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the program runs", f.isRunning)
	if m.conns != 0 || len(m.commands()) != 0 {
		t.Fatalf("a connection was opened: %d, %v", m.conns, m.commands())
	}
	if err := s.ProfileStart(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the program runs", f.isRunning)
	m.mu.Lock()
	m.cmds = nil
	m.mu.Unlock()
	if _, err := s.ReadMemory(ctx, BankCPU, 0x0314, 2); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the program runs", f.isRunning)
	if got := m.commands(); len(got) != 1 || got[0] != "stopwatch" {
		t.Fatalf("commands %v", got)
	}
	if m.conns != 1 {
		t.Errorf("%d connections", m.conns)
	}
}

func TestProfileWhileStoppedStaysStopped(t *testing.T) {
	s, f, _ := profSession(t)
	ctx := ctxT(t, 10*time.Second)
	f.setReg(rPC, 0x0841)
	f.stopPlain(0x0841)
	if _, err := s.WaitStopped(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProfileCollect(ctx, false); err != nil {
		t.Fatal(err)
	}
	if s.State() != Stopped || f.isRunning() {
		t.Fatalf("state %v running %v", s.State(), f.isRunning())
	}
}

func TestProfileUnsupportedAndMissing(t *testing.T) {
	m := newFakeTextMonitor(t) // answers "ERROR -- Unknown command" to prof
	tm, _ := NewTextMonitor(m.addr())
	s, _, _ := attach(t, Options{Text: tm})
	ctx := ctxT(t, 10*time.Second)
	if err := s.ProfileStart(ctx); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
	if _, err := s.ProfileCollect(ctx, false); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
	s2, _, _ := attach(t, Options{})
	if err := s2.ProfileStart(ctx); !errors.Is(err, ErrNoTextMonitor) {
		t.Fatalf("%v", err)
	}
}

func TestTextMonitorRunOnlyProf(t *testing.T) {
	m := newFakeTextMonitor(t)
	tm, _ := NewTextMonitor(m.addr())
	ctx := ctxT(t, 5*time.Second)
	for _, c := range []string{"", "m 0000", "prof", "prof on\nquit", "prof on\r", "prof " + strings.Repeat("x", 80), "profile"} {
		if _, err := tm.Run(ctx, c); err == nil {
			t.Errorf("%q was sent", c)
		}
	}
	if len(m.commands()) != 0 {
		t.Fatalf("commands %q reached the monitor", m.commands())
	}
}

// histItem is one item of the binary history answer.
func histItem(pc uint16, clock uint64, op byte) []byte {
	var b []byte
	b = binary.LittleEndian.AppendUint16(b, 6)
	for _, r := range []binmon.RegisterValue{{ID: rPC, Value: pc}, {ID: rA}, {ID: rX}, {ID: rY}, {ID: rSP, Value: 0xF8}, {ID: rFL, Value: 0x20}} {
		b = append(b, 3, r.ID, byte(r.Value), byte(r.Value>>8))
	}
	b = binary.LittleEndian.AppendUint64(b, clock)
	b = append(b, 4, op, 0, 0, 0xFF)
	return append([]byte{byte(len(b))}, b...)
}

func historyAnswer(items ...[]byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(items)))
	for _, it := range items {
		b = append(b, it...)
	}
	return b
}

func intResource(v int) []byte { return binary.LittleEndian.AppendUint32([]byte{1, 4}, uint32(v)) }

func TestCaptureHistory(t *testing.T) {
	s, f, _ := attach(t, Options{})
	size := 8192
	var set []int
	f.mu.Lock()
	f.override[binmon.CmdResourceGet] = func(r fakeReq) [][]byte {
		return [][]byte{frame(uint8(r.cmd), 0, r.id, intResource(size))}
	}
	f.override[binmon.CmdResourceSet] = func(r fakeReq) [][]byte {
		n := int(r.body[1])
		set = append(set, int(binary.LittleEndian.Uint32(r.body[2+n+1:])))
		size = set[len(set)-1]
		return [][]byte{frame(uint8(r.cmd), 0, r.id, nil)}
	}
	var asked uint32
	f.override[binmon.CmdCPUHistoryGet] = func(r fakeReq) [][]byte {
		asked = binary.LittleEndian.Uint32(r.body[1:])
		return [][]byte{frame(uint8(r.cmd), 0, r.id, historyAnswer(
			histItem(0x0841, 1000, 0xCA), histItem(0x0842, 1002, 0xD0), histItem(0x0841, 1005, 0xCA)))}
	}
	f.regs[rLIN], f.regs[rCYC] = 7, 33
	f.mu.Unlock()
	ctx := ctxT(t, 10*time.Second)
	hc, err := s.CaptureHistory(ctx, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if len(hc.Entries) != 3 || hc.Entries[1].PC != 0x0842 || hc.Entries[1].Clock != 1002 || hc.Entries[1].Opcode != 0xD0 {
		t.Fatalf("%+v", hc.Entries)
	}
	if !hc.Stop.HasRaster || hc.Stop.Line != 7 || hc.Stop.Cycle != 33 {
		t.Fatalf("%+v", hc.Stop)
	}
	// The emulator keeps 8192, which is below what the timeline needs: it is raised once.
	if len(set) != 1 || set[0] != MinHistory || asked != 5000 {
		t.Fatalf("set %v asked %d", set, asked)
	}
	if _, err := s.CaptureHistory(ctx, 5000); err != nil || len(set) != 1 {
		t.Fatalf("%v set %v", err, set)
	}
	waitFor(t, "the program runs", f.isRunning)
	if n, err := s.PrepareHistory(ctx, 16000); err != nil || n != 16000 {
		t.Fatalf("%d %v", n, err)
	}
	if _, err := s.PrepareHistory(ctx, binmon.MaxHistoryItems+1); err == nil {
		t.Fatal("too large")
	}
}

func TestCaptureHistoryEmptyAndOldVICE(t *testing.T) {
	s, f, _ := attach(t, Options{})
	f.mu.Lock()
	f.override[binmon.CmdResourceGet] = func(r fakeReq) [][]byte {
		return [][]byte{frame(uint8(r.cmd), 0, r.id, intResource(MinHistory))}
	}
	f.override[binmon.CmdCPUHistoryGet] = func(r fakeReq) [][]byte {
		return [][]byte{frame(uint8(r.cmd), 0, r.id, historyAnswer(histItem(1, 5, 0xEA)))}
	}
	f.mu.Unlock()
	ctx := ctxT(t, 10*time.Second)
	if _, err := s.CaptureHistory(ctx, 100); !errors.Is(err, ErrHistoryEmpty) {
		t.Fatalf("%v", err)
	}
	f.mu.Lock()
	f.override[binmon.CmdCPUHistoryGet] = func(r fakeReq) [][]byte {
		return [][]byte{frame(uint8(r.cmd), binmon.ErrCodeUnknownCommand, r.id, nil)}
	}
	f.mu.Unlock()
	if _, err := s.CaptureHistory(ctx, 100); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("%v", err)
	}
	f.mu.Lock()
	f.override[binmon.CmdCPUHistoryGet] = func(r fakeReq) [][]byte {
		return [][]byte{frame(uint8(r.cmd), 0, r.id, []byte{9, 9, 9})}
	}
	f.mu.Unlock()
	if _, err := s.CaptureHistory(ctx, 100); !errors.Is(err, binmon.ErrMalformed) {
		t.Fatalf("%v", err)
	}
}
