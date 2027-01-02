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
	log      []string
	frame    int
	mem      map[uint16]byte
	regs     Regs
	driveErr error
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

func (f *fake) Write(_ context.Context, a uint16, b []byte) error {
	if f.mem == nil {
		f.mem = map[uint16]byte{}
	}
	for i, v := range b {
		f.mem[a+uint16(i)] = v
	}
	return nil
}

func (f *fake) Regs(context.Context) (Regs, error) { return f.regs, nil }

func (f *fake) SetJoy(_ context.Context, p int, s byte) error {
	f.log = append(f.log, fmt.Sprintf("joy%d=%s", p, JoyString(s)))
	return nil
}

func (f *fake) SetDrive8(_ context.Context, off bool) error {
	f.log = append(f.log, fmt.Sprintf("drive8 off=%v", off))
	return f.driveErr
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
		"type \"GO\\r\"|joy1=|joy2=left+fire|frame 6"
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
	f := &fake{mem: map[uint16]byte{0x400: 7, 0x401: 8, 0xd020: 2, 0xdd00: 3, 0xd018: 0x14}, regs: Regs{A: 5, PC: 0x0900}}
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
		if i < n {
			out[i] = byte(c-'a') + 1
		}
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

type labelSet map[string]int

func (l labelSet) Addr(n string) (int, bool) { v, ok := l[n]; return v, ok }
func (l labelSet) Names() []string {
	var out []string
	for k := range l {
		out = append(out, k)
	}
	return out
}

func TestCompareAssertions(t *testing.T) {
	src := `
[[poke]]
frame = 0
mem = "rendered_frames"
bytes = [150, 1]

[[assert]]
frame = 1
mem = "rendered_frames"
size = 2
eq = 406

[[assert]]
frame = 1
mem = "rendered_frames"
size = 2
ge = 400

[[assert]]
frame = 1
mem = "rendered_frames"
size = 2
le = 405

[[assert]]
frame = 1
mem = "rendered_frames"
size = 2
between = [400, 410]

[[assert]]
frame = 1
mem = "rendered_frames"
ne = 150

[[assert]]
frame = 1
mem = "rendered_frames"
ne = 406
size = 2

[[assert]]
frame = 1
mem = "$c000"
eq = "$96 $01"

[[assert]]
frame = 1
reg = "A"
ge = 3
`
	tst, err := Parse([]byte(strings.ReplaceAll(src, "eq = 406", "eq = \"406\"")))
	if err != nil {
		t.Fatal(err)
	}
	if !tst.HasLabels() {
		t.Error("HasLabels")
	}
	if _, err := Run(context.Background(), Env{}, nil, tst, 0); err == nil || !strings.Contains(err.Error(), "not resolved") {
		t.Errorf("run unresolved: %v", err)
	}
	if err := tst.Resolve(labelSet{"rendered_frames": 0xC000}); err != nil {
		t.Fatal(err)
	}
	f := &fake{regs: Regs{A: 5}}
	r := Play(context.Background(), f, tst, 0)
	if r.Err != nil || r.Asserts != 8 {
		t.Fatalf("%+v", r)
	}
	var what []string
	for _, fl := range r.Failures {
		what = append(what, fl.What+" got "+fl.Got+" want "+fl.Want)
	}
	// le 405 fails (406), ne 150 passes (150 low byte ... is equal: fails)
	want := []string{
		"mem rendered_frames ($c000) (2 bytes) got 406 ($0196) want le 405 ($0195)",
		"mem rendered_frames ($c000) got 150 ($96) want ne 150 ($96)",
		"mem rendered_frames ($c000) (2 bytes) got 406 ($0196) want ne 406 ($0196)",
	}
	if strings.Join(what, "\n") != strings.Join(want, "\n") {
		t.Fatalf("failures:\n%s\nwant:\n%s", strings.Join(what, "\n"), strings.Join(want, "\n"))
	}
}

func TestCompareErrors(t *testing.T) {
	for name, c := range map[string]struct{ src, want string }{
		"two comparisons": {"[[assert]]\nframe = 1\nmem = \"$10\"\nge = 1\nle = 5\n", "line 5, le): only one comparison"},
		"eq and ge":       {"[[assert]]\nframe = 1\nmem = \"$10\"\neq = \"1\"\nge = 1\n", "(line 5, ge)"},
		"none":            {"[[assert]]\nframe = 1\nmem = \"$10\"\nsize = 2\n", "needs one comparison"},
		"bad size":        {"[[assert]]\nframe = 1\nmem = \"$10\"\nsize = 3\nge = 1\n", "(line 4, size): 3 is not 1, 2 or 4"},
		"too big":         {"[[assert]]\nframe = 1\nmem = \"$10\"\nge = 256\n", "(line 4, ge): value 256 is out of range 0..255"},
		"negative":        {"[[assert]]\nframe = 1\nmem = \"$10\"\nsize = 2\nle = -1\n", "(line 5, le)"},
		"between len":     {"[[assert]]\nframe = 1\nmem = \"$10\"\nbetween = [1]\n", "(line 4, between): needs two"},
		"between order":   {"[[assert]]\nframe = 1\nmem = \"$10\"\nbetween = [9, 1]\n", "above high"},
		"size on reg":     {"[[assert]]\nframe = 1\nreg = \"A\"\nsize = 2\neq = \"1\"\n", "(line 4, size): is only for mem"},
		"ge on screen":    {"[[assert]]\nframe = 1\nscreen = \"x\"\nge = 1\n", "(line 4, ge): a comparison is only"},
		"word eq list":    {"[[assert]]\nframe = 1\nmem = \"$10\"\nsize = 2\neq = \"1 2\"\n", "(line 5, eq)"},
		"past end":        {"[[assert]]\nframe = 1\nmem = \"$ffff\"\nsize = 2\nge = 1\n", "(line 3, mem)"},
		"bad mem":         {"[[assert]]\nframe = 1\nmem = \"$zz\"\nge = 1\n", "(line 3, mem)"},
		"poke empty":      {"[[poke]]\nframe = 1\nmem = \"$10\"\nbytes = []\n", "poke 1 (line 4, bytes)"},
		"poke range":      {"[[poke]]\nframe = 1\nmem = \"$10\"\nbytes = [1, 256]\n", "out of range 0..255"},
		"poke past end":   {"[[poke]]\nframe = 1\nmem = \"$ffff\"\nbytes = [1, 2]\n", "past $FFFF"},
		"poke no mem":     {"[[poke]]\nframe = 1\nbytes = [1]\n", "poke 1"},
		"poke order":      {"[[poke]]\nframe = 3\nmem = \"$10\"\nbytes = [1]\n[[poke]]\nframe = 2\nmem = \"$10\"\nbytes = [1]\n", "poke 2 (line 6, frame)"},
	} {
		_, err := Parse([]byte(c.src))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want %q)", name, err, c.want)
		}
	}
	for _, ok := range []string{
		"[[assert]]\nframe = 1\nmem = \"$10\"\nge = 255\n",
		"[[assert]]\nframe = 1\nmem = \"label\"\nsize = 4\nge = 4294967295\n",
		"[[assert]]\nframe = 1\nmem = \"$10\"\nsize = 2\neq = \"$1234\"\n",
		"[[assert]]\nframe = 1\nreg = \"PC\"\nbetween = [2048, 4096]\n",
		"[[poke]]\nframe = 0\nmem = \"$d020\"\nbytes = [1]\n",
	} {
		if _, err := Parse([]byte(ok)); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}

