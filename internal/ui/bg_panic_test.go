package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/crashlog"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// R65E-P2: a panic in a background job is logged with its stack in
// crash.log, and a translated message names the job (not "the project
// package job").
func TestCrashBgPanicIsLoggedAndNamed(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		cfg := &ide.UserConfig{Dir: t.TempDir()}
		s := newState(Options{Tr: tr, Config: cfg}, func() {})
		s.flowReload2Panic()
		s.pumpBg(func() bool { return s.pk.jobs.Load() == 0 })
		to := s.toastByKey(bgFailedToast)
		if to == nil {
			t.Fatalf("%s: no message", lang)
		}
		if !strings.Contains(to.text, tr.T("job_flow")) || !strings.Contains(to.text, "crash.log") {
			t.Errorf("%s: message %q", lang, to.text)
		}
		if len(to.acts) == 0 {
			t.Errorf("%s: no action to open the log", lang)
		}
		b, _ := os.ReadFile(filepath.Join(cfg.Dir, crashlog.Name))
		if !strings.Contains(string(b), "boom65e") || !strings.Contains(string(b), "goroutine") {
			t.Errorf("%s: crash.log %q", lang, b)
		}
	}
}

// flowReload2Panic stands in for flowReload: the job is named by the caller.
func (s *state) flowReload2Panic() {
	s.bgNamed("flowReload", func() func() { panic("boom65e") }, nil)
}

// R65E-P2: the Settings dialog does not stay "loading" when its load panics.
func TestSettingsReloadPanicDoesNotStayLoading(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	settingsLoadHook = func() { panic("boom65e") }
	defer func() { settingsLoadHook = nil }()
	s.openSettings()
	h.waitFor("the dialog to give up loading", func() bool { return s.setd.loaded })
	if s.setd.note == "" || strings.Contains(s.setd.note, "loading") {
		t.Errorf("note %q", s.setd.note)
	}
	s.settingsToggle(settingsRowIndex(s, setWarp))
	if s.setd.note == s.tr.T("settings_saved") {
		t.Error("a change was saved over a file that was not read")
	}
}

// The job is named after the function that called bg, closures stripped.
func TestCrashBgJobName(t *testing.T) {
	for in, want := range map[string]string{
		"pagezero/internal/ui.(*state).settingsReload":           "settingsReload",
		"pagezero/internal/ui.(*state).settingsReload.func1":     "settingsReload",
		"pagezero/internal/ui.(*state).startAnimCapture.func2.1": "startAnimCapture",
		"pagezero/internal/ui.helper":                            "helper",
		"":                                                       "",
	} {
		if got := bgJobName(in); got != want {
			t.Errorf("bgJobName(%q) = %q, want %q", in, got, want)
		}
	}
	tr, _ := i18n.New("en")
	s := newState(Options{Tr: tr}, func() {})
	if s.bgJobLabel("settingsReload") != tr.T("job_settings") || s.bgJobLabel("nope") != tr.T("job_other") {
		t.Error("job labels")
	}
}

// R65E-P6: a crash of the last run is said once at start, with an action
// that opens crash.log.
func TestCrashOfTheLastRunIsShown(t *testing.T) {
	log := filepath.Join(t.TempDir(), crashlog.Name)
	h := newHarnessOpts(t, Options{CrashLog: log})
	to := h.s.toastByKey(crashReportToast)
	if to == nil || !strings.Contains(to.text, "crash.log") || len(to.acts) == 0 {
		t.Fatalf("toast %+v", to)
	}
	if h2 := newHarnessOpts(t, Options{}); h2.s.toastByKey(crashReportToast) != nil {
		t.Fatal("a crash toast without a crash")
	}
}
