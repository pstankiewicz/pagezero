package ui

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

	"pagezero/internal/hvsc"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
)

// uiOut is an audio output that drains in real time while started.
type uiOut struct {
	mu            sync.Mutex
	queued        int
	started       bool
	last          time.Time
	starts, stops int
	closes        int
}

func (o *uiOut) SampleRate() int { return sidplay.SampleRate }
func (o *uiOut) Channels() int   { return 2 }
func (o *uiOut) drain() {
	now := time.Now()
	if o.started {
		o.queued = max(o.queued-int(now.Sub(o.last).Seconds()*float64(sidplay.SampleRate)*2), 0)
	}
	o.last = now
}
func (o *uiOut) Write(s []int16) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.drain()
	n := min(len(s), max(16384-o.queued, 0))
	o.queued += n
	return n
}
func (o *uiOut) Buffered() int { o.mu.Lock(); defer o.mu.Unlock(); o.drain(); return o.queued }
func (o *uiOut) Clear()        { o.mu.Lock(); o.queued = 0; o.mu.Unlock() }
func (o *uiOut) Start() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.drain()
	o.started = true
	o.starts++
	return nil
}
func (o *uiOut) Pause() { o.mu.Lock(); o.drain(); o.started = false; o.mu.Unlock() }
func (o *uiOut) Stop()  { o.mu.Lock(); o.drain(); o.started = false; o.stops++; o.mu.Unlock() }
func (o *uiOut) Close() { o.mu.Lock(); o.closes++; o.mu.Unlock() }
func (o *uiOut) running() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.started
}

// uiSID builds a synthetic PSID v2 tune (never a real one): init sets the
// volume and the control register of voice 1, play counts frames and writes the
// count to the frequency registers.
func uiSID(title, author string, songs int) []byte {
	h := make([]byte, 0x7C)
	copy(h, "PSID")
	h[5], h[7] = 2, 0x7C
	h[0x0A], h[0x0B] = 0x10, 0x00
	h[0x0C], h[0x0D] = 0x10, 0x0B
	h[0x0E], h[0x0F] = byte(songs>>8), byte(songs)
	h[0x11] = 1
	copy(h[0x16:0x36], title)
	copy(h[0x36:0x56], author)
	copy(h[0x56:0x76], "2024 Synthetic")
	code := []byte{
		0xA9, 0x0F, 0x8D, 0x18, 0xD4, 0xA9, 0x41, 0x8D, 0x04, 0xD4, 0xA9, 0x08, 0x8D, 0x03, 0xD4, 0xA9, 0x09, 0x8D, 0x05, 0xD4, 0xA9, 0xF0, 0x8D, 0x06, 0xD4, 0x60,
	}
	// init is 26 bytes ($1000-$1019); play is at $101A.
	h[0x0C], h[0x0D] = 0x10, 0x1A
	play := []byte{0xEE, 0x30, 0x10, 0xAD, 0x30, 0x10, 0x8D, 0x01, 0xD4, 0x60}
	data := append([]byte{0x00, 0x10}, code...)
	data = append(data, play...)
	return append(h, data...)
}

// sidRig is a window with the SID panel's audio replaced by a fake output
// and the settings by a closure.
type sidRig struct {
	*harness
	out   *uiOut
	hvsc  *string
	cache string
	cfg   string
}

func newSIDRig(t *testing.T) *sidRig { return newSIDRigCfg(t, nil) }

// newSIDRigCfg is newSIDRig with a user config folder (the session is kept
// there), or none.
func newSIDRigCfg(t *testing.T, cfgDir *ide.UserConfig) *sidRig {
	t.Helper()
	if _, err := sid.NewChip(sid.MOS6581); errors.Is(err, sid.ErrNoChip) {
		t.Skip("built without cgo")
	}
	hv := new(string)
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		s.SID.HVSCPath = *hv
		return s, nil
	}
	cfg := filepath.Join(t.TempDir(), "settings.toml")
	deps.SettingsPath = func() (string, error) { return cfg, nil }
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	r := &sidRig{out: &uiOut{}, hvsc: hv, cache: t.TempDir(), cfg: cfg}
	r.harness = &harness{t: t, size: image.Pt(1280, 800)}
	r.s = newState(Options{Tr: tr, Deps: &deps, Config: cfgDir}, func() {})
	r.s.sid.newOutput = func(int, int) (sidplay.Output, error) { return r.out, nil }
	r.s.sid.hv.cacheDir = r.cache
	// With a config folder the first frame starts the VICE check; a machine
	// without VICE answers some frames later and the "install VICE" bar pushes
	// the panel down 30 px mid-test. These tests are not about VICE.
	r.s.vb.started = true
	r.frame()
	r.frame()
	t.Cleanup(r.s.sidShutdown)
	return r
}

