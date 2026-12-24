//go:build linux || darwin

package teensyrom

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"golang.org/x/sys/unix"
)

// Open opens the serial port at name in raw mode, 8N1 (a TeensyROM's USB
// port takes any speed; the document suggests 2000000 and any works).
func Open(name string) (Port, error) {
	if !ValidPortName(runtime.GOOS, name) {
		return nil, ErrBadPort
	}
	fd, err := unix.Open(name, unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("teensyrom: %s: %w", name, err)
	}
	t, err := unix.IoctlGetTermios(fd, ioctlGet)
	if err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("teensyrom: %s is not a serial port: %w: %w", name, ErrBadPort, err)
	}
	makeRaw(t)
	if err := unix.IoctlSetTermios(fd, ioctlSet, t); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("teensyrom: %s: %w", name, err)
	}
	f := os.NewFile(uintptr(fd), name)
	if f == nil {
		_ = unix.Close(fd)
		return nil, ErrBadPort
	}
	return &filePort{f: f}, nil
}

// makeRaw sets raw mode: no echo, no line editing, no translation, 8 bits, no
// parity, one stop bit, no flow control, the modem lines ignored. Reads do
// not wait (the file's deadline does).
func makeRaw(t *unix.Termios) {
	t.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON | unix.IXOFF
	t.Oflag &^= unix.OPOST
	t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	t.Cflag &^= unix.CSIZE | unix.PARENB | unix.CSTOPB
	t.Cflag |= unix.CS8 | unix.CLOCAL | unix.CREAD
	t.Cc[unix.VMIN] = 1
	t.Cc[unix.VTIME] = 0
}

type filePort struct{ f *os.File }

func (p *filePort) Read(b []byte) (int, error)        { return p.f.Read(b) }
func (p *filePort) Write(b []byte) (int, error)       { return p.f.Write(b) }
func (p *filePort) Close() error                      { return p.f.Close() }
func (p *filePort) SetDeadline(t time.Time) error     { return p.f.SetDeadline(t) }
func (p *filePort) SetReadDeadline(t time.Time) error { return p.f.SetReadDeadline(t) }

// ListPorts returns the serial ports that look like a USB device: the
// usbmodem devices of macOS and the ttyACM and ttyUSB devices of Linux.
func ListPorts() []string {
	var pats []string
	if runtime.GOOS == "darwin" {
		pats = []string{"/dev/cu.usbmodem*", "/dev/cu.usbserial*"}
	} else {
		pats = []string{"/dev/ttyACM*", "/dev/ttyUSB*"}
	}
	var out []string
	for _, p := range pats {
		m, _ := filepath.Glob(p)
		out = append(out, m...)
	}
	sort.Strings(out)
	return out
}
