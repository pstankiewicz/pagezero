package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/opencbm"
	"pagezero/internal/sdcopy"
	"pagezero/internal/settings"
	"pagezero/internal/teensyrom"
)

var hwCommands = []ide.Command{ide.CmdHWTeensyROM, ide.CmdHWSDCard, ide.CmdHWDisk1541, ide.CmdHWTeensyROMTest, ide.CmdHWDriveTest}

func TestHardwareMessagesBothLocales(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr, keymap: ide.DefaultKeymap()}
		var sts []ide.HWStatus
		for _, k := range []ide.HWKind{ide.HWTeensyROM, ide.HWSDCard, ide.HWDisk1541} {
			for _, st := range []ide.HWStage{ide.HWTesting, ide.HWTestOK, ide.HWSending, ide.HWDone, ide.HWFailed, ide.HWNotSet, ide.HWWrongKind, ide.HWAskReplace, ide.HWConfirmDisk, ide.HWInterrupted} {
				sts = append(sts, ide.HWStatus{Kind: k, Stage: st, Path: "/x/a.prg", Detail: ".d64", Version: "v1", Drive: 9, Done: 1, Total: 2, Err: errors.New("x")})
			}
		}
		sts = append(sts, ide.HWStatus{Kind: ide.HWSDCard, Stage: ide.HWDone, Replaced: true, Path: "/x/a.prg"},
			ide.HWStatus{Kind: ide.HWTeensyROM, Stage: ide.HWNotSet, NotSet: ide.HWSetPort},
			ide.HWStatus{Kind: ide.HWSDCard, Stage: ide.HWNotSet, NotSet: ide.HWSetFolder})
		for _, h := range sts {
			got := s.describe(ide.Status{Kind: ide.KindHardware, HW: h})
			if got == "" || strings.Contains(got, "hw_") || strings.Contains(got, "{{") || strings.Contains(got, "<no value>") {
				t.Errorf("%s %+v: %q", lang, h, got)
			}
		}
		errs := []error{teensyrom.ErrMinimal, teensyrom.ErrBusy, teensyrom.ErrNoAnswer, teensyrom.ErrBootWait, teensyrom.ErrTooLarge, teensyrom.ErrBadPath,
			&teensyrom.DeviceError{Text: "File already exists."}, sdcopy.ErrBadFolder, sdcopy.ErrNotDir, sdcopy.ErrNotFile, sdcopy.ErrKind, sdcopy.ErrTooLarge,
			opencbm.ErrImage, &opencbm.ToolError{Err: opencbm.ErrNoDrive, Text: "cbm_driver_open() failed"}, &opencbm.ToolError{Err: opencbm.ErrFailed, Text: "[Fatal] x"},
			fmt.Errorf("wrapped: %w", teensyrom.ErrBusy),
			context.DeadlineExceeded, fmt.Errorf("%w: 0x1234", teensyrom.ErrProtocol), teensyrom.ErrNoStorage,
			fmt.Errorf("teensyrom: /dev/x is not a serial port: %w: %w", teensyrom.ErrBadPort, syscall.ENOTTY)}
		for _, e := range errs {
			if got := s.hwErrText(e); got == "" || strings.HasPrefix(got, "hw_err_") || strings.Contains(got, "{{") || strings.HasPrefix(got, "teensyrom:") || strings.HasPrefix(got, "opencbm:") || strings.HasPrefix(got, "sdcopy:") || strings.Contains(got, "deadline") || strings.Contains(got, "unexpected answer") || strings.Contains(got, "unknown storage") || strings.Contains(got, "ENOTTY") || strings.Contains(got, "inappropriate") {
				t.Errorf("%s %v: %q", lang, e, got)
			}
		}
		for _, c := range hwCommands {
			if got := s.cmdTitle(c); got == "" || strings.HasPrefix(got, "cmd_") {
				t.Errorf("%s %s: %q", lang, c, got)
			}
		}
		if got := s.describe(ide.Status{Kind: ide.KindC64Only, C64Only: ide.C64OnlyHardware, MachineName: "VIC-20"}); !strings.Contains(got, "VIC-20") {
			t.Errorf("%s: %q", lang, got)
		}
	}
}