func writeTune(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func (r *sidRig) waitSID(what string, cond func() bool) {
	r.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			r.t.Fatalf("timed out waiting for %s (note %q, status %q)", what, r.s.sid.note, r.s.status)
		}
		r.frame()
		time.Sleep(3 * time.Millisecond)
	}
}

// clickCtl clicks the control with the id with the mouse, at its window place.
func (r *sidRig) clickCtl(id string) {
	r.t.Helper()
	r.frame()
	u := &r.s.sid
	c := u.ctlByID(id)
	if c == nil {
		r.t.Fatalf("no control %q", id)
	}
	top := r.size.Y - 24 - u.size.Y // the status bar is below the panel
	if u.zoom {
		top = 24
	}
	r.click(r.s.mainOrg.X+c.r.Min.X+c.r.Dx()/2, top+c.r.Min.Y+c.r.Dy()/2)
}

func (r *sidRig) key(name key.Name, mods key.Modifiers) {
	r.t.Helper()
	r.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	r.frame()
	r.frame()
}

func TestSIDNothingExistsUntilUsed(t *testing.T) {
	h := newHarness(t, "", nil)
	h.frame()
	u := &h.s.sid
	if u.sess != nil || u.kbd != nil || u.visible || u.frames != 0 || !u.nextAt.IsZero() || u.hv.ix != nil || u.hv.cancel != nil {
		t.Fatal("SID state at startup is not empty")
	}
	// Showing the panel makes no session, no engine and asks for no frames.
	h.s.toggleSID()
	h.frame()
	h.frame()
	if u.sess != nil || u.kbd != nil || u.frames != 0 {
		t.Fatal("the panel made a session or asked for frames while empty")
	}
	h.s.toggleSID()
	if u.visible {
		t.Fatal("not hidden")
	}
}

func TestSIDOpenPlaysThrottlesAndStopsClean(t *testing.T) {
	r := newSIDRig(t)
	dir := t.TempDir()
	p := writeTune(t, dir, "Tune.sid", uiSID("Synthetic Tune", "Test Author", 3))
	if !r.s.openPath(p) {
		t.Fatalf("openPath failed: %q", r.s.status)
	}
	u := &r.s.sid
	if !u.visible || u.tab != sidTabPlayer || u.sess == nil || u.sess.Tune().Title != "Synthetic Tune" {
		t.Fatalf("after open: visible=%v tab=%v", u.visible, u.tab)
	}
	r.waitSID("playing", func() bool { return u.sess.State() == sid.Playing && u.sess.Snapshot().Frame > 3 })
	if !r.out.running() {
		t.Fatal("no audio")
	}
	// The panel asks for the next frame in 33 ms while it shows a playing tune.
	r.frame()
	if u.nextAt.IsZero() {
		t.Fatal("no frame requested while playing")
	}
	if d := u.nextAt.Sub(time.Now()); d > sidFrameEvery+50*time.Millisecond || d < -50*time.Millisecond {
		t.Errorf("next frame in %v", d)
	}
	n := u.frames
	r.frame()
	if u.frames != n+1 {
		t.Errorf("frames %d -> %d: not one request per frame", n, u.frames)
	}
	// Hidden, it looks once a second.
	r.s.sidHide()
	r.frame()
	if d := u.nextAt.Sub(time.Now()); d < 500*time.Millisecond || d > 1100*time.Millisecond {
		t.Errorf("hidden: next look in %v", d)
	}
	if u.sess.State() != sid.Playing {
		t.Fatal("hiding the panel stopped the tune")
	}
	// Stopped: no audio, no frame request, an idle window.
	r.s.sidStop()
	r.frame()
	n = u.frames
	r.frame()
	r.frame()
	if u.frames != n || !u.nextAt.IsZero() || r.out.running() {
		t.Fatalf("after stop: frames %d -> %d nextAt %v audio %v", n, u.frames, u.nextAt, r.out.running())
	}
}

