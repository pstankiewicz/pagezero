package xmega65

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeXemu speaks Xemu's uartmon over a connection and runs a few 6502
// instructions, with Xemu's quirks: the echo, the "." line, one breakpoint
// that stops after the instruction at it (with a register dump nobody asked
// for), trace mode, and a second dump in a trace step's reply when the step
// starts on the breakpoint.
type fakeXemu struct {
	mu      sync.Mutex
	wmu     sync.Mutex
	conn    net.Conn
	mem     [0x10000]byte
	pc      uint16
	a, x, y uint8
	z       uint8
	sp      uint16
	p       uint8
	paused  bool
	bp      int
	irqNext bool // the next hit serves an IRQ first (handler at $C000: RTI)
	// loadAt: once the CPU ran this many instructions, prg is copied in and
	// PC goes to start (Xemu's -prg after the boot).
	loadAt  int
	prg     []byte
	start   uint16
	ran     int
	log     []string
	stopped chan struct{}
}

func newFakeXemu(t *testing.T) (*fakeXemu, *Monitor) {
	t.Helper()
	a, b := net.Pipe()
	f := &fakeXemu{conn: a, bp: -1, sp: 0x01FF, p: 0x20, stopped: make(chan struct{})}
	f.mem[0xC000] = 0x40 // RTI
	go f.serve()
	go f.run()
	m := NewMonitor(b)
	t.Cleanup(func() {
		_ = m.Close()
		close(f.stopped)
		_ = a.Close()
	})
	return f, m
}

// testPRG is "10 SYS2061" and at $080D: INX; JSR $0814; JMP $080D;
// $0814: INY; RTS.
var testPRG = append([]byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0},
	0xE8, 0x20, 0x14, 0x08, 0x4C, 0x0D, 0x08, 0xC8, 0x60)

func (f *fakeXemu) loadPRG(prg []byte, pc uint16) {
	f.mu.Lock()
	defer f.mu.Unlock()
	load := int(prg[0]) | int(prg[1])<<8
	copy(f.mem[load:], prg[2:])
	f.pc = pc
}

func (f *fakeXemu) regsText() string {
	return fmt.Sprintf("\r\nPC   A  X  Y  Z  B  SP   MAPH MAPL LAST-OP     P  P-FLAGS   RGP uS IO\r\n"+
		"%04X %02X %02X %02X %02X %02X %04X %04X %04X %02X       %02X %02X --E----- \r\n,0777%04X\r\n",
		f.pc, f.a, f.x, f.y, f.z, 0, f.sp, 0, 0, 0xEA, f.p, 0, f.pc)
}

func (f *fakeXemu) send(s string) {
	f.wmu.Lock()
	defer f.wmu.Unlock()
	_, _ = f.conn.Write([]byte(s))
}

// exec runs one instruction (or, with irqNext, enters the IRQ).
func (f *fakeXemu) exec() {
	f.ran++
	if f.irqNext {
		f.irqNext = false
		f.push(uint8(f.pc >> 8))
		f.push(uint8(f.pc))
		f.push(f.p)
		f.pc = 0xC000
		return
	}
	op := f.mem[f.pc]
	arg := func(i uint16) byte { return f.mem[f.pc+i] }
	w := uint16(arg(1)) | uint16(arg(2))<<8
	switch op {
	case 0xE8:
		f.x++
		f.pc++
	case 0xC8:
		f.y++
		f.pc++
	case 0x1B:
		f.z++
		f.pc++
	case 0xA9:
		f.a = arg(1)
		f.pc += 2
	case 0x4C:
		f.pc = w
	case 0x20:
		ret := f.pc + 2
		f.push(uint8(ret >> 8))
		f.push(uint8(ret))
		f.pc = w
	case 0x60:
		lo := f.pop()
		hi := f.pop()
		f.pc = (uint16(hi)<<8 | uint16(lo)) + 1
	case 0x40:
		f.p = f.pop()
		lo := f.pop()
		hi := f.pop()
		f.pc = uint16(hi)<<8 | uint16(lo)
	case 0x80:
		f.pc += 2 + uint16(int16(int8(arg(1))))
	default:
		f.pc++
	}
}

