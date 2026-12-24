package ui

import (
	"context"
	"image"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/debugger"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

const inlineAsmSrc = `*=$0900
border = $d020
vec = $0314
ptr = $fb
start:
  lda #$05
  sta border
  ldx #3
  lda tab,x
  lda (ptr),y
  bne start
  jmp (vec)
tab: !byte 1,2,3,4
`

func newInlineRig(t *testing.T) *debugRig {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         inlineAsmSrc,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "a.asm"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.waitFor("symbols", func() bool { _, ok := h.s.symbolValue("border"); return ok })
	return &debugRig{harness: h, fake: fake}
}

// stopWith stops at a 1-based line with the registers and waits for the
// values of that stop.
func (r *debugRig) stopWith(line int, regs debugger.Registers) {
	r.t.Helper()
	r.fake.SetRegs(regs)
	r.fake.StopAt(0xC000, debugger.ReasonBreakpoint, "a.asm", line)
	r.waitFor("stop", func() bool {
		return r.s.dbgStatus.Stopped() && r.s.dbg.have && r.s.dbg.snap.Gen == r.s.dbgStatus.Gen && len(r.s.inl.segs) > 0
	})
}

func segTexts(segs []view.InlineSeg) string {
	var out []string
	for _, s := range segs {
		t := s.Text
		if s.Changed {
			t += "!"
		}
		out = append(out, t)
	}
	return strings.Join(out, " ")
}

func TestInlineValuesShowAndMarkChanges(t *testing.T) {
	r := newInlineRig(t)
	r.press(key.NameF5, 0)
	r.waitFor("build", func() bool { return r.s.dbg != nil || r.s.probs.Len() > 0 })
	for i := 0; i < r.s.probs.Len(); i++ {
		t.Logf("problem: %+v", r.s.probs.At(i))
	}
	r.startDebugging()
	r.fake.Mem[0xD020] = 0x06
	r.stopWith(7, debugger.Registers{A: 0x05, X: 0x03})
	if got := segTexts(r.s.inl.segs[6]); got != "border=$06" {
		t.Fatalf("sta line: %q", got)
	}
	if got := segTexts(r.s.inl.segs[7]); got != "X=$03" {
		t.Errorf("ldx #3 shows %q", got)
	}
	if got := segTexts(r.s.inl.segs[11]); !strings.HasPrefix(got, "(vec)=$") {
		t.Errorf("jmp (vec): %q", got)
	}
	if got := segTexts(r.s.inl.segs[9]); !strings.Contains(got, "A=$05") || !strings.Contains(got, "Y=$00") || !strings.Contains(got, "(ptr)=$") {
		t.Errorf("(ptr),y: %q", got)
	}
	if got := segTexts(r.s.inl.segs[8]); !strings.Contains(got, "tab,X=$") || !strings.Contains(got, "X=$03") {
		t.Errorf("tab,x: %q", got)
	}
	if r.s.execDoc.ed.InlineVals == nil {
		t.Fatal("the editor has no inline values")
	}
	// The next stop: what differs is marked, what is the same is not.
	r.fake.Mem[0xD020] = 0x07
	r.stopWith(7, debugger.Registers{A: 0x05, X: 0x03})
	r.waitFor("second stop", func() bool { return strings.Contains(segTexts(r.s.inl.segs[6]), "border=$07") })
	if got := segTexts(r.s.inl.segs[6]); got != "border=$07!" {
		t.Fatalf("second stop: %q", got)
	}
	// A frame at a narrow width draws without trouble.
	r.size = image.Pt(360, 500)
	r.frame()
}

func TestInlineValuesToggleAndDisabledReason(t *testing.T) {
	r := newInlineRig(t)
	if on, why := r.s.cmdState(ide.CmdInlineValues); !on {
		t.Fatalf("without a session: on %v, why %q", on, why)
	}
	if !r.s.inlineVals {
		t.Fatal("not on by default")
	}
	// A setting: toggling without a session flips it and the menu check.
	r.s.disp.Do(ide.CmdInlineValues)
	if r.s.inlineVals || r.s.itemChecked(menuItem{cmd: ide.CmdInlineValues}) {
		t.Fatal("not off without a session")
	}
	r.s.disp.Do(ide.CmdInlineValues)
	if !r.s.inlineVals || !r.s.itemChecked(menuItem{cmd: ide.CmdInlineValues}) {
		t.Fatal("not on again without a session")
	}
	r.startDebugging()
	if on, why := r.s.cmdState(ide.CmdInlineValues); !on {
		t.Fatalf("with a session: %s", why)
	}
	r.fake.Mem[0xD020] = 0x06
	r.stopWith(7, debugger.Registers{A: 0x05})
	if !r.s.itemChecked(menuItem{cmd: ide.CmdInlineValues}) {
		t.Error("the menu item is not checked")
	}
	r.s.disp.Do(ide.CmdInlineValues)
	if r.s.inlineVals || r.s.inl.segs != nil || r.s.execDoc.ed.InlineVals != nil || r.s.status == "" {
		t.Fatalf("not off: %v %v", r.s.inlineVals, r.s.inl.segs)
	}
	r.s.disp.Do(ide.CmdInlineValues) // on again: the stop that is shown gets its values
	r.waitFor("values again", func() bool { return len(r.s.inl.segs) > 0 })
	// The program runs: the values go. The session ends: the memory of them goes.
	r.fake.Mem[0] = 0
	r.press(key.NameF5, key.ModShift)
	r.waitFor("session end", func() bool { return !r.s.dbgStatus.Active })
	r.frame()
	if r.s.inl.segs != nil || r.s.inl.last != nil || r.s.inl.planOD != nil {
		t.Fatalf("values after the session: %+v", r.s.inl)
	}
	if on, _ := r.s.cmdState(ide.CmdInlineValues); !on {
		t.Error("disabled without a session")
	}
}

func TestInlineValuesInBothLocales(t *testing.T) {
	r := newInlineRig(t)
	en := r.s.cmdTitle(ide.CmdInlineValues)
	r.s.disp.Do(ide.CmdViewLanguagePl)
	r.frame()
	pl := r.s.cmdTitle(ide.CmdInlineValues)
	if en == "" || pl == "" || en == pl || strings.HasPrefix(en, "cmd_") || strings.HasPrefix(pl, "cmd_") {
		t.Fatalf("titles %q %q", en, pl)
	}
	for _, id := range []string{"settings_inline_values", "status_inline_values_on", "status_inline_values_off"} {
		if v := r.s.tr.T(id); v == "" || v == id {
			t.Errorf("no Polish text for %s", id)
		}
	}
}

func TestInlineValuesInTheMenuAndSettings(t *testing.T) {
	r := newInlineRig(t)
	var items []menuItem
	for _, top := range r.s.menu.tops {
		if top.title == r.s.tr.T("menu_debug") {
			items = top.items()
		}
	}
	if !menuCmds(items)[ide.CmdInlineValues] {
		t.Error("not in the Debug menu")
	}
	r.s.runCommand("settings.open")
	r.frame()
	row := -1
	for i, rw := range r.s.setd.rows {
		if rw.kind == setInlineVals {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("no Settings row")
	}
	if r.s.settingsValue(r.s.setd.rows[row]) != "on" {
		t.Error("the row is not on")
	}
}

func TestInlineValuesOfBasicVariables(t *testing.T) {
	r := newDebugRig(t)
	r.s.inl = inlineState{}
	od := r.s.cur
	od.ed.Exec = 1
	r.s.execDoc = od
	r.s.dbgStatus.Stop = &debugger.Stop{Seq: 1}
	r.s.inl.plan = []inlineLine{{line: 0, vars: []string{"HE%", "A$", "ZZ"}}}
	r.s.inl.planOD = od
	snap := &ide.Snapshot{Stop: &debugger.Stop{Seq: 1}, Vars: &basicvars.Result{Vars: []basicvars.Var{
		{Name: "HE%", Kind: basicvars.Int, Value: basicvars.Value{Kind: basicvars.Int, Int: 7}},
	}}}
	r.s.fillInline(snap)
	got := segTexts(r.s.inl.segs[0])
	if !strings.HasPrefix(got, "HE%=7") || strings.Contains(got, "ZZ") || strings.Contains(got, "A$") {
		t.Fatalf("variables: %q", got)
	}
}
