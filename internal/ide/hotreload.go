package ide

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice/binmon"
)

// Apply Changes to Running Program rebuilds the program that runs in VICE and
// writes only the bytes that changed into the emulator's memory: no reset, the
// breakpoints stay and the program goes on from where it was (or from an
// address the user gave). It replaced the older Hot Reload command, which
// restarted the program on its own when a change was unsafe.
//
// It is safe only when nothing the program is doing at that moment can see
// half of a change. The rules, checked in this order (see docs/manual.md,
// "Apply Changes to Running Program"):
//
//   - the build is a plain PRG of machine code, not packed (BASIC, disks,
//     tapes, cartridges and packed programs are refused);
//   - the layout is the same: load address, size, segments, and every label
//     inside the program at the address it had (a moved label means code
//     shifted, and a return address on the stack or a vector the program set
//     could point into the middle of an instruction);
//   - no change is in a segment the tool marks as written by the program
//     (ld65's rw, bss and zp segments);
//   - at the moment of the write, with the CPU held: the PC is not inside a
//     changed range, the PC is not inside an interrupt handler that changed
//     (the targets of the IRQ, BRK and NMI vectors at $0314-$0319 and
//     $FFFA-$FFFF), and the program has not changed the bytes since they were
//     loaded (they are data it writes to).
//
// The two data rules can be overridden (ReloadOptions.Force); the others
// cannot. An unsafe change is never written and never restarts the program:
// the outcome says why (KindReloadRefused), so the user can choose Restart
// Program.

// ReloadReason says why Apply Changes refused a change.
type ReloadReason int

// The reasons. New ones are added at the end: the values are compared by
// tests and kept in the Problems entry.
const (
	ReloadOK          ReloadReason = iota // possible
	ReloadNoImage                         // the running program is not a plain PRG (a disk, a cartridge or a BASIC extension)
	ReloadBASIC                           // a BASIC program: its text is tokenised with pointers into program memory
	ReloadLoadAddress                     // the program loads at another address
	ReloadSize                            // the program grew or shrank
	ReloadSegments                        // the segments moved or changed their size
	ReloadPacked                          // the PRG is packed: memory holds what its unpacker made of it
	ReloadLabelMoved                      // a label of the program moved (Detail, At: old address, To: new)
	ReloadPC                              // the CPU stopped inside a changed range (At: the PC)
	ReloadIRQ                             // the CPU stopped inside an interrupt handler that changed (At: the PC, To: the handler)
	ReloadWritable                        // a change is in a segment the program writes to (Detail: the segment, At: the address)
	ReloadRuntimeData                     // the program changed the bytes since they were loaded (At: the address)
)

// Forceable reports whether the user may write the change anyway: the data
// rules only.
func (r ReloadReason) Forceable() bool { return r == ReloadWritable || r == ReloadRuntimeData }

// reasonIDs name the reasons in the Problems entry (see ReloadReasonByID).
var reasonIDs = [...]string{
	ReloadOK: "ok", ReloadNoImage: "image", ReloadBASIC: "basic", ReloadLoadAddress: "load", ReloadSize: "size",
	ReloadSegments: "segments", ReloadPacked: "packed", ReloadLabelMoved: "label", ReloadPC: "pc", ReloadIRQ: "irq",
	ReloadWritable: "writable", ReloadRuntimeData: "runtime",
}

// ID is the short name of the reason.
func (r ReloadReason) ID() string {
	if r >= 0 && int(r) < len(reasonIDs) {
		return reasonIDs[r]
	}
	return "image"
}

// ReloadReasonByID is the reason of an ID; ReloadNoImage for an unknown one.
func ReloadReasonByID(id string) ReloadReason {
	for i, s := range reasonIDs {
		if s == id {
			return ReloadReason(i)
		}
	}
	return ReloadNoImage
}

