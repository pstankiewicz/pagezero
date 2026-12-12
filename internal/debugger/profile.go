package debugger

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"pagezero/internal/profiler"
	"pagezero/internal/vice/binmon"
)

// The profiler and the raster timeline need the CPU stopped for the length of
// a command, and the program to go on running afterwards. They use the
// session's internal hold ([Session.halted]): the CPU is stopped and let go
// again without a stop that the user would see.
//
//   - The profiler is VICE's own ("prof" in the text monitor, VICE 3.8 and
//     later), which counts every cycle while the program runs. The binary
//     monitor cannot send it a command, so it goes through the text monitor,
//     the same connection the stopwatch and the history use.
//   - The raster timeline reads the CPU history of the binary monitor
//     (command 0x86): the last instructions with their cycle counter.

// TextCommander sends a command to the text monitor of a stopped emulator and
// returns its answer. [TextMonitor] is the one for VICE; it is used for the
// profiler's "prof" commands only.
type TextCommander interface {
	Run(ctx context.Context, cmd string) ([]byte, error)
}

// Run sends one profiler command ("prof ..."; nothing else is accepted) to the
// text monitor and returns the answer up to the next prompt. The program must
// be stopped. A failure drops the connection like the other reads do.
func (m *TextMonitor) Run(ctx context.Context, cmd string) ([]byte, error) {
	if !strings.HasPrefix(cmd, "prof ") || len(cmd) > 64 || strings.ContainsAny(cmd, "\r\n\x00") {
		return nil, fmt.Errorf("debugger: %q is not a profiler command", cmd)
	}
	var ans []byte
	err := m.with(ctx, func(conn net.Conn) error {
		if _, err := stopwatchAt(conn); err != nil { // sync: drops the stop banner
			return err
		}
		if _, err := conn.Write([]byte(cmd + "\n")); err != nil {
			return err
		}
		var err error
		ans, err = readUntilPrompt(conn, profileTextMax)
		return err
	})
	return ans, err
}

// profileTextMax bounds one answer of the profiler.
const profileTextMax = 2 << 20

// ErrNoTextMonitor: the emulator was started without its text monitor, which
// the profiler needs.
var ErrNoTextMonitor = errors.New("debugger: the emulator was started without its text monitor")