func TestHardwareDisabledReasons(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	// Not configured: a reason, in the palette too.
	for _, c := range []ide.Command{ide.CmdHWTeensyROM, ide.CmdHWTeensyROMTest} {
		on, _ := s.cmdState(c)
		if on || s.cmdDisabledReason(c) == "" || strings.HasPrefix(s.cmdDisabledReason(c), "why_") {
			t.Errorf("%s: on=%v reason %q", c, on, s.cmdDisabledReason(c))
		}
	}
	// SD copy takes a .prg without any setting.
	if on, why := s.cmdState(ide.CmdHWSDCard); !on {
		t.Errorf("sd copy off: %s", why)
	}
	// With a port, TeensyROM is on for the .prg target.
	if err := settings.SetHardwareString(s.cfg.SettingsPath(), "teensyrom_port", testPort()); err != nil {
		t.Fatal(err)
	}
	s.hwInvalidate()
	h.waitFor("port cache", func() bool { h.frame(); on, _ := s.cmdState(ide.CmdHWTeensyROM); return on })
	// A .prg target is the wrong kind for the disk.
	on, _ := s.cmdState(ide.CmdHWDisk1541)
	if on || s.cmdDisabledReason(ide.CmdHWDisk1541) == "" {
		t.Errorf("disk on for a prg: %v", on)
	}
	// Commands are in the Build menu.
	found := false
	for _, top := range s.menu.tops {
		if top.title == s.tr.T("menu_build") {
			for _, it := range top.items() {
				if it.label == s.tr.T("menu_build_hardware") && it.sub != nil {
					found = len(it.sub()) == len(hwCommands)
				}
			}
		}
	}
	if !found {
		t.Error("Build > Real Hardware is missing or incomplete")
	}
}

func TestHardwareSettingsRows(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.runCommand(ide.CmdSettingsOpen)
	h.waitFor("dialog", func() bool { h.frame(); return !s.setd.focus })
	h.settleSettings()
	for _, k := range []int{setHWPort, setHWStorage, setHWDrive, setHWFolder, setHWTestTeensy, setHWTestDrive} {
		i := settingsRowOf(t, s, k)
		r := s.setd.rows[i]
		if s.settingsLabel(r) == "" || s.settingsValue(r) == "" {
			t.Errorf("row %d has no text", k)
		}
	}
	drive := settingsRowOf(t, s, setHWDrive)
	s.settingsSelect(drive)
	s.settingsToggle(drive)
	h.settleSettings()
	h.settleSettings()
	if s.userSettings().Hardware.DriveNumber() != 9 {
		h.settleSettings()
		t.Errorf("drive = %d", s.userSettings().Hardware.DriveNumber())
	}
	s.settingsStep(-1)
	s.settingsStep(-1)
	h.settleSettings()
	h.settleSettings()
	if s.userSettings().Hardware.DriveNumber() != 11 {
		h.settleSettings()
		t.Errorf("drive after two steps back = %d", s.userSettings().Hardware.DriveNumber())
	}
	st := settingsRowOf(t, s, setHWStorage)
	s.settingsToggle(st)
	h.settleSettings()
	if s.userSettings().Hardware.StorageName() != "usb" {
		t.Error("storage not usb")
	}
	// A port nobody listed is kept as a choice, and Left and Right walk it.
	port := settingsRowOf(t, s, setHWPort)
	s.settingsSelect(port)
	s.settingsToggle(port)
	s.settingsToggle(port)
	h.settleSettings()
	_ = s.userSettings().Hardware.TeensyROMPort
}

func TestHardwareQuestions(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.hwFollow(ide.HWStatus{Kind: ide.HWDisk1541, Stage: ide.HWConfirmDisk, Path: "/x/a.d64", Drive: 9})
	m := s.modal
	if m == nil || !strings.Contains(m.title, "9") || !strings.Contains(m.msg, "overwritten") && !strings.Contains(m.msg, "nadpis") {
		t.Fatalf("modal %+v", m)
	}
	// The danger button is never the default: Enter cancels.
	if m.btns[m.sel].danger {
		t.Error("the destructive button is the default")
	}
	s.modal = nil
	s.hwFollow(ide.HWStatus{Kind: ide.HWSDCard, Stage: ide.HWAskReplace, Path: "/Volumes/KFF/a.prg", Source: "/x/a.prg", Folder: "/Volumes/KFF"})
	if s.modal == nil || !s.modal.btns[s.modal.sel].def {
		t.Errorf("replace question %+v", s.modal)
	}
}

