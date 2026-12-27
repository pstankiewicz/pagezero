package debugger

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"pagezero/internal/vice/binmon"
)

// PointKind says what a [Point] is.
type PointKind int

// Kinds of points.
const (
	PointBreak     PointKind = iota // stops before an instruction runs
	PointWatch                      // stops after an access to memory
	PointBasicLine                  // stops when the BASIC interpreter starts a line
	PointBasicVar                   // stops when a BASIC variable changes
)

// Point is a breakpoint, watchpoint, logpoint (a breakpoint with Log set) or
// BASIC line breakpoint, as seen by the caller. It is a snapshot.
type Point struct {
	ID   int
	Kind PointKind

	// PointBreak: the addresses (several when a source line compiled to code
	// in more than one place) and, when set from a source line, which.
	Addrs []uint16
	File  string
	Line  int
	// PointBasicLine: the BASIC line number.
	BasicLine int
	// PointWatch: the range and what triggers it (binmon.OpLoad, OpStore,
	// OpExec).
	Start, End uint16
	Mode       binmon.CPUOp

	// PointBasicVar: the variable as written ("A$", "B%(1,2)") and where its
	// storage is now (zero Start and End while it does not exist).
	Var string

	Condition string // VICE monitor expression, checked by VICE
	Ignore    int    // hits to skip before stopping (counted by the session)
	Log       string // logpoint template: print and go on, see FormatLog
	Enabled   bool
	// Space is the CPU a breakpoint is for: the computer, or a drive's
	// (binmon.MemDrive8 ...), whose addresses are the drive's.
	Space binmon.MemSpace
	Hits  int    // hits so far (those VICE reported)
	Err   string // why the point is not set in VICE (empty when it is, or waiting)
}

// IsLog reports whether the point prints instead of stopping.
func (p Point) IsLog() bool { return p.Log != "" }

// BreakpointSpec describes a breakpoint to add. Exactly one location is used,
// in this order: File and Line (through the session's Lines, or with Basic
// through BasicLines), Basic with BasicLine, else Addr.
type BreakpointSpec struct {
	Addr      uint16
	File      string
	Line      int
	Basic     bool
	BasicLine int

	Condition string
	Ignore    int
	// Log makes it a logpoint: when hit, the template is formatted, sent as
	// an EventLog and the program goes on. Each hit costs a stop and a resume
	// of the emulation (VICE has no non-stopping checkpoint with output), so
	// a logpoint in a hot loop slows the program down a lot.
	Log      string
	Disabled bool
	// Space puts the breakpoint on a drive's CPU (binmon.MemDrive8 ...):
	// Addr is the drive's address, and File and Line are looked up in
	// Options.DriveLines. Not with Basic.
	Space binmon.MemSpace
}

// WatchSpec describes a watchpoint.
type WatchSpec struct {
	Addr      uint16
	Len       int // bytes from Addr; 0 means 1
	Mode      binmon.CPUOp
	Condition string
	Ignore    int
	Disabled  bool
}

type point struct {
	Point
	nums      []uint32 // checkpoint numbers in VICE
	bv        *basicVarState
	installed bool
}

type tag uint8

const (
	tagUser tag = iota
	tagTemp
	tagStart
	tagRaster
	tagIRQ
	tagNMI
	tagBasicStep
	tagBasicErr
	tagWriteCount // the non-stopping checkpoints of the exact write count
	tagPreload    // BASIC's RUN: the preload goes into RAM, then the program goes on
)

type cpOwner struct {
	tag   tag
	point int
}

// Addresses of the BASIC V2 ROM that the BASIC hooks use. They are facts about
// the interpreter, from the C64 Studio plugin: NEWSTT starts a statement
// line after storing the line number in CURLIN ($39/$3A, high byte $FF in
// direct mode), and $A437 is the error handler entered with X = error number.
const (
	basicLineHook  = 0xA7D8
	basicErrorHook = 0xA437
	// With Options.BasicByCurLin: the high byte of CURLIN is stored once per
	// line (NEWSTT, and RETURN restoring it), and $E38B is the KERNAL's
	// error message routine, where IERROR ($0300) points by default; X holds
	// the error number there too.
	basicCurLinHi    = 0x3A
	basicErrorKernal = 0xE38B
	basicCurLin      = 0x39
	maxIgnore        = 0xFFFF
	maxPoints        = 512
)

