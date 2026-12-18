package debugger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/vice/binmon"
)

// The BASIC watch: what a plain run (no debug session) of a BASIC program
// needs to report its run time errors. It is lighter than a debug session:
// one or two checkpoints, no breakpoints, no history. When the interpreter
// raises an error (or ends with END, STOP or the STOP key) the CPU stops at
// the checkpoint; the watch reads the error number, the line and a copy of
// BASIC's memory (for the variables) and lets the program go on to READY,
// as it would without the watch.

// BasicRunKind says how a BASIC program stopped.
type BasicRunKind uint8

// How a program stops.
const (
	BasicRunError BasicRunKind = iota // a run time error, Err is its number
	BasicRunBreak                     // STOP, or the STOP key: BREAK IN line
	BasicRunEnd                       // END
)

// BasicRunEvent is a stop of the program the watch saw.
type BasicRunEvent struct {
	Kind BasicRunKind
	Err  int    // the error number (1 to 30) for BasicRunError
	Text string // the interpreter's message: "?BAD SUBSCRIPT ERROR", "BREAK"
	Line int    // the BASIC line (CURLIN)
	// Vars are the program's variables when it stopped; nil when they
	// could not be read.
	Vars *basicvars.Result
}

// BasicWatchOptions configure a BASIC watch.
type BasicWatchOptions struct {
	// Dialect finds errors through the KERNAL's error routine ($E38B)
	// instead of the BASIC V2 ROM, for a BASIC extension whose cartridge
	// can hide the ROM; END and STOP are not seen then.
	Dialect bool
	// Hold leaves the CPU stopped at an error instead of letting BASIC go
	// on to READY.
	Hold bool
	// Notify is called (from the watch's goroutine) for every stop.
	Notify func(BasicRunEvent)
	// CallTimeout bounds each command; default 5 s.
	CallTimeout time.Duration
	// Vars bounds the variables read; nil takes small defaults.
	Vars *basicvars.Options
	// Lock, when set, is held while a stop is handled, up to the Resume:
	// the IDE's other monitor jobs take it too, so none lets the CPU run
	// in the middle of another.
	Lock sync.Locker
}

// The addresses the watch stops at.
const (
	// basicEndHook is the common end of END and STOP in the BASIC V2 ROM:
	// the carry is clear for END and set for STOP and the STOP key.
	basicEndHook = 0xA84B
	// basicMemTop is the end of the copy of memory the watch reads: BASIC's
	// program, variables and strings live below the BASIC ROM.
	basicMemTop = 0x9FFF
	// maxBasicEvents bounds the stops one watch reports (a program that
	// catches errors itself and loops).
	maxBasicEvents = 64
)

// defaultWatchVars are the bounds of the variables a watch reads.
var defaultWatchVars = basicvars.Options{MaxVars: 256, MaxElements: 16, MaxString: 64}

// BasicWatch is a running watch.
type BasicWatch struct {
	c    *binmon.Client
	opt  BasicWatchOptions
	errC uint32 // checkpoint at the error handler
	endC uint32 // checkpoint at the end of END and STOP; 0 without
	regX uint8
	regF uint8

	mu     sync.Mutex
	closed bool
	count  int
	done   chan struct{}
	quit   chan struct{} // closed by Release
	once   sync.Once
}

// WatchBasic sets the watch's checkpoints. The commands halt a running CPU;
// the caller lets it go with the command that starts the program
// (autostart, or a resume after injecting it). The watch reads the events of
// the client until Close or the end of the connection, so nothing else may.
func WatchBasic(ctx context.Context, c *binmon.Client, opt BasicWatchOptions) (*BasicWatch, error) {
	if c == nil {
		return nil, errors.New("debugger: nil client")
	}
	if opt.CallTimeout <= 0 {
		opt.CallTimeout = 5 * time.Second
	}
	w := &BasicWatch{c: c, opt: opt, done: make(chan struct{}), quit: make(chan struct{})}
	cctx, cancel := context.WithTimeout(ctx, 3*opt.CallTimeout)
	defer cancel()
	meta, err := c.RegistersAvailable(cctx, binmon.MemMain)
	if err != nil {
		return nil, fmt.Errorf("debugger: registers: %w", err)
	}
	haveX, haveF := false, false
	for _, m := range meta {
		switch strings.ToUpper(m.Name) {
		case "X":
			w.regX, haveX = m.ID, true
		case "FL":
			w.regF, haveF = m.ID, true
		}
	}
	if !haveX || !haveF {
		return nil, errors.New("debugger: VICE names no X or FL register")
	}
	// Not in direct mode, where CURLIN's high byte is $FF.
	running := fmt.Sprintf("@cpu:$%02x != $ff", basicCurLin+1)
	hook, cond := uint16(basicErrorHook), running
	if opt.Dialect {
		hook, cond = basicErrorKernal, "("+running+") && (X < $80)"
	}
	if w.errC, err = w.set(cctx, hook, cond); err != nil {
		return nil, err
	}
	if !opt.Dialect {
		if w.endC, err = w.set(cctx, basicEndHook, running); err != nil {
			_ = c.CheckpointDelete(cctx, w.errC)
			return nil, err
		}
	}
	go w.loop()
	return w, nil
}

