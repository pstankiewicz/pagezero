package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	h := ultRig(t, secret.Unsupported())
	s := h.s
	s.typeInRow(setUltPassword, "s3cret-pw")
	h.settleSettings()
	if s.setd.note != s.tr.T("settings_hw_ult_pw_nostore_err") {
		t.Errorf("note %q", s.setd.note)
	}
	if data, _ := os.ReadFile(s.cfg.SettingsPath()); strings.Contains(string(data), "s3cret-pw") {
		t.Error("the password went to settings.toml")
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

// The Linux keychain texts exist in both languages and name the keyring.
func TestUltimateLinuxKeyringTexts(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"settings_hw_ult_pw_nostore_err_linux", "settings_hw_ult_edit_pw_hint_linux"} {
			got := tr.T(k)
			if got == k || !strings.Contains(got, "Secret Service") {
				t.Errorf("%s: %s = %q", lang, k, got)
			}
		}
		if got := tr.T("settings_hw_ult_seconds"); strings.Contains(got, "sek") {
			t.Errorf("%s: seconds unit %q", lang, got)
		}
	}
}