func TestResolveErrors(t *testing.T) {
	src := "[[assert]]\nframe = 1\nmem = \"rendered_frame\"\nge = 1\n"
	tst, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	err = tst.Resolve(labelSet{"rendered_frames": 0xC000, "score": 0xC010})
	if err == nil || !strings.Contains(err.Error(), `assert 1 (line 3, mem): unknown label "rendered_frame" (closest: "rendered_frames")`) {
		t.Errorf("unknown: %v", err)
	}
	if err := tst.Resolve(nil); err == nil || !strings.Contains(err.Error(), "no labels") {
		t.Errorf("nil: %v", err)
	}
	if err := tst.Resolve(labelSet{"zzz": 1}); err == nil || strings.Contains(err.Error(), "closest") {
		t.Errorf("no hint wanted: %v", err)
	}
	tst, _ = Parse([]byte("[[poke]]\nframe = 0\nmem = \"edge\"\nbytes = [1, 2]\n"))
	if err := tst.Resolve(labelSet{"edge": 0xFFFF}); err == nil || !strings.Contains(err.Error(), "poke 1 (line 3, mem)") {
		t.Errorf("past end: %v", err)
	}
}

func TestPokeOrderAndRoundTrip(t *testing.T) {
	tst, err := Parse([]byte("[[poke]]\nframe = 2\nmem = \"$0400\"\nbytes = [1, 2]\n\n[[assert]]\nframe = 2\nmem = \"$0400\"\neq = \"1 2\"\n[[assert]]\nframe = 2\nmem = \"$0400\"\nsize = 2\nbetween = [0, 600]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Play(context.Background(), &fake{}, tst, 0); !r.OK() || r.Asserts != 2 {
		t.Fatalf("%+v", r)
	}
	b, err := tst.Write()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(b)
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	c, _ := again.Write()
	if string(b) != string(c) || len(again.Pokes) != 1 || again.Asserts[1].Between[1] != 600 {
		t.Fatalf("round trip:\n%s\n%s", b, c)
	}
}

// The screen assertion follows the screen: VIC bank 1 (CIA 2 bits 0-1 = %10)
// and screen offset 4 of $D018 is $4000 + $1000 = $5000.
func TestScreenAssertFollowsVIC(t *testing.T) {
	f := &fake{mem: map[uint16]byte{0xdd00: 2, 0xd018: 0x40}}
	for i, c := range "moved" {
		f.mem[0x5000+uint16(i)] = byte(c-'a') + 1
	}
	tst := &Test{Asserts: []Assert{{Screen: "moved"}, {Screen: "nothing"}}}
	r := Play(context.Background(), f, tst, 0)
	if r.Err != nil || len(r.Failures) != 1 || r.Failures[0].Want != `"nothing"` {
		t.Fatalf("%+v", r)
	}
}

func TestReadStep(t *testing.T) {
	tst, err := Parse([]byte("[[poke]]\nframe = 1\nmem = \"$0345\"\nbytes = [0x34, 0x12]\n[[read]]\nframe = 1\nmem = \"$0345\"\nlength = 2\n[[read]]\nframe = 1\nmem = \"lbl\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := tst.Resolve(labelSet{"lbl": 0x345}); err != nil {
		t.Fatal(err)
	}
	r := Play(context.Background(), &fake{}, tst, 0)
	if r.Err != nil || len(r.Reads) != 2 || r.Reads[0].Hex != "$34 $12" || r.Reads[0].Word != 0x1234 || r.Reads[1].Hex != "$34" || r.Reads[1].Word != -1 || r.Reads[1].Addr != 0x345 {
		t.Fatalf("%+v", r)
	}
	for _, bad := range []string{"[[read]]\nframe = 1\nmem = \"$ffff\"\nlength = 2\n", "[[read]]\nframe = 1\nlength = 2\n", "[[read]]\nframe = 1\nmem = \"$10\"\nlength = 99999\n"} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	b, err := tst.Write()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := Parse(b); err != nil || len(again.Reads) != 2 {
		t.Fatalf("%v\n%s", err, b)
	}
}

// bankFake has an I/O bank apart from the CPU view: with I/O off ($01 =
// $34) the CPU reads RAM at $DD00 and $D018, the VIC registers stay in io.
type bankFake struct {
	fake
	io, ram map[uint16]byte
}

func (b *bankFake) ReadBank(_ context.Context, bank string, a uint16, n int) ([]byte, error) {
	src := b.ram
	if bank == "io" {
		src = b.io
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = src[a+uint16(i)]
	}
	return out, nil
}

func TestScreenAssertWithIOOff(t *testing.T) {
	b := &bankFake{
		fake: fake{mem: map[uint16]byte{0xdd00: 3, 0xd018: 0x10}}, // the CPU view: RAM, wrong
		io:   map[uint16]byte{0xdd00: 2, 0xd018: 0x40},
		ram:  map[uint16]byte{},
	}
	for i, c := range "moved" {
		b.ram[0x5000+uint16(i)] = byte(c-'a') + 1
	}
	tst := &Test{Asserts: []Assert{{Screen: "moved"}}}
	r := Play(context.Background(), b, tst, 0)
	if r.Err != nil || len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestTypeText(t *testing.T) {
	for in, want := range map[string]string{"s": "S", "S": "S", "a b\n1": "A B\r1", "+": "+"} {
		if got := TypeText(in); got != want {
			t.Errorf("TypeText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSize4CheckNumbers(t *testing.T) {
	tst, err := Parse([]byte("frames = 2\n[[assert]]\nframe = 1\nmem = \"$10\"\nsize = 4\nge = 4000000000\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tst.Asserts) != 1 {
		t.Fatal(tst.Asserts)
	}
}

func TestJoyBytes(t *testing.T) {
	got := joyBytes([]byte{0xE5, 0xAD, 0xCB, 0x03}, [3]byte{0, 0, Left})
	want := []byte{0xE5&^0x1F | ^byte(Left)&0x1F, 0xAD&^0x1F | 0x1F, 0xDF | 0x1F, 0x1F}
	if string(got) != string(want) {
		t.Fatalf("% x, want % x", got, want)
	}
}

const driveSample = `name = "cut"
frames = 10

[[input]]
frame = 3
drive8 = "off"

[[input]]
frame = 6
drive8 = "on"
`

func TestDrive8Step(t *testing.T) {
	tst, err := Parse([]byte(driveSample))
	if err != nil {
		t.Fatal(err)
	}
	out, err := tst.Write()
	if err != nil || !strings.Contains(string(out), `drive8 = "off"`) {
		t.Fatalf("round trip: %v\n%s", err, out)
	}
	f := &fake{}
	if r := Play(context.Background(), f, tst, 0); r.Err != nil {
		t.Fatal(r.Err)
	}
	var got []string
	for _, l := range f.log {
		if strings.HasPrefix(l, "drive8") {
			got = append(got, l)
		}
	}
	if strings.Join(got, ";") != "drive8 off=true;drive8 off=false" {
		t.Fatalf("log %v", f.log)
	}
	// the emulator refuses: the replay ends with the frame and the reason
	f = &fake{driveErr: fmt.Errorf("drive 8 is already off")}
	r := Play(context.Background(), f, tst, 0)
	if r.Err == nil || !strings.Contains(r.Err.Error(), "frame 3: drive8 off: drive 8 is already off") {
		t.Fatalf("err %v", r.Err)
	}
}

func TestDrive8StepInvalid(t *testing.T) {
	for _, in := range []string{
		"drive8 = \"maybe\"",
		"drive8 = \"off\"\njoy1 = \"fire\"",
	} {
		src := "name = \"x\"\nframes = 5\n\n[[input]]\nframe = 1\n" + in + "\n"
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", in)
		}
	}
}

func TestManyFailuresCounted(t *testing.T) {
	tst := &Test{}
	n := MaxFailures + 10
	for i := 0; i < n; i++ {
		tst.Asserts = append(tst.Asserts, Assert{Frame: 0, Mem: "$d020", Eq: "9"})
	}
	r := Play(context.Background(), &fake{mem: map[uint16]byte{0xd020: 2}}, tst, 0)
	if r.Err != nil || r.Failed != n || len(r.Failures) != MaxFailures || !r.Truncated() || r.OK() {
		t.Fatalf("failed %d listed %d: %+v", r.Failed, len(r.Failures), r.Err)
	}
}