// ReloadInfo is the outcome of the last Apply Changes, part of [Status] for the
// reload Kinds.
type ReloadInfo struct {
	Bytes  int // changed bytes written to memory
	Chunks int // changed ranges
	Writes int // monitor writes (ranges close together go in one)
	// Jumped says the program was sent to Jump.
	Jumped bool
	Jump   uint16
	// Reason is why nothing was written (KindReloadRefused). Detail names
	// the label or segment of the reason, At and To are its addresses (see
	// the reasons).
	Reason ReloadReason
	Detail string
	At, To uint16
	// Forced is set when the user overrode a data rule.
	Forced bool
}

// ReloadOptions tells ApplyChanges where to continue and how careful to be.
type ReloadOptions struct {
	// Jump is an address, a label or a number to continue at after the
	// upload; empty means no jump.
	Jump string
	// Setting uses emulator.hot_reload_jump of the user's settings instead
	// of Jump.
	Setting bool
	// Force writes a change in data the program writes to (a reason whose
	// Forceable is true) instead of refusing it.
	Force bool
}

// ReloadChunk is one write into memory.
type ReloadChunk struct {
	Addr uint16
	// Data is the new program's bytes; Old the bytes that were loaded. Where
	// they are equal (a gap between two changed ranges written in one go)
	// the write puts back what memory holds at that moment.
	Data, Old []byte
	// Bank is the memory bank to write: the CPU's view below $A000 and for
	// $C000 to $CFFF, the RAM under the ROMs and I/O elsewhere.
	Bank string
}

// ReloadRun is a range of changed bytes, [Start, End).
type ReloadRun struct{ Start, End int }

// ReloadPlan is what Apply Changes would write, or why it cannot.
type ReloadPlan struct {
	Reason ReloadReason
	Detail string
	At, To uint16
	// Runs are the changed ranges, Chunks the writes that cover them.
	Runs   []ReloadRun
	Chunks []ReloadChunk
}

// Bytes is the number of changed bytes the plan writes.
func (p ReloadPlan) Bytes() int {
	n := 0
	for _, r := range p.Runs {
		n += r.End - r.Start
	}
	return n
}

// prgImage is the program as it was written into memory.
type prgImage struct {
	Load  uint16
	Data  []byte
	Debug *debuginfo.Info
}

const maxImage = 0x10000

// mergeGap is the largest run of unchanged bytes between two changed ranges
// that are still written in one monitor command (the gap is written back as
// memory holds it).
const mergeGap = 8

// imageOf reads the PRG of a build. When the build is not one that can be
// reloaded the reason says why.
func imageOf(res *build.Result) (*prgImage, ReloadReason) {
	switch {
	case res == nil || !res.OK || res.Output == "" || res.Cart != nil || res.Dialect != "" ||
		res.Language == project.LangDisk || res.Language == project.LangCart ||
		!strings.EqualFold(filepath.Ext(res.Output), ".prg"):
		return nil, ReloadNoImage
	case res.Language == project.LangBASIC || res.Language == project.LangSBASIC:
		return nil, ReloadBASIC
	case res.PackTool != "":
		return nil, ReloadPacked
	}
	data, err := readCapped(res.Output, maxImage+2)
	if err != nil || len(data) < 3 {
		return nil, ReloadNoImage
	}
	load := uint16(data[0]) | uint16(data[1])<<8
	if int(load)+len(data)-2 > maxImage {
		return nil, ReloadNoImage
	}
	return &prgImage{Load: load, Data: data[2:], Debug: res.Debug}, ReloadOK
}

// bankFor is the bank a byte at addr is written to: the program was loaded
// into RAM, so where ROM or I/O may be switched in the RAM is written.
func bankFor(addr int) string {
	if addr >= 0xA000 && addr < 0xC000 || addr >= 0xD000 {
		return debugger.BankRAM
	}
	return debugger.BankCPU
}

