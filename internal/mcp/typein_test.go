package mcp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/lang/basic"
	"pagezero/internal/vice/binmon"
)

// basicImage builds the stored form of lines at base: link, number, body, 0
// and the closing 0 link.
func basicImage(base int, lines ...basicLine) []byte {
	var out []byte
	for _, l := range lines {
		next := base + len(out) + 4 + len(l.Body) + 1
		out = append(out, byte(next), byte(next>>8), byte(l.Num), byte(l.Num>>8))
		out = append(out, l.Body...)
		out = append(out, 0)
	}
	return append(out, 0, 0)
}

func TestParseBasicLines(t *testing.T) {
	img := basicImage(0x0801, basicLine{10, []byte{0x99, 0x22, 0x41, 0x22}}, basicLine{20, []byte{0x80}}, basicLine{63999, nil})
	got, err := parseBasicLines(img, 0x0801, 100)
	if err != nil || len(got) != 3 || got[0].Num != 10 || string(got[0].Body) != "\x99\"A\"" || got[2].Num != 63999 || len(got[2].Body) != 0 {
		t.Fatalf("%v %+v", err, got)
	}
	if got, err := parseBasicLines([]byte{0, 0}, 0x0801, 10); err != nil || len(got) != 0 {
		t.Fatalf("empty %v %v", got, err)
	}
	bad := map[string][]byte{
		"no end":        img[:len(img)-2],
		"empty":         nil,
		"cut":           img[:6],
		"link back":     {0x01, 0x08, 10, 0, 0x80, 0, 0, 0},
		"link self":     {0x05, 0x08, 10, 0, 0x80, 0, 0, 0},
		"link outside":  {0xFF, 0xFF, 10, 0, 0x80, 0, 0, 0},
		"zero mismatch": {0x08, 0x08, 10, 0, 0x80, 0x80, 0x80, 0, 0, 0},
		"zero in body":  {0x0A, 0x08, 10, 0, 0x80, 0, 0x80, 0, 0, 0},
		"order":         append(basicImage(0x0801, basicLine{20, []byte{0x80}})[:7], 0x0c, 0x08, 10, 0, 0x80, 0, 0, 0),
	}
	for name, b := range bad {
		if _, err := parseBasicLines(b, 0x0801, 100); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := parseBasicLines(img, 0x0801, 2); err == nil || !strings.Contains(err.Error(), "more than 2") {
		t.Errorf("max: %v", err)
	}
}

func TestParseTypeText(t *testing.T) {
	got, dup, err := parseTypeText("10 print \"a\"\r\n\n  20 goto 10\n30 end\nVariables:\nfoo = ab\n", 10)
	if len(dup) != 0 || err != nil || len(got) != 3 || got[1].Num != 20 || got[1].Text != "20 goto 10" || got[0].Text != "10 print \"a\"" {
		t.Fatalf("%v %+v", err, got)
	}
	for _, bad := range []string{"print 1", "64000 end", "1234567 end", "10 a\nb"} {
		if _, _, err := parseTypeText(bad, 10); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, _, err := parseTypeText("1 a\n2 b\n3 c", 2); err == nil {
		t.Error("max lines")
	}
}

func TestParseLineSet(t *testing.T) {
	s, err := parseLineSet("10, 20-30,100-")
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range map[int]bool{10: true, 11: false, 20: true, 30: true, 31: false, 99: false, 100: true, 63999: true} {
		if s.has(n) != want {
			t.Errorf("has(%d) = %v", n, !want)
		}
	}
	for _, bad := range []string{"", ",", "a", "5-2", "10-x", "70000", "-5"} {
		if _, err := parseLineSet(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestCompareTypeIn(t *testing.T) {
	want := []basicLine{{10, []byte{1, 2}}, {20, []byte{3}}, {30, []byte{4}}, {40, []byte{5}}}
	got := []basicLine{{10, []byte{1, 2}}, {20, []byte{9}}, {40, []byte{5}}, {50, []byte{7}}}
	r := compareTypeIn([]int{10, 20, 30, 40}, want, got)
	if r.Matched != 2 || r.NMismatch != 1 || len(r.Mismatches) != 1 || r.Mismatches[0].Line != 20 ||
		r.Mismatches[0].Expected != "03" || r.Mismatches[0].Got != "09" ||
		len(r.Missing) != 1 || r.Missing[0] != 30 || len(r.Extra) != 1 || r.Extra[0] != 50 {
		t.Fatalf("%+v", r)
	}
	long := make([]byte, 300)
	r = compareTypeIn([]int{10}, []basicLine{{10, long}}, []basicLine{{10, nil}})
	if !r.Mismatches[0].Truncated || len(r.Mismatches[0].Expected) != 2*typeInHexBytes {
		t.Fatalf("cap %+v", r.Mismatches[0])
	}
	var many []basicLine
	var nums []int
	for i := 1; i <= 300; i++ {
		many = append(many, basicLine{i, []byte{1}})
		nums = append(nums, i)
	}
	r = compareTypeIn(nums, many, nil)
	if len(r.Missing) != 300 || len(capInts(r.Missing)) != typeInMaxRows {
		t.Fatalf("missing cap")
	}
}

func TestParseTypeTextBOMAndDuplicates(t *testing.T) {
	got, dup, err := parseTypeText("\xEF\xBB\xBF10 a\r\n20 b\r\n10 c\r\n10 d\r\n", 10)
	if err != nil || len(got) != 2 || got[0].Num != 10 || got[0].Text != "10 d" || len(dup) != 1 || dup[0] != 10 {
		t.Fatalf("%v %+v %v", err, got, dup)
	}
}

func TestBodyKeys(t *testing.T) {
	// every PETSCII code in a string is typed as itself, except the ones that
	// cannot be typed
	for c := 1; c < 256; c++ {
		body := []byte{0x99, '"', byte(c), '"'}
		k, why := bodyKeys(body)
		switch c {
		case 0x0d, 0x8d, 0x14:
			if why == "" {
				t.Errorf("code %02x: typeable", c)
			}
		case '"':
			// closes the string: the byte after it is code
		default:
			if why != "" || !bytes.Equal(k, []byte{'P', 'R', 'I', 'N', 'T', '"', byte(c), '"'}) {
				t.Errorf("code %02x: %q %q", c, k, why)
			}
		}
	}
	// keywords by their text; pi and the pound sign as bytes; REM and DATA raw
	k, why := bodyKeys([]byte{0x8b, 'A', 0xb2, '1', 0xa7, 0x89, '1', '0', ':', 0x8f, ' ', 0x99, 0xc1})
	if why != "" || string(k) != "IFA=1THENGOTO10:REM \x99\xc1" {
		t.Fatalf("%q %q", k, why)
	}
	k, why = bodyKeys([]byte{0x83, '1', ',', 0xc1, ':', 0x99, 0xff, 0x5c})
	if why != "" || string(k) != "DATA1,\xc1:PRINT\xff\\" {
		t.Fatalf("%q %q", k, why)
	}
	if _, why = bodyKeys([]byte{0xcc}); why == "" {
		t.Error("an unknown token is typeable")
	}
}

func TestFileLineBody(t *testing.T) {
	check := func(num int, text string, upper bool, want []byte) {
		t.Helper()
		body, why := fileLineBody(num, text, upper)
		if why != "" || !bytes.Equal(trimLead(body), want) {
			t.Errorf("%s: % x %q, want % x", text, body, why, want)
		}
	}
	// lower case is the unshifted letter, a capital the shifted one
	check(10, `10 print "Hello"`, false, []byte{0x99, 0x20, '"', 0xc8, 0x45, 0x4c, 0x4c, 0x4f, '"'})
	// a print listing: capitals are the unshifted letters
	check(10, `10 PRINT "HELLO"`, true, []byte{0x99, 0x20, '"', 0x48, 0x45, 0x4c, 0x4c, 0x4f, '"'})
	// graphics, pound and pi
	check(20, `20 print "{CBM-T}\~{SHIFT-POUND}"`, false, []byte{0x99, 0x20, '"', 0xa3, 0x5c, 0xff, 0xa9, '"'})
	if _, why := fileLineBody(30, `30 print "{nonsense}"`, false); why == "" {
		t.Error("unknown code accepted")
	}
	body, why := fileLineBody(30, `30 print "a{return}b"`, false)
	if why != "" {
		t.Fatal(why)
	}
	if _, why = bodyKeys(body); why == "" {
		t.Error("{return} in a string is typeable")
	}
	if _, why = fileLineBody(40, `40`, false); why == "" {
		t.Error("an empty line accepted")
	}
}

// trimLead drops the space after the line number that a body may start with.
func trimLead(b []byte) []byte { return bytes.TrimLeft(b, " ") }

func TestLowerOutsideCodes(t *testing.T) {
	if !hasLowerOutsideCodes("10 print") || hasLowerOutsideCodes(`10 PRINT "{clr}{CBM-T}"`) {
		t.Error("hasLowerOutsideCodes")
	}
	if got := lowerOutsideCodes(`10 PRINT "{CLR}A"`); got != `10 print "{CLR}a"` {
		t.Errorf("%q", got)
	}
}

// bodyKeys of a tokenized line types the same keys the keywords spell, so the
// keys of the own listing match the build for all of BASIC V2's keywords.
func TestBodyKeysAllKeywords(t *testing.T) {
	for i, k := range basic.Keywords {
		keys, why := bodyKeys([]byte{byte(0x80 + i)})
		if why != "" || strings.ToLower(string(keys)) != k.Text {
			t.Errorf("token %02x: %q %q", 0x80+i, keys, why)
		}
	}
}

// fakeMon is a tiny monitor: memory reads and writes, an answer to anything
// else. ready puts READY. on the screen.
type fakeMon struct {
	conn net.Conn
	mu   sync.Mutex
	mem  [0x10000]byte
}

func newFakeMon(t *testing.T, ready bool) (*fakeMon, *binmon.Client) {
	a, b := net.Pipe()
	m := &fakeMon{conn: a}
	if ready {
		copy(m.mem[0x0400:], []byte{0x12, 0x05, 0x01, 0x04, 0x19, 0x2e})
	}
	go m.serve()
	cl := binmon.NewClient(b)
	t.Cleanup(func() { cl.Close(); a.Close() })
	return m, cl
}

func (m *fakeMon) serve() {
	le := binary.LittleEndian
	for {
		var h [11]byte
		if _, err := io.ReadFull(m.conn, h[:]); err != nil {
			return
		}
		body := make([]byte, le.Uint32(h[2:6]))
		if _, err := io.ReadFull(m.conn, body); err != nil {
			return
		}
		id, cmd := le.Uint32(h[6:10]), binmon.Command(h[10])
		var out []byte
		switch cmd {
		case binmon.CmdMemoryGet:
			start, end := le.Uint16(body[1:]), le.Uint16(body[3:])
			n := int(end) - int(start) + 1
			out = make([]byte, 2+n)
			le.PutUint16(out, uint16(n))
			m.mu.Lock()
			copy(out[2:], m.mem[start:int(end)+1])
			m.mu.Unlock()
		case binmon.CmdMemorySet:
			start, end := le.Uint16(body[1:]), le.Uint16(body[3:])
			m.mu.Lock()
			copy(m.mem[start:int(end)+1], body[8:])
			m.mu.Unlock()
		}
		r := make([]byte, 12+len(out))
		r[0], r[1] = 0x02, binmon.APIVersion
		le.PutUint32(r[2:], uint32(len(out)))
		r[6], r[7] = byte(cmd), binmon.ErrCodeOK
		le.PutUint32(r[8:], id)
		copy(r[12:], out)
		if _, err := m.conn.Write(r); err != nil {
			return
		}
	}
}

type fakeTypeSession struct {
	cl      *binmon.Client
	stopped atomic.Int32
}

func (f *fakeTypeSession) Client() *binmon.Client { return f.cl }
func (f *fakeTypeSession) Stop() error            { f.stopped.Add(1); return nil }

// The emulator the check started is stopped when the screen never shows
// READY. (the timeout), when the emulator ends, and when the check is
// cancelled; a launch that fails starts nothing.
func TestRunTypeInStopsTheEmulator(t *testing.T) {
	launchWith := func(ready bool) (func(context.Context) (typeInSession, error), *fakeTypeSession, *fakeMon) {
		mon, cl := newFakeMon(t, ready)
		sess := &fakeTypeSession{cl: cl}
		return func(context.Context) (typeInSession, error) { return sess, nil }, sess, mon
	}

	launch, sess, _ := launchWith(false)
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	if _, err := runTypeIn(ctx, launch, []byte("NEW\r")); !errors.Is(err, context.DeadlineExceeded) || sess.stopped.Load() != 1 {
		t.Fatalf("timeout: %v stopped %d", err, sess.stopped.Load())
	}

	launch, sess, mon := launchWith(true)
	go func() { time.Sleep(500 * time.Millisecond); mon.conn.Close() }() // VICE ends during the typing
	if _, err := runTypeIn(context.Background(), launch, bytes.Repeat([]byte{'A'}, 5000)); err == nil || sess.stopped.Load() != 1 {
		t.Fatalf("ended: %v stopped %d", err, sess.stopped.Load())
	}

	launch, sess, _ = launchWith(false)
	ctx, cancel2 := context.WithCancel(context.Background())
	go func() { time.Sleep(300 * time.Millisecond); cancel2() }()
	if _, err := runTypeIn(ctx, launch, nil); !errors.Is(err, context.Canceled) || sess.stopped.Load() != 1 {
		t.Fatalf("cancel: %v stopped %d", err, sess.stopped.Load())
	}

	boom := errors.New("boom")
	if _, err := runTypeIn(context.Background(), func(context.Context) (typeInSession, error) { return nil, boom }, nil); !errors.Is(err, boom) {
		t.Fatalf("launch error: %v", err)
	}
}

// The stop tool (an interrupt) ends the context of a check.
func TestCancelOnStop(t *testing.T) {
	s := &Server{}
	ctx, end := s.cancelOnStop(context.Background())
	defer end()
	s.intr.Add(1)
	select {
	case <-ctx.Done():
		if !errors.Is(context.Cause(ctx), errTypeInStopped) {
			t.Fatalf("cause %v", context.Cause(ctx))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not cancelled")
	}
}

// type_in_check is refused while a program runs and for a target that is not
// BASIC, with no emulator started.
func TestTypeInCheckRefusals(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if _, isErr, text := r.tool("type_in_check", nil); !isErr || !strings.Contains(text, "BASIC") {
		t.Fatalf("asm target: %q", text)
	}
	r.ok("run", nil)
	if _, isErr, text := r.tool("type_in_check", nil); !isErr || !strings.Contains(text, "stop first") {
		t.Fatalf("running: %q", text)
	}
}

// A BASIC extension target is refused.
func TestTypeInCheckDialect(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\ndialect = \"simons\"\n",
		"src/a.bas":     "10 print 1\n",
	}})
	r.init()
	if _, isErr, text := r.tool("type_in_check", nil); !isErr || !strings.Contains(text, "plain C64") {
		t.Fatalf("dialect: %q", text)
	}
}
