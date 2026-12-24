package debugger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"

	"pagezero/internal/vice/binmon"
)

// DriveMonitor reads and runs the CPU of a disk drive without going through
// VICE's binary monitor, which lets the drive catch up with the computer
// before every command (see drive.go). [TextMonitor] implements it with the
// text monitor; tests supply a fake.
type DriveMonitor interface {
	// DriveRegisters reads the registers of a drive's CPU.
	DriveRegisters(ctx context.Context, space binmon.MemSpace) (Registers, error)
	// DriveMemory reads n bytes of a drive's memory, without side effects.
	DriveMemory(ctx context.Context, space binmon.MemSpace, addr uint16, n int) ([]byte, error)
	// Device makes space the monitor's default device: the CPU the steps
	// and the register names of conditions are for.
	Device(ctx context.Context, space binmon.MemSpace) error
	// DriveGo sends a command that leaves the monitor ("z", "n", "ret" or
	// "x") and returns without waiting: the stop that follows is reported by
	// the binary monitor's events.
	DriveGo(ctx context.Context, cmd string) error
	// DeleteCheckpoint deletes a checkpoint by number.
	DeleteCheckpoint(ctx context.Context, n uint32) error
	// SetCheckpointEnabled enables or disables a checkpoint by number.
	SetCheckpointEnabled(ctx context.Context, n uint32, on bool) error
}

var _ DriveMonitor = (*TextMonitor)(nil)

// devicePrefix is the text monitor's name of a memory space ("c", "8" ...).
func devicePrefix(space binmon.MemSpace) (string, error) {
	switch space {
	case binmon.MemMain:
		return "c", nil
	case binmon.MemDrive8, binmon.MemDrive9, binmon.MemDrive10, binmon.MemDrive11:
		return strconv.Itoa(int(space) + 7), nil
	}
	return "", fmt.Errorf("debugger: invalid memory space %d", space)
}

// command sends one command after a sync and returns its answer up to the
// prompt.
func (m *TextMonitor) command(ctx context.Context, cmd string, max int) ([]byte, error) {
	var out []byte
	err := m.with(ctx, func(conn net.Conn) error {
		if _, err := stopwatchAt(conn); err != nil {
			return err
		}
		if _, err := conn.Write([]byte(cmd + "\n")); err != nil {
			return err
		}
		var err error
		out, err = readUntilPrompt(conn, max)
		return err
	})
	return out, err
}

// DriveRegisters sends "r" and parses the register line. VICE's "r" takes no
// device ("r 8:" is a syntax error), so the drive must be the default device
// already (see Device); the prompt that ends the answer must say so.
func (m *TextMonitor) DriveRegisters(ctx context.Context, space binmon.MemSpace) (Registers, error) {
	p, err := devicePrefix(space)
	if err != nil || space == binmon.MemMain {
		return Registers{}, fmt.Errorf("debugger: %d is not a drive", space)
	}
	out, err := m.command(ctx, "r", 4096)
	if err != nil {
		return Registers{}, err
	}
	if !bytes.Contains(out, []byte("("+p+":$")) {
		return Registers{}, fmt.Errorf("debugger: the monitor is not on drive %s: %q", p, truncate(out, 120))
	}
	return parseTextRegisters(out)
}

// parseTextRegisters reads the line ".;0502 ff 04 00 45 00 00 00100011 ..."
// that "r" prints (PC, A, X, Y, SP, the bytes at $00 and $01, then the
// flags NV-BDIZC as digits, the third always 1).
func parseTextRegisters(out []byte) (Registers, error) {
	i := bytes.Index(out, []byte(".;"))
	if i < 0 {
		return Registers{}, fmt.Errorf("debugger: no registers in %q", truncate(out, 120))
	}
	f := bytes.Fields(out[i+2:])
	if len(f) < 8 {
		return Registers{}, fmt.Errorf("debugger: short register line %q", truncate(out[i:], 120))
	}
	var v [7]uint64
	for k := 0; k < 7; k++ {
		want := 2
		if k == 0 {
			want = 4
		}
		if len(f[k]) != want {
			return Registers{}, fmt.Errorf("debugger: bad register field %q", f[k])
		}
		n, err := strconv.ParseUint(string(f[k]), 16, 16)
		if err != nil {
			return Registers{}, fmt.Errorf("debugger: bad register field %q", f[k])
		}
		v[k] = n
	}
	fl := f[7]
	if len(fl) != 8 {
		return Registers{}, fmt.Errorf("debugger: bad flags %q", fl)
	}
	var p uint8
	for k := 0; k < 8; k++ {
		switch fl[k] {
		case '1':
			p |= 0x80 >> uint(k)
		case '0':
		default:
			return Registers{}, fmt.Errorf("debugger: bad flags %q", fl)
		}
	}
	return Registers{PC: uint16(v[0]), A: uint8(v[1]), X: uint8(v[2]), Y: uint8(v[3]), SP: uint8(v[4]), P: p}, nil
}

