package vim

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeShell replaces the shell: "up" upper-cases its input, "fail" fails,
// "none" writes nothing, "bin" writes a NUL, "crlf" writes CRLF lines, any
// other command echoes its own text. It records what it was asked.
type fakeShell struct {
	cmds   []string
	inputs []string
}

func (f *fakeShell) run(_ context.Context, cmd, dir string, in []byte, to time.Duration) ([]byte, *ShellFail) {
	f.cmds = append(f.cmds, cmd)
	f.inputs = append(f.inputs, string(in))
	switch cmd {
	case "up":
		return []byte(strings.ToUpper(string(in))), nil
	case "fail":
		return nil, &ShellFail{ID: MsgFilterFailed, S: "boom"}
	case "slow":
		return nil, &ShellFail{ID: MsgFilterTimeout, N: 10}
	case "none":
		return nil, nil
	case "bin":
		return []byte("a\x00b\n"), nil
	case "latin":
		return []byte("caf\xe9\n"), nil
	case "crlf":
		return []byte("x\r\ny\r\n"), nil
	case "cr":
		return []byte("x\ry\r"), nil
	case "blank":
		return []byte("\n"), nil
	}
	return []byte(cmd + "\n"), nil
}

func shellMachine(t *testing.T, text string) (*Machine, *fakeShell) {
	t.Helper()
	m, _ := newMachine(t, text)
	f := &fakeShell{}
	m.sh.Shell = f.run
	return m, f
}

