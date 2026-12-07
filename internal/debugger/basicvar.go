package debugger

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/vice/binmon"
)

// The BASIC variable watchpoint. BASIC keeps its variables in a table between
// the pointers VARTAB, ARYTAB and STREND ($2D-$32), and moves them when it
// creates a variable, so the storage of a variable is looked up at run time:
//
//   - a store watchpoint on the six pointer bytes says when the table moved or
//     grew; the variable is located again and its watch moved;
//   - a store watchpoint on the variable's value bytes says when it may have
//     changed; the value is compared with the last one seen (a string by its
//     characters, not its descriptor) and the program goes on when it is the
//     same, so storing the same value, or BASIC moving the table, does not
//     stop it.
//
// The block move that BASIC's ROM does to make room for a new variable writes
// the arrays on its way; hits while the PC is in the ROM's move routines are
// ignored.

type basicVarState struct {
	ref    basicvars.Ref
	place  basicvars.Place
	found  bool
	sig    []byte // the last value seen; nil while the variable does not exist
	ptrNum uint32
	valNum uint32
	tabNum uint32 // a watch on the whole table while the variable does not exist
	// A change is reported at the next statement, when a multi-byte value is
	// complete: pending is set from the first store, hooks are the
	// checkpoints at the interpreter's statement boundaries, and pendingLine
	// the BASIC line that did the store.
	pending     bool
	pendingLine int
	hooks       []uint32
}

type bvHit struct {
	p   *point
	num uint32
}

// BasicVarSpec describes a BASIC variable watchpoint.
type BasicVarSpec struct {
	// Var is the variable as BASIC writes it: "A", "N%", "NAME$", "A(3)".
	Var       string
	Ignore    int
	Disabled  bool
	Condition string // not supported: must be empty
}

// ROM routines that move memory (BLTUC and its neighbours).
const (
	romMoveLo = 0xA3A0
	romMoveHi = 0xA400
	ptrFirst  = 0x2D
	ptrLast   = 0x32
	maxTable  = 0xFFFF
)

// AddBasicVarWatch adds a watchpoint that stops when a BASIC variable
// changes. The variable need not exist yet. The stop carries the BASIC line
// that was running.
func (s *Session) AddBasicVarWatch(ctx context.Context, spec BasicVarSpec) (Point, error) {
	if spec.Ignore < 0 || spec.Ignore > maxIgnore {
		return Point{}, fmt.Errorf("debugger: ignore count %d out of range", spec.Ignore)
	}
	if spec.Condition != "" {
		return Point{}, errors.New("debugger: a BASIC variable watch takes no condition")
	}
	ref, err := basicvars.ParseRef(spec.Var)
	if err != nil {
		return Point{}, err
	}
	p := &point{Point: Point{Kind: PointBasicVar, Var: ref.String(), Ignore: spec.Ignore, Enabled: !spec.Disabled}}
	p.bv = &basicVarState{ref: ref}
	return s.addPoint(ctx, p)
}

// basicMemory reads the BASIC variable table into a 64 KiB image (only the
// pointers and the table are filled in). The CPU must be halted.
func (s *Session) basicMemory(ctx context.Context, c *binmon.Client) ([]byte, error) {
	s.mu.Lock()
	b := s.b
	s.mu.Unlock()
	zp, err := s.readCPU(ctx, c, b, ptrFirst, 6)
	if err != nil {
		return nil, err
	}
	w := func(i int) int { return int(zp[i]) | int(zp[i+1])<<8 }
	vt, at, se := w(0), w(2), w(4)
	if vt > at || at > se || vt < 0x0200 || se-vt > maxTable {
		return nil, basicvars.ErrPointers
	}
	mem := make([]byte, 0x10000)
	copy(mem[ptrFirst:], zp)
	if se > vt {
		tab, err := s.readCPU(ctx, c, b, uint16(vt), min(se-vt, 0x10000-vt))
		if err != nil {
			return nil, err
		}
		copy(mem[vt:], tab)
	}
	return mem, nil
}

// bvSignature is the value of the variable at its place: the bytes, and for a
// string its characters instead of its address.
func (s *Session) bvSignature(ctx context.Context, c *binmon.Client, mem []byte, p basicvars.Place, kind basicvars.Kind) []byte {
	raw := append([]byte(nil), mem[p.Addr:int(p.Addr)+p.Size]...)
	if kind != basicvars.String {
		return raw
	}
	n := int(raw[0])
	addr := int(raw[1]) | int(raw[2])<<8
	sig := []byte{raw[0]}
	if n > 0 && addr+n <= 0x10000 {
		s.mu.Lock()
		b := s.b
		s.mu.Unlock()
		if data, err := s.readCPU(ctx, c, b, uint16(addr), n); err == nil {
			sig = append(sig, data...)
		}
	}
	return sig
}

