package scripts

import (
	"context"
	"errors"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// Doc is the copy of the shown text document a run works on.
type Doc struct {
	Text   string
	Anchor int // the selection, byte offsets into Text
	Head   int
	File   string // the project path of the file, its name outside a project, or ""
}

// Env is what a load or run may see.
type Env struct {
	Doc    *Doc   // nil when no text document is shown
	Root   string // the project folder pz.read_file reads; "" for none
	Limits Limits // zero: RunLimits for a run, LoadLimits for a load
}

// Line is one line a script printed.
type Line struct {
	Name string // the script
	Line int    // where print was called; 0 when unknown
	Text string
}

// Result is what a load or a run produced.
type Result struct {
	Commands []Command // what the top level registered
	// Text is the new text of the document when TextChanged; Anchor and
	// Head the selection when SelChanged. Offsets are on character
	// boundaries of the text.
	Text        string
	TextChanged bool
	Anchor      int
	Head        int
	SelChanged  bool
	Status      string // what pz.status said last
	HasStatus   bool
	Output      []Line
	OutputCut   bool // print was called more than the limits allow
	Err         *Error
}

var (
	errTimeLimit   = errors.New("time limit")
	errMemoryLimit = errors.New("memory limit")
)

// Load runs the top level of a script and returns the commands it
// registered. The editor functions are not available.
func Load(ctx context.Context, sc *Script, env Env) Result {
	if env.Limits == (Limits{}) {
		env.Limits = LoadLimits
	}
	env.Doc = nil
	return run(ctx, sc, "", env)
}

// Run runs the command id of a script: the top level first, then the
// command's function.
func Run(ctx context.Context, sc *Script, id string, env Env) Result {
	if env.Limits == (Limits{}) {
		env.Limits = RunLimits
	}
	return run(ctx, sc, id, env)
}

func run(parent context.Context, sc *Script, id string, env Env) (res Result) {
	if sc == nil || sc.proto == nil {
		res.Err = &Error{Kind: ErrSyntax, Msg: "the script did not compile"}
		if sc != nil {
			res.Err.Name = sc.Name
		}
		return res
	}
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	timer := time.AfterFunc(env.Limits.Time, func() { cancel(errTimeLimit) })
	defer timer.Stop()
	stop := watchMemory(env.Limits.Memory, cancel)
	defer stop()

	L := newState()
	defer L.Close()
	h := &host{L: L, sc: sc, env: env, loading: true}
	if d := env.Doc; d != nil {
		h.doc, h.text = true, d.Text
		h.anchor = max(0, min(d.Anchor, len(d.Text)))
		h.head = max(0, min(d.Head, len(d.Text)))
	}
	h.install()
	L.SetContext(ctx)

	err := func() (err error) {
		defer func() {
			// gopher-lua turns errors into panics and catches them in PCall;
			// anything else is a bug of the library, not a reason to stop
			// the IDE.
			if r := recover(); r != nil {
				err = &lua.ApiError{Type: lua.ApiErrorPanic, Object: lua.LString("internal error")}
			}
		}()
		L.Push(L.NewFunctionFromProto(sc.proto))
		if err := L.PCall(0, 0, nil); err != nil {
			return err
		}
		if id == "" {
			return nil
		}
		h.loading = false
		fn := h.fns[id]
		if fn == nil {
			return &lua.ApiError{Type: lua.ApiErrorRun, Object: lua.LString("the script has no command " + strconv.Quote(id))}
		}
		return L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true})
	}()

	res.Commands = h.cmds
	res.Output, res.OutputCut = h.out, h.outCut
	res.Status, res.HasStatus = h.status, h.hasStatus
	if err != nil {
		res.Err = scriptError(sc.Name, err)
		switch context.Cause(ctx) {
		case errTimeLimit:
			res.Err.Kind, res.Err.Msg = ErrTime, "the script ran longer than "+env.Limits.Time.String()
		case errMemoryLimit:
			res.Err.Kind, res.Err.Msg = ErrMemory, "the script used too much memory"
		}
		return res // a failed run changes nothing
	}
	if h.textEdited && h.text != env.Doc.Text {
		res.Text, res.TextChanged = h.text, true
	}
	if h.selEdited {
		res.Anchor, res.Head = runeStart(h.text, h.anchor), runeStart(h.text, h.head)
		res.SelChanged = true
	}
	return res
}

// runeStart moves an offset back to the start of a UTF-8 sequence.
func runeStart(s string, i int) int {
	i = max(0, min(i, len(s)))
	for n := 0; n < 3 && i > 0 && i < len(s) && s[i]&0xc0 == 0x80; n++ {
		i--
	}
	return i
}

// scriptError turns an error of gopher-lua into an *Error with the line of
// the script it happened on.
func scriptError(name string, err error) *Error {
	e := &Error{Kind: ErrRuntime, Name: name}
	var ae *lua.ApiError
	if !errors.As(err, &ae) {
		e.Msg = clip(err.Error(), 500)
		return e
	}
	msg := "error object is not a string"
	if s, ok := ae.Object.(lua.LString); ok {
		msg = string(s)
	} else if ae.Object != nil && ae.Object.Type() == lua.LTNumber {
		msg = ae.Object.String()
	}
	if line, rest, ok := cutPlace(msg, name); ok {
		e.Line, msg = line, rest
	} else if line, ok := findPlace(ae.StackTrace, name); ok {
		e.Line = line
	}
	// A nested error carries the place again ("x.lua:3: x.lua:7: msg").
	for {
		_, rest, ok := cutPlace(msg, name)
		if !ok {
			break
		}
		msg = rest
	}
	e.Msg = clip(strings.TrimSpace(msg), 500)
	return e
}

// cutPlace splits "name:line: rest" off the start of msg.
func cutPlace(msg, name string) (int, string, bool) {
	if !strings.HasPrefix(msg, name+":") {
		return 0, msg, false
	}
	rest := msg[len(name)+1:]
	i := 0
	for i < len(rest) && i < 9 && isdigit(rest[i]) {
		i++
	}
	if i == 0 || i >= len(rest) || rest[i] != ':' {
		return 0, msg, false
	}
	n, _ := strconv.Atoi(rest[:i])
	return n, rest[i+1:], true
}

// findPlace finds the first "name:line:" in a stack trace.
func findPlace(trace, name string) (int, bool) {
	for len(trace) > 0 {
		i := strings.Index(trace, name+":")
		if i < 0 {
			return 0, false
		}
		if n, _, ok := cutPlace(trace[i:], name); ok {
			return n, true
		}
		trace = trace[i+len(name)+1:]
	}
	return 0, false
}

// heapMetric is the bytes of heap objects, live or not yet swept.
const heapMetric = "/memory/classes/heap/objects:bytes"

// watchEvery is how often the heap is looked at while a script runs.
const watchEvery = 5 * time.Millisecond

// watchMemory cancels the run when the heap grows by more than limit while
// it runs. The heap is the process's, so the watch is coarse: other work of
// the window counts too, and one Lua instruction (a concatenation) can go
// past the limit before the next look.
func watchMemory(limit uint64, cancel context.CancelCauseFunc) (stop func()) {
	if limit == 0 {
		return func() {}
	}
	sample := []metrics.Sample{{Name: heapMetric}}
	metrics.Read(sample)
	if sample[0].Value.Kind() != metrics.KindUint64 {
		return func() {}
	}
	base := sample[0].Value.Uint64()
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(watchEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				metrics.Read(sample)
				if sample[0].Value.Uint64() > base+limit {
					cancel(errMemoryLimit)
					return
				}
			}
		}
	}()
	return func() {
		close(done)
		wg.Wait()
	}
}