func (w *BasicWatch) set(ctx context.Context, addr uint16, cond string) (uint32, error) {
	cp, err := w.c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: addr, End: addr, Op: binmon.OpExec, Stop: true, Enabled: true})
	if err != nil {
		return 0, err
	}
	if err := w.c.ConditionSet(ctx, cp.Number, cond); err != nil {
		_ = w.c.CheckpointDelete(ctx, cp.Number)
		return 0, err
	}
	return cp.Number, nil
}

// Done is closed when the watch has stopped reading events.
func (w *BasicWatch) Done() <-chan struct{} { return w.done }

// Close stops reporting. The checkpoints stay in VICE (the emulator is
// usually being stopped); a stop that is being handled finishes first. The
// watch goes on reading the client's events; use Release when the emulator
// runs on with another watch.
func (w *BasicWatch) Close() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
}

// Release ends the watch so that another one can take over the emulator
// (a run that reuses it): the watch stops reading the client's events, once
// a stop it is handling is done, and deletes its checkpoints. A watch that
// was only closed would go on taking the events the next watch waits for.
// The deletions halt the CPU; the caller lets it go.
func (w *BasicWatch) Release(ctx context.Context) error {
	w.Close()
	w.once.Do(func() { close(w.quit) })
	select {
	case <-w.done:
	case <-ctx.Done():
		return fmt.Errorf("debugger: releasing the watch: %w", ctx.Err())
	}
	cps := []uint32{w.errC, w.endC}
	w.errC, w.endC = 0, 0
	return deleteCheckpoints(ctx, w.c, cps)
}

func (w *BasicWatch) loop() {
	defer close(w.done)
	var hit uint32
	var regs []binmon.RegisterValue
	events := w.c.Events()
	for {
		var m binmon.Message
		var ok bool
		select {
		case <-w.quit:
			return
		case m, ok = <-events:
		}
		if !ok {
			return
		}
		ev, err := binmon.DecodeEvent(m)
		if err != nil {
			continue
		}
		switch e := ev.(type) {
		case binmon.CheckpointHit:
			if e.Checkpoint.Hit && (e.Checkpoint.Number == w.errC || e.Checkpoint.Number == w.endC) {
				hit = e.Checkpoint.Number
			}
		case binmon.RegistersEvent:
			regs = e.Registers
		case binmon.Stopped:
			if hit != 0 {
				w.stopped(hit, regs)
			}
			hit, regs = 0, nil
		case binmon.Resumed:
			hit = 0
		}
	}
}

// stopped handles a stop at one of the checkpoints: it reads what the
// report needs and lets the program go on.
func (w *BasicWatch) stopped(cp uint32, regs []binmon.RegisterValue) {
	if w.opt.Lock != nil {
		w.opt.Lock.Lock()
		defer w.opt.Lock.Unlock()
	}
	w.mu.Lock()
	closed := w.closed
	w.count++
	over := w.count > maxBasicEvents
	w.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*w.opt.CallTimeout)
	defer cancel()
	if !closed && !over {
		ev := BasicRunEvent{Kind: BasicRunError}
		var x, fl uint16
		for _, r := range regs {
			switch r.ID {
			case w.regX:
				x = r.Value
			case w.regF:
				fl = r.Value
			}
		}
		switch {
		case cp == w.endC && fl&uint16(FlagC) != 0:
			ev.Kind, ev.Text = BasicRunBreak, "BREAK"
		case cp == w.endC:
			ev.Kind, ev.Text = BasicRunEnd, "END"
		default:
			ev.Err, ev.Text = int(x&0xFF), basicErrorText(int(x&0xFF))
		}
		mem, err := w.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0, End: basicMemTop})
		if err == nil && len(mem) == basicMemTop+1 {
			ev.Line = int(mem[basicCurLin]) | int(mem[basicCurLin+1])<<8
			full := make([]byte, 0x10000)
			copy(full, mem)
			o := w.opt.Vars
			if o == nil {
				o = &defaultWatchVars
			}
			if r, err := basicvars.Read(full, o); err == nil {
				ev.Vars = r
			}
		} else {
			ev.Line = -1
		}
		if w.opt.Notify != nil {
			w.opt.Notify(ev)
		}
		if w.opt.Hold && ev.Kind == BasicRunError {
			return
		}
	}
	_ = w.c.Resume(ctx)
}

// BasicErrorText is the interpreter's message for an error number:
// "?BAD SUBSCRIPT ERROR".
func BasicErrorText(n int) string { return basicErrorText(n) }
