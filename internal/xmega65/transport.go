package xmega65

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

// Transport is where xmega65's monitor (-uartmon) listens for the debugger.
//
// On macOS and Linux it is always a Unix domain socket in a private
// temporary folder (mode 0700): nothing is reachable over the network.
//
// On Windows Xemu takes only the ":port" form and binds that port on every
// network interface (INADDR_ANY); it has no option for the address. The
// owner approved this exception to the rule that monitors listen on
// 127.0.0.1 only (2026-12-10), for Windows only and only with a warning
// at the first debug start of each run of the IDE (see docs/mega65-debug.md and NetworkExposed).
// The port is a random free high port picked for each session, PageZero
// connects to 127.0.0.1 only, and xmega65 is closed when debugging ends; on
// Windows it is in the IDE's job object, so it also ends when the IDE dies.
type Transport struct {
	// Unix is set for the Unix socket form: Path is the socket, Dir the
	// private folder it is in (removed by Cleanup).
	Unix bool
	Path string
	Dir  string
	// Port is the TCP port of the Windows form.
	Port int
}

// NetworkExposed reports whether the monitor of a debug session on goos
// is reachable from the network while it runs: only on Windows, where Xemu
// binds its TCP port on all interfaces.
func NetworkExposed(goos string) bool { return goos == "windows" }

// maxSocketPath is the longest Unix socket path used: sun_path holds 104
// bytes on macOS and 108 on Linux, with the terminating zero.
const maxSocketPath = 100

// NewTransport picks the monitor transport for goos (runtime.GOOS in the
// program; tests force another). dir is the parent of the private folder
// ("" for the system's temporary folder).
func NewTransport(goos, dir string) (Transport, error) {
	if NetworkExposed(goos) {
		port, err := freePort()
		if err != nil {
			return Transport{}, err
		}
		return Transport{Port: port}, nil
	}
	if goos == "plan9" || goos == "js" || goos == "wasip1" {
		return Transport{}, fmt.Errorf("xmega65: no monitor transport on %s", goos)
	}
	priv, err := os.MkdirTemp(dir, "pzm65-")
	if err != nil {
		return Transport{}, fmt.Errorf("xmega65: %w", err)
	}
	if err := os.Chmod(priv, 0o700); err != nil {
		_ = os.RemoveAll(priv)
		return Transport{}, fmt.Errorf("xmega65: %w", err)
	}
	path := filepath.Join(priv, "mon")
	if len(path) > maxSocketPath && dir == "" {
		// A long TMPDIR: the socket goes into a private folder in /tmp.
		_ = os.RemoveAll(priv)
		return NewTransport(goos, "/tmp")
	}
	if len(path) > maxSocketPath {
		_ = os.RemoveAll(priv)
		return Transport{}, errors.New("xmega65: the socket path is too long")
	}
	return Transport{Unix: true, Path: path, Dir: priv}, nil
}

// Arg is the value of xmega65's -uartmon option.
func (t Transport) Arg() string {
	if t.Unix {
		return t.Path
	}
	return ":" + strconv.Itoa(t.Port)
}

// Dial connects to the monitor once. The Windows form connects to
// 127.0.0.1 only.
func (t Transport) Dial() (net.Conn, error) {
	if t.Unix {
		return net.Dial("unix", t.Path)
	}
	return net.Dial("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(t.Port)))
}

// Cleanup removes the private folder of a Unix socket.
func (t Transport) Cleanup() {
	if t.Unix && t.Dir != "" {
		_ = os.RemoveAll(t.Dir)
	}
}

// freePort returns a free TCP port of the dynamic range (Xemu takes 1024
// to 65535). It asks the system for one on 127.0.0.1 and lets it go again;
// another program can take it before xmega65 does, which ends in a failed
// connection, not in talking to that program: the monitor's replies are
// checked.
func freePort() (int, error) {
	for i := 0; i < 8; i++ {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return 0, fmt.Errorf("xmega65: no free port: %w", err)
		}
		port := l.Addr().(*net.TCPAddr).Port
		_ = l.Close()
		if port >= 49152 && port <= 65535 {
			return port, nil
		}
		if port >= 1024 && i == 7 {
			return port, nil
		}
	}
	return 0, errors.New("xmega65: no free port")
}
