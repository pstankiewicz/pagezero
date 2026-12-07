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
	"pagezero/internal/vice/binmon"
)

// Hot reload rebuilds the program that runs in VICE and writes only the bytes
// that changed into the emulator's memory: no reset, the breakpoints stay and
// the program goes on from where it was (or from an address the user gave).
// It is safe only while the new build has the same layout as the one in
// memory (same load address, same size, same segments); otherwise the program
// is restarted the normal way and the status says why.

// ReloadReason says why a hot reload was not possible.
type ReloadReason int

// The reasons.
const (
	ReloadOK          ReloadReason = iota // possible
	ReloadNoImage                         // the running program is not a plain PRG (a disk, a cartridge or a BASIC extension)
	ReloadBASIC                           // a BASIC program: its text is tokenised with pointers into program memory
	ReloadLoadAddress                     // the program loads at another address
	ReloadSize                            // the program grew or shrank
	ReloadSegments                        // the segments moved or changed their size
)

// ReloadInfo is the outcome of the last hot reload, part of [Status] for the
// reload Kinds.
type ReloadInfo struct {
	Bytes  int // bytes written to memory
	Chunks int // writes
	// Jumped says the program was sent to Jump.
	Jumped bool
	Jump   uint16
	// Reason is why the program was restarted instead (KindReloadRestarted).
	Reason ReloadReason
}

// ReloadOptions tells HotReload where to continue.
type ReloadOptions struct {
	// Jump is an address, a label or a number to continue at after the
	// upload; empty means no jump.
	Jump string
	// Setting uses emulator.hot_reload_jump of the user's settings instead
	// of Jump.
	Setting bool
}

// ReloadChunk is one write into memory.
type ReloadChunk struct {
	Addr uint16
	Data []byte
	// Bank is the memory bank to write: the CPU's view below $A000 and for
	// $C000 to $CFFF, the RAM under the ROMs and I/O elsewhere.
	Bank string
}

// ReloadPlan is what a hot reload would write, or why it cannot.
type ReloadPlan struct {
	Reason ReloadReason
	Chunks []ReloadChunk
}

// Bytes is the number of bytes the plan writes.
func (p ReloadPlan) Bytes() int {
	n := 0
	for _, c := range p.Chunks {
		n += len(c.Data)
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

// PlanReload compares the image in memory with the new one. The chunks are
// the runs of changed bytes, cut where the bank to write changes.
func PlanReload(old, cur *prgImage, why ReloadReason) ReloadPlan {
	switch {
	case old == nil:
		if why == ReloadOK {
			why = ReloadNoImage
		}
		return ReloadPlan{Reason: why}
	case cur == nil:
		if why == ReloadOK {
			why = ReloadNoImage
		}
		return ReloadPlan{Reason: why}
	case old.Load != cur.Load:
		return ReloadPlan{Reason: ReloadLoadAddress}
	case len(old.Data) != len(cur.Data):
		return ReloadPlan{Reason: ReloadSize}
	case !sameSegments(old.Debug, cur.Debug):
		return ReloadPlan{Reason: ReloadSegments}
	}
	var plan ReloadPlan
	n := len(cur.Data)
	for i := 0; i < n; {
		if old.Data[i] == cur.Data[i] {
			i++
			continue
		}
		start := i
		bank := bankFor(int(cur.Load) + i)
		for i < n && old.Data[i] != cur.Data[i] && bankFor(int(cur.Load)+i) == bank {
			i++
		}
		plan.Chunks = append(plan.Chunks, ReloadChunk{
			Addr: cur.Load + uint16(start), Data: append([]byte(nil), cur.Data[start:i]...), Bank: bank,
		})
	}
	return plan
}

// ErrNoReload is returned by HotReload when there is nothing to reload into.
var ErrNoReload = errors.New("ide: no program is running")

// HotReload rebuilds the running program and writes what changed into the
// emulator, in the background; the outcome is KindReloaded, KindReloadRestarted
// or an error kind. It returns ErrBusy while a job is running and ErrNoReload
// without a running program.
func (c *Controller) HotReload(opt ReloadOptions) error {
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

func (c *Controller) reload(ctx context.Context, l *live, opt ReloadOptions) func(*Status) {
	fail := func(err error) func(*Status) {
		return func(st *Status) { st.Kind = KindReloadFailed; st.Err = err }
	}
	job := l.job
	set, err := c.deps.LoadSettings()
	if err != nil {
		return fail(err)
	}
	bopts := build.Options{Settings: set, Compilers: c.deps.Compilers, Trusted: job.Trusted}
	if job.Debug {
		bopts.Profile = project.ProfileDebug
	}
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
	if plan.Reason != ReloadOK {
		return c.reloadRestart(ctx, job, plan.Reason)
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
	if err := c.upload(wctx, l, plan.Chunks); err != nil {
		return fail(fmt.Errorf("uploading: %w", err))
	}
	c.mu.Lock()
	l.res, l.img, l.why = res, cur, ReloadOK
	c.mu.Unlock()
	if l.dbg != nil {
		l.dbg.reloaded(wctx, res)
	}
	if hasJump {
		if err := c.jump(wctx, l, jump); err != nil {
			return fail(fmt.Errorf("jumping to $%04X: %w", jump, err))
		}
	}
	info := ReloadInfo{Bytes: plan.Bytes(), Chunks: len(plan.Chunks), Jumped: hasJump, Jump: jump}
	return func(st *Status) {
		built(st)
		st.Kind = KindReloaded
		st.Reload = info
	}
}

// reloadRestart restarts the program the normal way and says why.
func (c *Controller) reloadRestart(ctx context.Context, job Job, why ReloadReason) func(*Status) {
	final := c.run(ctx, job)
	return func(st *Status) {
		if final != nil {
			final(st)
		}
		if st.Kind == KindRunning {
			st.Kind = KindReloadRestarted
			st.Reload = ReloadInfo{Reason: why}
		}
	}
}

// upload writes the chunks into the memory of the running emulator.
func (c *Controller) upload(ctx context.Context, l *live, chunks []ReloadChunk) error {
	if l.dbg != nil {
		for _, ch := range chunks {
			if err := l.dbg.sess.WriteMemory(ctx, ch.Bank, ch.Addr, ch.Data); err != nil {
				return err
			}
		}
		return nil
	}
	cl, err := monitorOf(l.sess)
	if err != nil {
		return err
	}
	// A command stops the CPU in the monitor; Resume lets it go on.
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
	for _, ch := range chunks {
		id, ok := ids[ch.Bank]
		if !ok {
			return fmt.Errorf("VICE has no memory bank %q", ch.Bank)
		}
		if err := cl.MemorySet(ctx, binmon.MemMain, id, ch.Addr, ch.Data, false); err != nil {
			return err
		}
	}
	return nil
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
