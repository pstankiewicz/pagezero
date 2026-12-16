package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/extools"
	"pagezero/internal/ide"
	"pagezero/internal/music"
	"pagezero/internal/settings"
)

// goroutineID reads the id of the calling goroutine from its stack header.
func goroutineID() uint64 {
	var b [64]byte
	n := runtime.Stack(b[:], false)
	f := bytes.Fields(b[:n])
	if len(f) < 2 {
		return 0
	}
	id, _ := strconv.ParseUint(string(f[1]), 10, 64)
	return id
}

// No settings file read happens on the UI goroutine in a broad run: every
// command state, a Music song line drawn for two seconds, and the click and
// event paths that used to read the file (relocate, tracker, export, a saved
// song, the effect clock, a stop, a build error, the VICE bar, the Tools
// window). One snapshot in memory serves them all (ux-principles 3.2, 7.2).
func TestUIThreadReadsNoSettingsAnywhere(t *testing.T) {
	h := musicRig(t, map[string]string{
		"music/a.sid":   string(tunePSID(0x2000, 300)),
		"music/a.sng":   "song",
		"pagezero.toml": musicToml + "\n[[music]]\nfile = \"music/a.sid\"\nsong = \"music/a.sng\"\ntracker = \"goattracker\"\n",
	})
	s := h.s
	writeSettings(t, h, "[emulator]\nvideo = \"ntsc\"\n[debug]\nraise_on_stop = true\nerror_help = true\n")
	s.lsp.load = func() (settings.Settings, error) { return s.userSettings(), nil }
	t.Setenv("PATH", t.TempDir())
	s.raiseWindow = func() {}

	ui := goroutineID()
	var mu sync.Mutex
	var bad []string
	t.Cleanup(settings.SetLoadObserver(func(path string) {
		if goroutineID() == ui {
			mu.Lock()
			bad = append(bad, "read "+path+string(debug.Stack()))
			mu.Unlock()
		}
	}))
	t.Cleanup(settings.SetWriteObserver(func(path string) {
		if goroutineID() == ui {
			mu.Lock()
			bad = append(bad, "write "+path+string(debug.Stack()))
			mu.Unlock()
		}
	}))

	// No tracker program lookup (a stat or a PATH search) on the UI goroutine.
	t.Cleanup(music.SetLookupObserver(func() {
		if goroutineID() == ui {
			mu.Lock()
			bad = append(bad, "tracker lookup"+string(debug.Stack()))
			mu.Unlock()
		}
	}))

	for _, c := range ide.AllCommands {
		s.cmdState(c)
	}
	s.toggleMusic(musicTabTunes)
	end := time.Now().Add(2 * time.Second)
	for time.Now().Before(end) {
		h.frame()
		s.pollPack()
		time.Sleep(20 * time.Millisecond)
	}
	if !s.trackerUnset("goattracker") {
		// the program is not set, so the check must have answered "unset"
		t.Fatal("the off-thread tracker check did not report an unset tracker")
	}

	s.musicReloc()
	s.musicTracker()
	s.musicExport()
	s.musicTracker()
	s.mus.sess, s.mus.sessID = nil, "goattracker"
	_ = s.sfxClock()
	s.raiseForStop(&debugger.Stop{Reason: debugger.ReasonBreakpoint})
	s.viceBarFrame()
	s.xtInit()
	if tool, ok := extools.BySetting("images.comal80"); ok {
		_ = s.xtHasPath(tool)
	}
	s.openTools("")
	if !s.userSettings().Emulator.NTSC() || !s.userSettings().Debug.RaiseOnStop {
		t.Fatal("the snapshot does not hold the file")
	}
	// Every write goes through the background writer: the snapshot shows the
	// value in the same frame, the file follows, and the UI goroutine writes
	// nothing.
	s.setVideo("pal")
	if s.userSettings().Emulator.NTSC() {
		t.Fatal("the snapshot did not take the video standard at once")
	}
	s.toggleLivePreview()
	s.toggleApplyOnSave()
	s.setAutoNumber(false, true)
	s.setMinimap(true, true)
	s.setVim(false, true)
	s.setGuide(false, true)
	s.applyTheme("nord", true)
	s.applyMotion("on", true)
	s.setUILanguage("pl", true)
	if tool, ok := extools.BySetting("images.comal80"); ok {
		s.xtSetPath(tool, filepath.Join(t.TempDir(), "x.d64"))
	}
	s.openSettings()
	s.pumpBg(func() bool { return s.setd.loaded })
	if !s.userSettings().Debug.LivePreview {
		t.Fatal("the snapshot lost the live preview")
	}
	s.settingsToggle(s.setd.sel)
	// Wait for the queue to drain, then compare the file with the snapshot.
	s.pumpBg(func() bool { s.hw.mu.Lock(); defer s.hw.mu.Unlock(); return s.hw.pend == 0 })
	raw, rerr := os.ReadFile(s.cfg.SettingsPath())
	disk, _, err := settings.Parse(raw)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if err != nil || disk.Emulator.NTSC() || !disk.Debug.LivePreview || disk.UI.Theme != "nord" || disk.Editor.Minimap != true {
		t.Fatalf("the file does not hold the writes: %v %+v", err, disk.UI)
	}
	s.langSig = fileSig{}
	if err := os.WriteFile(s.cfg.SettingsPath(), []byte("[ui]\nlanguage = \"en\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.languageRecheck()
	s.pumpFor(200 * time.Millisecond)
	for i := 0; i < 3; i++ {
		h.frame()
	}

	// Let the background checks end before the test puts the globals back.
	s.pumpBg(func() bool {
		s.hw.mu.Lock()
		defer s.hw.mu.Unlock()
		return !s.hw.loading && s.hw.pend == 0 && !s.mus.trkBusy && !s.mus.trkStarting && s.mus.job == nil && s.xt.pending == 0
	})
	mu.Lock()
	defer mu.Unlock()
	if len(bad) != 0 {
		t.Fatalf("the UI goroutine touched settings or tracker files %d times: %v", len(bad), bad)
	}
}
