package asmshare

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/zpasm"
)

// files is a Source over strings that implements both read methods.
type files map[string]string

func (f files) ReadString(name string) (string, error) {
	if s, ok := f[name]; ok {
		return s, nil
	}
	return "", fs.ErrNotExist
}

func (f files) ReadFile(name string) ([]byte, error) {
	s, err := f.ReadString(name)
	if err != nil {
		return nil, err
	}
	return []byte(s), nil
}

// bytesOnly is a Source without ReadString.
type bytesOnly map[string]string

func (f bytesOnly) ReadFile(name string) ([]byte, error) {
	if s, ok := f[name]; ok {
		return []byte(s), nil
	}
	return nil, fs.ErrNotExist
}

// gate blocks the read of one file until it is opened.
type gate struct {
	files
	name    string
	reached chan struct{}
	open    chan struct{}
	once    sync.Once
}

func newGate(f files, name string) *gate {
	return &gate{files: f, name: name, reached: make(chan struct{}), open: make(chan struct{})}
}

func (g *gate) ReadString(name string) (string, error) {
	if name == g.name {
		g.once.Do(func() { close(g.reached) })
		<-g.open
	}
	return g.files.ReadString(name)
}

// newKept is a Shared with both users on.
func newKept() *Shared {
	sh := New()
	sh.SetKeep(true)
	return sh
}

func opts(src zpasm.Source) zpasm.Options {
	return zpasm.Options{Entry: "main.asm", Files: src}
}

// fingerprint is what an assembly produced, to compare two results.
func fingerprint(r *zpasm.Result) string {
	if r == nil {
		return "<nil>"
	}
	var b strings.Builder
	for _, it := range r.Items {
		fmt.Fprintf(&b, "%s:%d@%04x=%x;", it.File, it.Line, it.Addr, it.Bytes)
	}
	for _, d := range r.Diagnostics {
		b.WriteString(d.String())
		b.WriteByte(';')
	}
	return b.String()
}

func direct(t *testing.T, opt zpasm.Options, limit int) (string, bool) {
	t.Helper()
	r, over, err := (*Shared)(nil).Assemble(context.Background(), opt, limit)
	if err != nil {
		t.Fatal(err)
	}
	return fingerprint(r), over
}

const prog = "* = $c000\n!source \"inc.asm\"\n\tlda #1\n\tsta $d020\n"

