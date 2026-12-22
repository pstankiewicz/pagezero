package debugger

import (
	"context"
	"fmt"

	"pagezero/internal/vice/binmon"
)

// ---- stops on interrupts ----

// InterruptStops chooses which entries into the interrupt vectors stop the
// program. BRK and IRQ share the hardware vector at $FFFE; they are told
// apart by the B flag of the status byte the CPU pushed.
type InterruptStops struct {
	IRQ, NMI, BRK bool
}

func (i InterruptStops) any() bool { return i.IRQ || i.NMI || i.BRK }

type interruptStops = InterruptStops

type interruptState struct {
	want                 InterruptStops
	irqCP, nmiCP         uint32
	irqTarget, nmiTarget uint16
}

// StopOnInterrupts sets which interrupt entries stop the program. A
// checkpoint sits at the code the hardware vectors point to ($FFFA/$FFFE as
// the CPU sees them, so $FE43 and $FF48 with the KERNAL banked in); the
// vectors are read again before every run in case the program changed them
// (RAM under the ROM). An IRQ stop happens 50 or 60 times a second if the
// raster interrupt is on: stopping on every one is rarely what you want
// outside a breakpoint-condition-free hunt for a stray interrupt.
func (s *Session) StopOnInterrupts(ctx context.Context, want InterruptStops) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	s.uninstallInterrupts(cctx, c)
	if !want.any() {
		s.mu.Lock()
		s.irq = interruptState{}
		s.mu.Unlock()
		return nil
	}
	return s.installInterrupts(cctx, c, want)
}

func (s *Session) uninstallInterrupts(ctx context.Context, c *binmon.Client) {
	s.mu.Lock()
	st := s.irq
	delete(s.cps, st.irqCP)
	delete(s.cps, st.nmiCP)
	s.irq.irqCP, s.irq.nmiCP = 0, 0
	s.mu.Unlock()
	for _, n := range []uint32{st.irqCP, st.nmiCP} {
		if n != 0 {
			_ = c.CheckpointDelete(ctx, n)
		}
	}
}

func (s *Session) installInterrupts(ctx context.Context, c *binmon.Client, want InterruptStops) error {
	s.mu.Lock()
	id := s.b.banks[BankCPU]
	s.mu.Unlock()
	v, err := c.MemoryGet(ctx, binmon.MemoryRange{Bank: id, Start: 0xFFFA, End: 0xFFFF})
	if err != nil {
		return err
	}
	st := interruptState{want: want, nmiTarget: uint16(v[0]) | uint16(v[1])<<8, irqTarget: uint16(v[4]) | uint16(v[5])<<8}
	set := func(addr uint16) (uint32, error) {
		cp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: addr, End: addr, Op: binmon.OpExec, Stop: true, Enabled: true})
		return cp.Number, err
	}
	if want.IRQ || want.BRK {
		if st.irqCP, err = set(st.irqTarget); err != nil {
			return err
		}
	}
	if want.NMI {
		if st.nmiCP, err = set(st.nmiTarget); err != nil {
			if st.irqCP != 0 {
				_ = c.CheckpointDelete(ctx, st.irqCP)
			}
			return err
		}
	}
	s.mu.Lock()
	if st.irqCP != 0 {
		s.cps[st.irqCP] = cpOwner{tag: tagIRQ}
	}
	if st.nmiCP != 0 {
		s.cps[st.nmiCP] = cpOwner{tag: tagNMI}
	}
	s.irq = st
	s.mu.Unlock()
	return nil
}

// refreshInterrupts re-reads the vectors and moves the checkpoints if they
// changed. The CPU is stopped.
func (s *Session) refreshInterrupts(ctx context.Context, c *binmon.Client) {
	s.mu.Lock()
	st := s.irq
	id := s.b.banks[BankCPU]
	s.mu.Unlock()
	if !st.want.any() {
		return
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	v, err := c.MemoryGet(cctx, binmon.MemoryRange{Bank: id, Start: 0xFFFA, End: 0xFFFF})
	if err != nil {
		return
	}
	nmi, irq := uint16(v[0])|uint16(v[1])<<8, uint16(v[4])|uint16(v[5])<<8
	if nmi == st.nmiTarget && irq == st.irqTarget {
		return
	}
	s.uninstallInterrupts(cctx, c)
	if err := s.installInterrupts(cctx, c, st.want); err != nil {
		s.report(err)
	}
}

// interruptFrame reads what the CPU pushed on entering an interrupt: the
// status byte, then the return address. brk is the B flag.
func (s *Session) interruptFrame(ctx context.Context, c *binmon.Client, b *binding, regs Registers) (ret uint16, brk bool, ok bool) {
	if regs.SP > 0xFC {
		return 0, false, false
	}
	v, err := s.readCPU(ctx, c, b, 0x0100+uint16(regs.SP)+1, 3)
	if err != nil {
		return 0, false, false
	}
	return uint16(v[1]) | uint16(v[2])<<8, v[0]&FlagB != 0, true
}

// ---- BASIC ----

type basicErrState struct{ cp uint32 }

// StopOnBasicError stops when the BASIC interpreter raises an error while a
// program runs (not in direct mode): a checkpoint in the interpreter's error
// handler, which is entered with the error number in X. The stop carries the
// number, the message and the line (CURLIN).
func (s *Session) StopOnBasicError(ctx context.Context, on bool) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	s.mu.Lock()
	be := s.basicErr
	s.basicErr = nil
	if be != nil {
		delete(s.cps, be.cp)
	}
	s.mu.Unlock()
	if be != nil && be.cp != 0 { // 0: wanted, not set in this VICE
		_ = c.CheckpointDelete(cctx, be.cp)
	}
	if !on {
		return nil
	}
	return s.installBasicErr(cctx, c)
}