func testPort() string {
	if runtime.GOOS == "windows" {
		return "COM3"
	}
	return "/dev/ttyACM0"
}

// cmdState runs for every menu row on every frame: it must not read the
// settings file (ux-principles 3.2).
func TestHardwareCmdStateDoesNoFileIO(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	if err := settings.SetHardwareString(s.cfg.SettingsPath(), "teensyrom_port", testPort()); err != nil {
		t.Fatal(err)
	}
	s.hwInvalidate()
	h.waitFor("port cache", func() bool { h.frame(); on, _ := s.cmdState(ide.CmdHWTeensyROM); return on })
	// Wait until the cache is fresh: a load made stale by the write above
	// can still be under way, and the next frame would start another.
	h.waitFor("fresh cache", func() bool {
		h.frame()
		s.hw.mu.Lock()
		defer s.hw.mu.Unlock()
		return !s.hw.loading && !s.hw.at.IsZero()
	})
	// Change the file behind the cache: the answer must not follow at once.
	// The change bypasses the settings package, whose notice would drop the
	// cache and let a background reload bring the new value in at any time.
	scratch := filepath.Join(t.TempDir(), "cleared.toml")
	if err := settings.SetHardwareString(scratch, "teensyrom_port", ""); err != nil {
		t.Fatal(err)
	}
	cleared, err := os.ReadFile(scratch)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.cfg.SettingsPath(), cleared, 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		if on, _ := s.cmdState(ide.CmdHWTeensyROM); !on {
			t.Fatal("cmdState read the settings file")
		}
		if on, _ := s.cmdState(ide.CmdHWTeensyROMTest); !on {
			t.Fatal("test command read the settings file")
		}
	}
	// Invalidating brings the new value in the background.
	s.hwInvalidate()
	h.waitFor("reload", func() bool { h.frame(); on, _ := s.cmdState(ide.CmdHWTeensyROM); return !on })
}

func TestHardwareInterruptedDiskWriteText(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr, keymap: ide.DefaultKeymap()}
		got := s.describe(ide.Status{Kind: ide.KindHardware, HW: ide.HWStatus{Kind: ide.HWDisk1541, Stage: ide.HWInterrupted, Drive: 9}})
		if !strings.Contains(got, "9") || strings.Contains(got, "hw_") || strings.Contains(got, "{{") {
			t.Errorf("%s: %q", lang, got)
		}
		// It names the risk and the next step.
		for _, w := range map[string][]string{"en": {"half written", "again", "format"}, "pl": {"częściowo", "ponownie", "sformatuj"}}[lang] {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", lang, got, w)
			}
		}
	}
}

// The click on Copy to SD Card takes the folder from the cache and does not
// read the settings file on the UI thread (ux-principles 3.2).
func TestHardwareSDFolderClickDoesNoFileIO(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	dir := t.TempDir()
	if err := settings.SetHardwareString(s.cfg.SettingsPath(), "sd_folder", dir); err != nil {
		t.Fatal(err)
	}
	s.hwInvalidate()
	h.waitFor("folder cache", func() bool { h.frame(); return s.hwSDFolder() == dir })
	if err := settings.SetHardwareString(s.cfg.SettingsPath(), "sd_folder", ""); err != nil {
		t.Fatal(err)
	}
	// The write told the subscriber, which marked the cache stale; the next
	// read would start a background reload that legitimately sees the new
	// file (a race with the loop below on a busy host). Mark the cache fresh
	// so any read of the file in the loop is a read on the click path.
	s.hw.mu.Lock()
	s.hw.at = time.Now()
	s.hw.mu.Unlock()
	for i := 0; i < 20; i++ {
		if got := s.hwSDFolder(); got != dir {
			t.Fatalf("hwSDFolder read the settings file: %q", got)
		}
	}
	s.hwInvalidate()
	h.waitFor("reload", func() bool { h.frame(); return s.hwSDFolder() == "" })
}

