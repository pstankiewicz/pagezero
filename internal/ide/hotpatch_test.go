package ide

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// The safety rules of hot reload and Apply Changes to Running Program, one
// refusal each, and the diff and merge of the changed ranges.

func infoWith(syms []debuginfo.Symbol, segs []debuginfo.Segment) *debuginfo.Info {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj", Dir: "/proj"})
	for _, s := range syms {
		b.AddSymbol(s)
	}
	for _, s := range segs {
		b.AddSegment(s)
	}
	return b.Info()
}

func filled(load uint16, n int, set map[int]byte) *prgImage {
	d := make([]byte, n)
	for i := range d {
		d[i] = byte(i)
	}
	for k, v := range set {
		d[k] = v
	}
	return &prgImage{Load: load, Data: d}
}

func TestPlanMergesCloseRangesOnly(t *testing.T) {
	old := filled(0x1000, 64, nil)
	// Changes at 2, 2+1+mergeGap (exactly mergeGap unchanged bytes between)
	// and far away at 40.
	far := 2 + 1 + mergeGap
	cur := filled(0x1000, 64, map[int]byte{2: 0xEE, far: 0xEE, 40: 0xEE, 41: 0xEE})
	p := PlanReload(old, cur, ReloadOK)
	if p.Reason != ReloadOK || len(p.Runs) != 3 || p.Bytes() != 4 {
		t.Fatalf("plan %+v", p)
	}
	if len(p.Chunks) != 2 {
		t.Fatalf("chunks %+v", p.Chunks)
	}
	if c := p.Chunks[0]; c.Addr != 0x1002 || len(c.Data) != far-2+1 {
		t.Fatalf("first chunk %+v", c)
	}
	if c := p.Chunks[1]; c.Addr != 0x1028 || !slices.Equal(c.Data, []byte{0xEE, 0xEE}) || !slices.Equal(c.Old, []byte{40, 41}) {
		t.Fatalf("second chunk %+v", c)
	}
	// One more unchanged byte keeps them apart.
	cur = filled(0x1000, 64, map[int]byte{2: 0xEE, far + 1: 0xEE})
	if p := PlanReload(old, cur, ReloadOK); len(p.Chunks) != 2 || len(p.Runs) != 2 {
		t.Fatalf("plan %+v", p)
	}
	// A run that crosses into the BASIC ROM area is still cut at $A000.
	old = filled(0x9FF0, 32, nil)
	cur = filled(0x9FF0, 32, map[int]byte{14: 1, 15: 1, 16: 1, 17: 1})
	p = PlanReload(old, cur, ReloadOK)
	if len(p.Runs) != 1 || len(p.Chunks) != 2 || p.Chunks[1].Addr != 0xA000 || p.Chunks[1].Bank != debugger.BankRAM || p.Chunks[0].Bank != debugger.BankCPU {
		t.Fatalf("plan %+v", p)
	}
}