func (s *Session) installBasicErr(ctx context.Context, c *binmon.Client) error {
	hook := uint16(basicErrorHook)
	if s.opt.BasicByCurLin {
		hook = basicErrorKernal
	}
	cp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: hook, End: hook, Op: binmon.OpExec, Stop: true, Enabled: true})
	if err != nil {
		return err
	}
	// Not in direct mode: CURLIN's high byte is $FF there.
	cond := fmt.Sprintf("@cpu:$%02x != $ff", basicCurLin+1)
	if s.opt.BasicByCurLin {
		// $E38B is also entered with X = $80 for READY and BREAK
		cond = "(" + cond + ") && (X < $80)"
	}
	if err := c.ConditionSet(ctx, cp.Number, cond); err != nil {
		_ = c.CheckpointDelete(ctx, cp.Number)
		return err
	}
	s.mu.Lock()
	s.cps[cp.Number] = cpOwner{tag: tagBasicErr}
	s.basicErr = &basicErrState{cp: cp.Number}
	s.mu.Unlock()
	return nil
}

// BasicStep runs to the start of the next BASIC line: a checkpoint in the
// interpreter where it starts a line, with no condition. Called while the
// CPU is in machine code (a SYS routine) it stops at the next line the
// interpreter starts after returning.
func (s *Session) BasicStep(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, _, err := s.stoppedClient()
	if err != nil {
		return err
	}
	s.beforeRun(ctx, c)
	op := &operation{kind: opBasicStep}
	return s.runWithTemp(ctx, c, op, func(ctx context.Context) error {
		if s.opt.BasicByCurLin {
			// not in direct mode, where the high byte is $FF
			return s.tempCheckpointOp(ctx, c, op, binmon.OpStore, basicCurLinHi, basicCurLinHi, "A != $ff", tagBasicStep)
		}
		return s.tempCheckpoint(ctx, c, op, basicLineHook, basicLineHook, "", tagBasicStep)
	})
}

// BasicLine reads the BASIC line the interpreter is on (CURLIN, $39/$3A).
// In direct mode (high byte $FF) it returns [ErrNoBasic]. The program must be
// stopped.
func (s *Session) BasicLine(ctx context.Context) (int, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, _, err := s.stoppedClient()
	if err != nil {
		return 0, err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	line := s.readBasicLine(cctx, c, s.bindingForRead())
	if line < 0 {
		return 0, ErrNoBasic
	}
	return line, nil
}

func (s *Session) bindingForRead() *binding {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b
}

// readBasicLine returns the line in CURLIN, or -1 in direct mode or when it
// cannot be read.
func (s *Session) readBasicLine(ctx context.Context, c *binmon.Client, b *binding) int {
	v, err := s.readCPU(ctx, c, b, basicCurLin, 2)
	if err != nil || v[1] == 0xFF {
		return -1
	}
	return int(v[0]) | int(v[1])<<8
}

// basicErrors are the messages of the BASIC V2 interpreter indexed by the
// error number it passes in X (1-based), as listed in the Commodore BASIC
// documentation.
var basicErrors = [...]string{
	1: "TOO MANY FILES", 2: "FILE OPEN", 3: "FILE NOT OPEN", 4: "FILE NOT FOUND",
	5: "DEVICE NOT PRESENT", 6: "NOT INPUT FILE", 7: "NOT OUTPUT FILE", 8: "MISSING FILE NAME",
	9: "ILLEGAL DEVICE NUMBER", 10: "NEXT WITHOUT FOR", 11: "SYNTAX", 12: "RETURN WITHOUT GOSUB",
	13: "OUT OF DATA", 14: "ILLEGAL QUANTITY", 15: "OVERFLOW", 16: "OUT OF MEMORY",
	17: "UNDEF'D STATEMENT", 18: "BAD SUBSCRIPT", 19: "REDIM'D ARRAY", 20: "DIVISION BY ZERO",
	21: "ILLEGAL DIRECT", 22: "TYPE MISMATCH", 23: "STRING TOO LONG", 24: "FILE DATA",
	25: "FORMULA TOO COMPLEX", 26: "CAN'T CONTINUE", 27: "UNDEF'D FUNCTION", 28: "VERIFY", 29: "LOAD",
}

func basicErrorText(n int) string {
	if n >= 1 && n < len(basicErrors) {
		return "?" + basicErrors[n] + " ERROR"
	}
	return fmt.Sprintf("?ERROR %d", n)
}
