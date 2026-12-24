package teensyrom

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"pagezero/internal/leakcheck"
)

func TestMain(m *testing.M) { leakcheck.VerifyTestMain(m) }

// pipePort adapts net.Pipe (which has deadlines) to Port.
type pipePort struct{ net.Conn }

// fakeTR is a TeensyROM seen from the wire: it reads the commands of the
// document and answers as the firmware sources do.
type fakeTR struct {
	t    *testing.T
	c    io.ReadWriter
	mu   sync.Mutex
	done chan struct{}

	minimal  bool
	boot     int    // answers "Boot: in progress" this many times
	version  string // "v0.7.2"
	files    map[string][]byte
	failPost string // answers the header of a post with a Fail and this text
	badSum   bool   // flips a byte so the checksum fails
	launched []string
	log      []string
	stall    bool // never answers a post's data
}

func newFake(t *testing.T) (*fakeTR, Port) {
	a, b := net.Pipe()
	f := newFakeOn(t, b)
	t.Cleanup(func() { a.Close(); b.Close(); <-f.done })
	return f, pipePort{a}
}

// newFakeOn runs a fake cartridge on the given stream.
func newFakeOn(t *testing.T, rw io.ReadWriter) *fakeTR {
	f := &fakeTR{t: t, c: rw, done: make(chan struct{}), version: "v0.7.2", files: map[string][]byte{}}
	go f.serve()
	return f
}

func (f *fakeTR) u16() (uint16, bool) {
	var b [2]byte
	if _, err := io.ReadFull(f.c, b[:]); err != nil {
		return 0, false
	}
	return uint16(b[0])<<8 | uint16(b[1]), true // tokens come big-endian
}

func (f *fakeTR) send(v uint16) { f.c.Write([]byte{byte(v), byte(v >> 8)}) } // replies little-endian
func (f *fakeTR) text(s string) { f.c.Write([]byte(s)) }
func (f *fakeTR) fail(s string) { f.send(replyFail); f.text(s) }
func (f *fakeTR) logf(s string) { f.mu.Lock(); f.log = append(f.log, s); f.mu.Unlock() }

func (f *fakeTR) cstr() string {
	var s []byte
	var one [1]byte
	for {
		if _, err := io.ReadFull(f.c, one[:]); err != nil || one[0] == 0 {
			return string(s)
		}
		s = append(s, one[0])
	}
}

func (f *fakeTR) serve() {
	defer close(f.done)
	for {
		tok, ok := f.u16()
		if !ok {
			return
		}
		switch tok {
		case tokFWCheck:
			f.logf("fwcheck")
			if f.minimal {
				f.send(replyFWMinimal)
			} else {
				f.send(replyFWFull)
			}
		case tokVersionInfo:
			f.logf("version")
			f.send(replyAck)
			boot := "complete"
			if f.boot > 0 {
				f.boot--
				boot = "in progress"
			}
			if f.minimal {
				f.text("\n  FW: TeensyROM+ " + f.version + "(minimal)\n      Jul 27 2026, 09:41:32\n")
			} else {
				f.text("\n  FW: TeensyROM+ " + f.version + "\n      Jul 27 2026, 09:41:32\n  Teensy: 816MHz\n  Boot: " + boot + "\n")
			}
		case tokPostFile:
			f.send(replyAck)
			var h [7]byte
			if _, err := io.ReadFull(f.c, h[:]); err != nil {
				return
			}
			n := int(h[0])<<24 | int(h[1])<<16 | int(h[2])<<8 | int(h[3])
			sum := uint16(h[4])<<8 | uint16(h[5])
			st := h[6]
			path := f.cstr()
			f.logf("post " + path)
			if f.failPost != "" {
				f.fail(f.failPost)
				continue
			}
			if _, dup := f.files[path]; dup {
				f.fail("File already exists.\n")
				continue
			}
			f.send(replyAck)
			data := make([]byte, n)
			if _, err := io.ReadFull(f.c, data); err != nil {
				return
			}
			if f.stall {
				continue
			}
			if f.badSum {
				sum++
			}
			if Checksum(data) != sum || st > 1 {
				f.fail("CS Failed! RCS:1\n")
				continue
			}
			f.files[path] = data
			f.send(replyAck)
		case tokDeleteFile:
			f.send(replyAck)
			var st [1]byte
			io.ReadFull(f.c, st[:])
			path := f.cstr()
			f.logf("delete " + path)
			delete(f.files, path)
			f.send(replyAck)
		case tokLaunchFile:
			f.send(replyAck)
			var st [1]byte
			io.ReadFull(f.c, st[:])
			path := f.cstr()
			f.logf("launch " + path)
			if _, ok := f.files[path]; !ok {
				f.fail("No such file\n")
				continue
			}
			f.launched = append(f.launched, path)
			f.send(replyAck)
		default:
			f.fail("Unk cmd\n")
		}
	}
}