func sameSegments(a, b *debuginfo.Info) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := a.Segments(), b.Segments()
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// movedLabel finds a label inside the old program that the new build put at
// another address. Labels whose name is not unique (in its scope) are not
// compared, nor are labels outside the program (constants).
func movedLabel(old, cur *prgImage) (name string, from, to uint16, moved bool) {
	if old.Debug == nil || cur.Debug == nil {
		return "", 0, 0, false
	}
	type at struct {
		addr uint16
		dup  bool
	}
	index := func(syms []debuginfo.Symbol) map[string]at {
		m := make(map[string]at, len(syms))
		for _, s := range syms {
			k := s.Scope + "\x00" + s.Name
			if e, ok := m[k]; ok {
				if e.addr != s.Addr {
					m[k] = at{e.addr, true}
				}
				continue
			}
			m[k] = at{addr: s.Addr}
		}
		return m
	}
	now := index(cur.Debug.Symbols())
	before := index(old.Debug.Symbols())
	lo, hi := int(old.Load), int(old.Load)+len(old.Data)
	for _, s := range old.Debug.Symbols() {
		k := s.Scope + "\x00" + s.Name
		b, n := before[k], now[k]
		if b.dup || int(s.Addr) < lo || int(s.Addr) >= hi {
			continue
		}
		if e, ok := now[k]; ok && !n.dup && e.addr != s.Addr {
			label := s.Name
			if s.Scope != "" {
				label = s.Scope + "." + s.Name
			}
			return label, s.Addr, e.addr, true
		}
	}
	return "", 0, 0, false
}

// PlanReload compares the image in memory with the new one. The runs are the
// changed bytes; the chunks join runs at most mergeGap bytes apart and are
// cut where the bank to write changes. A plan whose Reason is Forceable still
// has its chunks, for a forced write.
func PlanReload(old, cur *prgImage, why ReloadReason) ReloadPlan {
	switch {
	case old == nil || cur == nil:
		if why == ReloadOK {
			why = ReloadNoImage
		}
		return ReloadPlan{Reason: why}
	case old.Load != cur.Load:
		return ReloadPlan{Reason: ReloadLoadAddress, At: old.Load, To: cur.Load}
	case len(old.Data) != len(cur.Data):
		return ReloadPlan{Reason: ReloadSize}
	case !sameSegments(old.Debug, cur.Debug):
		return ReloadPlan{Reason: ReloadSegments}
	}
	if name, from, to, moved := movedLabel(old, cur); moved {
		return ReloadPlan{Reason: ReloadLabelMoved, Detail: name, At: from, To: to}
	}
	var plan ReloadPlan
	base := int(cur.Load)
	n := len(cur.Data)
	for i := 0; i < n; {
		if old.Data[i] == cur.Data[i] {
			i++
			continue
		}
		start := i
		for i < n && old.Data[i] != cur.Data[i] {
			i++
		}
		plan.Runs = append(plan.Runs, ReloadRun{base + start, base + i})
	}
	plan.Chunks = chunksOf(plan.Runs, old, cur)
	if cur.Debug != nil {
		for _, sg := range cur.Debug.Segments() {
			if !sg.Writable {
				continue
			}
			for _, r := range plan.Runs {
				lo, hi := max(r.Start, int(sg.Start)), min(r.End, int(sg.Start+sg.Size))
				if lo < hi {
					plan.Reason, plan.Detail, plan.At = ReloadWritable, sg.Name, uint16(lo)
					return plan
				}
			}
		}
	}
	return plan
}

