package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/secret"
	"pagezero/internal/settings"
)

// ultRig opens the settings dialog with a fake keychain.
func ultRig(t *testing.T, store secret.Store) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	deps := ide.DefaultDeps()
	deps.Secrets = store
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	h := newHarnessOpts(t, Options{Config: cfg, Deps: &deps, Path: filepath.Join(root, "src", "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.runCommand(ide.CmdSettingsOpen)
	h.waitFor("dialog", func() bool { h.frame(); return !h.s.setd.focus })
	h.settleSettings()
	return h
}

func (s *state) typeInRow(kind int, text string) {
	s.settingsSelect(settingsRowOfNoT(s, kind))
	s.settingsToggle(s.setd.sel)
	s.settingsEditType(text)
	s.settingsEditCommit()
}

func settingsRowOfNoT(s *state, kind int) int {
	for i, r := range s.setd.rows {
		if r.kind == kind {
			return i
		}
	}
	return -1
}

func TestUltimateSettingsRows(t *testing.T) {
	fake := &secret.Fake{}
	h := ultRig(t, fake)
	s := h.s
	file := s.cfg.SettingsPath()

	s.typeInRow(setUltHost, "192.168.1.64:8080")
	h.settleSettings()
	if got := s.userSettings().Ultimate.Host; got != "192.168.1.64:8080" {
		t.Fatalf("host = %q", got)
	}
	// A bad address keeps the field open and says why; nothing is written.
	s.typeInRow(setUltHost, "ftp://x/y")
	if !s.setd.edit.active || s.setd.note == "" {
		t.Errorf("a bad address was accepted: %+v note %q", s.setd.edit, s.setd.note)
	}
	s.settingsEditCancel()
	h.settleSettings()
	if got := s.userSettings().Ultimate.Host; got != "192.168.1.64:8080" {
		t.Errorf("host after a bad address = %q", got)
	}

	s.typeInRow(setUltPassword, "s3cret-pw")
	h.settleSettings()
	if v, err := fake.Get(secret.Service, secret.AccountUltimate); err != nil || v != "s3cret-pw" {
		t.Fatalf("keychain: %q %v", v, err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "s3cret-pw") || strings.Contains(string(data), "password") {
		t.Errorf("settings.toml holds the password:\n%s", data)
	}
	row := s.setd.rows[settingsRowOfNoT(s, setUltPassword)]
	if v := s.settingsValue(row); v != s.tr.T("settings_hw_ult_pw_stored") || strings.Contains(v, "s3cret") {
		t.Errorf("password value %q", v)
	}
	// While typing, the value is masked.
	s.settingsSelect(settingsRowOfNoT(s, setUltPassword))
	s.settingsToggle(s.setd.sel)
	s.settingsEditType("abc")
	if v := s.settingsValue(row); strings.Contains(v, "abc") || !strings.Contains(v, "•••") {
		t.Errorf("typed password is shown: %q", v)
	}
	s.settingsEditCancel()

	// Timeout steps.
	s.settingsSelect(settingsRowOfNoT(s, setUltTimeout))
	s.settingsToggle(s.setd.sel)
	h.settleSettings()
	if got := s.userSettings().Ultimate.TimeoutSeconds; got != 5 {
		t.Errorf("timeout = %d", got)
	}

	// Clear removes it from the keychain.
	s.settingsSelect(settingsRowOfNoT(s, setUltClear))
	s.settingsToggle(s.setd.sel)
	if s.modal == nil {
		t.Fatal("Clear did not ask")
	}
	s.answerModal(0) // Remove
	h.settleSettings()
	if _, err := fake.Get(secret.Service, secret.AccountUltimate); err == nil {
		t.Error("the password is still in the keychain")
	}
	if s.settingsValue(s.setd.rows[settingsRowOfNoT(s, setUltPassword)]) == s.tr.T("settings_hw_ult_pw_stored") {
		t.Error("the row still says stored")
	}
	data, _ = os.ReadFile(file)
	if _, _, err := settings.Parse(data); err != nil {
		t.Errorf("settings.toml no longer parses: %v", err)
	}
}

func TestUltimatePasswordNoKeychain(t *testing.T) {
	file := func(h *harness) string {
		data, _ := os.ReadFile(h.s.cfg.SettingsPath())
		return string(data)
	}
	t.Run("no", func(t *testing.T) {
		h := ultRig(t, secret.Unsupported())
		s := h.s
		s.typeInRow(setUltPassword, "s3cret-pw")
		h.settleSettings()
		if s.modal == nil || s.modal.msg != s.tr.T("settings_hw_ult_pw_consent_msg") {
			t.Fatalf("no consent question: %+v", s.modal)
		}
		if strings.Contains(file(h), "s3cret-pw") {
			t.Fatal("the password was written before the answer")
		}
		s.cancelModal()
		h.settleSettings()
		if strings.Contains(file(h), "s3cret-pw") || s.setd.note != s.tr.T("settings_hw_ult_pw_not_saved") {
			t.Errorf("after No: note %q file %q", s.setd.note, file(h))
		}
		s.checkNoPassword(t, "s3cret-pw")
	})
	t.Run("yes", func(t *testing.T) {
		h := ultRig(t, secret.Unsupported())
		s := h.s
		s.typeInRow(setUltPassword, "s3cret-pw")
		s.modal.btns[modalDefault(s.modal.btns)].act()
		s.modal = nil
		h.settleSettings()
		if !strings.Contains(file(h), "s3cret-pw") {
			t.Fatalf("the password is not in the file:\n%s", file(h))
		}
		if fi, err := os.Stat(s.cfg.SettingsPath()); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
			t.Errorf("mode %v %v", fi, err)
		}
		row := s.setd.rows[settingsRowOfNoT(s, setUltPassword)]
		if v := s.settingsValue(row); v != s.tr.T("settings_hw_ult_pw_file") {
			t.Errorf("row value %q", v)
		}
		s.checkNoPassword(t, "s3cret-pw")
		// Clear removes it from the file.
		s.settingsSelect(settingsRowOfNoT(s, setUltClear))
		s.settingsToggle(s.setd.sel)
		if s.modal == nil {
			t.Fatal("Clear did not ask")
		}
		s.cancelModal() // Keep
		if !strings.Contains(file(h), "s3cret-pw") {
			t.Fatal("Keep removed the password")
		}
		s.settingsSelect(settingsRowOfNoT(s, setUltClear))
		s.settingsToggle(s.setd.sel)
		s.answerModal(0) // Remove
		h.settleSettings()
		if strings.Contains(file(h), "s3cret-pw") {
			t.Errorf("Clear left it in the file:\n%s", file(h))
		}
		if v := s.settingsValue(row); v == s.tr.T("settings_hw_ult_pw_file") {
			t.Error("the row still says in the file")
		}
	})
}

// checkNoPassword fails when the password shows in the status line, the
// dialog note or the row values.
func (s *state) checkNoPassword(t *testing.T, pw string) {
	t.Helper()
	if strings.Contains(s.status, pw) || strings.Contains(s.setd.note, pw) {
		t.Errorf("password in status %q or note %q", s.status, s.setd.note)
	}
	for _, r := range s.setd.rows {
		if strings.Contains(s.settingsValue(r), pw) {
			t.Errorf("password in a row value")
		}
	}
}

// A toast action that opens Settings or Tools closes the open dialog first
// (one dialog at a time), and is refused while a question is open.
func TestToastActionsKeepOneDialog(t *testing.T) {
	h := ultRig(t, &secret.Fake{})
	s := h.s
	s.closeSettings()
	s.openExamples()
	if !s.exw.open {
		t.Fatal("examples did not open")
	}
	s.openSettingsAct(setUltHost).act()
	if s.exw.open || !s.setd.open {
		t.Fatalf("examples %v settings %v", s.exw.open, s.setd.open)
	}
	s.openToolsAct("").act()
	if s.setd.open || !s.xt.open {
		t.Fatalf("settings %v tools %v", s.setd.open, s.xt.open)
	}
	s.closeTools()
	s.modal = &modalState{}
	s.openSettingsAct(setUltHost).act()
	if s.setd.open || s.status != s.tr.T("status_close_dialog_first") {
		t.Errorf("a question was not respected: settings %v status %q", s.setd.open, s.status)
	}
}

// The Linux keychain texts exist in both languages.
func TestUltimateLinuxKeyringTexts(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"settings_hw_ult_pw_nostore_linux", "settings_hw_ult_edit_pw_hint_file"} {
			got := tr.T(k)
			if got == k {
				t.Errorf("%s: %s = %q", lang, k, got)
			}
		}
		if got := tr.T("settings_hw_ult_seconds"); strings.Contains(got, "sek") {
			t.Errorf("%s: seconds unit %q", lang, got)
		}
	}
}

