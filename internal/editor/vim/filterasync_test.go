package vim

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRunShellCancel(t *testing.T) {
	cmd := "sleep 30"
	if runtime.GOOS == "windows" {
		cmd = "ping -n 30 127.0.0.1"
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, fail := RunShell(ctx, cmd, "", nil, 20*time.Second)
	if fail == nil || fail.ID != MsgFilterCancelled {
		t.Fatalf("fail %+v", fail)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
}

// blockShell is a shell that waits for release (or for its context), then
// upper-cases its input.
type blockShell struct {
	started chan struct{}
	release chan struct{}
	stopped chan struct{}
}

func newBlockShell() *blockShell {
	return &blockShell{started: make(chan struct{}, 8), release: make(chan struct{}), stopped: make(chan struct{}, 8)}
}

func (b *blockShell) run(ctx context.Context, cmd, dir string, in []byte, to time.Duration) ([]byte, *ShellFail) {
	b.started <- struct{}{}
	select {
	case <-b.release:
		return []byte(strings.ToUpper(string(in))), nil
	case <-ctx.Done():
		b.stopped <- struct{}{}
		return nil, &ShellFail{ID: MsgFilterCancelled}
	}
}

// asyncMachine is a machine whose shell runs in the background; woke gets a
// value at each wake-up.
func asyncMachine(t *testing.T, text string) (*Machine, *blockShell, chan struct{}) {
	t.Helper()
	m, _ := newMachine(t, text)
	b := newBlockShell()
	woke := make(chan struct{}, 8)
	m.sh.Shell = b.run
	m.sh.Wake = func() { woke <- struct{}{} }
	return m, b, woke
}

func waitCh(t *testing.T, ch chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout")
	}
}

func TestFilterAsyncApplies(t *testing.T) {
	m, b, woke := asyncMachine(t, "a\n|b\nc")
	feed(m, "!!up<CR>")
	waitCh(t, b.started)
	if !m.ShellBusy() || marked(m) != "a\n|b\nc" {
		t.Fatalf("busy %v text %q", m.ShellBusy(), marked(m))
	}
	if msg, ok := m.TakeMsg(); !ok || msg.ID != MsgFilterRunning {
		t.Fatalf("msg %+v %v", msg, ok)
	}
	if m.PollShell() {
		t.Fatal("polled before the end")
	}
	close(b.release)
	waitCh(t, woke)
	if !m.PollShell() || m.ShellBusy() {
		t.Fatal("not applied")
	}
	if got := marked(m); got != "a\n|B\nc" {
		t.Fatalf("got %q", got)
	}
	// One undo step.
	feed(m, "u")
	if got := marked(m); got != "a\n|b\nc" {
		t.Fatalf("after undo %q", got)
	}
}

func TestFilterAsyncBusy(t *testing.T) {
	m, b, woke := asyncMachine(t, "|a\nb")
	feed(m, "!!up<CR>")
	waitCh(t, b.started)
	m.TakeMsg()
	feed(m, "j!!up<CR>")
	if msg, ok := m.TakeMsg(); !ok || msg.ID != MsgFilterBusy {
		t.Fatalf("msg %+v %v", msg, ok)
	}
	if len(b.started) != 0 {
		t.Fatal("second command started")
	}
	close(b.release)
	waitCh(t, woke)
	m.PollShell()
}

func TestFilterAsyncCancel(t *testing.T) {
	for _, keys := range []string{"<Esc>", "<C-c>"} {
		m, b, _ := asyncMachine(t, "|a\nb")
		feed(m, "!!up<CR>")
		waitCh(t, b.started)
		feed(m, keys)
		if m.ShellBusy() {
			t.Fatalf("%s: still busy", keys)
		}
		if msg, ok := m.TakeMsg(); !ok || msg.ID != MsgFilterCancelled {
			t.Fatalf("%s: msg %+v %v", keys, msg, ok)
		}
		waitCh(t, b.stopped)
		if marked(m) != "|a\nb" {
			t.Fatalf("%s: text %q", keys, marked(m))
		}
		// A new command may start; closing the view stops it.
		feed(m, "!!up<CR>")
		waitCh(t, b.started)
		m.Close()
		waitCh(t, b.stopped)
	}
}

func TestFilterAsyncBufferChanged(t *testing.T) {
	m, b, woke := asyncMachine(t, "|a\nb")
	feed(m, "!!up<CR>")
	waitCh(t, b.started)
	m.TakeMsg()
	feed(m, "jx")
	close(b.release)
	waitCh(t, woke)
	if !m.PollShell() {
		t.Fatal("no result")
	}
	if msg, ok := m.TakeMsg(); !ok || msg.ID != MsgFilterStale {
		t.Fatalf("msg %+v %v", msg, ok)
	}
	if got := marked(m); got != "a\n|" {
		t.Fatalf("got %q", got)
	}
}

func TestFilterAsyncDot(t *testing.T) {
	m, b, woke := asyncMachine(t, "|a\nb\nc")
	close(b.release)
	feed(m, "!!up<CR>")
	waitCh(t, woke)
	m.PollShell()
	feed(m, "j.")
	waitCh(t, woke)
	m.PollShell()
	if got := marked(m); got != "A\n|B\nc" {
		t.Fatalf("got %q", got)
	}
}

func TestFilterAsyncFailure(t *testing.T) {
	m, _, woke := asyncMachine(t, "|a")
	m.sh.Shell = func(context.Context, string, string, []byte, time.Duration) ([]byte, *ShellFail) {
		return nil, &ShellFail{ID: MsgFilterFailed, S: "boom"}
	}
	feed(m, "!!x<CR>")
	waitCh(t, woke)
	m.PollShell()
	if msg, _ := m.TakeMsg(); msg.ID != MsgFilterFailed || marked(m) != "|a" {
		t.Fatalf("msg %+v text %q", msg, marked(m))
	}
}

func TestShellMessageAsync(t *testing.T) {
	m, _, woke := asyncMachine(t, "|a")
	m.sh.Shell = func(context.Context, string, string, []byte, time.Duration) ([]byte, *ShellFail) {
		return []byte("hi\n"), nil
	}
	feed(m, ":!x<CR>")
	waitCh(t, woke)
	m.PollShell()
	if msg, _ := m.TakeMsg(); msg.ID != MsgList || msg.S != "hi" {
		t.Fatalf("msg %+v", msg)
	}
}