// chunksOf joins the runs into writes: runs at most mergeGap bytes apart go
// together, and a write ends where the bank changes.
func chunksOf(runs []ReloadRun, old, cur *prgImage) []ReloadChunk {
	var out []ReloadChunk
	base := int(cur.Load)
	add := func(start, end int) {
		for start < end {
			bank := bankFor(start)
			stop := start
			for stop < end && bankFor(stop) == bank {
				stop++
			}
			out = append(out, ReloadChunk{
				Addr: uint16(start), Bank: bank,
				Data: append([]byte(nil), cur.Data[start-base:stop-base]...),
				Old:  append([]byte(nil), old.Data[start-base:stop-base]...),
			})
			start = stop
		}
	}
	for i := 0; i < len(runs); {
		start, end := runs[i].Start, runs[i].End
		i++
		for i < len(runs) && runs[i].Start-end <= mergeGap {
			end = runs[i].End
			i++
		}
		add(start, end)
	}
	return out
}

// Interrupt vectors read at the stop: CINV, CBINV and NMINV of the KERNAL
// (the same place on the C64, VIC-20, Plus/4 and C128) and the CPU's own NMI,
// reset and IRQ/BRK vectors as the CPU sees them.
const (
	softVectors = 0x0314
	hardVectors = 0xFFFA
)

// handlersOf are the interrupt handlers inside the program: from each vector
// target to the next label after it (or the end of a C function, or of the
// program).
func handlersOf(cur *prgImage, targets []uint16) []ReloadRun {
	lo, hi := int(cur.Load), int(cur.Load)+len(cur.Data)
	var out []ReloadRun
	for _, t := range targets {
		if int(t) < lo || int(t) >= hi {
			continue
		}
		end := hi
		if cur.Debug != nil {
			if f, ok := cur.Debug.FunctionAt(t); ok && f.Start == t {
				end = int(f.End)
				if end == 0 {
					end = 0x10000
				}
			} else {
				for _, s := range cur.Debug.Symbols() {
					if int(s.Addr) > int(t) && int(s.Addr) < end && s.Scope == "" && globalName(s.Name) {
						end = int(s.Addr)
					}
				}
			}
		}
		out = append(out, ReloadRun{int(t), min(end, hi)})
	}
	return out
}

// globalName reports whether a label looks like a routine's name, not a
// local label inside one (".loop", "@loop", "_loop", "irq.loop").
func globalName(name string) bool {
	if name == "" {
		return false
	}
	switch name[0] {
	case '.', '@', '_', '!', '-', '+':
		return false
	}
	return !strings.ContainsAny(name, ".:")
}

// atStop decides with what the held CPU showed: the PC (when checkPC), the
// interrupt handlers and what memory holds under each chunk. It returns the
// writes to make (the gaps filled with memory as it is), or why none; forced
// says force was needed to write data the program had changed.
func (p ReloadPlan) atStop(pc uint16, checkPC bool, handlers []ReloadRun, mem [][]byte, force bool) (out []ReloadChunk, why ReloadPlan, forced bool) {
	if checkPC {
		for _, r := range p.Runs {
			if int(pc) >= r.Start && int(pc) < r.End {
				why.Reason, why.At = ReloadPC, pc
				return nil, why, false
			}
		}
		for _, h := range handlers {
			if int(pc) < h.Start || int(pc) >= h.End {
				continue
			}
			for _, r := range p.Runs {
				if r.Start < h.End && h.Start < r.End {
					why.Reason, why.At, why.To = ReloadIRQ, pc, uint16(h.Start)
					return nil, why, false
				}
			}
		}
	}
	out = make([]ReloadChunk, len(p.Chunks))
	for i, ch := range p.Chunks {
		m := mem[i]
		if len(m) != len(ch.Data) {
			why.Reason = ReloadNoImage
			return nil, why, false
		}
		data := append([]byte(nil), m...)
		for j := range ch.Data {
			if ch.Data[j] == ch.Old[j] {
				continue // a gap: memory stays as it is
			}
			if m[j] != ch.Old[j] {
				if !force {
					why.Reason, why.At = ReloadRuntimeData, ch.Addr+uint16(j)
					return nil, why, false
				}
				forced = true
			}
			data[j] = ch.Data[j]
		}
		out[i] = ReloadChunk{Addr: ch.Addr, Bank: ch.Bank, Data: data, Old: ch.Old}
	}
	return out, why, forced
}

