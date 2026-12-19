package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/scripts"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// scriptWindow opens root with a config folder of its own, so trust and
// the user's scripts folder are the test's.
func scriptWindow(t *testing.T, root string, userScripts map[string]string) (*harness, *ide.UserConfig) {
	t.Helper()
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	for name, body := range userScripts {
		p := filepath.Join(cfg.Dir, scripts.DirName, name)
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, []byte(body), 0o644))
	}
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s, _, err := settings.Load(cfg.SettingsPath())
		return s, err
	}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(Options{Tr: tr, Path: root, Deps: &deps, Config: cfg}, func() {})
	t.Cleanup(h.s.scriptsShutdown)
	h.frame()
	h.frame()
	h.waitLoaded()
	h.waitScripts()
	return h, cfg
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (h *harness) waitScripts() {
	h.t.Helper()
	h.waitFor("the scripts", func() bool { return h.s.scr.started && h.s.scr.loadCh == nil })
}

func (h *harness) waitRun() {
	h.t.Helper()
	h.waitFor("the script run", func() bool { return h.s.scr.run == nil })
}

func scriptProject(t *testing.T, script string) string {
	return writeProject(t, map[string]string{
		"pagezero.toml":   "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":    "start:  lda #1\n        rts\n",
		"scripts/doc.lua": script,
	})
}

const upperScript = `-- upper case the selection, or the whole text
pz.command("upper", "Upper Case", function()
  local s = pz.selection()
  if s == "" then
    pz.set_text(pz.text():upper())
  else
    pz.replace_selection(s:upper())
  end
  pz.status("upper done")
end)
`

func paletteHas(h *harness, title string) bool {
	h.s.openPalette(palCommands)
	defer h.s.closePalette()
	for _, x := range h.s.pal.titles {
		if x == title {
			return true
		}
	}
	return false
}

// A project's scripts wait for the folder to be trusted; the window says
// so, lists them as not loaded and loads them when the folder is trusted.
func TestProjectScriptsNeedTrust(t *testing.T) {
	root := scriptProject(t, upperScript)
	h, _ := scriptWindow(t, root, nil)
	if len(h.s.scr.cmds) != 0 || paletteHas(h, "Script: Upper Case") {
		t.Fatal("an untrusted project's script was loaded")
	}
	if !strings.Contains(h.s.status, "not loaded: 1") {
		t.Errorf("status %q", h.s.status)
	}
	h.s.disp.Do(ide.CmdScriptsShow)
	h.frame()
	if !h.s.pal.open || len(h.s.pal.items) != 1 || !strings.Contains(h.s.pal.items[0].title, "not trusted") {
		t.Fatalf("show: %+v", h.s.pal.items)
	}
	h.s.closePalette()

	trustNow(t, h)
	h.waitScripts()
	if !paletteHas(h, "Script: Upper Case") {
		t.Fatalf("no command after trusting; status %q", h.s.status)
	}
	h.s.disp.Do(ide.CmdUntrustFolder)
	h.frame()
	h.waitScripts()
	if len(h.s.scr.cmds) != 0 {
		t.Error("the command stayed after the trust was taken back")
	}
}

// A command runs off the window's goroutine and its change is one undo
// step.
func TestScriptCommandEditsTheDocument(t *testing.T) {
	root := scriptProject(t, upperScript)
	h, _ := scriptWindow(t, root, nil)
	trustNow(t, h)
	h.waitScripts()
	before := string(h.s.ed.Buf.Bytes())
	c := ide.ScriptCommand("scripts/doc.lua", "upper")
	h.s.runCommand(c)
	h.waitRun()
	if got := string(h.s.ed.Buf.Bytes()); got != strings.ToUpper(before) {
		t.Fatalf("text %q", got)
	}
	if h.s.status != "upper done" {
		t.Errorf("status %q", h.s.status)
	}
	h.s.disp.Do(ide.CmdEditUndo)
	h.frame()
	if got := string(h.s.ed.Buf.Bytes()); got != before {
		t.Errorf("one undo gives %q", got)
	}
	// From the palette.
	h.s.openPalette(palCommands)
	h.s.pal.ed.SetText(">upper case")
	h.s.refilter()
	if len(h.s.pal.items) == 0 || h.s.pal.items[0].cmd != c {
		t.Fatalf("palette rows %+v", h.s.pal.items)
	}
	h.s.paletteRun(0)
	h.waitRun()
	if got := string(h.s.ed.Buf.Bytes()); got != strings.ToUpper(before) {
		t.Errorf("palette run: %q", got)
	}
	// From the Tools > Scripts menu.
	found := false
	for _, it := range h.s.scriptMenu() {
		found = found || it.cmd == c
	}
	if !found {
		t.Error("the command is not in the Scripts menu")
	}
}

