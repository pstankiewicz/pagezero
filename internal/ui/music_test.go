package ui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/music"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/sfx"
	"pagezero/internal/toolchain"
)

// tunePSID makes a PSID file: n bytes of NOPs at load, init at load, play 3
// bytes after it.
func tunePSID(load uint16, n int) []byte {
	b := make([]byte, 0x7C+n)
	copy(b, "PSID")
	put := func(o int, v int) { b[o], b[o+1] = byte(v>>8), byte(v) }
	put(4, 2)
	put(6, 0x7C)
	put(8, int(load))
	put(10, int(load))
	put(12, int(load)+3)
	put(14, 1)
	put(16, 1)
	copy(b[0x16:], "Synthetic Tune")
	copy(b[0x36:], "Nobody")
	copy(b[0x56:], "2026")
	for i := 0x7C; i < len(b); i++ {
		b[i] = 0xEA
	}
	return b
}

const musicToml = "[[targets]]\nsources = [\"src/main.asm\"]\nassembler = \"64tass\"\n\n[[targets.segments]]\nname = \"code\"\nstart = 0x1000\nsize = 0x200\n"

func musicRig(t *testing.T, extra map[string]string) *harness {
	t.Helper()
	files := map[string]string{"pagezero.toml": musicToml, "src/main.asm": "* = $0810\n        rts\n"}
	for k, v := range extra {
		files[k] = v
	}
	root := writeProject(t, files)
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	return h
}