func fastCfg() Config {
	return Config{Step: 400 * time.Millisecond, Settle: 30 * time.Millisecond, BootWait: 2 * time.Second, BootPoll: 10 * time.Millisecond}
}

func TestVersion(t *testing.T) {
	f, p := newFake(t)
	info, err := New(p, fastCfg()).Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != "v0.7.2" || info.Minimal || info.BootInProgress {
		t.Errorf("info = %+v", info)
	}
	_ = f
}

func TestVersionMinimalAndDevBuild(t *testing.T) {
	f, p := newFake(t)
	f.minimal = true
	f.version = "v0.9-pr65*"
	info, err := New(p, fastCfg()).Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !info.Minimal || info.Version != "v0.9-pr65*" {
		t.Errorf("info = %+v", info)
	}
}

func TestSendFramingAndLaunch(t *testing.T) {
	f, p := newFake(t)
	data := bytes.Repeat([]byte{1, 2, 3, 0xff}, 3000) // more than one chunk
	var seen []int
	err := New(p, fastCfg()).Send(context.Background(), SendRequest{Storage: StorageSD, Path: "/PageZero/game.prg", Data: data},
		func(done, total int) { seen = append(seen, done); _ = total })
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.files["/PageZero/game.prg"], data) {
		t.Error("the cartridge did not receive the file intact")
	}
	if len(f.launched) != 1 || f.launched[0] != "/PageZero/game.prg" {
		t.Errorf("launched %v", f.launched)
	}
	if len(seen) < 3 || seen[len(seen)-1] != len(data) {
		t.Errorf("progress %v", seen)
	}
}

func TestSendReplacesEarlierFile(t *testing.T) {
	f, p := newFake(t)
	f.files["/PageZero/game.prg"] = []byte("old")
	if err := New(p, fastCfg()).Send(context.Background(), SendRequest{Storage: StorageUSB, Path: "/PageZero/game.prg", Data: []byte{1, 8, 0, 0}}, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.files["/PageZero/game.prg"], []byte{1, 8, 0, 0}) {
		t.Errorf("file = %v", f.files["/PageZero/game.prg"])
	}
	joined := strings.Join(f.log, "|")
	if !strings.Contains(joined, "delete /PageZero/game.prg") {
		t.Errorf("log %s", joined)
	}
}

func TestSendWaitsForBoot(t *testing.T) {
	f, p := newFake(t)
	f.boot = 3
	if err := New(p, fastCfg()).Send(context.Background(), SendRequest{Storage: StorageSD, Path: "/PageZero/a.prg", Data: []byte{1}}, nil); err != nil {
		t.Fatal(err)
	}
	if f.boot != 0 {
		t.Errorf("boot polls left: %d", f.boot)
	}
}