// installBasicVar sets the checkpoints of a BASIC variable watch. The CPU is
// halted.
func (s *Session) installBasicVar(ctx context.Context, c *binmon.Client, p *point, created *[]uint32) error {
	bv := p.bv
	cp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: ptrFirst, End: ptrLast, Op: binmon.OpStore, Stop: true, Enabled: p.Enabled})
	if err != nil {
		return err
	}
	*created = append(*created, cp.Number)
	bv.ptrNum, bv.valNum, bv.found, bv.sig = cp.Number, 0, false, nil
	bv.pending, bv.hooks, bv.tabNum = false, nil, 0
	if mem, err := s.basicMemory(ctx, c); err == nil {
		if pl, err := basicvars.Locate(mem, bv.ref); err == nil {
			vcp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: pl.Addr, End: pl.Addr + uint16(pl.Size-1), Op: binmon.OpStore, Stop: true, Enabled: p.Enabled})
			if err != nil {
				return err
			}
			*created = append(*created, vcp.Number)
			bv.place, bv.found, bv.valNum = pl, true, vcp.Number
			bv.sig = s.bvSignature(ctx, c, mem, pl, bv.ref.Kind)
		}
	}
	bv.tabNum = 0
	if !bv.found {
		if mem, err := s.basicMemory(ctx, c); err == nil {
			if vt, se := wordAt(mem, basicvars.VARTAB), wordAt(mem, basicvars.STREND); se > vt {
				tcp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: uint16(vt), End: uint16(se - 1), Op: binmon.OpStore, Stop: true, Enabled: p.Enabled})
				if err != nil {
					return err
				}
				*created = append(*created, tcp.Number)
				bv.tabNum = tcp.Number
			}
		}
	}
	s.mu.Lock()
	p.Start, p.End = 0, 0
	if bv.found {
		p.Start, p.End = bv.place.Addr, bv.place.Addr+uint16(bv.place.Size-1)
	}
	s.mu.Unlock()
	return nil
}

func wordAt(mem []byte, a int) int { return int(mem[a]) | int(mem[a+1])<<8 }

// refreshTabWatch watches the table as it is now, while the variable does
// not exist: its entry is written there when BASIC creates it.
func (s *Session) refreshTabWatch(ctx context.Context, c *binmon.Client, p *point, mem []byte) {
	bv := p.bv
	s.dropCP(ctx, c, p, &bv.tabNum)
	vt, se := wordAt(mem, basicvars.VARTAB), wordAt(mem, basicvars.STREND)
	if se <= vt {
		return
	}
	cp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: uint16(vt), End: uint16(se - 1), Op: binmon.OpStore, Stop: true, Enabled: p.Enabled})
	if err != nil {
		s.report(fmt.Errorf("BASIC variable %s: %w", bv.ref, err))
		return
	}
	s.mu.Lock()
	bv.tabNum = cp.Number
	p.nums = append(p.nums, cp.Number)
	s.cps[cp.Number] = cpOwner{tagUser, p.ID}
	s.mu.Unlock()
}

// basicVarHit handles a hit of one of the two checkpoints of a BASIC variable
// watch (on the event loop, the CPU halted) and says whether the variable
// changed.
func (s *Session) basicVarHit(ctx context.Context, c *binmon.Client, b *binding, p *point, num uint32, regs Registers) bool {
	bv := p.bv
	mem, err := s.basicMemory(ctx, c)
	if err != nil {
		return false // the table is in an unusable state, mid-update
	}
	pl, err := basicvars.Locate(mem, bv.ref)
	if err != nil {
		if bv.found {
			s.dropBasicVarStorage(ctx, c, p)
		}
		s.refreshTabWatch(ctx, c, p, mem)
		return false
	}
	if bv.tabNum != 0 {
		s.dropCP(ctx, c, p, &bv.tabNum) // it exists now: watch its value instead
	}
	if !bv.found || pl != bv.place {
		// The table grew or moved (or the variable was just created): follow
		// the storage. A new variable has not been assigned yet; its first
		// store is a change.
		if !bv.found {
			bv.sig = nil
		}
		s.moveBasicVar(ctx, c, p, pl)
		if !s.isHook(bv, num) {
			return false
		}
	}
	if s.isHook(bv, num) {
		s.dropHooks(ctx, c, p)
		bv.pending = false
		sig := s.bvSignature(ctx, c, mem, pl, bv.ref.Kind)
		if bv.sig != nil && bytes.Equal(sig, bv.sig) {
			return false
		}
		bv.sig = sig
		return true
	}
	if num == bv.ptrNum {
		return false // a pointer was stored; the value was not
	}
	if regs.PC >= romMoveLo && regs.PC < romMoveHi {
		return false // BASIC is moving memory, not assigning
	}
	sig := s.bvSignature(ctx, c, mem, pl, bv.ref.Kind)
	if bv.sig != nil && bytes.Equal(sig, bv.sig) {
		return false
	}
	if !bv.pending {
		// Wait for the statement to finish: a float is stored byte by byte.
		bv.pending = true
		bv.pendingLine = s.readBasicLine(ctx, c, b)
		s.installHooks(ctx, c, p)
	}
	return false
}