func TestPlanRefusesMovedLabels(t *testing.T) {
	old := filled(0x0810, 32, nil)
	cur := filled(0x0810, 32, map[int]byte{5: 0xEA})
	old.Debug = infoWith([]debuginfo.Symbol{{Name: "start", Addr: 0x0810}, {Name: "loop", Addr: 0x0815}, {Name: "COLOR", Addr: 0x0002}}, nil)
	// A constant outside the program changed its value: not a moved label.
	cur.Debug = infoWith([]debuginfo.Symbol{{Name: "start", Addr: 0x0810}, {Name: "loop", Addr: 0x0815}, {Name: "COLOR", Addr: 0x0007}}, nil)
	if p := PlanReload(old, cur, ReloadOK); p.Reason != ReloadOK || p.Bytes() != 1 {
		t.Fatalf("constant: %+v", p)
	}
	cur.Debug = infoWith([]debuginfo.Symbol{{Name: "start", Addr: 0x0810}, {Name: "loop", Addr: 0x0817}}, nil)
	p := PlanReload(old, cur, ReloadOK)
	if p.Reason != ReloadLabelMoved || p.Detail != "loop" || p.At != 0x0815 || p.To != 0x0817 || len(p.Chunks) != 0 {
		t.Fatalf("moved: %+v", p)
	}
	// A scoped label is named with its scope.
	old.Debug = infoWith([]debuginfo.Symbol{{Name: "loop", Scope: "irq", Addr: 0x0815}}, nil)
	cur.Debug = infoWith([]debuginfo.Symbol{{Name: "loop", Scope: "irq", Addr: 0x0816}}, nil)
	if p := PlanReload(old, cur, ReloadOK); p.Reason != ReloadLabelMoved || p.Detail != "irq.loop" {
		t.Fatalf("scoped: %+v", p)
	}
	// A name used twice cannot be compared; a removed label is no problem.
	old.Debug = infoWith([]debuginfo.Symbol{{Name: "x", Addr: 0x0812}, {Name: "x", Addr: 0x0818}, {Name: "gone", Addr: 0x0820}}, nil)
	cur.Debug = infoWith([]debuginfo.Symbol{{Name: "x", Addr: 0x0813}}, nil)
	if p := PlanReload(old, cur, ReloadOK); p.Reason != ReloadOK {
		t.Fatalf("ambiguous: %+v", p)
	}
}

func TestPlanRefusesWritableSegments(t *testing.T) {
	segs := []debuginfo.Segment{{Name: "CODE", Start: 0x0810, Size: 16}, {Name: "DATA", Start: 0x0820, Size: 16, Writable: true}}
	old := filled(0x0810, 32, nil)
	old.Debug = infoWith(nil, segs)
	cur := filled(0x0810, 32, map[int]byte{3: 0xEE})
	cur.Debug = old.Debug
	if p := PlanReload(old, cur, ReloadOK); p.Reason != ReloadOK {
		t.Fatalf("code: %+v", p)
	}
	cur = filled(0x0810, 32, map[int]byte{3: 0xEE, 0x12: 0xEE})
	cur.Debug = old.Debug
	p := PlanReload(old, cur, ReloadOK)
	if p.Reason != ReloadWritable || p.Detail != "DATA" || p.At != 0x0822 || !p.Reason.Forceable() {
		t.Fatalf("data: %+v", p)
	}
	if len(p.Chunks) == 0 || p.Bytes() != 2 {
		t.Fatalf("a forced write needs the chunks: %+v", p)
	}
}