// maxDriveChunk is the most bytes one "m" command asks for.
const maxDriveChunk = 0x400

// DriveMemory reads with "m 8:aaaa 8:bbbb", a chunk at a time.
func (m *TextMonitor) DriveMemory(ctx context.Context, space binmon.MemSpace, addr uint16, n int) ([]byte, error) {
	p, err := devicePrefix(space)
	if err != nil || space == binmon.MemMain {
		return nil, fmt.Errorf("debugger: %d is not a drive", space)
	}
	if n <= 0 || int(addr)+n > 0x10000 {
		return nil, fmt.Errorf("debugger: drive read of %d bytes at %s does not fit", n, hex4(addr))
	}
	out := make([]byte, 0, n)
	for len(out) < n {
		a := int(addr) + len(out)
		k := min(n-len(out), maxDriveChunk)
		cmd := fmt.Sprintf("m %s:%04x %s:%04x", p, a, p, a+k-1)
		text, err := m.command(ctx, cmd, 16*k+4096)
		if err != nil {
			return nil, err
		}
		b, err := parseTextMemory(text, p, uint16(a), k)
		if err != nil {
			return nil, err
		}
		out = append(out, b...)
	}
	return out, nil
}

// parseTextMemory reads the lines of a hex dump:
//
//	>8:0300  01 02 03 04  05 06 07 08  09 0a 0b 0c  0d 0e 0f 10   ................
//
// The layout is fixed (mon_memory.c): the prefix and the address, then for
// each byte "xx " with an extra space before every group of four; sixteen
// bytes a line on the text monitor's 80 columns. The bytes are read by
// column, so the characters at the end never count.
func parseTextMemory(text []byte, dev string, addr uint16, n int) ([]byte, error) {
	prefix := []byte(">" + dev + ":")
	out := make([]byte, 0, n)
	for len(text) > 0 && len(out) < n {
		line := text
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = nil
		}
		j := bytes.Index(line, prefix)
		if j < 0 {
			continue
		}
		line = line[j+len(prefix):]
		if len(line) < 5 {
			return nil, fmt.Errorf("debugger: bad memory line %q", line)
		}
		a, err := strconv.ParseUint(string(line[:4]), 16, 16)
		want := int(addr) + len(out)
		if err != nil || int(a) != want {
			return nil, fmt.Errorf("debugger: memory line at %q, want $%04x", line[:4], want)
		}
		k := min(16, n-len(out))
		for i := 0; i < k; i++ {
			col := 5 + (i/4)*13 + 1 + (i%4)*3
			if col+2 > len(line) {
				return nil, fmt.Errorf("debugger: short memory line %q", line)
			}
			v, err := strconv.ParseUint(string(line[col:col+2]), 16, 8)
			if err != nil {
				return nil, fmt.Errorf("debugger: bad byte %q in memory line", line[col:col+2])
			}
			out = append(out, byte(v))
		}
	}
	if len(out) != n {
		return nil, fmt.Errorf("debugger: memory dump holds %d bytes, want %d", len(out), n)
	}
	return out, nil
}

// Device sends "device 8:" (or "device c:").
func (m *TextMonitor) Device(ctx context.Context, space binmon.MemSpace) error {
	p, err := devicePrefix(space)
	if err != nil {
		return err
	}
	out, err := m.command(ctx, "device "+p+":", 4096)
	if err != nil {
		return err
	}
	if !bytes.Contains(out, []byte("Setting default device")) {
		return fmt.Errorf("debugger: the text monitor did not switch to %s: %q", p, truncate(out, 120))
	}
	return nil
}

// DriveGo sends a command that leaves the monitor.
func (m *TextMonitor) DriveGo(ctx context.Context, cmd string) error {
	switch cmd {
	case "z", "n", "ret", "x":
	default:
		return fmt.Errorf("debugger: %q is not a run command", cmd)
	}
	return m.with(ctx, func(conn net.Conn) error {
		if _, err := stopwatchAt(conn); err != nil {
			return err
		}
		_, err := conn.Write([]byte(cmd + "\n"))
		return err
	})
}

// DeleteCheckpoint sends "del n".
func (m *TextMonitor) DeleteCheckpoint(ctx context.Context, n uint32) error {
	if n == 0 {
		return errors.New("debugger: checkpoint 0")
	}
	_, err := m.command(ctx, "del "+strconv.FormatUint(uint64(n), 10), 4096)
	return err
}

// SetCheckpointEnabled sends "enable n" or "disable n".
func (m *TextMonitor) SetCheckpointEnabled(ctx context.Context, n uint32, on bool) error {
	if n == 0 {
		return errors.New("debugger: checkpoint 0")
	}
	cmd := "disable "
	if on {
		cmd = "enable "
	}
	_, err := m.command(ctx, cmd+strconv.FormatUint(uint64(n), 10), 4096)
	return err
}