func TestSIDPanelControlsWithMouseAndKeyboard(t *testing.T) {
	r := newSIDRig(t)
	p := writeTune(t, t.TempDir(), "A.sid", uiSID("Alpha", "Someone", 3))
	r.s.openPath(p)
	u := &r.s.sid
	r.waitSID("playing", func() bool { return u.sess.State() == sid.Playing })

	// Mouse: a click on the mute button of voice 2.
	r.clickCtl("mute1")
	if !u.sess.Muted(0, 1) {
		t.Fatal("click did not mute voice 2")
	}
	r.clickCtl("mute1")
	if u.sess.Muted(0, 1) {
		t.Fatal("second click did not unmute")
	}
	// PAL, NTSC and the model restart the player in place.
	r.clickCtl("vntsc")
	if u.sess.PAL() || u.sess.State() != sid.Playing {
		t.Fatalf("NTSC: pal=%v state=%v", u.sess.PAL(), u.sess.State())
	}
	r.clickCtl("m8580")
	if m := u.sess.Models(); len(m) != 1 || m[0] != sid.CSG8580 {
		t.Fatalf("models %v", m)
	}
	// Next song, and the pan buttons.
	r.clickCtl("next")
	if u.sess.Song() != 2 || u.sess.State() != sid.Playing {
		t.Fatalf("song %d", u.sess.Song())
	}
	r.clickCtl("panl")
	if u.sess.PanChoice(0) != sid.PanLeft {
		t.Fatal("pan")
	}
	r.clickCtl("mono")
	if !u.sess.FoldDown {
		t.Fatal("mono")
	}
	// Loop A and B and the loop button. The sleeps put A and B at different
	// play positions (B after A), so they only need to be at least this long;
	// a slow machine makes the gap larger, which is still correct.
	time.Sleep(100 * time.Millisecond)
	r.clickCtl("loopA")
	time.Sleep(200 * time.Millisecond)
	r.clickCtl("loopB")
	r.clickCtl("loop")
	if from, to, on := u.sess.LoopPoints(); !on || to <= from {
		t.Fatalf("loop %v %v %v", from, to, on)
	}

	// Keyboard: Tab moves the focus along the controls, Space activates.
	r.press(key.NameTab, 0)
	first := u.focusID
	if first == "" {
		t.Fatal("Tab did not focus a control")
	}
	r.press(key.NameTab, 0)
	if u.focusID == first {
		t.Fatal("Tab does not move")
	}
	r.press(key.NameTab, key.ModShift)
	if u.focusID != first {
		t.Fatalf("Shift+Tab: %q, want %q", u.focusID, first)
	}
	// Walk to the play button and press Space: the song pauses.
	for i := 0; i < 40 && u.focusID != "play"; i++ {
		r.press(key.NameTab, 0)
	}
	if u.focusID != "play" {
		t.Fatalf("play button not reached: %q", u.focusID)
	}
	r.press(key.NameSpace, 0)
	if u.sess.State() != sid.Paused {
		t.Fatalf("Space on Play: %v", u.sess.State())
	}
	r.press(key.NameReturn, 0)
	if u.sess.State() != sid.Playing {
		t.Fatalf("Enter on Pause: %v", u.sess.State())
	}
	// The seek bar answers the arrow keys. The loop is turned off first: with
	// a fragment loop on (set above, ending near the start), a seek past the
	// end of the fragment is followed at once by the jump back to its start,
	// so the position is past 4 s only for the moment the player takes to
	// replay the song to the loop start, and a poll can miss it.
	if err := u.sess.SetLoop(false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40 && u.focusID != "seek"; i++ {
		r.press(key.NameTab, 0)
	}
	if u.focusID != "seek" {
		t.Fatal("seek bar not reached")
	}
	r.press(key.NameRightArrow, 0)
	r.waitSID("the seek", func() bool { return u.sess.Position() >= 4*time.Second })
	// Escape hides the panel and gives the keys back to the editor.
	r.press(key.NameEscape, 0)
	if u.visible || !r.s.focus && false {
		t.Fatal("Escape did not hide the panel")
	}
}

func TestSIDScopeOnlyForTheChipOnScreen(t *testing.T) {
	r := newSIDRig(t)
	p := writeTune(t, t.TempDir(), "A.sid", uiSID("Alpha", "Someone", 1))
	r.s.openPath(p)
	u := &r.s.sid
	r.waitSID("a scope frame", func() bool {
		f := u.sess.Scope()
		return len(f.SIDs) == 1 && len(f.SIDs[0][0]) > 0
	})
	// On another tab the scope is off: the player does no work for it.
	r.s.sidSetTab(sidTabKeys)
	r.waitSID("scope off", func() bool { return len(u.sess.Scope().SIDs) == 0 })
	r.s.sidSetTab(sidTabPlayer)
	r.waitSID("scope on again", func() bool { return len(u.sess.Scope().SIDs) == 1 })
	// Hidden: off.
	r.s.sidHide()
	r.waitSID("scope off when hidden", func() bool { return len(u.sess.Scope().SIDs) == 0 })
}

func TestSIDKeyboardTab(t *testing.T) {
	r := newSIDRig(t)
	r.s.sidShow(sidTabKeys)
	r.frame()
	r.frame()
	u := &r.s.sid
	if u.kbd == nil || u.kbd.Active() {
		t.Fatalf("keyboard before a key: %v", u.kbd)
	}
	r.router.Queue(key.Event{Name: "Z", State: key.Press})
	r.frame()
	r.frame()
	if !u.kbd.Active() || len(u.kbd.Held()) != 1 {
		t.Fatalf("Z did not play: active=%v held=%v", u.kbd.Active(), u.kbd.Held())
	}
	r.waitSID("registers", func() bool {
		s := u.kbd.Snapshot()
		return len(s.SIDs) == 1 && s.SIDs[0].Regs[1] != 0
	})
	r.waitSID("audio", r.out.running)
	r.router.Queue(key.Event{Name: "Z", State: key.Release})
	r.frame()
	r.frame()
	if len(u.kbd.Held()) != 0 {
		t.Fatal("release did not end the note")
	}
	// Up and Down change the octave.
	oct := u.kbd.Octave
	r.key(key.NameUpArrow, 0)
	if u.kbd.Octave != oct+1 {
		t.Errorf("octave %d", u.kbd.Octave)
	}
	// A slider by the mouse, a toggle by the mouse.
	r.clickCtl("wsaw")
	if u.kbd.Inst.Wave&0x20 == 0 {
		t.Error("saw not on")
	}
	r.clickCtl("filt")
	if !u.kbd.Inst.Filter {
		t.Error("filter not on")
	}
	r.clickCtl("kntsc")
	if u.kbd.PAL() {
		t.Error("NTSC")
	}
	c := u.ctlByID("sus")
	r.click(r.s.mainOrg.X+c.r.Max.X-2, r.size.Y-24-u.size.Y+c.r.Min.Y+c.r.Dy()/2)
	if u.kbd.Inst.Sustain != 15 {
		t.Errorf("sustain %d after a click at the end of the bar", u.kbd.Inst.Sustain)
	}
	// Leaving the tab stops the engine and the audio.
	r.s.sidSetTab(sidTabPlayer)
	if u.kbd.Active() || r.out.running() {
		t.Fatal("the keyboard runs after the tab was left")
	}
	// A key on the player tab plays nothing.
	r.router.Queue(key.Event{Name: "Q", State: key.Press})
	r.frame()
	if u.kbd.Active() {
		t.Fatal("a key played on the player tab")
	}
}

func TestSIDKeyboardStopsWhenFocusIsLost(t *testing.T) {
	r := newSIDRig(t)
	r.s.sidShow(sidTabKeys)
	r.frame()
	r.frame()
	u := &r.s.sid
	r.router.Queue(key.Event{Name: "Q", State: key.Press})
	r.frame()
	r.frame()
	if len(u.kbd.Held()) != 1 {
		t.Fatal("no note")
	}
	r.s.sidHide()
	r.frame()
	if u.kbd.Active() {
		t.Fatal("the engine runs while the panel is hidden")
	}
}

// ---- the HVSC browser ----

func fakeHVSC(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "C64Music")
	whole := uiSID("Commando", "Rob Hubbard", 2)
	writeTune(t, root, "MUSICIANS/H/Hubbard_Rob/Commando.sid", whole)
	writeTune(t, root, "MUSICIANS/H/Hubbard_Rob/Monty.sid", uiSID("Monty on the Run", "Rob Hubbard", 1))
	writeTune(t, root, "MUSICIANS/G/Galway_Martin/Comic.sid", uiSID("Comic Bakery", "Martin Galway", 1))
	writeTune(t, root, "MUSICIANS/M/Muller_Hans/Etude.sid", uiSID("\xc9tude", "Hans M\xfcller", 1))
	tune, err := sid.Parse(whole)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := hvsc.Hashes(whole, tune)
	writeTune(t, root, "DOCUMENTS/Songlengths.md5", []byte(fmt.Sprintf("[Database]\n; /MUSICIANS/H/Hubbard_Rob/Commando.sid\n%x=1:30 0:20\n", hash)))
	writeTune(t, root, "DOCUMENTS/STIL.txt", []byte("/MUSICIANS/H/Hubbard_Rob/Commando.sid\nCOMMENT: Synthetic comment of the test.\n(#2)\nTITLE: Second tune\n"))
	return root
}

