package xmega65

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Lines as the real xmega65 (Xemu master e2a668f) printed them.
const (
	realRegLine = "A1DE F3 03 13 3F BF BEFD 3F00 0000 D0       24 00 --E--I-- "
	realMemLine = ":0777080D:A5018D1B3829F809068501BA8E1C3820"
)

func TestParseRegLineGolden(t *testing.T) {
	r, err := ParseRegLine(realRegLine)
	if err != nil {
		t.Fatal(err)
	}
	want := Regs{PC: 0xA1DE, A: 0xF3, X: 0x03, Y: 0x13, Z: 0x3F, B: 0xBF, SP: 0xBEFD, MapHi: 0x3F00, LastOp: 0xD0, P: 0x24}
	if r != want {
		t.Fatalf("got %+v, want %+v", r, want)
	}
	for _, bad := range []string{"", "A1DE", "A1DE F3 03 13 3F BF BEF 3F00 0000 D0 24 00", "A1DE G3 03 13 3F BF BEFD 3F00 0000 D0 24 00",
		strings.Repeat("00 ", 20)} {
		if _, err := ParseRegLine(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestParseMemLineGolden(t *testing.T) {
	a, d, err := ParseMemLine(realMemLine)
	if err != nil || a != 0x777080D || d[0] != 0xA5 || d[15] != 0x20 {
		t.Fatalf("%x %x %v", a, d, err)
	}
	for _, bad := range []string{"", ":0777080D:", ":0777080DA5018D1B3829F809068501BA8E1C38200", ":FFFFFFFF:A5018D1B3829F809068501BA8E1C3820",
		":0777080D:A5018D1B3829F809068501BA8E1C38ZZ"} {
		if _, _, err := ParseMemLine(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestLastRegsTakesTheLastDump(t *testing.T) {
	lines := []string{"", regHeader + " LAST-OP", "0811 00 00 04 01 00 01F7 3F00 0000 1B       20 00 --E----- ", ",07770811",
		"", regHeader + " LAST-OP", "0814 00 00 04 01 00 01F7 3F00 0000 1B       20 00 --E----- ", ",07770814"}
	r, err := lastRegs(lines)
	if err != nil || r.PC != 0x0814 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := lastRegs([]string{"x"}); err == nil {
		t.Fatal("no dump parsed")
	}
}

func TestReadLineCapsAndCleans(t *testing.T) {
	long := strings.Repeat("A", 10000) + "\r\nok\x01\xff\r\n"
	br := bufio.NewReaderSize(strings.NewReader(long), 16)
	l, err := readLine(br)
	if err != nil || len(l) != maxLine {
		t.Fatalf("len %d %v", len(l), err)
	}
	l, err = readLine(br)
	if err != nil || l != "ok??" {
		t.Fatalf("%q %v", l, err)
	}
}

// A reply is framed by the echo and "."; a dump before the echo is a hit.
func TestMonitorFraming(t *testing.T) {
	a, b := net.Pipe()
	m := NewMonitor(b)
	defer m.Close()
	go func() {
		br := bufio.NewReader(a)
		_, _ = br.ReadString('\n')
		_, _ = a.Write([]byte("\r\n" + regHeader + " LAST-OP     P  P-FLAGS   RGP uS IO\r\n" + realRegLine + "\r\n,0777A1DE\r\n"))
		_, _ = a.Write([]byte("m0777080D\r\n" + realMemLine + "\r\n.\r\n"))
		_, _ = br.ReadString('\n')
		_, _ = a.Write([]byte("zz\r\n?SYNTAX ERROR  unknown (or not implemented) command 'z'\r\n.\r\n"))
	}()
	ctx := context.Background()
	lines, err := m.Command(ctx, "m0777080D")
	if err != nil || len(lines) != 1 || lines[0] != realMemLine {
		t.Fatalf("%q %v", lines, err)
	}
	h, ok := m.TakeHit()
	if !ok || h.Regs.PC != 0xA1DE {
		t.Fatalf("hit %+v %v", h, ok)
	}
	if _, ok := m.TakeHit(); ok {
		t.Fatal("hit taken twice")
	}
	select {
	case <-m.Hits():
	default:
		t.Fatal("no hit signalled")
	}
	if _, err := m.Command(ctx, "zz"); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("syntax error: %v", err)
	}
}

func TestMonitorRefusesBadCommands(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	m := NewMonitor(b)
	defer m.Close()
	for _, c := range []string{"", "r\nr", "r\r", strings.Repeat("s", maxCommand+1)} {
		if _, err := m.Command(context.Background(), c); err == nil {
			t.Errorf("%q sent", c)
		}
	}
}

// A monitor that does not answer ends the connection: a late reply could
// not be told from the next one.
func TestMonitorTimeoutCloses(t *testing.T) {
	a, b := net.Pipe()
	go func() { _, _ = bufio.NewReader(a).ReadString('\n') }()
	m := NewMonitor(b)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := m.Command(ctx, "r"); err == nil {
		t.Fatal("no timeout")
	}
	select {
	case <-m.Done():
	case <-time.After(time.Second):
		t.Fatal("connection still open")
	}
	if _, err := m.Command(context.Background(), "r"); err == nil {
		t.Fatal("command on a closed monitor")
	}
}

// A reply longer than the cap is refused.
func TestMonitorReplyCap(t *testing.T) {
	a, b := net.Pipe()
	m := NewMonitor(b)
	defer m.Close()
	go func() {
		_, _ = bufio.NewReader(a).ReadString('\n')
		_, _ = a.Write([]byte("M0\r\n" + strings.Repeat(realMemLine+"\n", maxReplyLines+5) + ".\r\n"))
	}()
	if _, err := m.Command(context.Background(), "M0"); err == nil {
		t.Fatal("long reply accepted")
	}
}

func TestTransportPerOS(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "freebsd"} {
		tr, err := NewTransport(goos, "")
		if err != nil {
			t.Fatal(goos, err)
		}
		if !tr.Unix || tr.Port != 0 || NetworkExposed(goos) || !strings.HasSuffix(tr.Path, "mon") || len(tr.Path) > maxSocketPath {
			t.Errorf("%s: %+v", goos, tr)
		}
		if tr.Arg() != tr.Path {
			t.Errorf("%s: arg %q", goos, tr.Arg())
		}
		fi, err := os.Stat(tr.Dir)
		if err != nil || fi.Mode().Perm() != 0o700 || filepath.Dir(tr.Path) != tr.Dir {
			t.Errorf("%s: dir %v %v", goos, fi, err)
		}
		tr.Cleanup()
		if _, err := os.Stat(tr.Dir); !os.IsNotExist(err) {
			t.Errorf("%s: dir left", goos)
		}
	}
	tr, err := NewTransport("windows", "")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Unix || tr.Port < 1024 || tr.Port > 65535 || !NetworkExposed("windows") || tr.Arg() != ":"+strconv.Itoa(tr.Port) {
		t.Errorf("windows: %+v", tr)
	}
}

// The Windows form connects to 127.0.0.1 only; the Unix form to its socket.
func TestTransportDial(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		if c, err := l.Accept(); err == nil {
			c.Close()
		}
	}()
	c, err := Transport{Port: l.Addr().(*net.TCPAddr).Port}.Dial()
	if err != nil {
		t.Fatal(err)
	}
	if ra := c.RemoteAddr().(*net.TCPAddr); !ra.IP.IsLoopback() {
		t.Errorf("dialled %v", ra)
	}
	c.Close()

	tr, err := NewTransport("darwin", "")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Cleanup()
	ul, err := net.Listen("unix", tr.Path)
	if err != nil {
		t.Skip("no unix sockets here:", err)
	}
	defer ul.Close()
	go func() {
		if c, err := ul.Accept(); err == nil {
			answerRegs(c)
		}
	}()
	exited := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	m, err := DialMonitor(ctx, tr, exited)
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
}

// answerRegs plays an Xemu that answers the register command once.
func answerRegs(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	if _, err := br.ReadString('\n'); err != nil {
		return
	}
	fmt.Fprint(c, "r\r\n\r\nPC   A  X  Y  Z  B  SP   MAPH MAPL LAST-OP     P  P-FLAGS   RGP uS IO\r\n"+
		"0801 00 00 00 00 00 01F8 0000 0000 EA       24 00 --E----- \r\n,07770801\r\n.\r\n")
	_, _ = io.Copy(io.Discard, br)
}

// A program that took the port and does not speak like Xemu is refused.
func TestDialMonitorRefusesForeignListener(t *testing.T) {
	old := verifyTimeout
	verifyTimeout = 300 * time.Millisecond
	defer func() { verifyTimeout = old }()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				if _, err := br.ReadString('\n'); err == nil {
					fmt.Fprint(c, "HTTP/1.1 400 Bad Request\r\n\r\n.\r\n")
				}
			}()
		}
	}()
	tr := Transport{Port: l.Addr().(*net.TCPAddr).Port}
	_, err = DialMonitor(context.Background(), tr, make(chan struct{}))
	if !errors.Is(err, ErrNotXemu) {
		t.Fatalf("got %v", err)
	}
	// silence is refused too
	l2, _ := net.Listen("tcp4", "127.0.0.1:0")
	defer l2.Close()
	go func() {
		c, err := l2.Accept()
		if err == nil {
			defer c.Close()
			time.Sleep(2 * time.Second)
		}
	}()
	_, err = DialMonitor(context.Background(), Transport{Port: l2.Addr().(*net.TCPAddr).Port}, make(chan struct{}))
	if !errors.Is(err, ErrNotXemu) {
		t.Fatalf("silent: %v", err)
	}
}