// ErrNoReload is returned by ApplyChanges when there is nothing to apply to.
var ErrNoReload = errors.New("ide: no program is running")

// ApplyChanges rebuilds the running program and writes what changed into the
// emulator, in the background; the outcome is KindReloaded, KindReloadRefused
// or an error kind. It returns ErrBusy while a job is running and ErrNoReload
// without a running program.
func (c *Controller) ApplyChanges(opt ReloadOptions) error {
	c.mu.Lock()
	if c.busy || c.shut {
		c.mu.Unlock()
		return ErrBusy
	}
	l := c.sess
	if l == nil || l.job.Project == nil {
		c.mu.Unlock()
		return ErrNoReload
	}
	c.busy = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	job := l.job
	c.mu.Unlock()
	c.publish(func(st *Status) { st.Kind = KindBuilding; st.Target = job.Target }, false)
	go c.goDo(cancel, func() func(*Status) { return c.reload(ctx, l, opt) })
	return nil
}

// ApplyOnSave applies the saved changes to the running program when the
// user's settings ask for it ([run] hot_reload_on_save). It returns ErrNoReload when there is nothing to
// do (the setting is off or nothing runs) and ErrBusy while a job is running.
func (c *Controller) ApplyOnSave() error {
	if !c.SessionRunning() {
		return ErrNoReload
	}
	set, err := c.deps.LoadSettings()
	if err != nil || !set.Run.HotReloadOnSave {
		return ErrNoReload
	}
	return c.ApplyChanges(ReloadOptions{})
}

