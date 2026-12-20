package basic_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// A real-VICE machine for the BASIC 3.5 and 7.0 tests. They open an emulator
// window, so they run only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/lang/basic/ -run RealVICE -v
//
// Sound is the dummy device, the monitor listens on 127.0.0.1 only, and the
// ROMs are the ones of the user's VICE install (never copied anywhere).
type viceMachine struct {
	exe    string // emulator program on PATH
	model  string // value of -model
	keybuf uint16 // keyboard queue
	kbcnt  uint16 // number of keys in the queue
	txttab uint16 // zero page pointer to the start of BASIC text
	load   uint16 // where a BASIC program starts

	ctx context.Context
	cl  *binmon.Client
	t   *testing.T
}

var (
	machinePlus4 = viceMachine{exe: machine.Plus4.ViceBinary, model: machine.Plus4.ViceModel, keybuf: 0x0527, kbcnt: 0x00ef, txttab: 0x2b, load: 0x1001}
	machineC128  = viceMachine{exe: machine.C128.ViceBinary, model: machine.C128.ViceModel, keybuf: 0x034a, kbcnt: 0x00d0, txttab: 0x2d, load: 0x1c01}
)

// TestVICEMachinesMatchProfiles keeps the values above, read from a real
// VICE, and the machine profiles the same.
func TestVICEMachinesMatchProfiles(t *testing.T) {
	for _, c := range []struct {
		m viceMachine
		p machine.Profile
		d *basic.Dialect
	}{{machinePlus4, machine.Plus4, basic.BASIC35}, {machineC128, machine.C128, basic.BASIC7}} {
		if c.m.txttab != c.p.BasicPointersLo || c.m.load != c.p.BasicStart || c.d.LoadAddress() != c.p.BasicStart {
			t.Errorf("%s: VICE says TXTTAB at $%02x and text at $%04x, the profile %+v", c.p.ID, c.m.txttab, c.m.load, c.p)
		}
		if basic.DialectFor(c.p) != c.d || c.d.Machine().ID != c.p.ID {
			t.Errorf("%s: dialect %s", c.p.ID, basic.DialectFor(c.p).ID)
		}
	}
	if basic.DialectFor(machine.C64) != basic.V2 || basic.V2.Machine().ID != "c64" || basic.Simons.Machine().ID != "c64" || (*basic.Dialect)(nil).Machine().ID != "c64" {
		t.Error("the C64 dialects")
	}
}

// startVICE launches the emulator of the machine and waits for READY.
func startVICE(t *testing.T, m viceMachine) *viceMachine {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(m.exe)
	if err != nil {
		t.Skipf("%s is not on PATH", m.exe)
	}
	if exe, err = filepath.Abs(exe); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	t.Cleanup(cancel)
	cfg := vice.Config{Exe: exe, Model: m.model, SoundDevice: "dummy", WarpUntilStart: true, StartTimeout: 60 * time.Second}
	sess, err := vice.Launch(ctx, cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Stop() })
	m.ctx, m.cl, m.t = ctx, sess.Client(), t
	time.Sleep(5 * time.Second) // the READY prompt
	return &m
}

func (m *viceMachine) read(start, end uint16) []byte {
	m.t.Helper()
	b, err := m.cl.MemoryGet(m.ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: start, End: end})
	if err != nil {
		m.t.Fatal(err)
	}
	return b
}

func (m *viceMachine) write(addr uint16, data []byte) {
	m.t.Helper()
	if err := m.cl.MemorySet(m.ctx, binmon.MemMain, 0, addr, data, false); err != nil {
		m.t.Fatal(err)
	}
}

// typeKeys puts keys into the keyboard queue in pieces of at most 8 and
// waits until the machine has taken them all.
func (m *viceMachine) typeKeys(keys []byte) {
	m.t.Helper()
	for len(keys) > 0 {
		n := len(keys)
		if n > 8 {
			n = 8
		}
		m.write(m.keybuf, keys[:n])
		m.write(m.kbcnt, []byte{byte(n)})
		keys = keys[n:]
		for i := 0; ; i++ {
			if err := m.cl.Resume(m.ctx); err != nil {
				m.t.Fatal(err)
			}
			time.Sleep(60 * time.Millisecond)
			if m.read(m.kbcnt, m.kbcnt)[0] == 0 {
				break
			}
			if i > 100 {
				m.t.Fatal("the keyboard queue does not drain")
			}
		}
	}
	if err := m.cl.Resume(m.ctx); err != nil {
		m.t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond) // the line is crunched and stored
}

