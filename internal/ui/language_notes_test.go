package ui

import (
	"os"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/problems"
)

func TestLanguageSwitchRewordsNotesAndProblems(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	s := r.s
	en, pl := s.tr, mustTr(t, "pl")
	args := map[string]any{"File": "x.sid"}

	// Notes of the panels, the status line and the sfx problem.
	s.status = en.TF("music_added", args)
	s.dbg.note = en.TF("dbg_err_value", map[string]any{"Text": "zz"})
	s.mus.note = en.TF("music_added", args)
	s.mus.sfx.problem = en.T("sfx_no_project")
	s.mm.note = en.T("memmap_no_source")
	s.sid.note = en.T("sid_err_no_tune")
	s.gfx.imp = &importDlg{note: en.T("gfx_import_no_rom")}
	// A text that is not one of ours must stay as it is.
	s.dbg.prompt.label = "compiler said: bad"

	// Problems: keyed ones are worded at draw time, tool output is kept.
	s.probs.Set([]problems.Problem{
		{File: "a.bas", Line: 1, Message: "Prog8 needs 64tass.", Key: "prog8_no_64tass", Tool: "prog8c"},
		{File: "a.bas", Line: 2, Message: "syntax error in line 2", Tool: "acme"},
	})
	if got := s.problemMessage(s.probs.At(0)); got != en.T("prog8_no_64tass") {
		t.Fatalf("before: %q", got)
	}

	s.setUILanguage("pl", false)
	for name, c := range map[string]struct{ got, want string }{
		"status":  {s.status, pl.TF("music_added", args)},
		"dbg":     {s.dbg.note, pl.TF("dbg_err_value", map[string]any{"Text": "zz"})},
		"music":   {s.mus.note, pl.TF("music_added", args)},
		"sfx":     {s.mus.sfx.problem, pl.T("sfx_no_project")},
		"memmap":  {s.mm.note, pl.T("memmap_no_source")},
		"sid":     {s.sid.note, pl.T("sid_err_no_tune")},
		"import":  {s.gfx.imp.note, pl.T("gfx_import_no_rom")},
		"problem": {s.problemMessage(s.probs.At(0)), pl.T("prog8_no_64tass")},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", name, c.got, c.want)
		}
	}
	if got := s.problemMessage(s.probs.At(1)); got != "syntax error in line 2" {
		t.Errorf("tool text changed: %q", got)
	}
	if s.dbg.prompt.label != "compiler said: bad" {
		t.Errorf("foreign text changed: %q", s.dbg.prompt.label)
	}
}

func TestLanguageSwitchKeepsModalOpenAndRewordsIt(t *testing.T) {
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	h := newHarnessOpts(t, Options{Config: cfg})
	s := h.s
	en, pl := s.tr, mustTr(t, "pl")
	acted := false
	s.showModal(en.T("trust_yes"), en.TF("music_added", map[string]any{"File": "q"}),
		modalBtn{label: en.T("trust_yes"), def: true, act: func() { acted = true }},
		modalBtn{label: en.T("btn_cancel"), cancel: true})

	// The settings file changes while the window is away; focus returns.
	if err := os.WriteFile(cfg.SettingsPath(), []byte("[ui]\nlanguage = \"pl\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.onFocus()
	s.pumpBg(func() bool { return s.langIs("pl") })
	if !s.langIs("pl") {
		t.Fatal("language did not follow the file")
	}
	m := s.modal
	if m == nil {
		t.Fatal("the modal was closed by the language switch")
	}
	if m.title != pl.T("trust_yes") || m.msg != pl.TF("music_added", map[string]any{"File": "q"}) ||
		m.btns[0].label != pl.T("trust_yes") || m.btns[1].label != pl.T("btn_cancel") {
		t.Fatalf("modal not reworded: %+v", m)
	}
	s.answerModal(0)
	if !acted || s.modal != nil {
		t.Fatal("the reworded modal no longer works")
	}
}