func TestSendRefusals(t *testing.T) {
	cases := []struct {
		name string
		set  func(*fakeTR)
		want func(error) bool
	}{
		{"minimal", func(f *fakeTR) { f.minimal = true }, func(e error) bool { return errors.Is(e, ErrMinimal) }},
		{"busy", func(f *fakeTR) { f.failPost = "Busy!\n" }, func(e error) bool { return errors.Is(e, ErrBusy) }},
		{"no card", func(f *fakeTR) { f.failPost = "Specified storage device was not found: 1\n" }, func(e error) bool {
			var de *DeviceError
			return errors.As(e, &de) && strings.Contains(de.Text, "storage device")
		}},
		{"bad checksum", func(f *fakeTR) { f.badSum = true }, func(e error) bool {
			var de *DeviceError
			return errors.As(e, &de) && strings.HasPrefix(de.Text, "CS Failed")
		}},
		{"no answer", func(f *fakeTR) { f.stall = true }, func(e error) bool { return errors.Is(e, ErrNoAnswer) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, p := newFake(t)
			c.set(f)
			cfg := fastCfg()
			cfg.Step = 60 * time.Millisecond
			err := New(p, cfg).Send(context.Background(), SendRequest{Storage: StorageSD, Path: "/PageZero/a.prg", Data: []byte{1, 2}}, nil)
			if err == nil || !c.want(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestSendCancel(t *testing.T) {
	f, p := newFake(t)
	f.stall = true
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	cfg := fastCfg()
	cfg.Step = 5 * time.Second
	start := time.Now()
	err := New(p, cfg).Send(ctx, SendRequest{Storage: StorageSD, Path: "/PageZero/a.prg", Data: []byte{1, 2}}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Error("cancel was slow")
	}
}

func TestSendRejectsBadInput(t *testing.T) {
	_, p := newFake(t)
	c := New(p, fastCfg())
	ctx := context.Background()
	if err := c.Send(ctx, SendRequest{Storage: StorageSD, Path: "../x.prg", Data: []byte{1}}, nil); !errors.Is(err, ErrBadPath) {
		t.Errorf("path: %v", err)
	}
	if err := c.Send(ctx, SendRequest{Storage: StorageSD, Path: "/a.prg"}, nil); !errors.Is(err, ErrTooLarge) {
		t.Errorf("empty: %v", err)
	}
	if err := c.Send(ctx, SendRequest{Storage: 7, Path: "/a.prg", Data: []byte{1}}, nil); !errors.Is(err, ErrNoStorage) {
		t.Errorf("storage: %v", err)
	}
}

func TestStaleBytesAreDrained(t *testing.T) {
	f, p := newFake(t)
	// A late token from the cartridge (a SID header token) before the command.
	go f.send(0x9B81)
	time.Sleep(20 * time.Millisecond)
	if _, err := New(p, fastCfg()).Version(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestChecksum(t *testing.T) {
	if got := Checksum(bytes.Repeat([]byte{0xff}, 300)); got != uint16(0xff*300&0xffff) {
		t.Errorf("sum = %#x", got)
	}
}

func TestRemotePath(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"/home/u/proj/build/Game.prg", "/PageZero/Game~c6a.prg"},
		{`C:\Users\x\my game (v2).prg`, "/PageZero/my_game__v2_~bcf.prg"},
		{"żółw.prg", "/PageZero/zolw~4fb.prg"},
		{"..", ""},
		{"/x/.hidden.prg", "/PageZero/hidden.prg"},
		{"a/b/ünï.prg", "/PageZero/uni~68b.prg"},
	} {
		got, err := RemotePath(c.in)
		if c.want == "" {
			if err == nil {
				t.Errorf("%q: want an error, got %q", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%q = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	long, err := RemotePath(strings.Repeat("a", 200) + ".prg")
	if err != nil || len(long) > len(Folder)+1+64 || !strings.HasSuffix(long, ".prg") {
		t.Errorf("long = %q, %v", long, err)
	}
}

func TestValidatePath(t *testing.T) {
	for _, p := range []string{"", "a.prg", "/", "/a//b", "/a/../b", "/a/./b", "/a\\b", "/a\x00b", "/é", "/" + strings.Repeat("a", MaxPath)} {
		if ValidateRemotePath(p) == nil {
			t.Errorf("%q accepted", p)
		}
	}
	if err := ValidateRemotePath("/PageZero/a-b_c.prg"); err != nil {
		t.Error(err)
	}
}

func TestValidPortName(t *testing.T) {
	ok := map[string][]string{
		"windows": {"COM3", "com12", `\\.\COM10`, "COM256"},
		"darwin":  {"/dev/cu.usbmodem1101"},
		"linux":   {"/dev/ttyACM0"},
	}
	bad := map[string][]string{
		"windows": {"", "COM", "COM0", "COM257", "COM1x", "C:\\x", "/dev/ttyACM0", "COM3 ", "LPT1"},
		"darwin":  {"", "/dev/", "usbmodem", "/etc/passwd", "/dev/../etc/x", "/dev/tty\n"},
		"linux":   {"COM3", "/tmp/x"},
	}
	for os, l := range ok {
		for _, n := range l {
			if !ValidPortName(os, n) {
				t.Errorf("%s %q rejected", os, n)
			}
		}
	}
	for os, l := range bad {
		for _, n := range l {
			if ValidPortName(os, n) {
				t.Errorf("%s %q accepted", os, n)
			}
		}
	}
}

func TestParseVersionDefensive(t *testing.T) {
	var info Info
	parseVersion("\x00\x01 garbage FW:\nBoot:\n", &info)
	if info.Version != "" || info.BootInProgress {
		t.Errorf("%+v", info)
	}
	if got := cleanText("a\x00b\x1b[31mc\r\n"); got != "ab[31mc" {
		t.Errorf("clean = %q", got)
	}
}

func TestRemotePathKeepsProgramsApart(t *testing.T) {
	seen := map[string]string{}
	for _, in := range []string{
		// R65C-R4: replaced characters, case (the card folds it) and
		// diacritics never share a path.
		"my game.prg", "my_game.prg", "a+b.prg", "a_b.prg", "Game.prg", "game.prg", "GAME.prg",
		"zolw.prg", "żółw.prg",
		strings.Repeat("a", 70) + "1.prg", strings.Repeat("a", 70) + "2.prg",
		"日本.prg", "中文.prg", "x日.prg", "x中.prg",
	} {
		got, err := RemotePath(in)
		if err != nil || len(got) > len(Folder)+1+64 || !strings.HasSuffix(got, ".prg") {
			t.Fatalf("%q = %q, %v", in, got, err)
		}
		key := strings.ToLower(got) // the card's file system folds the case
		if prev, ok := seen[key]; ok {
			t.Errorf("%q and %q both give %q", prev, in, got)
		}
		seen[key] = in
	}
}