func (f *fakeXemu) push(b byte) { f.mem[0x100|f.sp&0xFF] = b; f.sp = 0x0100 | (f.sp-1)&0xFF }
func (f *fakeXemu) pop() byte   { f.sp = 0x0100 | (f.sp+1)&0xFF; return f.mem[0x100|f.sp&0xFF] }

// run is the emulation loop: the breakpoint is checked before each
// instruction; a hit prints the registers, sets trace mode and still runs
// the instruction.
func (f *fakeXemu) run() {
	for {
		select {
		case <-f.stopped:
			return
		default:
		}
		f.mu.Lock()
		if f.paused {
			f.mu.Unlock()
			time.Sleep(200 * time.Microsecond)
			continue
		}
		for i := 0; i < 50 && !f.paused; i++ {
			if f.loadAt > 0 && f.ran >= f.loadAt {
				f.loadAt = 0
				load := int(f.prg[0]) | int(f.prg[1])<<8
				copy(f.mem[load:], f.prg[2:])
				f.pc = f.start
			}
			if f.bp == int(f.pc) {
				f.send(f.regsText())
				f.paused = true
			}
			f.exec()
		}
		f.mu.Unlock()
		time.Sleep(100 * time.Microsecond)
	}
}

func (f *fakeXemu) serve() {
	br := bufio.NewReader(f.conn)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimRight(line, "\r\n")
		f.mu.Lock()
		f.log = append(f.log, cmd)
		out := f.handle(cmd)
		f.mu.Unlock()
		if !strings.HasSuffix(out, "\n") {
			out += "\r\n"
		}
		f.send(cmd + "\r\n" + out + ".\r\n")
	}
}

func hexArg(s string) (int, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 16, 32)
	return int(v), err == nil
}

func (f *fakeXemu) cpuAddr(a int) (int, bool) {
	if a>>16 == 0x777 {
		return a & 0xFFFF, true
	}
	if a < 0x10000 {
		return a, true
	}
	return 0, false
}

func (f *fakeXemu) handle(cmd string) string {
	if cmd == "" {
		return ""
	}
	rest := cmd[1:]
	switch cmd[0] {
	case 'r':
		return f.regsText()
	case 't':
		switch rest {
		case "0":
			f.paused = false
			return ""
		case "1":
			f.paused = true
			return ""
		case "":
			if !f.paused {
				return "?SYNTAX ERROR  trace can be used only in trace mode"
			}
			out := ""
			if f.bp == int(f.pc) {
				out = f.regsText()
			}
			f.exec()
			return out + f.regsText()
		}
	case 'b':
		if v, ok := hexArg(rest); ok && v <= 0xFFFF {
			f.bp = v
			return ""
		}
	case 'g':
		if v, ok := hexArg(rest); ok {
			f.pc = uint16(v)
			return ""
		}
	case 'm', 'M':
		v, ok := hexArg(rest)
		if !ok {
			break
		}
		n := 1
		if cmd[0] == 'M' {
			n = 16
		}
		var sb strings.Builder
		for l := 0; l < n; l++ {
			a := v + 16*l
			fmt.Fprintf(&sb, ":%08X:", a&0xFFFFFFF)
			for k := 0; k < 16; k++ {
				b := byte(0)
				if ca, ok := f.cpuAddr(a + k); ok {
					b = f.mem[ca]
				}
				fmt.Fprintf(&sb, "%02X", b)
			}
			if cmd[0] == 'M' {
				sb.WriteString("\n")
			}
		}
		return sb.String()
	case 's':
		fs := strings.Fields(rest)
		if len(fs) < 1 {
			break
		}
		v, ok := hexArg(fs[0])
		if !ok {
			break
		}
		for i, h := range fs[1:] {
			b, ok := hexArg(h)
			if !ok || b > 0xFF {
				return "?SYNTAX ERROR  invalid data"
			}
			if ca, ok := f.cpuAddr(v + i); ok {
				f.mem[ca] = byte(b)
			}
		}
		return ""
	}
	return "?SYNTAX ERROR  unknown (or not implemented) command '" + cmd[:1] + "'"
}

func (f *fakeXemu) byteAt(a uint16) byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mem[a]
}

func (f *fakeXemu) commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.log...)
}