func (c *Controller) reload(ctx context.Context, l *live, opt ReloadOptions) func(*Status) {
	fail := func(err error) func(*Status) {
		return func(st *Status) { st.Kind = KindReloadFailed; st.Err = err }
	}
	job := l.job
	set, err := c.deps.LoadSettings()
	if err != nil {
		return fail(err)
	}
	bopts := build.Options{Settings: set, Compilers: c.deps.Compilers, Trusted: job.Trusted, Incremental: true}
	if job.Debug {
		bopts.Profile = project.ProfileDebug
	}
	if job.Profile != "" {
		bopts.Profile = job.Profile
	}
	bopts.Defines = job.Defines
	res, err := c.deps.Build(ctx, job.Project, job.Target, bopts)
	if ctx.Err() != nil {
		return func(st *Status) { st.Kind = KindCancelled }
	}
	if err != nil {
		return func(st *Status) { st.Kind = KindError; st.Err = err }
	}
	errs, warns := count(res.Diagnostics)
	built := func(st *Status) {
		st.Kind = KindBuilt
		if !res.OK {
			st.Kind = KindBuildFailed
		}
		st.Result = res
		st.Diagnostics = res.Diagnostics
		st.DiagSeq++
		st.Errors, st.Warnings = errs, warns
	}
	if !res.OK {
		// The program keeps running as it was.
		return built
	}
	c.resolveBreakpoints(res)
	c.mu.Lock()
	gone := c.sess != l
	old, why := l.img, l.why
	c.mu.Unlock()
	if gone {
		return fail(ErrNoReload)
	}
	cur, curWhy := imageOf(res)
	if cur == nil {
		why = curWhy
	}
	plan := PlanReload(old, cur, why)
	info := ReloadInfo{Forced: opt.Force && plan.Reason.Forceable()}
	unsafe := func(p ReloadPlan) func(*Status) {
		info.Reason, info.Detail, info.At, info.To = p.Reason, p.Detail, p.At, p.To
		return func(st *Status) {
			built(st)
			st.Kind = KindReloadRefused
			st.Reload = info
			st.Diagnostics = append(append([]toolchain.Diagnostic(nil), res.Diagnostics...), reloadDiag(info))
		}
	}
	if plan.Reason != ReloadOK && !info.Forced {
		return unsafe(plan)
	}

	text := opt.Jump
	if opt.Setting {
		text = set.Emulator.HotReloadJump
	}
	var jump uint16
	hasJump := strings.TrimSpace(text) != ""
	if hasJump {
		if jump, err = ParseAddr(res.Debug, text); err != nil {
			return fail(err)
		}
	}
	wctx, wcancel := context.WithTimeout(ctx, 4*callTimeout)
	defer wcancel()
	var refused ReloadPlan
	writes, planned := 0, 0
	var written []ReloadChunk
	if len(plan.Chunks) > 0 {
		// Everything is known before the CPU is held: the job reads the PC,
		// the vectors and the memory under the changes, decides, writes and
		// lets the CPU go.
		err := c.held(wctx, l, func(h debugger.Halted) error {
			var pc uint16
			var handlers []ReloadRun
			checkPC := !hasJump // a jump leaves the code where the CPU was
			if checkPC {
				var err error
				if pc, err = h.PC(); err != nil {
					return err
				}
				handlers = handlersOf(cur, readVectors(h))
			}
			mem := make([][]byte, len(plan.Chunks))
			for i, ch := range plan.Chunks {
				m, err := h.Read(ch.Bank, ch.Addr, len(ch.Data))
				if err != nil {
					return err
				}
				mem[i] = m
			}
			out, why, forced := plan.atStop(pc, checkPC, handlers, mem, opt.Force)
			if why.Reason != ReloadOK {
				refused = why
				return nil
			}
			info.Forced = info.Forced || forced
			planned = len(out)
			for _, ch := range out {
				if err := h.Write(ch.Bank, ch.Addr, ch.Data); err != nil {
					return err
				}
				writes++
				written = append(written, ch)
			}
			return nil
		})
		if err != nil && writes > 0 {
			// Part of the change is in memory and the program runs with it.
			// The image of what is loaded gets the written bytes, so the next
			// Apply Changes sees them as applied and writes the rest instead
			// of refusing them as changed by the program (audit 48, A48-P6).
			c.mu.Lock()
			if c.sess == l && l.img == old {
				l.img = withWritten(old, cur, written)
			}
			c.mu.Unlock()
			return fail(&ReloadPartialError{Done: writes, Total: planned, Err: err})
		}
		if err != nil {
			return fail(fmt.Errorf("uploading: %w", err))
		}
		if refused.Reason != ReloadOK {
			info.Forced = false
			return unsafe(refused)
		}
	}
	stamp := stampOfResult(res)
	c.mu.Lock()
	l.res, l.img, l.why = res, cur, ReloadOK
	l.stamp = stamp
	c.mu.Unlock()
	if l.dbg != nil {
		l.dbg.reloaded(wctx, res)
	}
	if hasJump {
		if err := c.jump(wctx, l, jump); err != nil {
			return fail(&ReloadJumpError{Addr: jump, Err: err})
		}
	}
	info.Bytes, info.Chunks, info.Writes = plan.Bytes(), len(plan.Runs), writes
	info.Jumped, info.Jump = hasJump, jump
	return func(st *Status) {
		built(st)
		st.Kind = KindReloaded
		st.Reload = info
		st.Diagnostics = append(append([]toolchain.Diagnostic(nil), res.Diagnostics...), reloadDiag(info))
	}
}

// withWritten is the image old with the bytes of the written chunks taken
// from cur (the plan's images have the same load address and size).
func withWritten(old, cur *prgImage, written []ReloadChunk) *prgImage {
	img := &prgImage{Load: old.Load, Data: append([]byte(nil), old.Data...), Debug: old.Debug}
	base := int(old.Load)
	for _, ch := range written {
		lo := int(ch.Addr) - base
		hi := min(lo+len(ch.Data), len(img.Data), len(cur.Data))
		if lo >= 0 && lo < hi {
			copy(img.Data[lo:hi], cur.Data[lo:hi])
		}
	}
	return img
}