func TestImageRefusesWhatIsNotAPlainPRG(t *testing.T) {
	dir := t.TempDir()
	prg := filepath.Join(dir, "a.prg")
	if err := os.WriteFile(prg, []byte{0x01, 0x08, 1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		res  build.Result
		want ReloadReason
	}{
		{"plain", build.Result{OK: true, Output: prg, Language: project.LangASM}, ReloadOK},
		{"failed", build.Result{OK: false, Output: prg}, ReloadNoImage},
		{"disk", build.Result{OK: true, Output: filepath.Join(dir, "a.d64"), Language: project.LangDisk}, ReloadNoImage},
		{"tape", build.Result{OK: true, Output: filepath.Join(dir, "a.tap"), Language: project.LangDisk}, ReloadNoImage},
		{"cartridge", build.Result{OK: true, Output: filepath.Join(dir, "a.crt"), Language: project.LangCart}, ReloadNoImage},
		{"extension", build.Result{OK: true, Output: prg, Dialect: "simons"}, ReloadNoImage},
		{"BASIC", build.Result{OK: true, Output: prg, Language: project.LangBASIC}, ReloadBASIC},
		{"packed", build.Result{OK: true, Output: prg, Language: project.LangASM, PackTool: "exomizer"}, ReloadPacked},
	}
	for _, c := range cases {
		res := c.res
		img, why := imageOf(&res)
		if why != c.want || (why == ReloadOK) != (img != nil) {
			t.Errorf("%s: %v %v, want %v", c.name, img, why, c.want)
		}
	}
	if img, _ := imageOf(&cases[0].res); img.Load != 0x0801 || !slices.Equal(img.Data, []byte{1, 2, 3}) {
		t.Fatalf("image %+v", img)
	}
}

func TestAtStopRules(t *testing.T) {
	old := filled(0x0810, 32, nil)
	cur := filled(0x0810, 32, map[int]byte{4: 0xEE, 6: 0xEE})
	p := PlanReload(old, cur, ReloadOK)
	mem := func(p ReloadPlan) [][]byte {
		m := make([][]byte, len(p.Chunks))
		for i, c := range p.Chunks {
			m[i] = append([]byte(nil), c.Old...)
		}
		return m
	}
	// The PC inside a changed range.
	if _, why, _ := p.atStop(0x0814, true, nil, mem(p), false); why.Reason != ReloadPC || why.At != 0x0814 {
		t.Fatalf("pc: %+v", why)
	}
	// Next to it (an instruction whose operand changed has not run yet), or
	// with the check off (a jump follows): fine.
	for _, pc := range []uint16{0x0813, 0x0815, 0x0817} {
		if out, why, _ := p.atStop(pc, true, nil, mem(p), false); why.Reason != ReloadOK || len(out) != 1 {
			t.Fatalf("pc $%04X: %+v", pc, why)
		}
	}
	if _, why, _ := p.atStop(0x0814, false, nil, mem(p), false); why.Reason != ReloadOK {
		t.Fatalf("no pc check: %+v", why)
	}
	// Stopped inside an interrupt handler that changed.
	irq := []ReloadRun{{0x0812, 0x0818}}
	if _, why, _ := p.atStop(0x0812, true, irq, mem(p), false); why.Reason != ReloadIRQ || why.At != 0x0812 || why.To != 0x0812 {
		t.Fatalf("irq: %+v", why)
	}
	// A handler that did not change, or the PC outside the changed one.
	if _, why, _ := p.atStop(0x0820, true, []ReloadRun{{0x0820, 0x0828}}, mem(p), false); why.Reason != ReloadOK {
		t.Fatalf("unchanged handler: %+v", why)
	}
	if _, why, _ := p.atStop(0x0820, true, irq, mem(p), false); why.Reason != ReloadOK {
		t.Fatalf("pc outside the handler: %+v", why)
	}
	// The program wrote to a changed byte: refused unless forced.
	m := mem(p)
	m[0][0] = 0x55 // $0814
	if _, why, _ := p.atStop(0x0900, true, nil, m, false); why.Reason != ReloadRuntimeData || why.At != 0x0814 || !why.Reason.Forceable() {
		t.Fatalf("runtime data: %+v", why)
	}
	out, why, forced := p.atStop(0x0900, true, nil, m, true)
	if why.Reason != ReloadOK || !forced || !slices.Equal(out[0].Data, []byte{0xEE, 5, 0xEE}) {
		t.Fatalf("forced: %+v %v %+v", why, forced, out)
	}
	// What the program wrote into the gap between two changes stays.
	m = mem(p)
	m[0][1] = 0x77 // $0815, unchanged by the build
	out, why, forced = p.atStop(0x0900, true, nil, m, false)
	if why.Reason != ReloadOK || forced || !slices.Equal(out[0].Data, []byte{0xEE, 0x77, 0xEE}) {
		t.Fatalf("gap: %+v %v %+v", why, forced, out)
	}
	// A short read is not written over.
	if _, why, _ := p.atStop(0x0900, true, nil, [][]byte{{1}}, false); why.Reason == ReloadOK {
		t.Fatal("a short read was accepted")
	}
}

func TestHandlersOf(t *testing.T) {
	cur := filled(0x0810, 0x40, nil)
	cur.Debug = infoWith([]debuginfo.Symbol{
		{Name: "main", Addr: 0x0810}, {Name: "irq", Addr: 0x0820}, {Name: ".wait", Addr: 0x0824},
		{Name: "irq.loop", Addr: 0x0826}, {Name: "@x", Addr: 0x0827}, {Name: "next", Addr: 0x0830},
	}, nil)
	got := handlersOf(cur, []uint16{0x0820, 0xEA31, 0x0838, 0xFE47})
	want := []ReloadRun{{0x0820, 0x0830}, {0x0838, 0x0850}}
	if !slices.Equal(got, want) {
		t.Fatalf("handlers %+v, want %+v", got, want)
	}
	// A C function ends where its debug info says.
	cur.Debug.Functions = []debuginfo.Function{{Name: "isr", Start: 0x0840, End: 0x0844}}
	if got := handlersOf(cur, []uint16{0x0840}); !slices.Equal(got, []ReloadRun{{0x0840, 0x0844}}) {
		t.Fatalf("function %+v", got)
	}
	// Without debug info a handler runs to the end of the program.
	cur.Debug = nil
	if got := handlersOf(cur, []uint16{0x0820}); !slices.Equal(got, []ReloadRun{{0x0820, 0x0850}}) {
		t.Fatalf("no info %+v", got)
	}
}

type fakeHeld struct {
	mem [0x10000]byte
	err error
}

func (f *fakeHeld) PC() (uint16, error) { return 0, f.err }
func (f *fakeHeld) Read(_ string, addr uint16, n int) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]byte(nil), f.mem[addr:int(addr)+n]...), nil
}
func (f *fakeHeld) Write(string, uint16, []byte) error { return f.err }