// ProfileStart starts (or restarts, which clears the counts) VICE's profiler
// and lets the program run on. It returns ErrUnsupported when VICE has no
// profiler.
func (s *Session) ProfileStart(ctx context.Context) error {
	tc := s.opt.Text
	if tc == nil {
		return ErrNoTextMonitor
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	_, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	ans, err := tc.Run(cctx, "prof on")
	if err != nil {
		return err
	}
	if !strings.Contains(string(ans), "Profiling") {
		return fmt.Errorf("%w: %s", ErrUnsupported, truncateText(ans, 100))
	}
	return nil
}

// ProfileCollect reads what the profiler counted so far. When stop is set the
// profiler is switched off afterwards, otherwise it goes on counting. The
// program is stopped for the time of the reads (a few commands) and runs on
// afterwards if it ran before.
func (s *Session) ProfileCollect(ctx context.Context, stop bool) (*profiler.Profile, error) {
	return s.profileCollect(ctx, stop, profiler.Collect, 4)
}

// CoverageCollect reads every instruction the profiler counted (see
// [profiler.CollectAll]) and lets the profiler go on. The program is stopped
// for the time of the reads, one monitor command per function that ran.
func (s *Session) CoverageCollect(ctx context.Context) (*profiler.Profile, error) {
	return s.profileCollect(ctx, false, profiler.CollectAll, 16)
}

func (s *Session) profileCollect(ctx context.Context, stop bool, collect func(context.Context, profiler.Runner) (*profiler.Profile, error), timeouts time.Duration) (*profiler.Profile, error) {
	tc := s.opt.Text
	if tc == nil {
		return nil, ErrNoTextMonitor
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	_, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, timeouts*s.opt.CallTimeout)
	defer cancel()
	p, err := collect(cctx, tc)
	if err != nil {
		if errors.Is(err, profiler.ErrUnsupported) {
			return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
		}
		return nil, err
	}
	if stop {
		if _, err := tc.Run(cctx, "prof off"); err != nil {
			return p, err
		}
	}
	return p, nil
}

func truncateText(b []byte, n int) string {
	return strings.TrimSpace(string(truncate(b, n)))
}

// MinHistory is the history size the raster timeline needs: a full frame of
// two-cycle instructions is 9828 of them, and one more power of two keeps a
// margin.
const MinHistory = 10240

// HistoryCapture is the CPU history read by [Session.CaptureHistory].
type HistoryCapture struct {
	Entries []profiler.Entry
	// CPU is the registers before each instruction, parallel to Entries (the
	// memory heat map replays the instructions with them).
	CPU []CPUState
	// Stop is the raster position of the CPU when the history was read.
	Stop profiler.Stop
}

// CPUState is the registers of the CPU before an instruction ran.
type CPUState struct{ A, X, Y, SP, P uint8 }

// ErrHistoryEmpty: the emulator's history holds too little. It is empty right
// after its size was changed; the program has to run for a while.
var ErrHistoryEmpty = errors.New("debugger: the CPU history is still empty")

// PrepareHistory makes the emulator keep at least want instructions of CPU
// history (the resource MonitorChisLines) and returns how many it keeps. A
// change empties the history, which refills while the program runs. VICE
// without the history command gives [ErrUnsupported].
func (s *Session) PrepareHistory(ctx context.Context, want int) (int, error) {
	if want < 1 || want > binmon.MaxHistoryItems {
		return 0, fmt.Errorf("debugger: history of %d instructions, want 1..%d", want, binmon.MaxHistoryItems)
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return 0, err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	return s.prepareHistoryLocked(cctx, c, want)
}

func (s *Session) prepareHistoryLocked(ctx context.Context, c *binmon.Client, want int) (int, error) {
	have, err := c.ResourceInt(ctx, "MonitorChisLines")
	if err != nil {
		return 0, historyErr(err)
	}
	if have >= want {
		return have, nil
	}
	if err := c.SetResourceInt(ctx, "MonitorChisLines", want); err != nil {
		return 0, historyErr(err)
	}
	s.rwHistoryReset(ctx, c)
	return want, nil
}

func historyErr(err error) error {
	var ce *binmon.CommandError
	if errors.As(err, &ce) && ce.Code == binmon.ErrCodeUnknownCommand {
		return fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	return err
}

// CaptureHistory reads the last n instructions (at most the size [PrepareHistory]
// set) with the raster position of the stop. The program is stopped for the
// read and runs on afterwards if it ran before. It returns [ErrHistoryEmpty]
// when the history holds fewer than two instructions.
func (s *Session) CaptureHistory(ctx context.Context, n int) (HistoryCapture, error) {
	var hc HistoryCapture
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return hc, err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	size, err := s.prepareHistoryLocked(cctx, c, max(n, MinHistory))
	if err != nil {
		return hc, err
	}
	items, err := c.CPUHistoryLoose(cctx, binmon.MemMain, min(n, size))
	if err != nil {
		return hc, historyErr(err)
	}
	s.mu.Lock()
	b := s.b
	s.mu.Unlock()
	// After a rewind the history also holds the abandoned future: only the
	// part after the last cut is this timeline.
	items = s.trustedRaw(items, b.regs)
	if len(items) < 2 {
		return hc, ErrHistoryEmpty
	}
	vals, err := c.Registers(cctx, binmon.MemMain)
	if err != nil {
		return hc, err
	}
	regs, err := b.regs.convert(vals)
	if err != nil {
		return hc, err
	}
	hc.Stop = profiler.Stop{Line: int(regs.Raster), Cycle: int(regs.Cycle), HasRaster: regs.HasRaster}
	hc.Entries = make([]profiler.Entry, 0, len(items))
	for _, it := range items {
		pc, ok := it.Register(b.regs.pc)
		if !ok || len(it.Bytes) == 0 {
			return hc, fmt.Errorf("%w: a history item without PC or opcode", ErrHistoryBad)
		}
		hc.Entries = append(hc.Entries, profiler.Entry{PC: pc, Clock: it.Clock, Opcode: it.Bytes[0]})
		reg := func(id uint8) uint8 { v, _ := it.Register(id); return uint8(v) }
		hc.CPU = append(hc.CPU, CPUState{A: reg(b.regs.a), X: reg(b.regs.x), Y: reg(b.regs.y), SP: reg(b.regs.sp), P: reg(b.regs.fl)})
	}
	return hc, nil
}