// Errors and printed lines go to the Problems panel with the script's file
// and line; a runaway script is stopped and the window keeps drawing.
func TestScriptErrorsAndRunaway(t *testing.T) {
	root := scriptProject(t, `pz.command("fail", "Fail", function()
  print("before")
  local x = nil
  return x.y
end)
pz.command("loop", "Loop", function()
  while true do end
end)
`)
	h, _ := scriptWindow(t, root, nil)
	trustNow(t, h)
	h.waitScripts()
	h.s.runCommand(ide.ScriptCommand("scripts/doc.lua", "fail"))
	h.waitRun()
	var gotErr, gotPrint bool
	for i := 0; i < h.s.probs.Len(); i++ {
		p := h.s.probs.At(i)
		if p.Tool != scriptTool {
			continue
		}
		if p.Severity == toolchain.Error && p.File == "scripts/doc.lua" && p.Line == 4 {
			gotErr = true
		}
		if p.Severity == toolchain.Info && p.Message == "before" && p.Line == 2 {
			gotPrint = true
		}
	}
	if !gotErr || !gotPrint || !h.s.panel.visible {
		t.Fatalf("problems: error %v, print %v, panel %v", gotErr, gotPrint, h.s.panel.visible)
	}
	// Jumping to the error opens the script at its line.
	for i := 0; i < h.s.probs.Len(); i++ {
		if p := h.s.probs.At(i); p.Severity == toolchain.Error && p.Tool == scriptTool {
			if !h.s.jump(p) || !strings.HasSuffix(h.s.cur.doc.Path, "doc.lua") {
				t.Errorf("jump: %q", h.s.status)
			}
			if line, _ := h.s.ed.Caret(); line != 3 {
				t.Errorf("caret line %d", line)
			}
		}
	}

	old := scripts.RunLimits
	scripts.RunLimits.Time = 300 * time.Millisecond
	defer func() { scripts.RunLimits = old }()
	h.s.runCommand(ide.ScriptCommand("scripts/doc.lua", "loop"))
	start := time.Now()
	frames := 0
	for h.s.scr.run != nil && time.Since(start) < 5*time.Second {
		h.frame()
		frames++
		time.Sleep(time.Millisecond)
	}
	if h.s.scr.run != nil {
		t.Fatal("the runaway script was not stopped")
	}
	if frames < 5 {
		t.Errorf("only %d frames while the script ran", frames)
	}
	stopped := false
	for i := 0; i < h.s.probs.Len(); i++ {
		p := h.s.probs.At(i)
		stopped = stopped || p.Tool == scriptTool && strings.Contains(p.Message, "too long") && p.Line == 7
	}
	if !stopped {
		t.Error("the stop is not in the Problems panel")
	}
}

// A change made while the script runs wins: the script's result is dropped.
func TestScriptResultDroppedWhenTheDocumentChanged(t *testing.T) {
	root := scriptProject(t, `pz.command("slow", "Slow", function()
  local t = pz.text()
  local n = 0
  for i = 1, 3e6 do n = n + 1 end
  pz.set_text("replaced")
end)
`)
	h, _ := scriptWindow(t, root, nil)
	trustNow(t, h)
	h.waitScripts()
	// The loop takes over 3 s under the race detector: give it room, so
	// the script ends normally and only the typed change can drop it.
	old := scripts.RunLimits
	scripts.RunLimits.Time = 60 * time.Second
	defer func() { scripts.RunLimits = old }()
	h.s.runCommand(ide.ScriptCommand("scripts/doc.lua", "slow"))
	h.s.ed.InsertText("typed ")
	h.waitRun()
	if got := string(h.s.ed.Buf.Bytes()); got == "replaced" || !strings.Contains(got, "typed ") {
		t.Errorf("text %q", got)
	}
	if !strings.Contains(h.s.status, "changed while the script ran") {
		t.Errorf("status %q", h.s.status)
	}
}