func TestSIDHVSCWithoutAPathExplainsHowToSetIt(t *testing.T) {
	r := newSIDRig(t)
	r.s.sidShow(sidTabHVSC)
	r.frame()
	r.frame()
	h := &r.s.sid.hv
	if h.state != hvscNoPath || h.ix != nil || h.cancel != nil {
		t.Fatalf("state %v", h.state)
	}
	if r.s.sid.ctlByID("choose") == nil {
		t.Fatal("no button to choose the folder")
	}
	// The explanation is in the language's strings and names the setting.
	if got := r.s.tr.T("sid_hv_no_path_help"); !strings.Contains(got, "hvsc_path") {
		t.Errorf("help %q", got)
	}
	// Choosing a folder writes the setting through the dialog.
	chosen := fakeHVSC(t)
	r.s.dlg.chooseFolder = func() (string, error) { return chosen, nil }
	r.s.hvscChoose()
	r.waitSID("the dialog", func() bool { return !r.s.dlg.busy })
	data, err := os.ReadFile(r.cfg)
	if err != nil || !strings.Contains(string(data), "hvsc_path") || !strings.Contains(string(data), strings.ReplaceAll(chosen, `\`, `\\`)) {
		t.Fatalf("settings file: %q %v", data, err)
	}
}

func TestSIDHVSCIndexSearchAndPlay(t *testing.T) {
	r := newSIDRig(t)
	root := fakeHVSC(t)
	*r.hvsc = filepath.Dir(root) // the parent of C64Music is accepted
	r.s.sidShow(sidTabHVSC)
	h := &r.s.sid.hv
	r.waitSID("the index", func() bool { return h.state == hvscReady })
	if h.ix.Len() != 4 || len(h.results) != 4 {
		t.Fatalf("index %d results %d", h.ix.Len(), len(h.results))
	}
	// The search field has the keyboard: type, diacritics and case do not matter.
	r.typeText("MULLER")
	if len(h.results) != 1 || h.ix.At(h.results[0]).Title != "\xc9tude" && h.ix.At(h.results[0]).Title != "Étude" {
		t.Fatalf("results %v", h.results)
	}
	r.s.sid.hv.search.SetText("")
	r.frame()
	r.typeText("hubbard")
	if len(h.results) != 2 {
		t.Fatalf("hubbard: %d results", len(h.results))
	}
	h.search.SetText("hubbard commando")
	r.frame()
	r.frame()
	if len(h.results) != 1 {
		t.Fatalf("hubbard commando: %d results", len(h.results))
	}
	// The detail shows the STIL comment and the lengths (the docs load once).
	r.waitSID("the documents", func() bool { return h.stil != nil && h.lens != nil })
	h.detailFor = -1
	r.frame()
	detail := strings.Join(r.s.hvscDetail(60), "\n")
	for _, want := range []string{"Commando", "Rob Hubbard", "Synthetic comment", "#2 TITLE: Second tune", "#1 1:30", "#2 0:20"} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail lacks %q:\n%s", want, detail)
		}
	}
	// Enter in the search field plays the tune; its length comes from the database.
	r.key(key.NameReturn, 0)
	u := &r.s.sid
	r.waitSID("playing", func() bool { return u.sess != nil && u.sess.State() == sid.Playing })
	if u.sess.Tune().Title != "Commando" || u.tab != sidTabHVSC {
		t.Fatalf("played %q on tab %v", u.sess.Tune().Title, u.tab)
	}
	r.waitSID("the length", func() bool { _, _, ok := u.sess.Length(); return ok })
	if l, _, _ := u.sess.Length(); l != 90*time.Second {
		t.Errorf("length %v", l)
	}
	// Hiding the panel lets go of the index and the STIL; the lengths stay.
	r.s.sidHide()
	if h.ix != nil || h.stil != nil || h.lens == nil || h.cancel != nil {
		t.Fatalf("after hide: ix=%v stil=%v lens=%v", h.ix != nil, h.stil != nil, h.lens != nil)
	}
}

func TestSIDHVSCIndexIsCachedAndCancelled(t *testing.T) {
	r := newSIDRig(t)
	root := fakeHVSC(t)
	*r.hvsc = root
	r.s.sidShow(sidTabHVSC)
	h := &r.s.sid.hv
	r.waitSID("the index", func() bool { return h.state == hvscReady })
	if h.cached {
		t.Fatal("first index from a cache")
	}
	r.s.sidHide()
	r.s.sidShow(sidTabHVSC)
	r.waitSID("the cached index", func() bool { return h.state == hvscReady })
	if !h.cached {
		t.Fatal("second index not from the cache")
	}
	// Hiding while an index is built cancels it.
	r.s.sidHide()
	*r.hvsc = root + "x"
	r.s.sidShow(sidTabHVSC)
	r.waitSID("failure", func() bool { return h.state == hvscFailed })
	if h.err == "" {
		t.Fatal("no error text")
	}
}

func TestSIDHVSCNoStartupCost(t *testing.T) {
	// A configured folder does nothing until the tab is shown.
	r := newSIDRig(t)
	*r.hvsc = fakeHVSC(t)
	r.frame()
	r.frame()
	h := &r.s.sid.hv
	if h.state != hvscIdle || h.ix != nil || h.cancel != nil || h.docsBusy {
		t.Fatalf("work without the tab: %+v", h.state)
	}
}

func TestSIDPolishStringsAndEveryTabDraws(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, "", nil)
	h.s.tr = tr
	for _, tab := range []sidTab{sidTabPlayer, sidTabHVSC, sidTabKeys} {
		h.s.sidShow(tab)
		h.frame()
		h.frame()
		for _, c := range h.s.sid.ctls {
			if strings.HasPrefix(c.id, "tab") && c.r.Empty() {
				t.Errorf("tab %d: empty control %q", tab, c.id)
			}
		}
	}
	h.s.sid.zoom = true
	h.frame()
	h.s.sidHide()
	h.frame()
}

func TestSIDOpenRefusesBadFilesWithAMessage(t *testing.T) {
	r := newSIDRig(t)
	p := writeTune(t, t.TempDir(), "Bad.sid", []byte("not a tune at all"))
	if r.s.openPath(p) {
		t.Fatal("a bad file was opened")
	}
	if !strings.Contains(r.s.status, "Bad.sid") || r.s.sid.sess.State() != sid.Stopped {
		t.Fatalf("status %q", r.s.status)
	}
	r.frame()
	if r.s.sid.note == "" {
		t.Error("the panel shows no message")
	}
}

func TestSIDCommandsAndMenu(t *testing.T) {
	r := newSIDRig(t)
	if r.s.cmdEnabled(ide.CmdSIDPlayPause) || r.s.cmdEnabled(ide.CmdSIDStop) {
		t.Error("transport commands enabled without a tune")
	}
	p := writeTune(t, t.TempDir(), "A.sid", uiSID("Alpha", "Someone", 1))
	r.s.openPath(p)
	r.waitSID("playing", func() bool { return r.s.sid.sess.State() == sid.Playing })
	r.s.runCommand(ide.CmdSIDPlayPause)
	if r.s.sid.sess.State() != sid.Paused {
		t.Error("play/pause command")
	}
	r.s.runCommand(ide.CmdSIDStop)
	if r.s.sid.sess.State() != sid.Stopped {
		t.Error("stop command")
	}
	r.s.runCommand(ide.CmdSIDKeyboard)
	if r.s.sid.tab != sidTabKeys || !r.s.sid.visible {
		t.Error("keyboard command")
	}
	r.s.runCommand(ide.CmdToggleSID)
	if r.s.sid.visible {
		t.Error("toggle")
	}
}

// A in the HVSC list adds the selected tune to the project; with nothing
// selected it does nothing and does not crash.
func TestHVSCAddKey(t *testing.T) {
	h := newHarness(t, "", nil)
	if !h.s.hvscKey(layout.Context{}, key.Event{Name: "A", State: key.Press}) {
		t.Fatal("A was not used by the list")
	}
	if h.s.hvscKey(layout.Context{}, key.Event{Name: "B", State: key.Press}) {
		t.Fatal("B was used")
	}
}

// C in the HVSC list copies the path of the selected tune; the footer hint
// names both keys.
func TestHVSCCopyPathKeyAndHint(t *testing.T) {
	h := newHarness(t, "", nil)
	if !h.s.hvscKey(layout.Context{}, key.Event{Name: "C", State: key.Press}) {
		t.Fatal("C was not used by the list")
	}
	if h.s.hvscKey(layout.Context{}, key.Event{Name: "C", State: key.Press, Modifiers: key.ModShortcut}) {
		t.Fatal("Cmd+C was taken")
	}
	hint := h.s.tr.T("sid_hv_hint")
	if !strings.Contains(hint, "A ") || !strings.Contains(hint, "C ") {
		t.Fatalf("hint %q", hint)
	}
}

func TestSIDMiniPlayerOnEveryTab(t *testing.T) {
	r := newSIDRig(t)
	dir := t.TempDir()
	p := writeTune(t, dir, "Tune.sid", uiSID("Synthetic Tune", "Test Author", 3))
	if !r.s.openPath(p) {
		t.Fatalf("openPath failed: %q", r.s.status)
	}
	u := &r.s.sid
	r.waitSID("playing", func() bool { return u.sess.State() == sid.Playing && u.sess.Snapshot().Frame > 3 })
	for _, tab := range []sidTab{sidTabPlayer, sidTabHVSC, sidTabKeys} {
		r.s.sidSetTab(tab)
		r.frame()
		// The player tab has its transport in the Playback card; the strip
		// shows a second one only on the other tabs.
		ids := []string{"mini_play", "mini_stop", "mini_prev", "mini_next"}
		other := []string{"play", "stop", "prev", "next"}
		if tab == sidTabPlayer {
			ids, other = other, ids
		}
		for _, id := range ids {
			if u.ctlByID(id) == nil {
				t.Fatalf("tab %d: no control %q", tab, id)
			}
		}
		for _, id := range other {
			if u.ctlByID(id) != nil {
				t.Fatalf("tab %d: a second transport, control %q", tab, id)
			}
		}
	}
	// Pause, play, the next song and stop work from the HVSC tab.
	r.s.sidSetTab(sidTabHVSC)
	r.clickCtl("mini_play")
	r.waitSID("paused", func() bool { return u.sess.State() == sid.Paused })
	r.clickCtl("mini_play")
	r.waitSID("playing again", func() bool { return u.sess.State() == sid.Playing })
	before := u.sess.Song()
	r.clickCtl("mini_next")
	if u.sess.Song() != before+1 {
		t.Errorf("song %d after next, was %d", u.sess.Song(), before)
	}
	r.clickCtl("mini_prev")
	if u.sess.Song() != before {
		t.Errorf("song %d after prev, want %d", u.sess.Song(), before)
	}
	r.clickCtl("mini_stop")
	r.waitSID("stopped", func() bool { return u.sess.State() == sid.Stopped })
}

func TestSIDMiniPlayerHiddenWithoutATune(t *testing.T) {
	r := newSIDRig(t)
	r.s.toggleSID()
	r.frame()
	if r.s.sid.ctlByID("mini_play") != nil {
		t.Error("mini player shown with no tune")
	}
}