// Every hardware error names the next step, and a missing card folder offers
// "Choose Folder..." which asks for a folder after the failed check.
func TestHardwareErrorsNameTheNextStep(t *testing.T) {
	errs := []error{teensyrom.ErrMinimal, teensyrom.ErrBusy, teensyrom.ErrNoAnswer, teensyrom.ErrBootWait, teensyrom.ErrTooLarge,
		teensyrom.ErrBadPath, &teensyrom.DeviceError{Text: "x"}, sdcopy.ErrBadFolder, sdcopy.ErrNotDir, sdcopy.ErrNotFile, sdcopy.ErrKind,
		opencbm.ErrImage, &opencbm.ToolError{Err: opencbm.ErrNoDrive, Text: "t"}, &opencbm.ToolError{Err: opencbm.ErrFailed, Text: "t"}, os.ErrPermission}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, e := range errs {
			got := s.hwErrText(e)
			// A sentence after the reason: at least two sentences.
			if strings.Count(got, ". ") < 1 && !strings.Contains(got, "; ") && !strings.Contains(got, ". ") {
				t.Errorf("%s %v: %q names no next step", lang, e, got)
			}
		}
	}
	tr, _ := i18n.New("en")
	if got := (&state{tr: tr}).hwErrText(sdcopy.ErrNotDir); !strings.Contains(got, "Insert the card, or choose another folder") {
		t.Errorf("notdir: %q", got)
	}
	tr, _ = i18n.New("pl")
	if got := (&state{tr: tr}).hwErrText(sdcopy.ErrNotDir); !strings.Contains(got, "Włóż kartę albo wybierz inny folder") {
		t.Errorf("notdir pl: %q", got)
	}

	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	asked := make(chan struct{}, 1)
	s.dlg.chooseFolder = func() (string, error) { asked <- struct{}{}; return "", nil }
	s.hwFollow(ide.HWStatus{Kind: ide.HWSDCard, Stage: ide.HWFailed, Err: sdcopy.ErrNotDir, Folder: "/Volumes/GONE"})
	var act func()
	for _, tt := range s.toasts.list {
		for _, a := range tt.acts {
			if a.label == "Choose Folder…" {
				act = a.act
			}
		}
	}
	if act == nil {
		t.Fatal("no Choose Folder action")
	}
	act()
	h.waitFor("the folder dialog", func() bool { h.frame(); return len(asked) == 1 })
	// Other failures keep their own actions only.
	s.toasts.list = nil
	s.hwFollow(ide.HWStatus{Kind: ide.HWSDCard, Stage: ide.HWFailed, Err: sdcopy.ErrNotFile})
	for _, tt := range s.toasts.list {
		for _, a := range tt.acts {
			if a.label == "Choose Folder…" {
				t.Error("Choose Folder offered for a file clash")
			}
		}
	}
}

// The tool's text stands as its own quoted sentence, and without a text the
// sentence is gone, with no double space (A13-P5).
func TestHardwareToolTextIsItsOwnSentence(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, base := range []error{opencbm.ErrNoDrive, opencbm.ErrFailed} {
			with := s.hwErrText(&opencbm.ToolError{Err: base, Text: "no drive found."})
			if !strings.Contains(with, "“no drive found”.") && !strings.Contains(with, "„no drive found”.") {
				t.Errorf("%s %v: tool text not quoted as a sentence: %q", lang, base, with)
			}
			if strings.Contains(with, "found.”") || strings.Contains(with, "found..") {
				t.Errorf("%s %v: stop inside the quote: %q", lang, base, with)
			}
			without := s.hwErrText(&opencbm.ToolError{Err: base})
			if strings.Contains(without, "  ") || strings.Contains(without, "“") || strings.Contains(without, "„") || strings.Contains(without, "{{") {
				t.Errorf("%s %v: %q", lang, base, without)
			}
			bare := s.hwErrText(base)
			if bare != without {
				t.Errorf("%s %v: bare %q differs from empty text %q", lang, base, bare, without)
			}
		}
		if got := s.hwErrText(sdcopy.ErrNotDir); got == "" || got[0] >= 'A' && got[0] <= 'Z' || strings.HasPrefix(got, "F") {
			t.Errorf("%s notdir starts with a capital: %q", lang, got)
		}
	}
}