// start is the address of the BASIC text.
func (m *viceMachine) start() uint16 {
	z := m.read(m.txttab, m.txttab+1)
	return uint16(z[0]) | uint16(z[1])<<8
}

// program reads the tokenized program from memory as a PRG (load address
// first), up to its end marker.
func (m *viceMachine) program() []byte {
	m.t.Helper()
	s := m.start()
	mem := m.read(s, s+1023)
	out := []byte{byte(s), byte(s >> 8)}
	i := 0
	for i+2 <= len(mem) {
		if mem[i] == 0 && mem[i+1] == 0 {
			break
		}
		j := i + 4
		for j < len(mem) && mem[j] != 0 {
			j++
		}
		i = j + 1
	}
	if i+2 > len(mem) {
		m.t.Fatal("program end not found")
	}
	return append(out, mem[:i+2]...)
}

// programMin is program, polled for up to 10 seconds until it has at least n
// bytes (the machine may not have taken a typed line yet). It returns what
// it read last.
func (m *viceMachine) programMin(n int) []byte {
	m.t.Helper()
	p := m.program()
	for i := 0; len(p) < n && i < 100; i++ {
		time.Sleep(100 * time.Millisecond)
		p = m.program()
	}
	return p
}

// TestRealVICEMachineWords types every word and every abbreviation of BASIC
// 3.5 (xplus4) and 7.0 (x128) into a real VICE and compares the bytes VICE
// stores with those of Tokenize. The keys are the unshifted letters
// (upper case ASCII) and, for an abbreviation, the shifted letter
// (PETSCII $C1..$DA).
func TestRealVICEMachineWords(t *testing.T) {
	for _, mc := range []struct {
		m viceMachine
		d *basic.Dialect
	}{{machinePlus4, basic.BASIC35}, {machineC128, basic.BASIC7}} {
		t.Run(mc.m.model, func(t *testing.T) {
			v := startVICE(t, mc.m)
			var words []string
			for _, k := range basic.Keywords {
				words = append(words, k.Text)
			}
			for _, w := range mc.d.Words() {
				words = append(words, w.Text)
			}
			check := func(typed []byte, ours string) {
				v.typeKeys(append(append([]byte("10 "), typed...), '\r'))
				// "10 " plus the line: load address, link, number, text, 0, end.
				p := v.programMin(2 + 4 + 1 + 2 + 1)
				if len(p) < 2+4+1+2+1 {
					t.Errorf("%s: VICE did not store the line, read % x", ours, p)
					return
				}
				got := p[6 : len(p)-3]
				prg, _, _ := basic.Tokenize([]byte("10 "+ours+"\n"), basic.Options{Dialect: mc.d})
				if want := prg[6 : len(prg)-3]; !bytes.Equal(got, want) {
					t.Errorf("%s: VICE % x, tokenizer % x", ours, got, want)
				}
			}
			for _, w := range words {
				check([]byte(strings.ToUpper(w)), w)
				if w[0] < 'a' || w[0] > 'z' {
					continue
				}
				for i := 1; i < len(w)-1; i++ {
					c := w[i]
					if c < 'a' || c > 'z' {
						break
					}
					typed := append([]byte(strings.ToUpper(w[:i])), c-'a'+0xc1)
					check(typed, w[:i]+strings.ToUpper(string(c)))
				}
			}
		})
	}
}

// TestRealVICEMachineLine checks the line links and load address of a
// program typed into each machine against Tokenize.
func TestRealVICEMachineLine(t *testing.T) {
	for _, mc := range []struct {
		m viceMachine
		d *basic.Dialect
	}{{machinePlus4, basic.BASIC35}, {machineC128, basic.BASIC7}} {
		t.Run(mc.m.model, func(t *testing.T) {
			v := startVICE(t, mc.m)
			v.typeKeys([]byte("10 PRINT\"HI\":DOPEN\r"))
			v.typeKeys([]byte("20 GOTO 10\r"))
			got := v.programMin(2 + 4 + 1 + 2)
			want, _, _ := basic.Tokenize([]byte("10 print\"hi\":dopen\n20 goto 10\n"), basic.Options{Dialect: mc.d})
			if len(got) < 2 {
				t.Fatalf("VICE stored no program, read % x", got)
			}
			if !bytes.Equal(got[:2], want[:2]) {
				t.Errorf("load address % x, want % x", got[:2], want[:2])
			}
			if !bytes.Equal(got, want) { // 3.5 has no DOPEN: DO and PEN, as typed
				t.Errorf("VICE % x\ntokenizer % x", got, want)
			}
		})
	}
}
