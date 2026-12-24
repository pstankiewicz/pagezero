package gametest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

const sample = `name = "walk"
frames = 30

[[input]]
frame = 2
joy2 = "left+fire"

[[input]]
frame = 5
type = "go\r"

[[input]]
frame = 9
joy2 = "none"

[[assert]]
frame = 10
mem = "$0400"
eq = "$01 02"

[[assert]]
frame = 30
screen = "Game Over"
`

func TestParseCRLFAndRoundTrip(t *testing.T) {
	a, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Parse([]byte(strings.ReplaceAll(sample, "\n", "\r\n")))
	if err != nil {
		t.Fatalf("CRLF: %v", err)
	}
	ta, _ := a.Write()
	tb, _ := b.Write()
	if string(ta) != string(tb) {
		t.Fatalf("CRLF and LF differ:\n%s\n%s", ta, tb)
	}
	if strings.Contains(string(ta), "\r\n") {
		t.Error("Write must emit LF")
	}
	again, err := Parse(ta)
	if err != nil {
		t.Fatal(err)
	}
	tc, _ := again.Write()
	if string(tc) != string(ta) {
		t.Fatalf("not stable:\n%s\n%s", ta, tc)
	}
	if len(a.Inputs) != 3 || len(a.Asserts) != 2 || a.LastFrame() != 30 {
		t.Fatalf("parsed %+v", a)
	}
}

func TestParseErrors(t *testing.T) {
	for name, src := range map[string]string{
		"unknown key":    "bogus = 1\n",
		"out of order":   "[[input]]\nframe = 5\njoy2 = \"up\"\n[[input]]\nframe = 2\njoy2 = \"up\"\n",
		"two kinds":      "[[input]]\nframe = 1\njoy1 = \"up\"\ntype = \"a\"\n",
		"bad direction":  "[[input]]\nframe = 1\njoy1 = \"sideways\"\n",
		"assert none":    "[[assert]]\nframe = 1\n",
		"bad register":   "[[assert]]\nframe = 1\nreg = \"Q\"\neq = \"1\"\n",
		"mem without eq": "[[assert]]\nframe = 1\nmem = \"$10\"\n",
		"mem past end":   "[[assert]]\nframe = 1\nmem = \"$ffff\"\neq = \"1 2 3\"\n",
		"beyond limit":   "max_frames = 10\nframes = 11\n",
		"bad entry":      "entry = \"$12345\"\n",
	} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := Parse([]byte("[[assert]]\nframe = 1\nmem = \"$ffff\"\neq = \"1\"\n")); err != nil {
		t.Errorf("last byte of memory: %v", err)
	}
	if _, err := Parse([]byte("[[assert]]\nframe = 1\nmem = \"$ffff\"\neq = \"1 2\"\n")); err == nil || !strings.Contains(err.Error(), "assert 1") {
		t.Errorf("past $FFFF: %v", err)
	}
	if _, err := Parse(make([]byte, MaxFileSize+1)); err != ErrTooBig {
		t.Errorf("big file: %v", err)
	}
	var sb strings.Builder
	for i := 0; i <= MaxEvents; i++ {
		sb.WriteString("[[input]]\nframe = 0\njoy1 = \"up\"\n")
	}
	if _, err := Parse([]byte(sb.String())); err == nil {
		t.Error("too many events accepted")
	}
}

func TestJoy(t *testing.T) {
	m, err := ParseJoy("Up + FIRE")
	if err != nil || m != Up|Fire {
		t.Fatalf("%v %v", m, err)
	}
	if JoyString(Left|Right|Fire) != "left+right+fire" {
		t.Error(JoyString(Left | Right | Fire))
	}
}

// fake is a Machine that logs what the player does, one line per call.
type fake struct {
	log   []string
	frame int
	mem   map[uint16]byte
	regs  Regs
}

func (f *fake) NextFrame(context.Context) error {
	f.frame++
	f.log = append(f.log, fmt.Sprintf("frame %d", f.frame))
	return nil
}

func (f *fake) Read(_ context.Context, a uint16, n int) ([]byte, error) {
	out := make([]byte, n)
	for i := range out {
		out[i] = f.mem[a+uint16(i)]
	}
	return out, nil
}

func (f *fake) Regs(context.Context) (Regs, error) { return f.regs, nil }

func (f *fake) SetJoy(_ context.Context, p int, s byte) error {
	f.log = append(f.log, fmt.Sprintf("joy%d=%s", p, JoyString(s)))
	return nil
}