// The tunes of the project reach the profiler with the names of their
// [[music]] entries, so that time in a tune's memory is the tune's.
func TestMusicTunesFeedTheProfiler(t *testing.T) {
	h := musicRig(t, nil)
	if got := h.s.musicTunes(nil); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	ext := filepath.Join(t.TempDir(), "Title.sid")
	if err := os.WriteFile(ext, tunePSID(0x2000, 0x100), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.toggleMusic(musicTabTunes)
	h.s.musicAddPath(ext)
	got := h.s.musicTunes(nil)
	if len(got) != 1 {
		t.Fatalf("%+v (%s)", got, h.s.mus.note)
	}
	g := got[0]
	if g.Name != h.s.ws.Project.Music[0].Name || g.Start != 0x2000 || g.End != 0x2100 || g.Init != 0x2000 || g.Play != 0x2003 {
		t.Errorf("%+v", g)
	}
}

func TestMusicPanelHiddenReadsNothing(t *testing.T) {
	h := musicRig(t, map[string]string{"music/a.sid": string(tunePSID(0x2000, 300)), "pagezero.toml": musicToml + "\n[[music]]\nfile = \"music/a.sid\"\n"})
	h.frame()
	if h.s.mus.visible || h.s.mus.tunes != nil {
		t.Fatal("tunes read while the panel is hidden")
	}
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	if len(h.s.mus.tunes) != 1 || h.s.mus.tunes[0].info == nil {
		t.Fatalf("%+v", h.s.mus.tunes)
	}
	h.s.closeMusic()
	if h.s.mus.tunes != nil || h.s.mus.visible {
		t.Fatal("closing keeps the tunes")
	}
}

func TestAddTuneFromOutsideCopiesAndListsIt(t *testing.T) {
	h := musicRig(t, nil)
	ext := filepath.Join(t.TempDir(), "My Tune.sid")
	if err := os.WriteFile(ext, tunePSID(0x1000, 0x300), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.toggleMusic(musicTabTunes)
	h.s.musicAddPath(ext)
	h.frame()
	root := h.s.ws.Project.Root
	if _, err := os.Stat(filepath.Join(root, "music", "My_Tune.sid")); err != nil {
		t.Fatalf("not copied: %v (%s)", err, h.s.mus.note)
	}
	if len(h.s.ws.Project.Music) != 1 || h.s.ws.Project.Music[0].File != "music/My_Tune.sid" {
		t.Fatalf("%+v", h.s.ws.Project.Music)
	}
	// $1000-$12FF overlaps the target's segment "code" at $1000-$11FF.
	tr := h.s.mus.tunes[0]
	if len(tr.conflicts) == 0 || tr.conflicts[0].With != "code" {
		t.Fatalf("conflicts %+v", tr.conflicts)
	}
	if !tr.hasFree {
		t.Error("no free page suggested")
	}
	// Adding it again is said, not done.
	h.s.musicAddPath(ext)
	if len(h.s.ws.Project.Music) != 2 {
		// the copy gets a new name, so it is a second tune, never an overwrite
		t.Fatalf("%+v", h.s.ws.Project.Music)
	}
	if h.s.ws.Project.Music[1].File != "music/My_Tune-2.sid" {
		t.Errorf("%+v", h.s.ws.Project.Music[1])
	}
	// What is not a tune is refused with its own message.
	bad := filepath.Join(t.TempDir(), "x.sid")
	_ = os.WriteFile(bad, []byte("not a sid file at all, really not"), 0o644)
	h.s.musicAddPath(bad)
	if !strings.Contains(h.s.mus.note, "not a PSID or RSID") || len(h.s.ws.Project.Music) != 2 {
		t.Errorf("note %q", h.s.mus.note)
	}
	// The panel draws.
	h.frame()
	h.frame()
}

func TestInsertIncludeAndPlayerAtTheCaret(t *testing.T) {
	h := musicRig(t, map[string]string{"music/a.sid": string(tunePSID(0x2000, 300)), "pagezero.toml": musicToml + "\n[[music]]\nfile = \"music/a.sid\"\n"})
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	h.press("I", 0)
	got := string(h.s.doc.Buf.Bytes())
	// The target builds with 64tass: its syntax, the path as seen from src/.
	if !strings.Contains(got, ".binary \"../music/a.sid\",$7C,300") || !strings.Contains(got, "* = $2000") {
		t.Fatalf("%q (note %q)", got, h.s.mus.note)
	}
	h.s.mus.focusReq = true // the insert gave the focus back to the editor
	h.frame()
	h.press("P", 0)
	got = string(h.s.doc.Buf.Bytes())
	if !strings.Contains(got, "jsr music_play") || !strings.Contains(got, "music_init = $2000") {
		t.Fatalf("%q", got)
	}
}

func TestMusicMessagesWhenNotSetUp(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := musicRig(t, map[string]string{
			"music/a.sid":   string(tunePSID(0x2000, 300)),
			"pagezero.toml": musicToml + "\n[[music]]\nfile = \"music/a.sid\"\nsong = \"music/a.sng\"\ntracker = \"goattracker\"\n",
		})
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		h.s.cfg = &ide.UserConfig{Dir: t.TempDir()} // an empty settings file
		t.Setenv("PATH", t.TempDir())               // nothing to find by name
		t.Cleanup(settings.SetExtraDirs(func() []string { return nil }))
		h.s.toggleMusic(musicTabTunes)
		h.frame()
		want := map[string][3]string{
			"en": {"sidreloc is not set up", "GoatTracker 2 is not set up", "exporter of GoatTracker 2 is not set up"},
			"pl": {"sidreloc nie jest ustawiony", "GoatTracker 2 nie jest ustawiony", "Eksporter GoatTracker 2 nie jest ustawiony"},
		}[lang]
		// The tool check behind each key runs in the background: wait for the
		// note instead of reading it at once.
		noteHas := func(w string) {
			for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && !strings.Contains(h.s.mus.note, w); time.Sleep(2 * time.Millisecond) {
				h.frame()
			}
		}
		h.press("R", 0)
		noteHas(want[0])
		if !strings.Contains(h.s.mus.note, want[0]) {
			t.Errorf("%s reloc: %q", lang, h.s.mus.note)
		}
		// The message offers the Tools window, at the sidreloc row.
		var open *toastAct
		for _, tt := range h.s.toasts.list {
			for i := range tt.acts {
				if tt.acts[i].label == h.s.tr.T("toast_open_tools") {
					open = &tt.acts[i]
				}
			}
		}
		if open == nil {
			t.Fatalf("%s reloc: no Open Tools action", lang)
		}
		open.act()
		if !h.s.xt.open || h.s.xt.tools[h.s.xt.sel].ID != "sidreloc" {
			t.Errorf("%s reloc: Open Tools did not select sidreloc", lang)
		}
		h.s.xt.open = false
		h.s.mus.focusReq = true
		h.frame()
		h.press("T", 0)
		noteHas(want[1])
		if !strings.Contains(h.s.mus.note, want[1]) {
			t.Errorf("%s tracker: %q", lang, h.s.mus.note)
		}
		// The tracker row offers Locate tracker; the failed start offers Open Tools.
		found := false
		for _, tt := range h.s.toasts.list {
			if tt.key == "tracker" && len(tt.acts) == 2 {
				found = true
			}
		}
		if !found {
			t.Errorf("%s tracker: no Open Tools toast", lang)
		}
		// The song file does not exist either, but the first thing to say is
		// the missing exporter.
		_ = os.WriteFile(filepath.Join(h.s.ws.Project.Root, "music", "a.sng"), []byte("x"), 0o644)
		h.press("E", 0)
		noteHas(want[2])
		if !strings.Contains(h.s.mus.note, want[2]) {
			t.Errorf("%s export: %q", lang, h.s.mus.note)
		}
	}
}

// fakeScript writes a program that is a shell script (not on Windows).
func fakeScript(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake programs are shell scripts")
	}
	p := filepath.Join(t.TempDir(), "fake")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeSettings(t *testing.T, h *harness, text string) {
	t.Helper()
	h.s.cfg = &ide.UserConfig{Dir: t.TempDir()}
	if err := os.WriteFile(h.s.cfg.SettingsPath(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	h.s.settingsNow()
	// The trust list is read through the same loader the window uses.
	path := h.s.cfg.SettingsPath()
	h.s.lsp.load = func() (settings.Settings, error) {
		set, _, err := settings.Load(path)
		return set, err
	}
	h.s.reloadTrust()
}

func TestRelocateRunsSidrelocOnCommandAndOffersTheNewFile(t *testing.T) {
	// The fake sidreloc copies a prepared, relocated tune to its last argument.
	reloc := filepath.Join(t.TempDir(), "moved.sid")
	_ = os.WriteFile(reloc, tunePSID(0x2000, 0x300), 0o644)
	prog := fakeScript(t, "cp '"+reloc+"' \"$4\"\n")
	// The target's segment keeps everything up to $2000, so the first free
	// page is $20, where the fake puts the tune.
	busy := strings.Replace(musicToml, "start = 0x1000\nsize = 0x200", "start = 0x0400\nsize = 0x1C00", 1)
	h := musicRig(t, map[string]string{
		"music/a.sid":   string(tunePSID(0x1000, 0x300)),
		"pagezero.toml": busy + "\n[[music]]\nfile = \"music/a.sid\"\n",
	})
	writeSettings(t, h, "[tools]\nsidreloc = \""+prog+"\"\n")
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	if h.s.mus.job != nil {
		t.Fatal("a program started by itself")
	}
	h.press("R", 0)
	h.waitFor("the relocation", func() bool {
		return h.s.mus.job == nil && (h.s.modal != nil || strings.Contains(h.s.mus.note, "failed"))
	})
	if h.s.modal == nil {
		t.Fatalf("no offer: %q", h.s.mus.note)
	}
	if !strings.Contains(h.s.mus.note, "$2000") {
		t.Errorf("note %q", h.s.mus.note)
	}
	root := h.s.ws.Project.Root
	if _, err := os.Stat(filepath.Join(root, "music", "a-2000.sid")); err != nil {
		t.Fatalf("%v (%s)", err, h.s.mus.note)
	}
	// Using it changes the entry; the old file stays.
	for _, b := range h.s.modal.btns {
		if b.def {
			b.act()
		}
	}
	if len(h.s.ws.Project.Music) != 1 || !strings.HasPrefix(h.s.ws.Project.Music[0].File, "music/a-") {
		t.Fatalf("%+v", h.s.ws.Project.Music)
	}
	if _, err := os.Stat(filepath.Join(root, "music", "a.sid")); err != nil {
		t.Error("the old tune is gone")
	}
}

func TestTrackerExportOnlyAutomaticInATrustedFolder(t *testing.T) {
	good := filepath.Join(t.TempDir(), "good.sid")
	_ = os.WriteFile(good, tunePSID(0x2000, 0x300), 0o644)
	// The tracker "saves" the song; the exporter writes the tune.
	tracker := fakeScript(t, "echo saved > \"$1\"\n")
	exporter := fakeScript(t, "cp '"+good+"' \"$2\"\n")
	for _, trusted := range []bool{false, true} {
		h := musicRig(t, map[string]string{
			"music/a.sid":   string(tunePSID(0x1000, 0x300)),
			"music/a.sng":   "song",
			"pagezero.toml": musicToml + "\n[[music]]\nfile = \"music/a.sid\"\nsong = \"music/a.sng\"\ntracker = \"goattracker\"\n",
		})
		set := "[trackers.goattracker]\nprogram = \"" + tracker + "\"\nexporter = \"" + exporter + "\"\nexport_args = [\"{song}\", \"{out}\"]\n"
		if trusted {
			root, _ := filepath.EvalSymlinks(h.s.ws.Project.Root)
			set += "\n[trust]\nfolders = [\"" + root + "\"]\n"
		}
		writeSettings(t, h, set)
		h.s.toggleMusic(musicTabTunes)
		h.frame()
		song := filepath.Join(h.s.ws.Project.Root, "music", "a.sng")
		old := time.Now().Add(-time.Hour)
		_ = os.Chtimes(song, old, old)
		h.press("T", 0)
		// The fake tracker ends at once, so the end may be seen by the frame
		// already (the window does that when a tracker ends).
		// The tool check behind the key runs in the background: wait for the
		// start (or the end) to show.
		h.waitFor("the tracker to start", func() bool { return h.s.mus.sess != nil || h.s.mus.note != "" })
		if sess := h.s.mus.sess; sess != nil {
			<-sess.Done
		}
		// The window gets the focus again: the save is seen.
		h.s.musicOnFocus()
		h.frame()
		if trusted {
			h.waitFor("the export", func() bool { return h.s.mus.job == nil && strings.Contains(h.s.mus.note, "Exported") })
			info, err := os.ReadFile(filepath.Join(h.s.ws.Project.Root, "music", "a.sid"))
			if err != nil || len(info) != len(tunePSID(0x2000, 0x300)) {
				t.Errorf("the tune was not exported: %v", err)
			}
		} else {
			if h.s.mus.job != nil || !strings.Contains(h.s.mus.note, "not trusted") {
				t.Errorf("untrusted: job %v, note %q", h.s.mus.job, h.s.mus.note)
			}
			// The explicit command works anyway.
			h.press("E", 0)
			h.waitFor("the export", func() bool { return h.s.mus.job == nil && strings.Contains(h.s.mus.note, "Exported") })
		}
		// The export started a build: let it end before the folder goes.
		h.waitFor("the build", func() bool { return h.idle() && h.s.ctl.Status().Kind != ide.KindNone })
	}
}

func TestSFXEditorEditsSavesAndExports(t *testing.T) {
	h := musicRig(t, nil)
	h.s.toggleMusic(musicTabSFX)
	h.frame()
	f := &h.s.mus.sfx
	if f.bank == nil || len(f.bank.Effects) != 1 || len(f.frames) == 0 {
		t.Fatalf("%+v", f)
	}
	// Down to the note row and up by one octave with Shift+Right (10 steps do
	// not fit: it clamps at the top of the table), then Right once.
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	before := f.bank.Effects[0].Note
	h.press(key.NameRightArrow, 0)
	if f.bank.Effects[0].Note != before+1 || !f.dirty {
		t.Fatalf("note %d, dirty %v", f.bank.Effects[0].Note, f.dirty)
	}
	h.press(key.NameLeftArrow, key.ModShift)
	if f.bank.Effects[0].Note != before-9 {
		t.Fatalf("note %d", f.bank.Effects[0].Note)
	}
	// New effect, copy, delete.
	h.press("N", 0)
	h.press("D", 0)
	if len(f.bank.Effects) != 3 || f.sel != 2 {
		t.Fatalf("%d effects, selected %d", len(f.bank.Effects), f.sel)
	}
	h.press("X", 0)
	if len(f.bank.Effects) != 2 {
		t.Fatalf("%d effects", len(f.bank.Effects))
	}
	// Save writes the file the project keeps; it loads again.
	h.press("S", 0)
	root := h.s.ws.Project.Root
	b, err := os.ReadFile(filepath.Join(root, "music", "effects.sfx"))
	if err != nil {
		t.Fatalf("%v (%s)", err, h.s.mus.note)
	}
	bank, err := sfx.Parse(b)
	if err != nil || len(bank.Effects) != 2 {
		t.Fatalf("%v %v", err, bank)
	}
	// Export as every target: the player files appear and are regenerated, but
	// a file of the user's is never overwritten.
	for _, tg := range sfx.Targets() {
		f.target = tg
		h.s.sfxExport()
		if !strings.Contains(h.s.mus.note, "Wrote") {
			t.Fatalf("%s: %q", tg, h.s.mus.note)
		}
	}
	user := filepath.Join(root, "music", "sfx_player.bas")
	_ = os.WriteFile(user, []byte("10 print \"mine\"\n"), 0o644)
	h.s.sfxExport()
	if b, _ := os.ReadFile(user); !strings.Contains(string(b), "mine") || !strings.Contains(h.s.mus.note, "not overwritten") {
		t.Errorf("the user's file was touched: %q (%q)", b, h.s.mus.note)
	}
	// The panel draws, with the graphs.
	h.frame()
	h.frame()
	// Escape closes the panel.
	h.press(key.NameEscape, 0)
	if h.s.mus.visible {
		t.Error("Escape did not close the panel")
	}
}

// A player file over the 1 MiB read cap is the user's: it is not
// overwritten, even though it cannot be checked for the marker.
func TestSFXExportKeepsBigUserFile(t *testing.T) {
	h := musicRig(t, nil)
	h.s.toggleMusic(musicTabSFX)
	h.frame()
	f := &h.s.mus.sfx
	f.target = sfx.TargetACME
	big := filepath.Join(h.s.ws.Project.Root, "music", "sfx_player.asm")
	if err := os.MkdirAll(filepath.Dir(big), 0o755); err != nil {
		t.Fatal(err)
	}
	data := append([]byte("; mine\n"), make([]byte, 1<<20+10)...)
	if err := os.WriteFile(big, data, 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.sfxExport()
	got, _ := os.ReadFile(big)
	if len(got) != len(data) || !strings.Contains(h.s.mus.note, "not overwritten") {
		t.Errorf("the big user file was touched: %d bytes (%q)", len(got), h.s.mus.note)
	}
}

func TestSFXFileProblemsAreWordedInBothLanguages(t *testing.T) {
	for lang, want := range map[string]string{"en": "unknown key", "pl": "nieznany klucz"} {
		h := musicRig(t, map[string]string{"music/effects.sfx": "format = \"pagezero-sfx 1\"\nexe = \"x\"\n[[effect]]\nname = \"a\"\n"})
		tr, _ := i18n.New(lang)
		h.s.tr = tr
		h.s.toggleMusic(musicTabSFX)
		h.frame()
		if p := h.s.mus.sfx.problem; !strings.Contains(p, want) || !strings.Contains(p, "effects.sfx") {
			t.Errorf("%s: %q", lang, p)
		}
	}
}

func TestSIDTabShowsTheRegistersOfAStop(t *testing.T) {
	r := newDebugRig(t)
	root := r.s.ws.Project.Root
	_ = os.MkdirAll(filepath.Join(root, "music"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "music", "a.sid"), tunePSID(0x2000, 300), 0o644)
	r.s.ws.Project.Music = []project.Music{{Name: "a", File: "music/a.sid"}}
	copy(r.fake.Mem[0xD400:], []byte{0x34, 0x12, 0x00, 0x08, 0x41, 0x09, 0xA5})
	r.fake.Mem[0xD418] = 0x1F
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabSID)
	r.waitFor("the SID registers", func() bool { return r.s.dbg.have && len(r.s.dbg.snap.SID) == 1 })
	v := r.s.dbg.snap.SID[0].Voices[0]
	if v.Freq != 0x1234 || !v.Gate || v.Waveform != "pulse" {
		t.Fatalf("%+v", v)
	}
	r.frame()
	r.frame()
	if r.s.dockTabNames()[tabSID] != "SID" {
		t.Errorf("tab name %q", r.s.dockTabNames()[tabSID])
	}
}

// A tracker that is not set up offers "Locate tracker": the picked program is
// saved in the settings and the tracker starts with the song.
func TestLocateTrackerSavesAndStarts(t *testing.T) {
	tracker := fakeScript(t, "echo saved > \"$1\"\n")
	h := musicRig(t, map[string]string{
		"music/a.sid":   string(tunePSID(0x2000, 300)),
		"music/a.sng":   "song",
		"pagezero.toml": musicToml + "\n[[music]]\nfile = \"music/a.sid\"\nsong = \"music/a.sng\"\ntracker = \"goattracker\"\n",
	})
	h.s.cfg = &ide.UserConfig{Dir: t.TempDir()}
	t.Setenv("PATH", t.TempDir())
	t.Cleanup(settings.SetExtraDirs(func() []string { return nil }))
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	h.press("T", 0)
	// The tracker check runs in the background; the toast comes with it.
	var locate *toastAct
	h.waitFor("the Locate tracker action", func() bool {
		for _, tt := range h.s.toasts.list {
			for i := range tt.acts {
				if tt.key == "tracker" && tt.acts[i].label == h.s.tr.T("music_act_locate_tracker") {
					locate = &tt.acts[i]
				}
			}
		}
		return locate != nil
	})
	h.s.dlg.chooseFile = func() (string, error) { return tracker, nil }
	locate.act()
	// The fake tracker rewrites the song and exits at once, so the "started"
	// note can be replaced by the song-changed note, and the session cleared,
	// between two frames (it is on Linux). The song is the proof it ran.
	song := filepath.Join(h.s.ws.Project.Root, "music", "a.sng")
	h.waitFor("the tracker", func() bool {
		h.frame()
		b, _ := os.ReadFile(song)
		return strings.TrimSpace(string(b)) == "saved"
	})
	set, _, err := settings.Load(h.s.cfg.SettingsPath())
	if err != nil || set.Trackers["goattracker"].Program != tracker {
		t.Fatalf("settings: %v %+v", err, set.Trackers)
	}
	if sess := h.s.mus.sess; sess != nil {
		<-sess.Done
	}
}

func TestMusicPanelRolesAndUnsavedEscape(t *testing.T) {
	h := musicRig(t, nil)
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	h.frame()
	if _, ok := h.find(roleButton, strings.TrimSpace(h.s.tr.T("music_act_add"))); !ok {
		t.Error("the Add action is not a button")
	}
	h.s.musicTab(musicTabSFX)
	h.frame()
	h.frame()
	if d, ok := h.find(roleTab, h.s.tr.T("music_tab_sfx")); !ok || !d.Selected {
		t.Errorf("the Effects tab is not a selected tab: %+v %v", d, ok)
	}
	if d, ok := h.find(roleTab, h.s.tr.T("music_tab_tunes")); !ok || d.Selected {
		t.Errorf("the Tunes tab is not an unselected tab: %+v %v", d, ok)
	}
	f := &h.s.mus.sfx
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	h.press(key.NameRightArrow, 0)
	if !f.dirty {
		t.Fatal("the edit did not mark the bank")
	}
	h.press(key.NameEscape, 0)
	if h.s.mus.visible || !f.dirty || h.s.status != h.s.tr.T("music_sfx_unsaved_closed") {
		t.Errorf("visible=%v dirty=%v status=%q", h.s.mus.visible, f.dirty, h.s.status)
	}
}

// Tune rows, effect parameter rows and effect names carry a role, a label
// and the selected state, like the chips (B48).
func TestMusicRowsHaveSemantics(t *testing.T) {
	h := musicRig(t, nil)
	ext := filepath.Join(t.TempDir(), "Title.sid")
	if err := os.WriteFile(ext, tunePSID(0x2000, 0x100), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.toggleMusic(musicTabTunes)
	h.s.musicAddPath(ext)
	h.frame()
	h.frame()
	rows := 0
	for _, n := range h.semNodes() {
		if n.Desc.Class == roleButton && n.Desc.Selected && strings.Contains(n.Desc.Label, "Title") {
			rows++
		}
	}
	if rows != 1 {
		t.Errorf("%d selected tune rows with a label", rows)
	}
	h.s.musicTab(musicTabSFX)
	h.frame()
	h.frame()
	name := h.s.tr.T("sfx_f_name")
	sel, other := 0, 0
	for _, n := range h.semNodes() {
		if n.Desc.Class == roleButton && strings.HasPrefix(n.Desc.Label, name+": ") {
			sel++
		}
		if n.Desc.Class == roleButton && strings.Contains(n.Desc.Label, ": ") && !n.Desc.Selected {
			other++
		}
	}
	if sel != 1 || other == 0 {
		t.Errorf("name row %d, other unselected rows %d", sel, other)
	}
	if len(h.s.mus.sfx.bank.Effects) == 0 {
		t.Fatal("no effect in the bank")
	}
	e := h.s.mus.sfx.bank.Effects[h.s.mus.sfx.sel].Name
	if d, ok := h.find(roleTab, e); !ok || !d.Selected {
		t.Errorf("effect %q is not a selected tab: %+v %v", e, d, ok)
	}
}

// R65C-B2: the result of a job of another project only shows a note.
func TestMusicJobResultOfAnotherProjectIsOnlyANote(t *testing.T) {
	h := musicRig(t, map[string]string{
		"music/a.sid":   string(tunePSID(0x1000, 0x300)),
		"pagezero.toml": musicToml + "\n[[music]]\nfile = \"music/a.sid\"\n",
	})
	other := &project.Project{Root: t.TempDir()}
	before := mustRead(t, filepath.Join(h.s.ws.Project.Root, "pagezero.toml"))
	for _, kind := range []string{"reloc", "export"} {
		job := &musicJob{kind: kind, name: "a", proj: other}
		r := musicResult{old: "music/a.sid", rel: "music/a-2000.sid", info: &music.Info{Load: 0x2000}}
		h.s.musicJobDone(job, r)
		if h.s.modal != nil {
			t.Fatalf("%s: a question was shown", kind)
		}
		if !strings.Contains(h.s.mus.note, "project was changed") {
			t.Errorf("%s: note %q", kind, h.s.mus.note)
		}
	}
	if string(mustRead(t, filepath.Join(h.s.ws.Project.Root, "pagezero.toml"))) != string(before) {
		t.Error("the project file was changed")
	}
	if k := h.s.ctl.Status().Kind; k != ide.KindNone {
		t.Errorf("a job was started: %v", k)
	}
}

// R65C-P2: the reasons of a failed relocation or export are worded by the UI
// in the language of the UI, not taken from the English text of the package.
func TestMusicFailureReasonsAreTranslated(t *testing.T) {
	h := musicRig(t, nil)
	runErr := errors.New("start failed")
	rels := []*music.RelocFailed{
		{Kind: music.RelocBadPage, Page: 2, Reason: "ENGLISH page"},
		{Kind: music.RelocExists, File: "a-2000.sid", Reason: "ENGLISH exists"},
		{Kind: music.RelocRun, Err: runErr, Reason: "ENGLISH run"},
		{Kind: music.RelocRun, Err: toolchain.ErrTimeout, Reason: "ENGLISH timeout"},
		{Kind: music.RelocBadResult, Reason: "ENGLISH result"},
		{Kind: music.RelocWrongPage, Page: 0x20, Load: 0x1000, Reason: "ENGLISH wrong"},
	}
	for code := 1; code <= 14; code++ {
		rels = append(rels, &music.RelocFailed{Kind: music.RelocExit, Code: code, Reason: "ENGLISH exit"})
	}
	exps := []*music.ExportError{
		{Kind: music.ExportNoSong, Reason: "ENGLISH song"},
		{Kind: music.ExportRun, Err: runErr, Reason: "ENGLISH run"},
		{Kind: music.ExportRun, Err: toolchain.ErrTimeout, Reason: "ENGLISH timeout"},
		{Kind: music.ExportFailed, Reason: "ENGLISH failed"},
		{Kind: music.ExportBadResult, Reason: "ENGLISH result"},
		{Kind: music.ExportNoFile, Reason: "ENGLISH nofile"},
	}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		var all []string
		for _, rf := range rels {
			all = append(all, h.s.relocReason(rf))
		}
		for _, ee := range exps {
			all = append(all, h.s.exportReason(ee))
		}
		for _, got := range all {
			if got == "" || strings.Contains(got, "ENGLISH") || strings.Contains(got, "music_") || strings.Contains(got, "{{") || strings.Contains(got, "<no value>") {
				t.Errorf("%s: %q", lang, got)
			}
		}
	}
}

func hangingRelocRig(t *testing.T) *harness {
	t.Helper()
	prog := fakeScript(t, "exec sleep 30\n")
	busy := strings.Replace(musicToml, "start = 0x1000\nsize = 0x200", "start = 0x0400\nsize = 0x1C00", 1)
	h := musicRig(t, map[string]string{
		"music/a.sid":   string(tunePSID(0x1000, 0x300)),
		"pagezero.toml": busy + "\n[[music]]\nfile = \"music/a.sid\"\n",
	})
	writeSettings(t, h, "[tools]\nsidreloc = \""+prog+"\"\n")
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	h.press("R", 0)
	if h.s.mus.job == nil {
		t.Fatalf("no job: %q", h.s.mus.note)
	}
	return h
}

// R65C-P4: Escape in the panel and the Cancel button stop a running program.
func TestMusicJobCanBeCancelled(t *testing.T) {
	h := hangingRelocRig(t)
	start := time.Now()
	h.press(key.NameEscape, 0)
	// The cancelled program can end and be taken in by the frames of the
	// same press, so the job may already be gone: the panel must stay open
	// and the note must tell that the job was cancelled.
	if !h.s.mus.visible {
		t.Fatal("Escape closed the panel instead of cancelling the job")
	}
	h.waitFor("the cancel", func() bool { return h.s.mus.job == nil })
	if time.Since(start) > 15*time.Second {
		t.Error("the program was not stopped")
	}
	if h.s.modal != nil || !strings.Contains(strings.ToLower(h.s.mus.note), "cancel") {
		t.Errorf("modal %v, note %q", h.s.modal != nil, h.s.mus.note)
	}
	// The Cancel button exists while the job runs.
	h = hangingRelocRig(t)
	h.frame()
	found := false
	for _, n := range h.semNodes() {
		if n.Desc.Class == roleButton && n.Desc.Label == h.s.tr.T("btn_cancel") {
			found = true
		}
	}
	if !found {
		t.Error("no Cancel button while the job runs")
	}
	h.s.musicCancel()
	h.waitFor("the cancel", func() bool { return h.s.mus.job == nil })
}

// R65C-P4: a job of a project that is no longer open is stopped.
func TestMusicJobStopsWhenTheProjectChanges(t *testing.T) {
	h := hangingRelocRig(t)
	job := h.s.mus.job
	job.proj = &project.Project{Root: t.TempDir()} // as if another project were open
	h.frame()
	if job.ctx.Err() == nil {
		t.Fatal("the job was not cancelled")
	}
	h.waitFor("the end", func() bool { return h.s.mus.job == nil })
}
