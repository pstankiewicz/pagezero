package vice

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"pagezero/internal/leakcheck"
)

// The test binary doubles as a fake emulator: Launch is pointed at
// os.Executable() with PAGEZERO_FAKE_VICE set, and the process serves the
// binary monitor on the address it finds in its arguments.
//
// PAGEZERO_FAKE_VICE: ok | ignorequit | die | silent | nobind | keepalive
// (keepalive: like ok, but runs on when its monitor client leaves, as
// real VICE does)
// PAGEZERO_FAKE_PID: file to write the process id to
// PAGEZERO_FAKE_ARGS: file to write the received arguments to (one per line)

func TestMain(m *testing.M) {
	if mode := os.Getenv("PAGEZERO_FAKE_VICE"); mode != "" {
		os.Exit(fakeVICE(mode, os.Args[1:]))
	}
	leakcheck.VerifyTestMain(m)
}

func fakeVICE(mode string, args []string) int {
	// The pid goes first: tests wait for the arguments file and then read
	// the pid, so the pid must exist before the arguments do.
	if f := os.Getenv("PAGEZERO_FAKE_PID"); f != "" {
		_ = os.WriteFile(f, []byte(strconv.Itoa(os.Getpid())), 0o600)
	}
	if f := os.Getenv("PAGEZERO_FAKE_ARGS"); f != "" {
		_ = os.WriteFile(f, []byte(strings.Join(args, "\n")), 0o600)
	}
	if f := os.Getenv("PAGEZERO_FAKE_CWD"); f != "" {
		wd, _ := os.Getwd()
		_ = os.WriteFile(f, []byte(wd), 0o600)
	}
	var addr, textAddr, nonce string
	for i, a := range args {
		if a == "-binarymonitoraddress" && i+1 < len(args) {
			addr = strings.TrimPrefix(args[i+1], "ip4://")
		}
		if a == "-netplayserver" && i+1 < len(args) {
			nonce = args[i+1]
		}
		if a == "-remotemonitoraddress" && i+1 < len(args) {
			textAddr = strings.TrimPrefix(args[i+1], "ip4://")
		}
	}
	if textAddr != "" {
		// Like VICE, go on without the text monitor when its port is taken.
		if tl, err := net.Listen("tcp4", textAddr); err != nil {
			fmt.Fprintln(os.Stderr, "Error - vice_network_server(): bind() failed:", err)
		} else {
			defer tl.Close()
		}
	}
	switch mode {
	case "die":
		fmt.Fprint(os.Stderr, "fake vice: cannot open ROM\r\nsecond line\r\n")
		return 3
	case "silent":
		time.Sleep(time.Hour)
		return 0
	case "nobind":
		// What VICE 3.10 does when the monitor port is taken: it says so
		// and runs on without a monitor.
		fmt.Fprintln(os.Stderr, "Error - vice_network_server(): bind() failed: Address already in use")
		fmt.Fprintln(os.Stderr, "Error - monitor_binary_activate(): could not initialize listening socket")
		time.Sleep(time.Hour)
		return 0
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	conn, err := ln.Accept()
	if err != nil {
		return 2
	}
	for {
		var h [11]byte
		if _, err := io.ReadFull(conn, h[:]); err != nil {
			if mode == "keepalive" {
				time.Sleep(time.Hour)
			}
			return 0
		}
		body := make([]byte, binary.LittleEndian.Uint32(h[2:6]))
		if _, err := io.ReadFull(conn, body); err != nil {
			return 0
		}
		id := binary.LittleEndian.Uint32(h[6:10])
		cmd := h[10]
		reply := func(typ uint8, rid uint32, b []byte) {
			f := make([]byte, 12+len(b))
			f[0], f[1] = 0x02, 0x02
			binary.LittleEndian.PutUint32(f[2:], uint32(len(b)))
			f[6] = typ
			binary.LittleEndian.PutUint32(f[8:], rid)
			copy(f[12:], b)
			_, _ = conn.Write(f)
		}
		switch cmd {
		case 0xBB: // quit
			if mode == "ignorequit" {
				continue
			}
			reply(cmd, id, nil)
			return 0
		case 0x51: // resource get: the nonce of the launch, as a string
			reply(cmd, id, append([]byte{0, byte(len(nonce))}, nonce...))
		case 0xAA: // exit = resume
			reply(0x63, 0xFFFFFFFF, []byte{0x0D, 0x08})
			reply(cmd, id, nil)
		default:
			reply(cmd, id, nil)
		}
	}
}

// fakeConfig points a Config at the test binary acting as VICE.
func fakeConfig(t *testing.T, mode string) Config {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PAGEZERO_FAKE_VICE", mode)
	return Config{Exe: exe, StartTimeout: 10 * time.Second, StopTimeout: 2 * time.Second}
}