func TestReadVectors(t *testing.T) {
	h := &fakeHeld{}
	copy(h.mem[0x0314:], []byte{0x20, 0x08, 0x66, 0xFE, 0x47, 0xFE})
	copy(h.mem[0xFFFA:], []byte{0x43, 0xFE, 0xE2, 0xFC, 0x48, 0xFF})
	got := readVectors(h)
	// IRQ, BRK, NMI of the KERNAL, then the CPU's NMI and IRQ (not reset).
	if want := []uint16{0x0820, 0xFE66, 0xFE47, 0xFE43, 0xFF48}; !slices.Equal(got, want) {
		t.Fatalf("vectors %x, want %x", got, want)
	}
	if got := readVectors(&fakeHeld{err: errors.New("gone")}); len(got) != 0 {
		t.Fatalf("vectors of a failed read %x", got)
	}
}

func TestReloadReasonIDs(t *testing.T) {
	for r := ReloadOK; r <= ReloadRuntimeData; r++ {
		if ReloadReasonByID(r.ID()) != r {
			t.Errorf("reason %d: id %q", r, r.ID())
		}
	}
	if ReloadReasonByID("bogus") != ReloadNoImage || ReloadReason(99).ID() != "image" {
		t.Error("unknown reasons")
	}
}

// ---- the controller ----

func applyRig(t *testing.T) (*rig, *idetest.Session) {
	t.Helper()
	r, fake := startAsmDebug(t)
	t.Cleanup(r.ctl.Shutdown)
	return r, fake
}