func (s *Session) lines() Lines { return s.srcLines() }

// AddBreakpoint adds a breakpoint, logpoint or BASIC line breakpoint. The
// program may be running (it is paused for the command). A source line
// without code gives [ErrNoCode].
func (s *Session) AddBreakpoint(ctx context.Context, spec BreakpointSpec) (Point, error) {
	if spec.Ignore < 0 || spec.Ignore > maxIgnore {
		return Point{}, fmt.Errorf("debugger: ignore count %d out of range", spec.Ignore)
	}
	cond, err := binmon.ValidateCondition(spec.Condition)
	if err != nil {
		return Point{}, err
	}
	if spec.Log != "" {
		if err := checkLogTemplate(spec.Log); err != nil {
			return Point{}, err
		}
	}
	if spec.Space != binmon.MemMain && (!IsDrive(spec.Space) || spec.Basic) {
		return Point{}, fmt.Errorf("debugger: a breakpoint cannot be in memory space %d", spec.Space)
	}
	p := &point{Point: Point{Kind: PointBreak, Condition: cond, Ignore: spec.Ignore, Log: spec.Log, Enabled: !spec.Disabled, Space: spec.Space}}
	switch {
	case spec.File != "" && IsDrive(spec.Space):
		l := s.driveLines()
		if l == nil {
			return Point{}, ErrNoLines
		}
		addrs := dedupe(l.AddrsOf(spec.File, spec.Line))
		if len(addrs) == 0 {
			return Point{}, ErrNoCode
		}
		p.Addrs, p.File, p.Line = addrs, spec.File, spec.Line
	case spec.File != "" && spec.Basic:
		if s.basicSrcLines() == nil {
			return Point{}, ErrNoLines
		}
		addrs := s.basicSrcLines().AddrsOf(spec.File, spec.Line)
		if len(addrs) == 0 {
			return Point{}, ErrNoCode
		}
		p.Kind, p.BasicLine, p.File, p.Line = PointBasicLine, int(addrs[0]), spec.File, spec.Line
	case spec.File != "":
		if s.srcLines() == nil {
			return Point{}, ErrNoLines
		}
		addrs := dedupe(s.srcLines().AddrsOf(spec.File, spec.Line))
		if len(addrs) == 0 {
			return Point{}, ErrNoCode
		}
		p.Addrs, p.File, p.Line = addrs, spec.File, spec.Line
	case spec.Basic:
		if spec.BasicLine < 0 || spec.BasicLine > 0xFFFF {
			return Point{}, fmt.Errorf("debugger: BASIC line %d out of range", spec.BasicLine)
		}
		p.Kind, p.BasicLine = PointBasicLine, spec.BasicLine
	default:
		p.Addrs = []uint16{spec.Addr}
	}
	if p.Kind == PointBasicLine && cond != "" {
		return Point{}, errors.New("debugger: a BASIC line breakpoint takes no condition (ignore counts do)")
	}
	return s.addPoint(ctx, p)
}

