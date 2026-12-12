package debugger

// The fake monitor and the scenarios built on it follow the C64 Studio
// plugin's fake-server tests (tests/c64_asm/test_debug_pro.py, MIT; see
// THIRD_PARTY_NOTICES.md). The byte sequences match what VICE 3.10 sent.

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// fakeVICE is a scriptable stand-in for VICE's binary monitor. It keeps
// memory, registers and checkpoints, answers the commands the debugger sends
// and does what VICE does around them (a command stops a running CPU, the
// events of a stop come in the order checkpoint info, registers, stopped,
// events precede the answer). It does not execute code: the test says when
// and where the CPU stops.
type fakeVICE struct {
	t  *testing.T
	ln net.Listener

	mu       sync.Mutex
	conn     net.Conn
	running  bool
	mem      [0x10000]byte
	regs     map[uint8]uint16
	cps      map[uint32]*fakeCP
	nextCP   uint32
	reqs     []fakeReq
	override map[binmon.Command]func(r fakeReq) [][]byte // replaces the answer
	onExit   func(f *fakeVICE)                           // after an Exit
	onAdv    func(f *fakeVICE, over bool)
	silent   map[binmon.Command]bool // never answered
	res      map[string]int          // integer resources (drive tests)
}

type fakeCP struct {
	spec    binmon.CheckpointSpec
	cond    string
	enabled bool
	hits    uint32
	space   binmon.MemSpace
}

type fakeReq struct {
	id   uint32
	cmd  binmon.Command
	body []byte
}

// register ids as VICE 3.10's x64sc has them
const (
	rA, rX, rY, rPC, rSP, rFL = 0, 1, 2, 3, 4, 5
	rLIN, rCYC, r00, r01      = 0x35, 0x36, 0x37, 0x38
)

func newFake(t *testing.T) *fakeVICE {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeVICE{
		t: t, ln: ln, running: true, cps: map[uint32]*fakeCP{}, nextCP: 1,
		regs:     map[uint8]uint16{rA: 0, rX: 0, rY: 0, rPC: 0x0810, rSP: 0xF8, rFL: 0x20, rLIN: 0, rCYC: 0, r00: 0x2F, r01: 0x37},
		override: map[binmon.Command]func(fakeReq) [][]byte{},
		silent:   map[binmon.Command]bool{},
	}
	t.Cleanup(func() {
		ln.Close()
		f.mu.Lock()
		if f.conn != nil {
			f.conn.Close()
		}
		f.mu.Unlock()
	})
	// A KERNAL-like IRQ and NMI vector.
	f.mem[0xFFFA], f.mem[0xFFFB] = 0x43, 0xFE
	f.mem[0xFFFE], f.mem[0xFFFF] = 0x48, 0xFF
	return f
}

