package ui

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"pagezero/internal/extools"
	"pagezero/internal/extools/extoolstest"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Every tool has its purpose, and every note and "where" key exists, in
// both languages.
func TestToolsWindowTexts(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		for _, tl := range extools.All() {
			keys := []string{"xt_purpose_" + tl.ID}
			if tl.WhereKey != "" {
				keys = append(keys, tl.WhereKey)
			}
			for _, r := range tl.Recipes {
				if r.NoteKey != "" {
					keys = append(keys, r.NoteKey)
				}
			}
			for _, k := range keys {
				if got := s.tr.T(k); got == "" || got == k {
					t.Errorf("%s: %s missing", lang, k)
				}
			}
			for _, l := range s.xtDetails(tl) {
				if strings.Contains(l, "xt_") || strings.Contains(l, "{{") {
					t.Errorf("%s: %s: raw text %q", lang, tl.ID, l)
				}
			}
		}
	}
}

func testToolsState(t *testing.T) (*state, string) {
	t.Helper()
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	s := newState(Options{Tr: tr, Config: cfg}, func() {})
	s.xt.check = func(_ context.Context, tl extools.Tool, env extools.Env) extools.State {
		return extools.State{Tool: tl, Status: extools.Missing}
	}
	s.xt.goos = "darwin"
	return s, cfg.SettingsPath()
}

func TestToolsConfirmText(t *testing.T) {
	s, _ := testToolsState(t)
	s.xt.toolsDir = func() (string, error) { return filepath.Join("/home/u/tools"), nil }
	s.xtInit()
	vice, _ := extools.ByID("vice_c64")
	var brew, dl, apt extools.Recipe
	for _, r := range vice.Recipes {
		switch r.Method {
		case extools.Brew:
			brew = r
		case extools.Download:
			dl = r
		case extools.Apt:
			apt = r
		}
	}
	got := s.xtConfirmText(vice, brew)
	for _, want := range []string{"brew install vice", "GPL-2.0-or-later", "never asks for an administrator password"} {
		if !strings.Contains(got, want) {
			t.Errorf("brew confirm lacks %q:\n%s", want, got)
		}
	}
	got = s.xtConfirmText(vice, dl)
	for _, want := range []string{dl.URL, dl.SHA256, filepath.Join("/home/u/tools", "vice-3.10"), "45.1 MB",
		filepath.Join("/home/u/tools", "vice-3.10", "GTK3VICE-3.10-win64", "bin", "x64sc.exe")} {
		if !strings.Contains(got, want) {
			t.Errorf("download confirm lacks %q:\n%s", want, got)
		}
	}
	// The question names the tool, not a settings key (audit 65B, R65B-R3).
	if strings.Contains(got, "vice.c64") || !strings.Contains(got, s.toolName(vice)) {
		t.Errorf("download confirm names a settings key or no tool:\n%s", got)
	}
	got = s.xtConfirmText(vice, apt)
	for _, want := range []string{"sudo apt install vice", "does not run it", "without the Commodore ROMs"} {
		if !strings.Contains(got, want) {
			t.Errorf("apt confirm lacks %q:\n%s", want, got)
		}
	}
	// apt opens a box with Copy Command, not Install.
	s.xtAskInstall(vice, apt)
	if s.modal == nil || s.modal.btns[0].label != "Copy Command" {
		t.Fatalf("apt box: %+v", s.modal)
	}
	s.modal = nil
	s.xtAskInstall(vice, brew)
	if s.modal == nil || s.modal.btns[0].label != "Install" {
		t.Fatalf("brew box: %+v", s.modal)
	}
}

func TestToolsButtonsPerOS(t *testing.T) {
	s, _ := testToolsState(t)
	s.openTools("comal80")
	labels := func() []string {
		var out []string
		for _, b := range s.xtButtons() {
			out = append(out, b.label)
		}
		return out
	}
	if got := strings.Join(labels(), "|"); got != "Locate…|Check Again" {
		t.Errorf("commercial: %s", got)
	}
	s.openTools("vice_c64")
	if got := strings.Join(labels(), "|"); got != "Install with Homebrew|Locate…|Open Homepage|Check Again" {
		t.Errorf("vice darwin: %s", got)
	}
	s.xt.goos = "windows"
	if got := strings.Join(labels(), "|"); got != "Install with winget|Download 3.10|Locate…|Open Homepage|Check Again" {
		t.Errorf("vice windows: %s", got)
	}
	s.xt.goos = "linux"
	if got := strings.Join(labels(), "|"); got != "Command (apt)|Locate…|Open Homepage|Check Again" {
		t.Errorf("vice linux: %s", got)
	}
	s.openTools("vice_roms")
	for _, l := range labels() {
		if l == "Locate…" {
			t.Error("the ROMs are not located on their own")
		}
	}
}