func TestApplyChangesWritesAndKeepsAProblemsEntry(t *testing.T) {
	r, fake := applyRig(t)
	writeSrc(t, r, fmt.Sprintf(asmSrc, 6))
	seq := r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("applied", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if st.Reload.Bytes != 1 || st.Reload.Chunks != 1 || st.Reload.Writes != 1 || !st.Reload.Strict || st.Reload.Forced {
		t.Fatalf("reload %+v", st.Reload)
	}
	if fake.Count("WithHalted") != 1 || fake.Count("WriteMemory cpu 0811 06") != 1 || fake.Mem[0x0811] != 6 {
		t.Fatalf("calls %q", fake.Calls())
	}
	d := st.Diagnostics[len(st.Diagnostics)-1]
	if d.Key != "hot_patch_applied" || d.Severity != toolchain.Info || !strings.HasSuffix(d.Arg, toolchain.PackArgs([]string{"1", "1"})) {
		t.Fatalf("problems entry %+v", d)
	}
}

func TestApplyChangesRefusesInsteadOfRestarting(t *testing.T) {
	r, fake := applyRig(t)
	writeSrc(t, r, fmt.Sprintf(asmSrc, 1)+"        nop\n")
	seq := r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("refused", func(st Status) bool { return st.Kind == KindReloadRefused && st.Seq > seq && !st.Busy })
	if st.Reload.Reason != ReloadSize || !st.Running || len(r.launches) != 1 || fake.Count("WithHalted") != 0 || fake.Count("Autostart") != 1 {
		t.Fatalf("status %+v calls %q", st.Reload, fake.Calls())
	}
	if d := st.Diagnostics[len(st.Diagnostics)-1]; d.Key != "hot_patch_refused" || !strings.HasPrefix(d.Arg, "size") {
		t.Fatalf("problems entry %+v", d)
	}
}

func TestApplyChangesRefusesAtThePC(t *testing.T) {
	r, fake := applyRig(t)
	// Stopped on the operand's instruction: fine. On the changed byte itself
	// (a program jumped into the middle of it): refused, nothing written.
	fake.StopAt(0x0811, debugger.ReasonPause, "", 0)
	r.wait("stopped", func(st Status) bool { return st.Debug.Stopped() })
	writeSrc(t, r, fmt.Sprintf(asmSrc, 4))
	seq := r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("refused", func(st Status) bool { return st.Kind == KindReloadRefused && st.Seq > seq && !st.Busy })
	if st.Reload.Reason != ReloadPC || st.Reload.At != 0x0811 || fake.Count("WriteMemory") != 0 {
		t.Fatalf("status %+v calls %q", st.Reload, fake.Calls())
	}
	fake.StopAt(0x0810, debugger.ReasonPause, "", 0)
	seq = r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	st = r.wait("applied", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if fake.Mem[0x0811] != 4 || st.Debug.State != debugger.Stopped {
		t.Fatalf("status %+v calls %q", st, fake.Calls())
	}
}

func TestApplyChangesRefusesInAChangedInterruptHandler(t *testing.T) {
	src := "        * = $0810\nmain    jmp main\nirq     lda #%d\n        sta $d020\n        jmp $ea31\nnext    rts\n"
	r := newRig(t, map[string]string{"main.asm": fmt.Sprintf(src, 1)}, asmProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy && st.Kind == KindRunning })
	t.Cleanup(r.ctl.Shutdown)
	fake.Mem[0x0314], fake.Mem[0x0315] = 0x13, 0x08 // CINV points at irq
	fake.HaltPC = 0x0818                            // in the handler, at jmp $ea31
	writeSrc(t, r, fmt.Sprintf(src, 2))
	seq := r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("refused", func(st Status) bool { return st.Kind == KindReloadRefused && st.Seq > seq && !st.Busy })
	if st.Reload.Reason != ReloadIRQ || st.Reload.At != 0x0818 || st.Reload.To != 0x0813 || fake.Count("WriteMemory") != 0 {
		t.Fatalf("status %+v calls %q", st.Reload, fake.Calls())
	}
	// Outside the handler it goes in.
	fake.HaltPC = 0x0810
	seq = r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	r.wait("applied", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if fake.Mem[0x0814] != 2 {
		t.Fatalf("calls %q", fake.Calls())
	}
}

func TestApplyChangesRuntimeDataNeedsForce(t *testing.T) {
	r, fake := applyRig(t)
	fake.Mem[0x0811] = 0x99 // the program changed its own operand
	writeSrc(t, r, fmt.Sprintf(asmSrc, 5))
	seq := r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("refused", func(st Status) bool { return st.Kind == KindReloadRefused && st.Seq > seq && !st.Busy })
	if st.Reload.Reason != ReloadRuntimeData || st.Reload.At != 0x0811 || fake.Mem[0x0811] != 0x99 {
		t.Fatalf("status %+v", st.Reload)
	}
	seq = st.Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true, Force: true}); err != nil {
		t.Fatal(err)
	}
	st = r.wait("forced", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if !st.Reload.Forced || fake.Mem[0x0811] != 5 {
		t.Fatalf("status %+v", st.Reload)
	}
}

// Hot Reload (not strict) keeps restarting an unsafe change, now with the new
// rules too.
func TestHotReloadRestartsOnRuntimeData(t *testing.T) {
	r, fake := applyRig(t)
	fake.Mem[0x0811] = 0x99
	writeSrc(t, r, fmt.Sprintf(asmSrc, 5))
	if err := r.ctl.HotReload(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("restart", func(st Status) bool { return st.Kind == KindReloadRestarted && !st.Busy })
	if st.Reload.Reason != ReloadRuntimeData {
		t.Fatalf("reload %+v", st.Reload)
	}
	if d := st.Diagnostics[len(st.Diagnostics)-1]; d.Key != "hot_patch_restarted" {
		t.Fatalf("problems entry %+v", d)
	}
}

// The breakpoints follow their lines: a line that the new build puts at
// another address (same size, same labels) gets its point there.
func TestApplyChangesMovesBreakpoints(t *testing.T) {
	src := "        * = $0810\n%s\n%s\nl       jmp l\n"
	lda, sta := "        lda #1", "        sta $d020"
	r := newRig(t, map[string]string{"main.asm": fmt.Sprintf(src, lda, sta)}, asmProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.ctl.Breakpoints.Toggle("main.asm", 2) // lda #1 at $0810
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy && st.Kind == KindRunning })
	t.Cleanup(r.ctl.Shutdown)
	if a := r.ctl.Debug().dinfo().AddrsOf("main.asm", 2); len(a) != 1 || a[0].Start != 0x0810 {
		t.Fatalf("before %+v", a)
	}
	// The two lines swap: lda #1 is now line 3, at $0813; the breakpoint
	// stays on line 2, which is now sta $d020 at $0810. Swap the point too,
	// as the editor would when the line is moved.
	writeSrc(t, r, fmt.Sprintf(src, sta, lda))
	r.ctl.Breakpoints.Toggle("main.asm", 2)
	r.ctl.Breakpoints.Toggle("main.asm", 3)
	adds := fake.Count("AddBreakpoint")
	seq := r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	r.wait("applied", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if a := r.ctl.Debug().dinfo().AddrsOf("main.asm", 3); len(a) != 1 || a[0].Start != 0x0813 {
		t.Fatalf("after %+v", a)
	}
	if fake.Count("AddBreakpoint main.asm:3") == 0 || fake.Count("AddBreakpoint") <= adds || fake.Count("SetDebugInfo") != 1 {
		t.Fatalf("calls %q", fake.Calls())
	}
	if !slices.Equal(fake.Mem[0x0810:0x0815], []byte{0x8D, 0x20, 0xD0, 0xA9, 0x01}) {
		t.Fatalf("memory % x", fake.Mem[0x0810:0x0815])
	}
}

func TestApplyOnSave(t *testing.T) {
	r, fake := applyRig(t)
	writeSrc(t, r, fmt.Sprintf(asmSrc, 3))
	if err := r.ctl.ApplyOnSave(); !errors.Is(err, ErrNoReload) {
		t.Fatalf("setting off: %v", err)
	}
	r.set.Run.HotReloadOnSave = true
	seq := r.ctl.Status().Seq
	if err := r.ctl.ApplyOnSave(); err != nil {
		t.Fatal(err)
	}
	st := r.wait("applied", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if !st.Reload.Strict || fake.Mem[0x0811] != 3 {
		t.Fatalf("status %+v", st.Reload)
	}
	r.ctl.Stop()
	r.wait("stopped", func(st Status) bool { return !st.Running })
	if err := r.ctl.ApplyOnSave(); !errors.Is(err, ErrNoReload) {
		t.Fatalf("nothing running: %v", err)
	}
}