// client accepts the connection and returns the binmon client for it. The
// events VICE sends at connect (a stop and a resume) are queued first.
func (f *fakeVICE) client(t *testing.T) *binmon.Client {
	t.Helper()
	acc := make(chan net.Conn, 1)
	go func() {
		c, err := f.ln.Accept()
		if err == nil {
			acc <- c
		}
	}()
	c, err := binmon.Dial(ctxT(t, 5*time.Second), f.ln.Addr().String(), binmon.DialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	f.mu.Lock()
	f.conn = <-acc
	conn := f.conn
	f.mu.Unlock()
	// The start-up noise Attach must discard.
	f.mu.Lock()
	f.sendStopLocked(0xFD75, nil)
	f.sendEventLocked(binmon.EvResumed, pcBody(0xFD75))
	f.mu.Unlock()
	go f.serve(conn)
	return c
}

func ctxT(t testing.TB, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func pcBody(pc uint16) []byte { return []byte{byte(pc), byte(pc >> 8)} }

func frame(typ, errCode uint8, id uint32, body []byte) []byte {
	b := make([]byte, 12+len(body))
	b[0], b[1] = 0x02, 0x02
	binary.LittleEndian.PutUint32(b[2:], uint32(len(body)))
	b[6], b[7] = typ, errCode
	binary.LittleEndian.PutUint32(b[8:], id)
	copy(b[12:], body)
	return b
}

func (f *fakeVICE) write(b []byte) {
	if f.conn != nil {
		f.conn.Write(b)
	}
}

func (f *fakeVICE) sendEventLocked(typ uint8, body []byte) {
	f.write(frame(typ, 0, binmon.EventID, body))
}

func (f *fakeVICE) regsBody() []byte {
	order := []uint8{rPC, rA, rX, rY, rSP, r00, r01, rFL, rLIN, rCYC}
	b := []byte{byte(len(order)), 0}
	for _, id := range order {
		v := f.regs[id]
		b = append(b, 3, id, byte(v), byte(v>>8))
	}
	return b
}

// sendStopLocked stops the CPU the way VICE tells it: checkpoint infos of the
// hit checkpoints, the registers, the stopped event.
func (f *fakeVICE) sendStopLocked(pc uint16, hit []uint32) {
	f.running = false
	f.regs[rPC] = pc
	for _, n := range hit {
		if cp := f.cps[n]; cp != nil {
			cp.hits++
			f.sendEventLocked(binmon.EvCheckpointInfo, f.cpBody(n, true))
		}
	}
	f.sendEventLocked(binmon.EvRegisters, f.regsBody())
	f.sendEventLocked(binmon.EvStopped, pcBody(pc))
}

func (f *fakeVICE) cpBody(n uint32, hit bool) []byte {
	cp := f.cps[n]
	b := make([]byte, 23)
	binary.LittleEndian.PutUint32(b, n)
	b[4] = boolB(hit)
	binary.LittleEndian.PutUint16(b[5:], cp.spec.Start)
	binary.LittleEndian.PutUint16(b[7:], cp.spec.End)
	b[9] = boolB(cp.spec.Stop)
	b[10] = boolB(cp.enabled)
	b[11] = byte(cp.spec.Op)
	binary.LittleEndian.PutUint32(b[13:], cp.hits)
	b[21] = boolB(cp.cond != "")
	b[22] = byte(cp.space)
	return b
}

func boolB(v bool) byte {
	if v {
		return 1
	}
	return 0
}

// hit makes the CPU stop at pc because of the checkpoints.
func (f *fakeVICE) hit(pc uint16, nums ...uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sendStopLocked(pc, nums)
}

// stopPlain stops the CPU with no checkpoint hit.
func (f *fakeVICE) stopPlain(pc uint16) { f.hit(pc) }

func (f *fakeVICE) setReg(id uint8, v uint16) {
	f.mu.Lock()
	f.regs[id] = v
	f.mu.Unlock()
}

func (f *fakeVICE) poke(addr uint16, data ...byte) {
	f.mu.Lock()
	copy(f.mem[addr:], data)
	f.mu.Unlock()
}

// requests returns the commands received so far.
func (f *fakeVICE) requests() []fakeReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeReq(nil), f.reqs...)
}

func (f *fakeVICE) count(cmd binmon.Command) int {
	n := 0
	for _, r := range f.requests() {
		if r.cmd == cmd {
			n++
		}
	}
	return n
}

// find returns the cp numbers whose range starts at addr.
func (f *fakeVICE) cpAt(addr uint16) []uint32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []uint32
	for n, cp := range f.cps {
		if cp.spec.Start == addr {
			out = append(out, n)
		}
	}
	return out
}

func (f *fakeVICE) cpCond(n uint32) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if cp := f.cps[n]; cp != nil {
		return cp.cond
	}
	return "<none>"
}

func (f *fakeVICE) isRunning() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running
}

func (f *fakeVICE) closeConn() {
	f.mu.Lock()
	if f.conn != nil {
		f.conn.Close()
	}
	f.mu.Unlock()
}