// AddWatchpoint adds a read, write or execute watchpoint on a range.
func (s *Session) AddWatchpoint(ctx context.Context, spec WatchSpec) (Point, error) {
	n := spec.Len
	if n == 0 {
		n = 1
	}
	if n < 0 || int(spec.Addr)+n > 0x10000 {
		return Point{}, fmt.Errorf("debugger: watch range %s+%d does not fit", hex4(spec.Addr), n)
	}
	if spec.Mode < 1 || spec.Mode > 7 {
		return Point{}, fmt.Errorf("debugger: invalid watch mode %d", spec.Mode)
	}
	if spec.Ignore < 0 || spec.Ignore > maxIgnore {
		return Point{}, fmt.Errorf("debugger: ignore count %d out of range", spec.Ignore)
	}
	cond, err := binmon.ValidateCondition(spec.Condition)
	if err != nil {
		return Point{}, err
	}
	p := &point{Point: Point{
		Kind: PointWatch, Start: spec.Addr, End: spec.Addr + uint16(n-1), Mode: spec.Mode,
		Condition: cond, Ignore: spec.Ignore, Enabled: !spec.Disabled,
	}}
	return s.addPoint(ctx, p)
}

func dedupe(a []uint16) []uint16 {
	seen := map[uint16]bool{}
	var out []uint16
	for _, v := range a {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (s *Session) addPoint(ctx context.Context, p *point) (Point, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	if len(s.points) >= maxPoints {
		s.mu.Unlock()
		return Point{}, fmt.Errorf("debugger: at most %d points", maxPoints)
	}
	if s.state == Exited {
		s.mu.Unlock()
		return Point{}, ErrExited
	}
	deferred := p.Kind == PointWatch && s.startWait
	s.mu.Unlock()
	if !deferred {
		c, release, err := s.halted(ctx)
		defer release()
		if err != nil {
			return Point{}, err
		}
		if IsDrive(p.Space) {
			cctx, cancel := s.callCtx(ctx)
			err := checkDrive(cctx, c, p.Space)
			cancel()
			if err != nil {
				return Point{}, err
			}
		}
		if err := s.install(ctx, c, p); err != nil {
			return Point{}, err
		}
	}
	s.mu.Lock()
	p.ID = s.nextID
	s.nextID++
	for _, n := range p.nums {
		s.cps[n] = cpOwner{tagUser, p.ID}
	}
	s.points[p.ID] = p
	out := p.snapshot()
	s.mu.Unlock()
	s.emit(Event{Kind: EventPointsChanged, State: s.State()})
	return out, nil
}

func (p *point) snapshot() Point {
	out := p.Point
	out.Addrs = append([]uint16(nil), p.Addrs...)
	return out
}

// basicStoreCond is the condition of a store to $3A: the low byte is in
// place, and the byte being stored is still in A, so it does not matter
// whether VICE tests the condition before or after the write.
func basicStoreCond(line int) string {
	return fmt.Sprintf("(@cpu:$%02x == $%02x) && (A == $%02x)", basicCurLin, line&0xFF, line>>8)
}

func basicCond(line int) string {
	return fmt.Sprintf("(@cpu:$%02x == $%02x) && (@cpu:$%02x == $%02x)", basicCurLin, line&0xFF, basicCurLin+1, line>>8)
}

// install sets the point's checkpoints in VICE (the CPU must be halted). On
// failure nothing stays set.
func (s *Session) install(ctx context.Context, c *binmon.Client, p *point) error {
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	var created []uint32
	fail := func(err error) error {
		for _, n := range created {
			_ = c.CheckpointDelete(cctx, n)
		}
		s.mu.Lock()
		p.nums, p.installed = nil, false
		p.Err = err.Error()
		s.mu.Unlock()
		return err
	}
	set := func(start, end uint16, op binmon.CPUOp, cond string) error {
		cp, err := c.CheckpointSet(cctx, binmon.CheckpointSpec{Start: start, End: end, Op: op, Stop: true, Enabled: p.Enabled, Space: p.Space})
		if err != nil {
			return err
		}
		created = append(created, cp.Number)
		if IsDrive(p.Space) {
			s.mu.Lock()
			s.driveCPs[cp.Number] = true
			s.mu.Unlock()
		}
		if cond != "" {
			// VICE reads the register names of a condition as the default
			// device's registers.
			if err := s.syncDevice(cctx, p.Space); err != nil {
				return err
			}
			if err := c.ConditionSet(cctx, cp.Number, cond); err != nil {
				return fmt.Errorf("VICE did not accept the condition %q: %w", cond, err)
			}
		}
		return nil
	}
	var err error
	switch p.Kind {
	case PointBreak:
		for _, a := range p.Addrs {
			if err = set(a, a, binmon.OpExec, p.Condition); err != nil {
				return fail(err)
			}
		}
	case PointWatch:
		if err = set(p.Start, p.End, p.Mode, p.Condition); err != nil {
			return fail(err)
		}
	case PointBasicVar:
		if err = s.installBasicVar(cctx, c, p, &created); err != nil {
			return fail(err)
		}
	case PointBasicLine:
		if s.opt.BasicByCurLin {
			err = set(basicCurLinHi, basicCurLinHi, binmon.OpStore, basicStoreCond(p.BasicLine))
		} else {
			err = set(basicLineHook, basicLineHook, binmon.OpExec, basicCond(p.BasicLine))
		}
		if err != nil {
			return fail(err)
		}
	}
	s.mu.Lock()
	p.nums, p.installed, p.Err = created, true, ""
	s.mu.Unlock()
	return nil
}

// uninstall deletes the point's checkpoints (best effort).
func (s *Session) uninstall(ctx context.Context, c *binmon.Client, p *point) {
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	s.mu.Lock()
	for _, n := range p.nums {
		delete(s.cps, n)
	}
	nums := p.nums
	p.nums, p.installed = nil, false
	s.mu.Unlock()
	for _, n := range nums {
		_ = c.CheckpointDelete(cctx, n)
	}
}

func (s *Session) lookup(id int) (*point, error) {
	p := s.points[id]
	if p == nil {
		return nil, ErrNoSuchPoint
	}
	return p, nil
}

// RemovePoint deletes a point.
func (s *Session) RemovePoint(ctx context.Context, id int) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	p, err := s.lookup(id)
	installed := err == nil && p.installed
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if installed {
		c, release, err := s.halted(ctx)
		defer release()
		if err != nil {
			return err
		}
		s.uninstall(ctx, c, p)
	}
	s.mu.Lock()
	delete(s.points, id)
	s.mu.Unlock()
	s.emit(Event{Kind: EventPointsChanged, State: s.State()})
	return nil
}

// SetPointEnabled enables or disables a point without losing its hit count.
func (s *Session) SetPointEnabled(ctx context.Context, id int, enabled bool) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	p, err := s.lookup(id)
	var nums []uint32
	if err == nil {
		p.Enabled = enabled
		nums = append(nums, p.nums...)
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if len(nums) > 0 {
		c, release, err := s.halted(ctx)
		defer release()
		if err != nil {
			return err
		}
		cctx, cancel := s.callCtx(ctx)
		defer cancel()
		for _, n := range nums {
			if err := c.CheckpointToggle(cctx, n, enabled); err != nil {
				return err
			}
		}
	}
	s.emit(Event{Kind: EventPointsChanged, State: s.State()})
	return nil
}

// SetPointCondition changes the condition. VICE cannot clear a condition, so
// the checkpoints are set again.
func (s *Session) SetPointCondition(ctx context.Context, id int, cond string) error {
	cond, err := binmon.ValidateCondition(cond)
	if err != nil {
		return err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	p, err := s.lookup(id)
	installed, old := false, ""
	if err == nil {
		if p.Kind == PointBasicLine && cond != "" {
			s.mu.Unlock()
			return errors.New("debugger: a BASIC line breakpoint takes no condition")
		}
		installed, old = p.installed, p.Condition
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if installed {
		c, release, err := s.halted(ctx)
		defer release()
		if err != nil {
			return err
		}
		s.uninstall(ctx, c, p)
		s.setCondition(p, cond)
		if err := s.install(ctx, c, p); err != nil {
			s.setCondition(p, old)
			_ = s.install(ctx, c, p) // put the old one back
			s.registerOwners(p)
			return err
		}
	} else {
		s.mu.Lock()
		p.Condition = cond
		s.mu.Unlock()
	}
	s.registerOwners(p)
	s.emit(Event{Kind: EventPointsChanged, State: s.State()})
	return nil
}

func (s *Session) setCondition(p *point, cond string) {
	s.mu.Lock()
	p.Condition = cond
	s.mu.Unlock()
}

func (s *Session) registerOwners(p *point) {
	s.mu.Lock()
	for _, n := range p.nums {
		s.cps[n] = cpOwner{tagUser, p.ID}
	}
	s.mu.Unlock()
}

// SetPointIgnore sets the number of hits to skip. It applies at once and does
// not touch VICE.
func (s *Session) SetPointIgnore(id, n int) error {
	if n < 0 || n > maxIgnore {
		return fmt.Errorf("debugger: ignore count %d out of range", n)
	}
	s.mu.Lock()
	p, err := s.lookup(id)
	if err == nil {
		p.Ignore = n
		p.Hits = 0
	}
	s.mu.Unlock()
	if err == nil {
		s.emit(Event{Kind: EventPointsChanged, State: s.State()})
	}
	return err
}

// SetPointLog turns a breakpoint into a logpoint or back (empty template).
func (s *Session) SetPointLog(id int, template string) error {
	if template != "" {
		if err := checkLogTemplate(template); err != nil {
			return err
		}
	}
	s.mu.Lock()
	p, err := s.lookup(id)
	if err == nil {
		p.Log = template
	}
	s.mu.Unlock()
	if err == nil {
		s.emit(Event{Kind: EventPointsChanged, State: s.State()})
	}
	return err
}

// Points lists the points ordered by id.
func (s *Session) Points() []Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Point, 0, len(s.points))
	for _, p := range s.points {
		out = append(out, p.snapshot())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// forgetInstalledLocked drops every checkpoint number the session knows
// (they belong to a VICE that is gone) and marks every point not installed.
// What is wanted stays: the interrupt stops, the BASIC error stop (with no
// number) and the write count (with its counts so far), so that reinstallAll
// can set them again. It is idempotent. The caller holds mu.
func (s *Session) forgetInstalledLocked() {
	s.cps = map[uint32]cpOwner{}
	for _, p := range s.points {
		p.nums, p.installed = nil, false
	}
	s.startCP = 0
	s.preloadCP, s.preload = 0, nil
	s.op = nil
	s.irq = interruptState{want: s.irq.want}
	if s.basicErr != nil {
		s.basicErr = &basicErrState{}
	}
	if wc := s.wc; wc != nil {
		for i := range wc.nums {
			wc.nums[i] = 0
			wc.base[i] += wc.last[i]
			wc.last[i] = 0
		}
	}
}

// reinstallAll sets every checkpoint of the session again (after a new VICE
// has been attached; checkpoint numbers start from scratch there). The caller
// holds opMu and the CPU is halted.
func (s *Session) reinstallAll(ctx context.Context, c *binmon.Client) {
	s.mu.Lock()
	s.forgetInstalledLocked()
	pts := make([]*point, 0, len(s.points))
	for _, p := range s.points {
		pts = append(pts, p)
	}
	startWait := s.startWait
	irq := s.irq
	be := s.basicErr
	s.basicErr = nil
	s.mu.Unlock()
	sort.Slice(pts, func(i, j int) bool { return pts[i].ID < pts[j].ID })
	for _, p := range pts {
		if p.Kind == PointWatch && startWait {
			continue
		}
		if err := s.install(ctx, c, p); err != nil {
			s.report(fmt.Errorf("point %d: %w", p.ID, err))
			continue
		}
		s.registerOwners(p)
	}
	if irq.want.any() {
		if err := s.installInterrupts(ctx, c, irq.want); err != nil {
			s.report(err)
		}
	}
	if be != nil {
		if err := s.installBasicErr(ctx, c); err != nil {
			s.report(err)
		}
	}
	s.reinstallWriteCount(ctx, c)
}