// readVectors reads the targets of the interrupt vectors; a vector that
// cannot be read is left out.
func readVectors(h debugger.Halted) []uint16 {
	var out []uint16
	for _, at := range []uint16{softVectors, hardVectors} {
		b, err := h.Read(debugger.BankCPU, at, 6)
		if err != nil || len(b) != 6 {
			continue
		}
		for i := 0; i < 6; i += 2 {
			if at == hardVectors && i == 2 {
				continue // the reset vector
			}
			out = append(out, uint16(b[i])|uint16(b[i+1])<<8)
		}
	}
	return out
}

// reloadDiag is the Problems entry of Apply Changes: what was written, or why
// nothing was. Its Arg holds the reason's ID, the detail, the two addresses
// and the counts (see the UI's diagMessage).
func reloadDiag(r ReloadInfo) toolchain.Diagnostic {
	args := []string{r.Reason.ID(), r.Detail, fmt.Sprintf("%04X", r.At), fmt.Sprintf("%04X", r.To),
		fmt.Sprint(r.Bytes), fmt.Sprint(r.Chunks)}
	d := toolchain.Diagnostic{Severity: toolchain.Info, Tool: "pagezero", Arg: toolchain.PackArgs(args)}
	if r.Reason == ReloadOK {
		d.Key = "hot_patch_applied"
		d.Message = fmt.Sprintf("Applied changes to the running program: %d bytes in %d ranges.", r.Bytes, r.Chunks)
	} else {
		d.Key = "hot_patch_refused"
		d.Message = fmt.Sprintf("Changes not applied to the running program (%s); restart the program to run them.", r.Reason.ID())
	}
	return d
}

// held runs f while the CPU of the running emulator is held: through the
// debugger when debugging, else through the monitor, which stops the CPU for
// any command; the CPU goes on afterwards.
func (c *Controller) held(ctx context.Context, l *live, f func(debugger.Halted) error) error {
	if l.dbg != nil {
		return l.dbg.sess.WithHalted(ctx, f)
	}
	cl, err := monitorOf(l.sess)
	if err != nil {
		return err
	}
	// Every other monitor job of the run ends with a Resume: they wait.
	c.mon.Lock()
	defer c.mon.Unlock()
	defer func() { _ = cl.Resume(context.WithoutCancel(ctx)) }()
	banks, err := cl.BanksAvailable(ctx)
	if err != nil {
		return err
	}
	ids := map[string]uint16{}
	for _, b := range banks {
		if _, dup := ids[b.Name]; !dup {
			ids[b.Name] = b.ID
		}
	}
	return f(&monHeld{ctx: ctx, cl: cl, ids: ids})
}

// monHeld is the CPU held by the monitor of a plain run.
type monHeld struct {
	ctx context.Context
	cl  *binmon.Client
	ids map[string]uint16
}

func (m *monHeld) bank(name string) (uint16, error) {
	id, ok := m.ids[name]
	if !ok && name == debugger.BankRAM {
		id, ok = m.ids[debugger.BankCPU] // no banking (xvic): the RAM is what the CPU sees
	}
	if !ok {
		return 0, fmt.Errorf("VICE has no memory bank %q", name)
	}
	return id, nil
}

func (m *monHeld) PC() (uint16, error) {
	regs, err := m.cl.RegistersAvailable(m.ctx, binmon.MemMain)
	if err != nil {
		return 0, err
	}
	id, ok := uint8(0), false
	for _, r := range regs {
		if r.Name == "PC" {
			id, ok = r.ID, true
			break
		}
	}
	if !ok {
		return 0, errors.New("VICE has no PC register")
	}
	vals, err := m.cl.Registers(m.ctx, binmon.MemMain)
	if err != nil {
		return 0, err
	}
	for _, v := range vals {
		if v.ID == id {
			return v.Value, nil
		}
	}
	return 0, errors.New("VICE did not give the PC")
}