func (f *fakeVICE) serve(conn net.Conn) {
	for {
		var h [11]byte
		if _, err := io.ReadFull(conn, h[:]); err != nil {
			return
		}
		body := make([]byte, binary.LittleEndian.Uint32(h[2:6]))
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}
		r := fakeReq{id: binary.LittleEndian.Uint32(h[6:10]), cmd: binmon.Command(h[10]), body: body}
		f.mu.Lock()
		f.reqs = append(f.reqs, r)
		if f.silent[r.cmd] {
			f.mu.Unlock()
			continue
		}
		if f.running && r.cmd != binmon.CmdQuit {
			// any command stops a running CPU
			f.sendStopLocked(f.regs[rPC], nil)
		}
		if ov := f.override[r.cmd]; ov != nil {
			for _, fr := range ov(r) {
				f.write(fr)
			}
			f.mu.Unlock()
			continue
		}
		f.handleLocked(r)
		f.mu.Unlock()
	}
}

func (f *fakeVICE) reply(r fakeReq, body []byte) {
	f.write(frame(uint8(r.cmd), 0, r.id, body))
}

func (f *fakeVICE) fail(r fakeReq, code uint8) {
	f.write(frame(uint8(r.cmd), code, r.id, nil))
}

func (f *fakeVICE) handleLocked(r fakeReq) {
	le := binary.LittleEndian
	switch r.cmd {
	case binmon.CmdPing:
		f.reply(r, nil)
	case binmon.CmdViceInfo:
		f.reply(r, []byte{4, 3, 10, 0, 0, 4, 0, 0, 0, 0})
	case binmon.CmdRegistersAvailable:
		meta := []struct {
			id   uint8
			bits uint8
			name string
		}{{rPC, 16, "PC"}, {rA, 8, "A"}, {rX, 8, "X"}, {rY, 8, "Y"}, {rSP, 8, "SP"}, {r00, 8, "00"}, {r01, 8, "01"}, {rFL, 8, "FL"}, {rLIN, 16, "LIN"}, {rCYC, 16, "CYC"}}
		b := []byte{byte(len(meta)), 0}
		for _, m := range meta {
			b = append(b, byte(3+len(m.name)), m.id, m.bits, byte(len(m.name)))
			b = append(b, m.name...)
		}
		f.reply(r, b)
	case binmon.CmdBanksAvailable:
		b := []byte{4, 0}
		for i, n := range []string{"cpu", "ram", "rom", "io"} {
			b = append(b, byte(3+len(n)), byte(i), 0, byte(len(n)))
			b = append(b, n...)
		}
		f.reply(r, b)
	case binmon.CmdRegistersGet:
		f.reply(r, f.regsBody())
	case binmon.CmdRegistersSet:
		n := int(le.Uint16(r.body[1:]))
		for i := 0; i < n; i++ {
			it := r.body[3+4*i:]
			f.regs[it[1]] = le.Uint16(it[2:])
		}
		f.reply(r, f.regsBody())
	case binmon.CmdMemoryGet:
		start, end := le.Uint16(r.body[1:]), le.Uint16(r.body[3:])
		n := int(end) - int(start) + 1
		b := make([]byte, 2+n)
		le.PutUint16(b, uint16(n))
		copy(b[2:], f.mem[start:int(end)+1])
		f.reply(r, b)
	case binmon.CmdMemorySet:
		start, end := le.Uint16(r.body[1:]), le.Uint16(r.body[3:])
		copy(f.mem[start:int(end)+1], r.body[8:])
		f.reply(r, nil)
	case binmon.CmdCheckpointSet:
		n := f.nextCP
		f.nextCP++
		f.cps[n] = &fakeCP{
			spec:    binmon.CheckpointSpec{Start: le.Uint16(r.body), End: le.Uint16(r.body[2:]), Stop: r.body[4] == 1, Enabled: r.body[5] == 1, Op: binmon.CPUOp(r.body[6])},
			enabled: r.body[5] == 1,
		}
		if len(r.body) > 8 {
			f.cps[n].space = binmon.MemSpace(r.body[8])
			f.cps[n].spec.Space = f.cps[n].space
		}
		f.write(frame(uint8(binmon.CmdCheckpointGet), 0, r.id, f.cpBody(n, false)))
	case binmon.CmdCheckpointGet:
		n := le.Uint32(r.body)
		if f.cps[n] == nil {
			f.fail(r, binmon.ErrCodeNoObject)
			return
		}
		f.write(frame(uint8(binmon.CmdCheckpointGet), 0, r.id, f.cpBody(n, false)))
	case binmon.CmdCheckpointList:
		for n := range f.cps {
			f.write(frame(uint8(binmon.CmdCheckpointGet), 0, r.id, f.cpBody(n, false)))
		}
		tot := make([]byte, 4)
		le.PutUint32(tot, uint32(len(f.cps)))
		f.write(frame(uint8(binmon.CmdCheckpointList), 0, r.id, tot))
	case binmon.CmdCheckpointDelete:
		n := le.Uint32(r.body)
		if f.cps[n] == nil {
			f.fail(r, binmon.ErrCodeNoObject)
			return
		}
		delete(f.cps, n)
		f.reply(r, nil)
	case binmon.CmdCheckpointToggle:
		n := le.Uint32(r.body)
		if cp := f.cps[n]; cp != nil {
			cp.enabled = r.body[4] == 1
			f.reply(r, nil)
			return
		}
		f.fail(r, binmon.ErrCodeNoObject)
	case binmon.CmdConditionSet:
		n := le.Uint32(r.body)
		cp := f.cps[n]
		if cp == nil {
			f.fail(r, binmon.ErrCodeNoObject)
			return
		}
		cp.cond = string(r.body[5 : 5+int(r.body[4])])
		f.reply(r, nil)
	case binmon.CmdExit:
		f.running = true
		f.sendEventLocked(binmon.EvResumed, pcBody(f.regs[rPC]))
		f.reply(r, nil)
		if f.onExit != nil {
			f.onExit(f)
		}
	case binmon.CmdAdvanceInstructions:
		f.running = true
		f.sendEventLocked(binmon.EvResumed, pcBody(f.regs[rPC]))
		f.reply(r, nil)
		if f.onAdv != nil {
			f.onAdv(f, r.body[0] == 1)
		}
	case binmon.CmdExecuteUntilReturn:
		f.running = true
		f.sendEventLocked(binmon.EvResumed, pcBody(f.regs[rPC]))
		f.reply(r, nil)
	case binmon.CmdAutostart, binmon.CmdReset:
		f.running = true
		f.sendEventLocked(binmon.EvResumed, pcBody(f.regs[rPC]))
		f.reply(r, nil)
	case binmon.CmdQuit:
		f.reply(r, nil)
		f.conn.Close()
	case binmon.CmdResourceGet:
		v, ok := f.res[string(r.body[1:1+int(r.body[0])])]
		if !ok {
			f.fail(r, binmon.ErrCodeNoObject)
			return
		}
		b := []byte{1, 4, 0, 0, 0, 0}
		le.PutUint32(b[2:], uint32(v))
		f.reply(r, b)
	case binmon.CmdResourceSet:
		name := string(r.body[2 : 2+int(r.body[1])])
		if f.res == nil {
			f.res = map[string]int{}
		}
		f.res[name] = 1
		f.reply(r, nil)
	case binmon.CmdKeyboardFeed, binmon.CmdDump:
		f.reply(r, nil)
	case binmon.CmdUndump:
		f.running = true
		f.sendEventLocked(binmon.EvResumed, pcBody(f.regs[rPC]))
		f.reply(r, pcBody(f.regs[rPC]))
	default:
		f.fail(r, binmon.ErrCodeUnknownCommand)
	}
}

// ---- helpers for the tests ----

// attach connects a session to a new fake.
func attach(t *testing.T, opt Options) (*Session, *fakeVICE, *events) {
	t.Helper()
	f := newFake(t)
	c := f.client(t)
	if opt.CallTimeout == 0 {
		opt.CallTimeout = 2 * time.Second
	}
	s, err := Attach(ctxT(t, 5*time.Second), c, opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, f, collect(s)
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func hasBody(r fakeReq, want []byte) bool { return bytes.Equal(r.body, want) }