// User scripts load without a trusted project, and saving a script loads
// the scripts again.
func TestUserScriptsAndReloadOnSave(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "start: rts\n",
	})
	h, cfg := scriptWindow(t, root, map[string]string{
		"mine.lua": "pz.command(\"hello\", \"Hello\", function() pz.insert(\"hi\") end)\r\n",
		"bad.lua":  "pz.command(\"x\", \"X\", function() end\n",
	})
	c := ide.ScriptCommand(scripts.UserPrefix+"mine.lua", "hello")
	if _, ok := h.s.scr.cmds[c]; !ok {
		t.Fatalf("user script not loaded; status %q", h.s.status)
	}
	if !strings.Contains(h.s.status, "errors: 1") {
		t.Errorf("status %q", h.s.status)
	}
	var bad bool
	for i := 0; i < h.s.probs.Len(); i++ {
		p := h.s.probs.At(i)
		if p.Tool == scriptTool && p.File == scripts.UserPrefix+"bad.lua" {
			bad = true
			if !h.s.jump(p) || !strings.HasSuffix(h.s.cur.doc.Path, "bad.lua") {
				t.Errorf("jump to a user script: %q", h.s.status)
			}
		}
	}
	if !bad {
		t.Fatal("the syntax error is not in the Problems panel")
	}
	// Fix the broken script in the editor and save it.
	h.s.ed.SetText([]byte("pz.command(\"x\", \"Fixed\", function() end)\n"))
	h.s.save()
	h.waitScripts()
	if _, ok := h.s.scr.cmds[ide.ScriptCommand(scripts.UserPrefix+"bad.lua", "x")]; !ok {
		t.Fatalf("not reloaded on save; status %q", h.s.status)
	}
	if !strings.Contains(h.s.status, "Scripts loaded: 2, commands: 2") {
		t.Errorf("status %q", h.s.status)
	}
	_ = cfg
}

// Without any scripts folder nothing is started.
func TestNoScriptsNoWork(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "start: rts\n",
	})
	h, _ := scriptWindow(t, root, nil)
	if h.s.scr.list != nil || h.s.scr.loadCh != nil {
		t.Error("work without scripts")
	}
	h.s.disp.Do(ide.CmdScriptsReload)
	if !strings.Contains(h.s.status, "No scripts found") {
		t.Errorf("status %q", h.s.status)
	}
}

func TestNewScriptWritesTheTemplateAndLoadsIt(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h, cfg := scriptWindow(t, root, nil)
	h.s.runCommand(ide.CmdScriptsNew)
	first := filepath.Join(cfg.Dir, scripts.DirName, "new-script.lua")
	b, err := os.ReadFile(first)
	if err != nil || string(b) != scriptTemplate {
		t.Fatalf("template not written: %v (%s)", err, h.s.status)
	}
	h.s.runCommand(ide.CmdScriptsNew)
	if _, err := os.Stat(filepath.Join(cfg.Dir, scripts.DirName, "new-script-2.lua")); err != nil {
		t.Fatalf("a second script overwrote or failed: %v", err)
	}
	h.waitScripts()
	if len(h.s.scr.order) == 0 {
		t.Fatal("the command of the template is not registered")
	}
	// The template is the example of the manual.
	man, err := os.ReadFile(filepath.Join("..", "..", "docs", "manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(scriptTemplate, "\n")[2:] {
		if line != "" && !strings.Contains(string(man), line) {
			t.Errorf("manual lacks %q", line)
		}
	}
}