// Tab and Shift+Tab walk the Settings rows and then the Close button, in
// reading order; Enter on Close closes the dialog.
func TestSettingsTabReachesClose(t *testing.T) {
	h := ultRig(t, &secret.Fake{})
	s := h.s
	n := 0
	for _, r := range s.setd.rows {
		if r.kind != setHeader {
			n++
		}
	}
	first := s.setd.sel
	if s.setd.rows[first].kind == setHeader {
		t.Fatal("selection on a header")
	}
	for i := 0; i < n; i++ {
		if s.setd.onClose {
			t.Fatalf("on Close after %d Tabs, want %d", i, n)
		}
		h.press(key.NameTab, 0)
	}
	if !s.setd.onClose {
		t.Fatalf("Close not reached after %d Tabs", n)
	}
	h.press(key.NameTab, 0)
	if s.setd.onClose || s.setd.sel != first {
		t.Fatalf("Tab from Close: onClose %v sel %d, want the first row %d", s.setd.onClose, s.setd.sel, first)
	}
	h.press(key.NameTab, key.ModShift)
	if !s.setd.onClose {
		t.Fatal("Shift+Tab from the first row did not reach Close")
	}
	h.press(key.NameTab, key.ModShift)
	if s.setd.onClose {
		t.Fatal("Shift+Tab from Close stayed on it")
	}
	h.press(key.NameTab, key.ModShift)
	if !s.setd.onClose {
		t.Fatal("Close not reached again")
	}
	h.press(key.NameReturn, 0)
	if s.setd.open {
		t.Error("Enter on Close did not close Settings")
	}
}