// DialMonitor gives up when the emulator ends.
func TestDialMonitorEmulatorEnded(t *testing.T) {
	tr := Transport{Unix: true, Path: filepath.Join(t.TempDir(), "none")}
	exited := make(chan struct{})
	close(exited)
	if _, err := DialMonitor(context.Background(), tr, exited); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%v", err)
	}
}

func FuzzParseRegLine(f *testing.F) {
	f.Add(realRegLine)
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseRegLine(s)
	})
}

func FuzzParseMemLine(f *testing.F) {
	f.Add(realMemLine)
	f.Fuzz(func(t *testing.T, s string) {
		a, _, err := ParseMemLine(s)
		if err == nil && a > 0xFFFFFFF {
			t.Fatal("address over 28 bits")
		}
	})
}

func FuzzReadLine(f *testing.F) {
	f.Add([]byte("r\r\n.\r\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		br := bufio.NewReaderSize(strings.NewReader(string(b)), 16)
		for {
			l, err := readLine(br)
			if err != nil {
				return
			}
			if len(l) > maxLine {
				t.Fatalf("line of %d", len(l))
			}
			for i := 0; i < len(l); i++ {
				if l[i] < 32 || l[i] > 126 {
					t.Fatalf("byte %d", l[i])
				}
			}
		}
	})
}

// The orphan reaper of package vice (reap.go) recognises a MEGA65 debug run
// left by a dead IDE by its socket: "mon" in a folder "pzm65-" and digits.
// Keep the two in step (audit 52, A52-R1).
func TestTransportSocketMarker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses a port")
	}
	tr, err := NewTransport(runtime.GOOS, "")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Cleanup()
	if filepath.Base(tr.Path) != "mon" || !strings.HasPrefix(tr.Path, "/") {
		t.Fatalf("path %q", tr.Path)
	}
	d, ok := strings.CutPrefix(filepath.Base(tr.Dir), "pzm65-")
	if !ok || d == "" || strings.Trim(d, "0123456789") != "" || len(d) > 20 {
		t.Fatalf("folder %q", tr.Dir)
	}
}