func (f *fake) Type(_ context.Context, s string) error {
	f.log = append(f.log, fmt.Sprintf("type %q", s))
	return nil
}

func TestPlayOrder(t *testing.T) {
	tst, _ := Parse([]byte(sample))
	tst.Asserts, tst.Inputs = nil, tst.Inputs[:2]
	tst.Frames = 6
	f := &fake{}
	r := Play(context.Background(), f, tst, 0)
	if !r.OK() || r.Frames != 6 {
		t.Fatalf("%+v", r)
	}
	got := strings.Join(f.log, "|")
	want := "joy1=|joy2=|frame 1|joy1=|joy2=|frame 2|" + // frames 0 and 1
		"joy1=|joy2=left+fire|frame 3|joy1=|joy2=left+fire|frame 4|joy1=|joy2=left+fire|frame 5|" +
		"type \"go\\r\"|joy1=|joy2=left+fire|frame 6"
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

func TestPlayLimit(t *testing.T) {
	tst, _ := Parse([]byte(sample))
	if r := Play(context.Background(), &fake{}, tst, 10); r.Err == nil {
		t.Error("limit not enforced")
	}
}

func TestAssertions(t *testing.T) {
	scr := make([]byte, 1000)
	for i, c := range "game over" {
		scr[i] = byte(c-'a') + 1
		if c == ' ' {
			scr[i] = 32
		}
	}
	f := &fake{mem: map[uint16]byte{0x400: 7, 0x401: 8, 0xd020: 2}, regs: Regs{A: 5, PC: 0x0900}}
	for i, b := range scr {
		if b != 0 {
			f.mem[0x400+uint16(i)] = b
		}
	}
	f.mem[0x400+0x0] = 7 // 'g'
	tst := &Test{Asserts: []Assert{
		{Frame: 0, Mem: "$d020", Eq: "2"},
		{Frame: 0, Mem: "$d020", Eq: "3"},
		{Frame: 0, Screen: "GAME OVER"},
		{Frame: 0, Screen: "you win"},
		{Frame: 0, Reg: "A", Eq: "5"},
		{Frame: 0, Reg: "a", Eq: "6"},
		{Frame: 0, PC: "$0900-$09ff"},
		{Frame: 0, PC: "$0a00"},
	}}
	r := Play(context.Background(), f, tst, 0)
	if r.Err != nil || r.Asserts != 8 {
		t.Fatalf("%+v", r)
	}
	var what []string
	for _, fl := range r.Failures {
		what = append(what, fl.What+" "+fl.Got+" "+fl.Want)
	}
	want := []string{"mem $d020 $02 $03", "screen text not on screen \"you win\"", "A $05 $06", "PC $0900 $0a00"}
	if strings.Join(what, "|") != strings.Join(want, "|") {
		t.Fatalf("failures:\n%q\nwant\n%q", what, want)
	}
}

func TestEntry(t *testing.T) {
	prg := []byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0}
	if a, err := Entry(prg); err != nil || a != 2061 {
		t.Fatalf("%d %v", a, err)
	}
	if _, err := Entry([]byte{0x00, 0xc0, 1, 2, 3, 4, 5, 6, 7}); err == nil {
		t.Error("no stub accepted")
	}
}

// pinFake is a Sampler with scripted pins and keyboard buffer.
type pinFake struct {
	fake
	pins   [][2]byte
	queue  [][]byte
	screen string
}

func (p *pinFake) Pins(context.Context) (byte, byte, error) {
	i := min(p.frame, len(p.pins)-1)
	return p.pins[i][0], p.pins[i][1], nil
}

func (p *pinFake) Read(_ context.Context, a uint16, n int) ([]byte, error) {
	if a == kbdCount {
		out := make([]byte, n)
		q := p.queue[min(p.frame, len(p.queue)-1)]
		out[0] = byte(len(q))
		copy(out[kbdQueue-kbdCount:], q)
		return out, nil
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = 32
	}
	for i, c := range p.screen {
		out[i] = byte(c-'a') + 1
	}
	return out, nil
}