func feed(m *Machine, keys string) {
	for _, k := range ParseKeys(keys, `\`) {
		m.Feed(k)
	}
}

func TestFilterOperator(t *testing.T) {
	cases := []struct {
		name, before, keys, after string
		in                        string // the input the command got
	}{
		{"!!", "a\n|b\nc", "!!up<CR>", "a\n|B\nc", "b\n"},
		{"2!!", "|a\nb\nc", "2!!up<CR>", "|A\nB\nc", "a\nb\n"},
		{"!j", "|a\nb\nc", "!jup<CR>", "|A\nB\nc", "a\nb\n"},
		{"!k backwards", "a\n|b\nc", "!kup<CR>", "|A\nB\nc", "a\nb\n"},
		{"!G", "a\n|b\nc", "!Gup<CR>", "a\n|B\nC", "b\nc\n"},
		{"!ip", "a\n|b\n\nc", "!ipup<CR>", "|A\nB\n\nc", "a\nb\n"},
		{"!ap", "|a\nb\n\nc", "!apup<CR>", "|A\nB\n\nc", "a\nb\n\n"},
		{"visual V", "|a\nb\nc", "Vj!up<CR>", "|A\nB\nc", "a\nb\n"},
		{"visual v", "a|x\nby\nc", "vj!up<CR>", "|AX\nBY\nc", "ax\nby\n"},
		{"ex range", "a\nb\nc", ":2,3!up<CR>", "a\n|B\nC", "b\nc\n"},
		{"ex percent", "a\nb", ":%!up<CR>", "|A\nB", "a\nb\n"},
		{"ex current", "a\n|b", ":.!up<CR>", "a\n|B", "b\n"},
		{"output of other length", "|a\nb\nc", "!!x y<CR>", "|x y\nb\nc", "a\n"},
		{"crlf output", "|a\nb\nc", "!jcrlf<CR>", "|x\ny\nc", "a\nb\n"},
		{"lone cr output", "|a\nb\nc", "!jcr<CR>", "|x\ny\nc", "a\nb\n"},
		{"empty output deletes the lines", "a\nb\n|c", "!!none<CR>", "a\n|b", "c\n"},
		{"empty output first line", "|a\nb", "!!none<CR>", "|b", "a\n"},
		{"empty output only line", "|a", "!!none<CR>", "|", "a\n"},
		{"empty output middle", "a\n|b\nc", "!!none<CR>", "a\n|c", "b\n"},
		{"blank output is one blank line", "a\n|b\nc", "!!blank<CR>", "a\n|\nc", "b\n"},
		{"escape cancels", "|a", "!!up<Esc>", "|a", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, f := shellMachine(t, tc.before)
			feed(m, tc.keys)
			if got := marked(m); got != tc.after {
				t.Fatalf("got %q want %q", got, tc.after)
			}
			if tc.in == "" {
				if len(f.cmds) != 0 {
					t.Fatalf("ran %q", f.cmds)
				}
				return
			}
			if len(f.inputs) != 1 || f.inputs[0] != tc.in {
				t.Fatalf("input %q want %q", f.inputs, tc.in)
			}
		})
	}
}

func TestFilterCommandLineText(t *testing.T) {
	m, _ := shellMachine(t, "|a\nb\nc\nd")
	feed(m, "!j")
	if m.Mode() != CmdLine || string(m.cl.text) != ".,.+1!" {
		t.Fatalf("mode %v text %q", m.Mode(), string(m.cl.text))
	}
	feed(m, "<Esc>G")
	feed(m, "!k")
	if string(m.cl.text) != "3,4!" {
		t.Fatalf("text %q", string(m.cl.text))
	}
}

func TestFilterUndoIsOneStep(t *testing.T) {
	m, _ := shellMachine(t, "|a\nb\nc")
	feed(m, "!2jup<CR>")
	if got := marked(m); got != "|A\nB\nC" {
		t.Fatal(got)
	}
	feed(m, "u")
	if got := string(m.buf.Bytes()); got != "a\nb\nc" {
		t.Fatalf("after u: %q", got)
	}
	feed(m, "<C-r>")
	if got := string(m.buf.Bytes()); got != "A\nB\nC" {
		t.Fatalf("after redo: %q", got)
	}
}

func TestFilterDotRepeat(t *testing.T) {
	m, f := shellMachine(t, "|a\nb\nc\nd")
	feed(m, "!jup<CR>")
	feed(m, "jj.")
	if got := string(m.buf.Bytes()); got != "A\nB\nC\nD" {
		t.Fatalf("got %q", got)
	}
	if strings.Join(f.cmds, ",") != "up,up" {
		t.Fatalf("cmds %q", f.cmds)
	}
	// The repeat is one undo step as well.
	feed(m, "u")
	if got := string(m.buf.Bytes()); got != "A\nB\nc\nd" {
		t.Fatalf("after u: %q", got)
	}
}

func TestFilterFailureKeepsText(t *testing.T) {
	cases := []struct {
		cmd string
		id  MsgID
	}{
		{"fail", MsgFilterFailed},
		{"slow", MsgFilterTimeout},
		{"bin", MsgFilterNotText},
		{"latin", MsgFilterNotText},
	}
	for _, tc := range cases {
		m, _ := shellMachine(t, "|a\nb")
		feed(m, "!!"+tc.cmd+"<CR>")
		if got := marked(m); got != "|a\nb" {
			t.Errorf("%s: text %q", tc.cmd, got)
		}
		if msg, ok := m.TakeMsg(); !ok || msg.ID != tc.id {
			t.Errorf("%s: message %+v", tc.cmd, msg)
		}
		// Nothing to repeat: the change was not made.
		feed(m, "u")
	}
}

func TestFilterBangExpansion(t *testing.T) {
	m, f := shellMachine(t, "|a")
	feed(m, ":!one<CR>")
	feed(m, `:!! two \! x<CR>`)
	if strings.Join(f.cmds, "|") != "one|one two ! x" {
		t.Fatalf("cmds %q", f.cmds)
	}
	m, _ = shellMachine(t, "|a")
	feed(m, ":!!<CR>")
	if msg, _ := m.TakeMsg(); msg.ID != MsgNoPrevCommand {
		t.Fatalf("message %+v", msg)
	}
}

func TestBangWithoutRangeShowsOutput(t *testing.T) {
	m, f := shellMachine(t, "|a")
	feed(m, ":!hello world<CR>")
	msg, ok := m.TakeMsg()
	if !ok || msg.ID != MsgList || msg.S != "hello world" {
		t.Fatalf("message %+v", msg)
	}
	if f.inputs[0] != "" || string(m.buf.Bytes()) != "a" {
		t.Fatalf("input %q text %q", f.inputs[0], m.buf.Bytes())
	}
	feed(m, ":!fail<CR>")
	if msg, _ := m.TakeMsg(); msg.ID != MsgFilterFailed {
		t.Fatalf("message %+v", msg)
	}
}

func TestFilterReadOnlyAndRange(t *testing.T) {
	m, f := shellMachine(t, "|a")
	feed(m, ":5!up<CR>")
	if msg, _ := m.TakeMsg(); msg.ID != MsgInvalidRange || len(f.cmds) != 0 {
		t.Fatalf("message %+v cmds %q", msg, f.cmds)
	}
	m, f = shellMachine(t, "|a")
	m.buf.SetReadOnly(true)
	feed(m, "!!up<CR>")
	if msg, _ := m.TakeMsg(); msg.ID != MsgReadOnly || len(f.cmds) != 0 {
		t.Fatalf("message %+v cmds %q", msg, f.cmds)
	}
}

func TestFilterManyLinesReported(t *testing.T) {
	m, _ := shellMachine(t, "|a\nb\nc")
	feed(m, ":%!up<CR>")
	if msg, _ := m.TakeMsg(); msg.ID != MsgFiltered || msg.N != 3 {
		t.Fatalf("message %+v", msg)
	}
}

func TestExpandBang(t *testing.T) {
	for _, tc := range []struct{ arg, last, want string }{
		{"ls", "", "ls"},
		{"!", "ls", "ls"},
		{"! -l", "ls", "ls -l"},
		{`echo \!`, "ls", "echo !"},
		{`dir C:\x\!y`, "", `dir C:\x!y`},
		{`dir C:\x\y`, "", `dir C:\x\y`},
	} {
		got, ok := expandBang(tc.arg, tc.last)
		if !ok || got != tc.want {
			t.Errorf("expandBang(%q, %q) = %q, %v; want %q", tc.arg, tc.last, got, ok, tc.want)
		}
	}
	if _, ok := expandBang("!", ""); ok {
		t.Error("no previous command should fail")
	}
}

func TestFilterText(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"a\nb\n", "a\nb\n", true},
		{"a\r\nb\r\n", "a\nb\n", true},
		{"a\rb", "a\nb", true},
		{"a\r\r\nb", "a\n\nb", true},
		{"a\x00", "", false},
		{"\xff\xfe", "", false},
		{"zażółć\r\n", "zażółć\n", true},
	} {
		got, ok := filterText([]byte(tc.in))
		if ok != tc.ok || got != tc.want {
			t.Errorf("filterText(%q) = %q, %v", tc.in, got, ok)
		}
	}
}

// The real shell: "sort" reads stdin and exists in sh and in cmd.
func TestRunShellReal(t *testing.T) {
	out, fail := RunShell(context.Background(), "sort", "", []byte("b\na\n"), 5*time.Second)
	if fail != nil {
		t.Fatal(fail)
	}
	got, _ := filterText(out)
	if got != "a\nb\n" {
		t.Fatalf("got %q", got)
	}
	_, fail = RunShell(context.Background(), "exit 3", "", nil, 5*time.Second)
	if fail == nil || fail.ID != MsgFilterFailed {
		t.Fatalf("fail %+v", fail)
	}
}

func TestRunShellTimeout(t *testing.T) {
	cmd := "sleep 30"
	if runtime.GOOS == "windows" {
		cmd = "ping -n 30 127.0.0.1"
	}
	start := time.Now()
	_, fail := RunShell(context.Background(), cmd, "", nil, 300*time.Millisecond)
	if fail == nil || fail.ID != MsgFilterTimeout {
		t.Fatalf("fail %+v", fail)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestRunShellOutputCap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs yes")
	}
	_, fail := RunShell(context.Background(), "yes", "", nil, 10*time.Second)
	if fail == nil || fail.ID != MsgFilterTooBig {
		t.Fatalf("fail %+v", fail)
	}
}

func TestRunShellLimits(t *testing.T) {
	if _, fail := RunShell(context.Background(), strings.Repeat("x", maxShellCmd+1), "", nil, time.Second); fail == nil || fail.ID != MsgFilterTooBig {
		t.Fatalf("long command: %+v", fail)
	}
	if _, fail := RunShell(context.Background(), "sort", "", make([]byte, maxShellInput+1), time.Second); fail == nil || fail.ID != MsgFilterTooBig {
		t.Fatalf("big input: %+v", fail)
	}
	if _, fail := RunShell(context.Background(), "a\x00b", "", nil, time.Second); fail == nil {
		t.Fatal("NUL in the command")
	}
}
