package ui

import (
	"bytes"
	"os"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/extools"
	"pagezero/internal/ide"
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
	t.Setenv("PATH", t.TempDir())
	t.Cleanup(settings.SetExtraDirs(func() []string { return nil }))
	s.raiseWindow = func() {}

	ui := goroutineID()
	var mu sync.Mutex
	var bad []string
	t.Cleanup(settings.SetLoadObserver(func(path string) {
		if goroutineID() == ui {
			mu.Lock()
			bad = append(bad, path)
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
	if err := settings.SetEmulatorVideo(s.cfg.SettingsPath(), "pal"); err != nil || s.userSettings().Emulator.NTSC() {
		t.Fatalf("a write did not replace the snapshot: %v", err)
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

	mu.Lock()
	defer mu.Unlock()
	if len(bad) != 0 {
		t.Fatalf("the UI goroutine read the settings file %d times: %v", len(bad), bad)
	}
}