func (s *Session) isHook(bv *basicVarState, num uint32) bool {
	for _, h := range bv.hooks {
		if h == num {
			return true
		}
	}
	return false
}

// The interpreter's statement boundary (NEWSTT) and the direct mode loop it
// returns to when the program ends.
const basicMainLoop = 0xA480

func (s *Session) installHooks(ctx context.Context, c *binmon.Client, p *point) {
	bv := p.bv
	add := func(spec binmon.CheckpointSpec) {
		cp, err := c.CheckpointSet(ctx, spec)
		if err != nil {
			s.report(fmt.Errorf("BASIC variable %s: %w", bv.ref, err))
			return
		}
		s.mu.Lock()
		bv.hooks = append(bv.hooks, cp.Number)
		p.nums = append(p.nums, cp.Number)
		s.cps[cp.Number] = cpOwner{tagUser, p.ID}
		s.mu.Unlock()
	}
	if s.opt.BasicByCurLin {
		add(binmon.CheckpointSpec{Start: basicCurLinHi, End: basicCurLinHi, Op: binmon.OpStore, Stop: true, Enabled: true})
	} else {
		add(binmon.CheckpointSpec{Start: basicLineHook, End: basicLineHook, Op: binmon.OpExec, Stop: true, Enabled: true})
	}
	add(binmon.CheckpointSpec{Start: basicMainLoop, End: basicMainLoop, Op: binmon.OpExec, Stop: true, Enabled: true})
}

func (s *Session) dropHooks(ctx context.Context, c *binmon.Client, p *point) {
	for _, h := range append([]uint32(nil), p.bv.hooks...) {
		n := h
		s.dropCP(ctx, c, p, &n)
	}
	s.mu.Lock()
	p.bv.hooks = nil
	s.mu.Unlock()
}

// moveBasicVar points the value checkpoint at a new place.
func (s *Session) moveBasicVar(ctx context.Context, c *binmon.Client, p *point, pl basicvars.Place) {
	bv := p.bv
	s.dropValueCP(ctx, c, p)
	cp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: pl.Addr, End: pl.Addr + uint16(pl.Size-1), Op: binmon.OpStore, Stop: true, Enabled: p.Enabled})
	if err != nil {
		s.report(fmt.Errorf("BASIC variable %s: %w", bv.ref, err))
		return
	}
	s.mu.Lock()
	bv.place, bv.found, bv.valNum = pl, true, cp.Number
	p.nums = append(p.nums, cp.Number)
	s.cps[cp.Number] = cpOwner{tagUser, p.ID}
	p.Start, p.End = pl.Addr, pl.Addr+uint16(pl.Size-1)
	s.mu.Unlock()
	s.emit(Event{Kind: EventPointsChanged, State: s.State()})
}

// dropBasicVarStorage forgets the storage of a variable that no longer exists
// (CLR, NEW or a new program).
func (s *Session) dropBasicVarStorage(ctx context.Context, c *binmon.Client, p *point) {
	s.dropValueCP(ctx, c, p)
	s.mu.Lock()
	p.bv.found, p.bv.sig = false, nil
	p.Start, p.End = 0, 0
	s.mu.Unlock()
	s.emit(Event{Kind: EventPointsChanged, State: s.State()})
}

func (s *Session) dropValueCP(ctx context.Context, c *binmon.Client, p *point) {
	s.dropCP(ctx, c, p, &p.bv.valNum)
}

// dropCP deletes one of the point's checkpoints and clears its number.
func (s *Session) dropCP(ctx context.Context, c *binmon.Client, p *point, num *uint32) {
	if *num == 0 {
		return
	}
	n := *num
	_ = c.CheckpointDelete(ctx, n)
	s.mu.Lock()
	delete(s.cps, n)
	for i, x := range p.nums {
		if x == n {
			p.nums = append(p.nums[:i], p.nums[i+1:]...)
			break
		}
	}
	*num = 0
	s.mu.Unlock()
}
