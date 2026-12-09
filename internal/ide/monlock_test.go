package ide

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// A tiny stand-in for VICE's binary monitor, enough for the plain-run hold of
// a hot reload, a window poll and a resume: it logs every command in the
// order it got them and can keep the answer to one memory read back until
// the test lets it go.
type logMonitor struct {
	t    *testing.T
	conn net.Conn

	mu  sync.Mutex
	log []binmon.Command
	mem [0x10000]byte
	// blockAt: a MemoryGet starting here waits for release; held is closed
	// when it arrives.
	blockAt uint16
	held    chan struct{}
	release chan struct{}
}

func newLogMonitor(t *testing.T) (*logMonitor, *binmon.Client) {
	a, b := net.Pipe()
	m := &logMonitor{t: t, conn: a, held: make(chan struct{}), release: make(chan struct{})}
	go m.serve()
	cl := binmon.NewClient(b)
	t.Cleanup(func() { cl.Close(); a.Close() })
	return m, cl
}

func (m *logMonitor) reply(id uint32, cmd binmon.Command, body []byte) {
	h := make([]byte, 12+len(body))
	h[0], h[1] = 0x02, binmon.APIVersion
	binary.LittleEndian.PutUint32(h[2:], uint32(len(body)))
	h[6], h[7] = byte(cmd), binmon.ErrCodeOK
	binary.LittleEndian.PutUint32(h[8:], id)
	copy(h[12:], body)
	_, _ = m.conn.Write(h)
}

func (m *logMonitor) serve() {
	le := binary.LittleEndian
	blocked := false
	for {
		var h [11]byte
		if _, err := io.ReadFull(m.conn, h[:]); err != nil {
			return
		}
		body := make([]byte, le.Uint32(h[2:6]))
		if _, err := io.ReadFull(m.conn, body); err != nil {
			return
		}
		id, cmd := le.Uint32(h[6:10]), binmon.Command(h[10])
		m.mu.Lock()
		m.log = append(m.log, cmd)
		m.mu.Unlock()
		switch cmd {
		case binmon.CmdBanksAvailable:
			b := []byte{2, 0}
			for i, n := range []string{"cpu", "ram"} {
				b = append(b, byte(3+len(n)), byte(i), 0, byte(len(n)))
				b = append(b, n...)
			}
			m.reply(id, cmd, b)
		case binmon.CmdRegistersAvailable:
			m.reply(id, cmd, []byte{1, 0, 5, 3, 16, 2, 'P', 'C'})
		case binmon.CmdRegistersGet:
			m.reply(id, cmd, []byte{1, 0, 3, 3, 0x00, 0x09}) // PC $0900, outside the program
		case binmon.CmdMemoryGet:
			start, end := le.Uint16(body[1:]), le.Uint16(body[3:])
			if start == m.blockAt && !blocked {
				blocked = true
				close(m.held)
				<-m.release
			}
			n := int(end) - int(start) + 1
			b := make([]byte, 2+n)
			le.PutUint16(b, uint16(n))
			m.mu.Lock()
			copy(b[2:], m.mem[start:int(end)+1])
			m.mu.Unlock()
			m.reply(id, cmd, b)
		case binmon.CmdMemorySet:
			start, end := le.Uint16(body[1:]), le.Uint16(body[3:])
			m.mu.Lock()
			copy(m.mem[start:int(end)+1], body[8:])
			m.mu.Unlock()
			m.reply(id, cmd, nil)
		default: // Ping, Exit (resume)
			m.reply(id, cmd, nil)
		}
	}
}

func (m *logMonitor) commands() []binmon.Command {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]binmon.Command(nil), m.log...)
}

// monSession is a plain run's emulator whose monitor is the log monitor.
type monSession struct {
	*fakeSession
	cl *binmon.Client
}

func (s monSession) Client() *binmon.Client { return s.cl }

// A window poll that comes while a hot reload holds the CPU of a plain run
// waits: its Resume (and its own command) come only after the patch is
// written, so the CPU never runs between the check and the write.
func TestWindowPollWaitsForThePatch(t *testing.T) {
	r := newRig(t, map[string]string{"main.asm": fmt.Sprintf(asmSrc, 1)}, asmProject)
	mon, cl := newLogMonitor(t)
	r.launchFn = func(context.Context) (Session, error) {
		s := newFakeSession()
		return monSession{s, cl}, nil
	}
	r.ctl.deps.ReadWindow = func(ctx context.Context, s Session) (vice.Geometry, error) {
		return vice.Geometry{}, cl.Ping(ctx)
	}
	r.ctl.deps.SaveWindow = func(string, vice.Geometry) {}
	r.ctl.deps.LoadWindow = func(string) vice.Geometry { return vice.Geometry{} }
	r.ctl.deps.Resume = resumeMachine
	t.Cleanup(r.ctl.Shutdown)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	prg, err := os.ReadFile(st.Result.Output)
	if err != nil {
		t.Fatal(err)
	}
	mon.mu.Lock()
	copy(mon.mem[0x0810:], prg[2:]) // what VICE loaded
	mon.mu.Unlock()
	mon.blockAt = 0x0811 // the read under the change
	r.ctl.mu.Lock()
	l := r.ctl.sess
	r.ctl.mu.Unlock()
	if l == nil || l.machine == "" {
		t.Fatal("the window is not tracked")
	}

	writeSrc(t, r, fmt.Sprintf(asmSrc, 7))
	seq := r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-mon.held:
	case <-time.After(5 * time.Second):
		t.Fatalf("the patch never read memory: %v", mon.commands())
	}
	before := len(mon.commands())
	polled := make(chan struct{})
	go func() { r.ctl.pollWindow(l); close(polled) }()
	time.Sleep(150 * time.Millisecond)
	if n := len(mon.commands()); n != before {
		t.Fatalf("the window poll talked to VICE inside the hold: %v", mon.commands()[before:])
	}
	close(mon.release)
	r.wait("applied", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	<-polled

	log := mon.commands()
	set, firstExit, ping := -1, -1, -1
	for i := before; i < len(log); i++ {
		switch log[i] {
		case binmon.CmdMemorySet:
			if set < 0 {
				set = i
			}
		case binmon.CmdExit:
			if firstExit < 0 {
				firstExit = i
			}
		case binmon.CmdPing:
			ping = i
		}
	}
	if set < 0 || firstExit < set || ping < set {
		t.Fatalf("order after the hold began: %v (write %d, first resume %d, poll %d)", log[before:], set, firstExit, ping)
	}
	if mon.mem[0x0811] != 7 {
		t.Fatalf("memory $%02X", mon.mem[0x0811])
	}
}
