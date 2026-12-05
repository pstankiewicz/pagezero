package sid

import "pagezero/internal/m6502"

// Skipping the KERNAL's wait for a key.
//
// A BASIC tune that has started its player and returned to BASIC leaves the
// CPU at the READY prompt, in the KERNAL's loop that waits for a key. The loop
// is a few instructions that read one byte of RAM and store it; the work of the
// machine (the player, the cursor) is done by interrupts. Running it costs
// about 2 % of a core in real time, so it is skipped like the driver's idle
// loop, but without knowing the ROM: the loop is found by looking at the CPU
// after the boot, and a pass is skipped only when the last pass is known to
// have changed nothing.
//
// A pass is the run from the loop's first instruction back to it. It can be
// repeated without running it when, after it, the registers are the same as
// before, it took the same number of cycles as the one before, it wrote no byte
// of RAM that differed from what was there, and it touched no I/O register
// (anything of the CPU's state that the next pass could see is then the same).
// Whole passes are skipped up to the first cycle an interrupt can be requested or the
// VIC may hold the bus, and the last passes run for real, so the timing is that of
// running the loop.

type cpuRegs struct {
	a, x, y, sp byte
	p           m6502.Flags
}

func regsOf(c *m6502.CPU) cpuRegs { return cpuRegs{c.A, c.X, c.Y, c.SP, c.P} }

// waitLoop is what is known about a loop.
type waitLoop struct {
	ok     bool
	head   uint16 // address of the first instruction of a pass
	length uint64 // cycles of a pass
	// mark is the cycle of the last arrival at the head (0: none yet), and
	// regs, changes and ios the registers and the counters of the machine then.
	mark         uint64
	regs         cpuRegs
	changes, ios uint64
}

// learnWaitLoop looks for the loop the CPU is in now: it runs up to 64
// instructions and takes the first address that is reached twice with the same
// registers, the same number of cycles between the visits and no change of
// RAM or I/O access in between (the machine counts both). It leaves e.wait.ok false when there is none.
func (e *Engine) learnWaitLoop() error {
	m := e.m
	cpu := m.cpu
	e.wait = waitLoop{}
	type visit struct {
		cycle        uint64
		regs         cpuRegs
		changes, ios uint64
	}
	seen := map[uint16]visit{}
	for i := 0; i < 64; i++ {
		pc := cpu.PC
		if v, ok := seen[pc]; ok && v.regs == regsOf(cpu) && v.changes == m.changes && v.ios == m.ios {
			e.wait = waitLoop{ok: true, head: pc, length: cpu.Cycles - v.cycle}
			return nil
		}
		seen[pc] = visit{cpu.Cycles, regsOf(cpu), m.changes, m.ios}
		m.sync()
		cpu.Step()
		if cpu.Jammed {
			return nil
		}
	}
	return nil
}

// tryWaitLoop is called at an instruction boundary of the main loop. It
// returns true when it moved time forward.
func (e *Engine) tryWaitLoop(end uint64) bool {
	w := &e.wait
	cpu := e.m.cpu
	if !w.ok || cpu.PC != w.head || cpu.NMIPending() {
		return false
	}
	m := e.m
	now := cpu.Cycles
	regs := regsOf(cpu)
	if w.mark == 0 || now-w.mark != w.length || regs != w.regs || m.changes != w.changes || m.ios != w.ios {
		w.mark, w.regs, w.changes, w.ios = now, regs, m.changes, m.ios
		return false
	}
	if cpu.IRQ && cpu.P&m6502.FlagI == 0 {
		return false
	}
	// The pass since the mark was clean and as long as the others.
	wake, stall := e.nextWake(end)
	limit := wake
	if stall != never && stall-1 < limit {
		limit = stall - 1
	}
	if limit <= now+w.length {
		return false
	}
	passes := (limit - now) / w.length
	if passes == 0 {
		return false
	}
	cpu.Cycles = now + passes*w.length
	e.waitSkips += passes
	w.mark, w.regs, w.changes, w.ios = cpu.Cycles, regs, m.changes, m.ios
	return true
}