// waitXT runs the background answers until cond holds.
func waitXT(t *testing.T, s *state, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		s.pollXT()
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	lines, _ := s.xt.log.Lines()
	t.Fatalf("timed out; note %q, log %q", s.xt.note, lines)
}

func TestToolsPackageManagerInstall(t *testing.T) {
	s, cfgPath := testToolsState(t)
	var ran []string
	var mu sync.Mutex
	s.xt.runner = extools.Runner{
		GOOS:    "darwin",
		Resolve: func(n string) (string, error) { return "/opt/homebrew/bin/" + n, nil },
		Exec: func(_ context.Context, path string, args []string, out io.Writer) error {
			mu.Lock()
			ran = append(ran, path+" "+strings.Join(args, " "))
			mu.Unlock()
			fmt.Fprintln(out, "==> Pouring llvm")
			return nil
		},
	}
	// After the install clangd is found in Homebrew's keg-only folder.
	keg := "/opt/homebrew/opt/llvm/bin/clangd"
	s.xt.check = func(_ context.Context, tl extools.Tool, env extools.Env) extools.State {
		mu.Lock()
		done := len(ran) > 0
		mu.Unlock()
		if tl.ID == "clangd" && done {
			return extools.State{Tool: tl, Status: extools.Found, Path: keg, Unsaved: true, Version: "23.1.7"}
		}
		return extools.State{Tool: tl}
	}
	s.openTools("clangd")
	tl, _ := extools.ByID("clangd")
	s.xtInstall(tl, tl.RecipesFor("darwin")[0])
	waitXT(t, s, func() bool { return !s.xt.busy && strings.HasPrefix(s.xt.note, "Saved") })
	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 1 || ran[0] != "/opt/homebrew/bin/brew install llvm" {
		t.Errorf("ran %q", ran)
	}
	s.flushSettings()
	set, _, err := settings.Load(cfgPath)
	if err != nil || set.Tools.Clangd != keg {
		t.Errorf("clangd setting %q %v", set.Tools.Clangd, err)
	}
	if l, _ := s.xt.log.Lines(); len(l) < 2 || l[0] != "$ brew install llvm" {
		t.Errorf("log %q", l)
	}
}

func TestToolsDownloadInstall(t *testing.T) {
	s, cfgPath := testToolsState(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: "dasm", Method: zip.Deflate}
	h.SetMode(0o755)
	w, _ := zw.CreateHeader(h)
	w.Write([]byte("#!/bin/sh\necho DASM 2.20.18\n"))
	zw.Close()
	body := buf.Bytes()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	sum := sha256.Sum256(body)
	tools := t.TempDir()
	s.xt.get = extoolstest.Getter(srv.Client())
	s.xt.toolsDir = func() (string, error) { return tools, nil }
	tl := extools.Tool{ID: "dasm", Name: "DASM", Kind: extools.KindFile, Setting: "tools.dasm"}
	r := extools.Recipe{Method: extools.Download, URL: srv.URL + "/d.zip", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body)),
		Format: extools.FormatZip, Dir: "dasm-2.20.18", Binary: "dasm", Version: "2.20.18"}
	s.openTools("dasm")
	s.xtInstall(tl, r)
	waitXT(t, s, func() bool { return !s.xt.busy && strings.HasPrefix(s.xt.note, "Saved") })
	s.flushSettings()
	set, _, err := settings.Load(cfgPath)
	if want := filepath.Join(tools, "dasm-2.20.18", "dasm"); err != nil || set.Tools.Dasm != want {
		t.Errorf("dasm setting %q, want %q (%v)", set.Tools.Dasm, want, err)
	}
	// A wrong hash is refused and nothing is saved.
	r.SHA256 = strings.Repeat("1", 64)
	r.Dir = "other"
	s.xtInstall(tl, r)
	waitXT(t, s, func() bool { return !s.xt.busy })
	if !strings.Contains(s.xt.note, "SHA-256") {
		t.Errorf("note %q", s.xt.note)
	}
	if _, err := os.Stat(filepath.Join(tools, "other")); err == nil {
		t.Error("unpacked despite a wrong hash")
	}
}