func (m *monHeld) Read(bank string, addr uint16, n int) ([]byte, error) {
	if n <= 0 || int(addr)+n > 0x10000 {
		return nil, fmt.Errorf("read of %d bytes at $%04X does not fit", n, addr)
	}
	id, err := m.bank(bank)
	if err != nil {
		return nil, err
	}
	b, err := m.cl.MemoryGet(m.ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: id, Start: addr, End: addr + uint16(n-1)})
	if err == nil && len(b) != n {
		err = fmt.Errorf("VICE gave %d bytes for %d", len(b), n)
	}
	return b, err
}

func (m *monHeld) Write(bank string, addr uint16, data []byte) error {
	id, err := m.bank(bank)
	if err != nil {
		return err
	}
	return m.cl.MemorySet(m.ctx, binmon.MemMain, id, addr, data, false)
}

// jump makes the CPU continue at addr.
func (c *Controller) jump(ctx context.Context, l *live, addr uint16) error {
	if l.dbg != nil {
		return l.dbg.jump(ctx, addr)
	}
	cl, err := monitorOf(l.sess)
	if err != nil {
		return err
	}
	c.mon.Lock()
	defer c.mon.Unlock()
	defer func() { _ = cl.Resume(context.WithoutCancel(ctx)) }()
	return setPC(ctx, cl, addr)
}

// setPC sets the program counter through the binary monitor.
func setPC(ctx context.Context, cl *binmon.Client, addr uint16) error {
	regs, err := cl.RegistersAvailable(ctx, binmon.MemMain)
	if err != nil {
		return err
	}
	for _, r := range regs {
		if r.Name == "PC" {
			_, err := cl.RegistersSet(ctx, binmon.MemMain, []binmon.RegisterValue{{ID: r.ID, Value: addr}})
			return err
		}
	}
	return errors.New("VICE has no PC register")
}

// jump sends the CPU to addr: a running program is paused for it and goes on
// from there; a stopped one stays stopped with the new PC.
func (d *Debug) jump(ctx context.Context, addr uint16) error {
	running := d.sess.State() == debugger.Running
	if running {
		if err := d.sess.Pause(ctx); err != nil {
			return err
		}
	}
	if err := d.sess.SetRegister(ctx, "PC", addr); err != nil {
		if running {
			// The program was running: let it run on where it was rather
			// than leave it stopped by a jump that did not happen (audit 48,
			// A48-R1).
			_ = d.sess.Continue(context.WithoutCancel(ctx))
		}
		return err
	}
	if running {
		return d.sess.Continue(ctx)
	}
	return nil
}

// reloaded tells the debugger that the program in memory was replaced by the
// build res: the source lines come from the new build, and the breakpoints are
// put on the addresses the new build gives their lines.
func (d *Debug) reloaded(ctx context.Context, res *build.Result) {
	d.infoP.Store(res.Debug)
	var lines, blines debugger.Lines
	var table *debugger.LineTable
	if res.Debug != nil {
		if d.basic {
			blines = NewBasicLines(res.Debug)
		} else {
			table = NewLineTable(res.Debug)
		}
		lines = NewLines(res.Debug)
	}
	d.sess.SetDebugInfo(lines, blines, table)

	d.syncMu.Lock()
	for id, a := range d.applied {
		// The line may have moved: the session sets the point again below.
		if err := d.sess.RemovePoint(ctx, a.point); err != nil && !errors.Is(err, debugger.ErrNoSuchPoint) {
			d.fail(err)
		}
		delete(d.applied, id)
	}
	err := d.syncLocked(ctx)
	d.syncMu.Unlock()
	d.fail(err)
	d.mu.Lock()
	d.gen++ // the panels read again
	d.mu.Unlock()
	d.notify()
}