func TestRecordThenReplayEvents(t *testing.T) {
	p := &pinFake{
		pins:   [][2]byte{{0, 0}, {0, 0}, {0, Left | Fire}, {0, Left | Fire}, {Up, 0}, {0, 0}},
		queue:  [][]byte{nil, nil, nil, {'h'}, {'h', 'i'}, nil},
		screen: "score",
	}
	stop := make(chan struct{})
	// stop after frame 5
	n := 0
	rec, err := recordUntil(p, stop, &n, 5)
	if err != nil {
		t.Fatal(err)
	}
	b, err := rec.Write()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`joy2 = "left+fire"`, `joy1 = "up"`, `type = "h"`, `type = "i"`, `screen = "score"`}
	for _, w := range want {
		if !strings.Contains(string(b), w) {
			t.Errorf("missing %s in\n%s", w, b)
		}
	}
	if rec.Frames != 5 {
		t.Errorf("frames %d", rec.Frames)
	}
	// the recording replays on a fresh fake: the same events in the same order
	f := &fake{}
	r := Play(context.Background(), f, rec, 0)
	if r.Err != nil || r.Frames != 5 {
		t.Fatalf("%+v", r)
	}
}

// recordUntil records until the fake reaches frame limit.
func recordUntil(p *pinFake, stop chan struct{}, _ *int, limit int) (*Test, error) {
	return Record(context.Background(), &stopAt{p, stop, limit}, RecordOptions{Stop: stop})
}

type stopAt struct {
	*pinFake
	stop  chan struct{}
	limit int
}

func (s *stopAt) NextFrame(ctx context.Context) error {
	err := s.pinFake.NextFrame(ctx)
	if s.frame >= s.limit {
		close(s.stop)
	}
	return err
}

func TestAddAssertion(t *testing.T) {
	f := &fake{mem: map[uint16]byte{0x10: 3, 0x11: 4}}
	tst := &Test{}
	if err := AddAssertion(context.Background(), f, tst, 7, 0x10, 2); err != nil {
		t.Fatal(err)
	}
	if a := tst.Asserts[0]; a.Frame != 7 || a.Mem != "$0010" || a.Eq != "$03 $04" {
		t.Fatalf("%+v", a)
	}
}

// A paced recording takes at least FrameTime a frame, and a stop ends the
// wait for the next frame at once.
func TestRecordPaced(t *testing.T) {
	p := &pinFake{pins: make([][2]byte, 30), queue: make([][]byte, 30), screen: "score"}
	stop := make(chan struct{})
	start := time.Now()
	rec, err := Record(context.Background(), &stopAt{p, stop, 20}, RecordOptions{Stop: stop, FrameTime: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 190*time.Millisecond {
		t.Errorf("20 frames of 10 ms took %v", d)
	}
	if rec.Frames != 20 {
		t.Errorf("frames %d", rec.Frames)
	}
	// a stop while waiting for a long frame
	p = &pinFake{pins: make([][2]byte, 30), queue: make([][]byte, 30)}
	stop = make(chan struct{})
	start = time.Now()
	if _, err := Record(context.Background(), &stopAt{p, stop, 1}, RecordOptions{Stop: stop, FrameTime: time.Hour}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("the stop waited %v", d)
	}
	if PALFrame < 19940*time.Microsecond || PALFrame > 19960*time.Microsecond || NTSCFrame < 16700*time.Microsecond || NTSCFrame > 16730*time.Microsecond {
		t.Errorf("frame times %v %v", PALFrame, NTSCFrame)
	}
}

func TestStartOf(t *testing.T) {
	sys := []byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0}
	pure := []byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x99, '"', 'A', '"', 0, 0, 0}
	mc := []byte{0x00, 0xC0, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA, 0xEA}
	cases := []struct {
		name    string
		prg     []byte
		entry   string
		basic   bool
		addr    uint16
		wantErr bool
	}{
		{"sys line", sys, "", false, 2061, false},
		{"pure basic", pure, "", true, 0, false},
		{"explicit basic", sys, "basic", true, 0, false},
		{"explicit basic upper", mc, "BASIC", true, 0, false},
		{"explicit address", pure, "$a480", false, 0xA480, false},
		{"machine code no sys", mc, "", false, 0, true},
		{"bad entry", sys, "zzz", false, 0, true},
	}
	for _, c := range cases {
		basic, addr, err := startOf(c.prg, c.entry)
		if (err != nil) != c.wantErr || basic != c.basic || addr != c.addr {
			t.Errorf("%s: basic %v addr %#x err %v", c.name, basic, addr, err)
		}
	}
	if _, err := Parse([]byte("entry = \"basic\"\n[[assert]]\nframe = 1\nscreen = \"x\"\n")); err != nil {
		t.Fatalf("entry basic: %v", err)
	}
}
