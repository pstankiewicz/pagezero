//go:build windows

package teensyrom

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Open opens a COM port: 115200 baud, 8N1, no flow control, DTR on (a
// TeensyROM's USB port takes any speed). Reads and writes have a timeout of
// their own, set per call from the deadlines.
func Open(name string) (Port, error) {
	if !ValidPortName("windows", name) {
		return nil, ErrBadPort
	}
	if !strings.HasPrefix(name, `\\.\`) {
		name = `\\.\` + name // COM10 and above need this form
	}
	p16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, ErrBadPort
	}
	h, err := windows.CreateFile(p16, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("teensyrom: %s: %w", name, err)
	}
	var dcb windows.DCB
	dcb.DCBlength = uint32(28)
	if err := windows.GetCommState(h, &dcb); err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("teensyrom: %s is not a serial port: %w", name, err)
	}
	dcb.BaudRate = 115200
	dcb.ByteSize = 8
	dcb.Parity = 0   // NOPARITY
	dcb.StopBits = 0 // ONESTOPBIT
	// Flags: fBinary (bit 0) and fDtrControl = DTR_CONTROL_ENABLE (bits 4-5 = 1);
	// everything else off (no parity check, no flow control, no XON/XOFF).
	dcb.Flags = 1 | 1<<4
	if err := windows.SetCommState(h, &dcb); err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("teensyrom: %s: %w", name, err)
	}
	return &winPort{h: h}, nil
}

type winPort struct {
	h windows.Handle
	// rd and wd are the deadlines; a call sets the comm timeouts from them.
	rd, wd time.Time
}

func (p *winPort) timeouts(d time.Time, read bool) {
	ms := uint32(1)
	if !d.IsZero() {
		if left := time.Until(d); left > 0 {
			ms = uint32(min(left.Milliseconds()+1, 1<<30))
		}
	} else {
		ms = 1 << 30
	}
	t := windows.CommTimeouts{}
	if read {
		// Return when something arrived (interval), or after ms.
		t.ReadIntervalTimeout = 0xFFFFFFFF
		t.ReadTotalTimeoutMultiplier = 0xFFFFFFFF
		t.ReadTotalTimeoutConstant = ms
		t.WriteTotalTimeoutConstant = 1 << 30
	} else {
		t.WriteTotalTimeoutConstant = ms
	}
	_ = windows.SetCommTimeouts(p.h, &t)
}

func (p *winPort) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	p.timeouts(p.rd, true)
	var n uint32
	if err := windows.ReadFile(p.h, b, &n, nil); err != nil {
		return int(n), err
	}
	if n == 0 {
		return 0, timeoutErr{}
	}
	return int(n), nil
}

func (p *winPort) Write(b []byte) (int, error) {
	p.timeouts(p.wd, false)
	var n uint32
	if err := windows.WriteFile(p.h, b, &n, nil); err != nil {
		return int(n), err
	}
	if int(n) < len(b) {
		return int(n), timeoutErr{}
	}
	return int(n), nil
}

func (p *winPort) Close() error { return windows.CloseHandle(p.h) }

func (p *winPort) SetDeadline(t time.Time) error     { p.rd, p.wd = t, t; return nil }
func (p *winPort) SetReadDeadline(t time.Time) error { p.rd = t; return nil }

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "serial: timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

// ListPorts returns the COM ports the system lists in the registry
// (HARDWARE\DEVICEMAP\SERIALCOMM), sorted by number.
func ListPorts() []string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil
	}
	var out []string
	for _, n := range names {
		if v, _, err := k.GetStringValue(n); err == nil && ValidPortName("windows", v) {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) < len(out[j])
		}
		return out[i] < out[j]
	})
	return out
}