func TestMissingToolMapping(t *testing.T) {
	for _, c := range []struct {
		st   ide.Status
		want string
	}{
		{ide.Status{Kind: ide.KindNoVice, SettingsKey: "vice.vic20"}, "vice_vic20"},
		{ide.Status{Kind: ide.KindNoVice, X16: true, SettingsKey: "vice.x16"}, "x16emu"},
		{ide.Status{Kind: ide.KindNoVice, MEGA65: true, SettingsKey: "vice.mega65"}, "xmega65"},
		{ide.Status{Kind: ide.KindNoDialect, MEGA65: true, SettingsKey: "images.mega65_rom"}, "mega65_rom"},
		{ide.Status{Kind: ide.KindNoDialect, SettingsKey: "dialects.simons"}, "simons"},
		{ide.Status{Kind: ide.KindError, Err: fmt.Errorf("build: %w", &toolchain.CompilerProblem{Kind: toolchain.ACME, Part: toolchain.PartTool})}, "acme"},
		{ide.Status{Kind: ide.KindError, Err: &toolchain.CompilerProblem{Kind: toolchain.KickAss, Part: toolchain.PartJava}}, "java"},
		{ide.Status{Kind: ide.KindError, Err: &toolchain.CompilerProblem{Kind: toolchain.CC65, Part: toolchain.PartBinutils}}, "ca65"},
		{ide.Status{Kind: ide.KindError, Err: &toolchain.CompilerProblem{Kind: toolchain.LLVMMOS, Part: toolchain.PartTool}}, "llvm_mos"},
		{ide.Status{Kind: ide.KindBuildFailed, Diagnostics: []toolchain.Diagnostic{{Key: "x"}, {Key: "prog8_no_java"}}}, "java"},
		{ide.Status{Kind: ide.KindBuildFailed, Diagnostics: []toolchain.Diagnostic{{Key: "bld_pack_no_exomizer"}}}, "exomizer"},
		{ide.Status{Kind: ide.KindError, Err: errors.New("other")}, ""},
		{ide.Status{Kind: ide.KindBuilt}, ""},
	} {
		if got := missingTool(c.st); got != c.want {
			t.Errorf("%+v: %q, want %q", c.st, got, c.want)
		}
		if c.want != "" {
			if _, ok := extools.ByID(c.want); !ok {
				t.Errorf("%s is not a tool", c.want)
			}
		}
	}
}

// Run without VICE: the status bar offers Install or Locate…, and a click
// opens the Tools window on VICE.
func TestRunWithoutViceOffersInstall(t *testing.T) {
	root := writeProject(t, map[string]string{"hello.bas": "10 print 1\n"})
	deps, _ := fakeDeps(t, false)
	h := newHarness(t, filepath.Join(root, "hello.bas"), deps)
	h.s.xt.check = func(_ context.Context, tl extools.Tool, _ extools.Env) extools.State { return extools.State{Tool: tl} }
	h.press(runKey())
	h.waitFor("message", func() bool { return strings.Contains(h.s.status, "VICE") })
	if h.s.xt.missing != "vice_c64" {
		t.Fatalf("missing %q", h.s.xt.missing)
	}
	h.frame()
	at := f32.Pt(float32(h.size.X-6), float32(h.size.Y-12))
	h.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	h.frame()
	h.frame()
	if !h.s.xt.open {
		t.Fatal("the Tools window did not open")
	}
	if tl, _ := h.s.xt.selected(); tl.ID != "vice_c64" {
		t.Errorf("selected %s", tl.ID)
	}
	// The window draws with every state, in a small window too.
	h.size = image.Pt(500, 300)
	h.frame()
}

// A row without a result yet shows no state word; the title carries the
// single "checking" note.
func TestToolsStateEmptyUntilChecked(t *testing.T) {
	s, _ := testToolsState(t)
	s.xtInit()
	vice, _ := extools.ByID("vice_c64")
	if txt, good := s.xtStateText(vice); txt != "" || good {
		t.Fatalf("unchecked row shows %q, %v", txt, good)
	}
	s.xt.states = map[string]extools.State{vice.ID: {Tool: vice, Status: extools.Missing}}
	if txt, _ := s.xtStateText(vice); txt == "" {
		t.Fatal("checked row has no state text")
	}
}

// The Tools text is built from whole sentences: the MEGA65 ROM shows its
// paragraph as it is, and no tool has a doubled period in EN or PL.
func TestToolsTextComposition(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		for _, tl := range extools.All() {
			for _, l := range s.xtDetails(tl) {
				if strings.Contains(l, "..") || strings.Contains(l, ". .") {
					t.Errorf("%s: %s: doubled period in %q", lang, tl.ID, l)
				}
			}
			if tl.ID != "mega65_rom" {
				continue
			}
			lines := s.xtDetails(tl)
			want := tr.T("xt_where_mega65_rom")
			found := false
			for _, l := range lines {
				if l == want {
					found = true
				}
				if strings.Contains(l, want) && l != want {
					t.Errorf("%s: paragraph pasted into %q", lang, l)
				}
			}
			if !found {
				t.Errorf("%s: MEGA65 ROM paragraph not shown as its own line: %q", lang, lines)
			}
			if !strings.HasSuffix(want, ".") || strings.HasSuffix(want, "..") {
				t.Errorf("%s: paragraph must end with one period: %q", lang, want)
			}
		}
	}
}