func TestEqualInputsAssembleOnce(t *testing.T) {
	sh := newKept()
	a := files{"main.asm": prog, "inc.asm": "\tnop\n"}
	// Another source with the same answers: a copy of every text, and one
	// without ReadString.
	b := bytesOnly{"main.asm": strings.Clone(prog), "inc.asm": "\tnop\n"}
	r1, _, err := sh.Assemble(context.Background(), opts(a), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	r2, _, err := sh.Assemble(context.Background(), opts(b), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if r1 != r2 {
		t.Fatal("the second caller assembled again")
	}
	if sh.Runs() != 1 || sh.Reused() != 1 {
		t.Fatalf("runs %d, reused %d; want 1 and 1", sh.Runs(), sh.Reused())
	}
}

// A result is never handed to a caller whose sources answer differently:
// another entry text, another include text, another error, or options that
// differ.
func TestMismatchNeverShared(t *testing.T) {
	base := files{"main.asm": prog, "inc.asm": "\tnop\n"}
	for _, tc := range []struct {
		name string
		opt  func() zpasm.Options
	}{
		{"newer entry text", func() zpasm.Options {
			return opts(files{"main.asm": prog + "\tinx\n", "inc.asm": "\tnop\n"})
		}},
		{"newer include text", func() zpasm.Options {
			return opts(files{"main.asm": prog, "inc.asm": "\tnop\n\tnop\n"})
		}},
		{"include missing", func() zpasm.Options { return opts(files{"main.asm": prog}) }},
		{"include read fails otherwise", func() zpasm.Options {
			return opts(failing{files: base, name: "inc.asm", err: errors.New("permission denied")})
		}},
		{"other dialect", func() zpasm.Options { o := opts(base); o.Dialect = zpasm.Tass64; return o }},
		{"defines", func() zpasm.Options { o := opts(base); o.Defines = map[string]int64{"X": 1}; return o }},
		{"small file cap", func() zpasm.Options { o := opts(base); o.MaxFileSize = 10; return o }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sh := newKept()
			if _, _, err := sh.Assemble(context.Background(), opts(base), 1<<20); err != nil {
				t.Fatal(err)
			}
			opt := tc.opt()
			want, _ := direct(t, opt, 1<<20)
			r, _, err := sh.Assemble(context.Background(), opt, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			if got := fingerprint(r); got != want {
				t.Fatalf("got %q\nwant %q", got, want)
			}
			if sh.Reused() != 0 || sh.Runs() != 2 {
				t.Fatalf("runs %d, reused %d; want 2 and 0", sh.Runs(), sh.Reused())
			}
		})
	}
}

// A per-file cap at or over the total limit cannot change an assembly, so it
// does not keep the gutter (no per-file cap) and the panel (a cap equal to
// the limit) apart.
func TestFileCapOverLimitShared(t *testing.T) {
	sh := newKept()
	src := files{"main.asm": prog, "inc.asm": "\tnop\n"}
	if _, _, err := sh.Assemble(context.Background(), opts(src), 1000); err != nil {
		t.Fatal(err)
	}
	o := opts(src)
	o.MaxFileSize = 1000
	if _, _, err := sh.Assemble(context.Background(), o, 1000); err != nil {
		t.Fatal(err)
	}
	if sh.Runs() != 1 {
		t.Fatalf("runs %d, want 1", sh.Runs())
	}
}

type failing struct {
	files
	name string
	err  error
}

func (f failing) ReadString(name string) (string, error) {
	if name == f.name {
		return "", f.err
	}
	return f.files.ReadString(name)
}

func (f failing) ReadFile(name string) ([]byte, error) {
	if name == f.name {
		return nil, f.err
	}
	return f.files.ReadFile(name)
}

// Binary includes are compared byte for byte.
func TestBinaryIncludeCompared(t *testing.T) {
	src := "* = $c000\n!binary \"d.bin\"\n"
	sh := newKept()
	if _, _, err := sh.Assemble(context.Background(), opts(files{"main.asm": src, "d.bin": "AB"}), 1<<20); err != nil {
		t.Fatal(err)
	}
	r, _, _ := sh.Assemble(context.Background(), opts(files{"main.asm": src, "d.bin": "AC"}), 1<<20)
	if len(r.Items) != 1 || string(r.Items[0].Bytes) != "AC" {
		t.Fatalf("items %+v, want the bytes AC", r.Items)
	}
	if sh.Runs() != 2 {
		t.Fatalf("runs %d, want 2", sh.Runs())
	}
}

func TestOverLimitIsReportedAndShared(t *testing.T) {
	sh := newKept()
	src := files{"main.asm": prog, "inc.asm": strings.Repeat("\tnop\n", 100)}
	_, over, _ := sh.Assemble(context.Background(), opts(src), 100)
	if !over {
		t.Fatal("over the limit not reported")
	}
	_, over2, _ := sh.Assemble(context.Background(), opts(src), 100)
	if !over2 || sh.Runs() != 1 {
		t.Fatalf("over %v, runs %d; want true and 1", over2, sh.Runs())
	}
	if _, over := direct(t, opts(src), 100); !over {
		t.Fatal("over the limit not reported without sharing")
	}
}

// A caller that finds the same assembly running waits for it and does not
// assemble again.
func TestJoinRunning(t *testing.T) {
	sh := newKept()
	g := newGate(files{"main.asm": prog, "inc.asm": "\tnop\n"}, "inc.asm")
	var r1 *zpasm.Result
	done := make(chan struct{})
	go func() {
		r1, _, _ = sh.Assemble(context.Background(), opts(g), 1<<20)
		close(done)
	}()
	<-g.reached
	got := make(chan *zpasm.Result)
	go func() {
		r, _, _ := sh.Assemble(context.Background(), opts(files{"main.asm": prog, "inc.asm": "\tnop\n"}), 1<<20)
		got <- r
	}()
	select {
	case <-got:
		t.Fatal("the second caller did not wait for the running assembly")
	case <-time.After(20 * time.Millisecond):
	}
	close(g.open)
	r2 := <-got
	<-done
	if r1 != r2 || sh.Runs() != 1 {
		t.Fatalf("same result %v, runs %d; want true and 1", r1 == r2, sh.Runs())
	}
}

// A running assembly of another entry text (the version before the last
// key) is not waited for.
func TestNoWaitForOlderVersion(t *testing.T) {
	sh := newKept()
	g := newGate(files{"main.asm": prog, "inc.asm": "\tnop\n"}, "inc.asm")
	go func() { _, _, _ = sh.Assemble(context.Background(), opts(g), 1<<20) }()
	<-g.reached
	defer close(g.open)
	newer := files{"main.asm": prog + "\tinx\n", "inc.asm": "\tnop\n"}
	want, _ := direct(t, opts(newer), 1<<20)
	r, _, err := sh.Assemble(context.Background(), opts(newer), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if fingerprint(r) != want {
		t.Fatal("got the result of the older text")
	}
}

// A caller that waits gives up when its context ends (a key typed while the
// 6502 panel waited for the gutter's assembly).
func TestWaitCancelled(t *testing.T) {
	sh := newKept()
	g := newGate(files{"main.asm": prog, "inc.asm": "\tnop\n"}, "inc.asm")
	go func() { _, _, _ = sh.Assemble(context.Background(), opts(g), 1<<20) }()
	<-g.reached
	defer close(g.open)
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error)
	go func() {
		_, _, err := sh.Assemble(ctx, opts(files{"main.asm": prog, "inc.asm": "\tnop\n"}), 1<<20)
		errc <- err
	}()
	time.Sleep(5 * time.Millisecond)
	cancel()
	select {
	case err := <-errc:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting caller did not stop")
	}
	if _, _, err := sh.Assemble(ctx, opts(files{"main.asm": prog}), 1<<20); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled context assembled: %v", err)
	}
}

// panicky panics on one read.
type panicky struct{ files }

func (p panicky) ReadString(name string) (string, error) {
	if name == "inc.asm" {
		time.Sleep(10 * time.Millisecond)
		panic("boom")
	}
	return p.files.ReadString(name)
}

// A caller waiting for an assembly that panicked assembles on its own.
func TestJoinAfterPanic(t *testing.T) {
	sh := newKept()
	src := files{"main.asm": prog, "inc.asm": "\tnop\n"}
	started := make(chan struct{})
	go func() {
		defer func() { _ = recover() }()
		close(started)
		_, _, _ = sh.Assemble(context.Background(), opts(panicky{src}), 1<<20)
	}()
	<-started
	time.Sleep(2 * time.Millisecond)
	want, _ := direct(t, opts(src), 1<<20)
	r, _, err := sh.Assemble(context.Background(), opts(src), 1<<20)
	if err != nil || fingerprint(r) != want {
		t.Fatalf("err %v, result %q", err, fingerprint(r))
	}
}

// The kept result goes after Linger, and with Drop.
func TestLingerAndDrop(t *testing.T) {
	sh := newKept()
	sh.SetLinger(5 * time.Millisecond)
	src := files{"main.asm": prog, "inc.asm": "\tnop\n"}
	_, _, _ = sh.Assemble(context.Background(), opts(src), 1<<20)
	deadline := time.Now().Add(5 * time.Second)
	for {
		sh.mu.Lock()
		kept := sh.last != nil
		sh.mu.Unlock()
		if !kept {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the result was kept past Linger")
		}
		time.Sleep(time.Millisecond)
	}
	_, _, _ = sh.Assemble(context.Background(), opts(src), 1<<20)
	if sh.Runs() != 2 {
		t.Fatalf("runs %d, want 2", sh.Runs())
	}
	sh.SetLinger(time.Hour)
	_, _, _ = sh.Assemble(context.Background(), opts(files{"main.asm": "nop\n"}), 1<<20)
	sh.Drop()
	sh.mu.Lock()
	kept, timer := sh.last != nil, sh.timer != nil
	sh.mu.Unlock()
	if kept || timer {
		t.Fatalf("after Drop: kept %v, timer %v", kept, timer)
	}
}

// The key covers every option but the source: a new field of zpasm.Options
// must be added to it.
func TestOptionsFieldsCovered(t *testing.T) {
	var names []string
	ty := reflect.TypeOf(zpasm.Options{})
	for i := range ty.NumField() {
		names = append(names, ty.Field(i).Name)
	}
	if got := strings.Join(names, ","); got != "Dialect,Entry,Files,Defines,MaxPasses,MaxStatements,MaxFileSize,CPU" {
		t.Fatalf("zpasm.Options has the fields %s: add the new ones to asmshare.key", got)
	}
}

// Many callers on many versions at once, two kinds of source: every caller
// gets exactly the result of its own sources (run with -race).
func TestConcurrentVersionsNeverMixed(t *testing.T) {
	sh := newKept()
	const versions = 6
	want := make([]string, versions)
	srcs := make([]files, versions)
	for v := range versions {
		srcs[v] = files{
			"main.asm": prog + strings.Repeat("\tinx\n", v%3),
			"inc.asm":  strings.Repeat("\tnop\n", 1+v/3),
		}
		want[v], _ = direct(t, opts(srcs[v]), 1<<20)
	}
	var wg sync.WaitGroup
	var bad atomic.Int32
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 200 {
				v := (g + i) % versions
				var src zpasm.Source = srcs[v]
				if i%2 == 1 {
					src = bytesOnly(srcs[v])
				}
				r, _, err := sh.Assemble(context.Background(), opts(src), 1<<20)
				if err != nil || fingerprint(r) != want[v] {
					bad.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if n := bad.Load(); n != 0 {
		t.Fatalf("%d callers got a result that is not of their sources", n)
	}
	t.Logf("runs %d, reused %d of %d", sh.Runs(), sh.Reused(), 8*200)
}

// kept reports whether a result is kept and a timer armed.
func kept(sh *Shared) (bool, bool) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	return sh.last != nil, sh.timer != nil
}

// With one user on nothing is kept and no timer runs; a result the second
// user took is not kept either; SetKeep(false) drops what was kept.
func TestKeepOnlyForTheOtherUser(t *testing.T) {
	src := files{"main.asm": prog, "inc.asm": "\tnop\n"}
	sh := New()
	_, _, _ = sh.Assemble(context.Background(), opts(src), 1<<20)
	if k, tm := kept(sh); k || tm {
		t.Fatalf("one user: kept %v, timer %v", k, tm)
	}
	_, _, _ = sh.Assemble(context.Background(), opts(src), 1<<20)
	if sh.Runs() != 2 {
		t.Fatalf("runs %d, want 2", sh.Runs())
	}

	sh.SetKeep(true)
	_, _, _ = sh.Assemble(context.Background(), opts(src), 1<<20)
	if k, tm := kept(sh); !k || !tm {
		t.Fatalf("two users: kept %v, timer %v", k, tm)
	}
	_, _, _ = sh.Assemble(context.Background(), opts(src), 1<<20)
	if k, tm := kept(sh); k || tm || sh.Reused() != 1 {
		t.Fatalf("after the second user took it: kept %v, timer %v, reused %d", k, tm, sh.Reused())
	}

	_, _, _ = sh.Assemble(context.Background(), opts(src), 1<<20)
	sh.SetKeep(false)
	if k, tm := kept(sh); k || tm {
		t.Fatalf("after SetKeep(false): kept %v, timer %v", k, tm)
	}
}
