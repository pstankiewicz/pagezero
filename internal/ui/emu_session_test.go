package ui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/emu"
	"pagezero/internal/settings"
)

// emuTestROMs is a synthetic ROM set (no real ROM data) whose KERNAL loops at
// $E000 while RAM $0200 is zero and hits a JAM when it is not.
func emuTestROMs(t *testing.T) *c64emu.ROMSet {
	t.Helper()
	k := bytes.Repeat([]byte{0xEA}, c64emu.KernalSize)
	put := func(addr uint16, code ...byte) { copy(k[addr-0xE000:], code) }
	put(0xE000, 0xAD, 0x00, 0x02, 0xF0, 0xFB, 0x02) // LDA $0200; BEQ $E000; JAM
	put(0xE100, 0x40)                               // RTI
	put(0xFFFA, 0x00, 0xE1, 0x00, 0xE0, 0x00, 0xE1)
	set, err := c64emu.NewROMSet(k, bytes.Repeat([]byte{0xBA}, c64emu.BasicSize), bytes.Repeat([]byte{0x00}, c64emu.ChargenSize))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// emuTestOut is a sound output whose Start fails (no audio device) or not.
type emuTestOut struct {
	mu       sync.Mutex
	n        int
	startErr error
}

func (o *emuTestOut) Write(b []int16) int { o.mu.Lock(); o.n += len(b); o.mu.Unlock(); return len(b) }
func (o *emuTestOut) Buffered() int       { o.mu.Lock(); defer o.mu.Unlock(); return o.n }
func (o *emuTestOut) Clear()              {}
func (o *emuTestOut) Start() error        { return o.startErr }
func (o *emuTestOut) Stop()               {}
func (o *emuTestOut) Close()              {}

// emuTestHooks makes the panel use the synthetic ROMs and a fake output; gate
// (when not nil) holds the ROM read until it is closed.
func emuTestHooks(t *testing.T, gate chan struct{}, out emu.Output) {
	t.Helper()
	roms := emuTestROMs(t)
	oldLoad, oldOut := emuLoadROMs, emuNewOutput
	emuLoadROMs = func(settings.Settings) (*c64emu.ROMSet, error) {
		if gate != nil {
			<-gate
		}
		return roms, nil
	}
	emuNewOutput = func() (emu.Output, error) { return out, nil }
	t.Cleanup(func() { emuLoadROMs, emuNewOutput = oldLoad, oldOut })
}

func TestEmuHideAndShowWhileTheSessionStarts(t *testing.T) {
	// Shown, then hidden before the machine arrives: it arrives paused.
	gate := make(chan struct{})
	emuTestHooks(t, gate, &emuTestOut{})
	h := newHarness(t, "", nil)
	u := &h.s.emu
	t.Cleanup(h.s.emuShutdown)
	h.s.emuShow()
	h.s.emuHide()
	close(gate)
	h.waitFor("the machine", func() bool { return u.sess != nil })
	if !u.sess.Paused() {
		t.Fatal("a machine that arrived under a hidden panel runs")
	}

	// Hidden at the start, shown before it arrives: it arrives running.
	gate2 := make(chan struct{})
	emuTestHooks(t, gate2, &emuTestOut{})
	h2 := newHarness(t, "", nil)
	u2 := &h2.s.emu
	t.Cleanup(h2.s.emuShutdown)
	h2.s.emuStart(nil)
	h2.s.emuHide()
	h2.s.emuShow()
	close(gate2)
	h2.waitFor("the machine", func() bool { return u2.sess != nil })
	if u2.sess.Paused() {
		t.Fatal("a machine that arrived under a visible panel is paused")
	}
}

func TestEmuNoSoundDeviceIsReportedAfterTheOpen(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{startErr: errors.New("no device")})
	h := newHarness(t, "", nil)
	u := &h.s.emu
	t.Cleanup(h.s.emuShutdown)
	h.s.emuShow()
	h.waitFor("the sound error", func() bool { return u.noSound })
	if !strings.Contains(u.info, h.s.tr.T("emu_no_sound")) {
		t.Fatalf("info %q", u.info)
	}
}

func TestEmuShowsROMAndDriveNotes(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := newHarness(t, "", nil)
	u := &h.s.emu
	t.Cleanup(h.s.emuShutdown)
	h.s.emuShow()
	h.waitFor("the notes", func() bool { return u.driveChecked })
	// The synthetic KERNAL has none of the known LOAD and SAVE code.
	if !strings.Contains(u.info, "drive 8 is off") || !strings.Contains(u.info, "Not a known ROM image") {
		t.Fatalf("info %q", u.info)
	}
	h.s.setUILanguage("pl", false)
	h.s.emuRefreshInfo()
	if !strings.Contains(u.info, "stacja 8 jest wyłączona") {
		t.Fatalf("info %q", u.info)
	}
}

func TestEmuRunProgramClearsAJam(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := newHarness(t, "", nil)
	u := &h.s.emu
	t.Cleanup(h.s.emuShutdown)
	h.s.emuShow()
	h.waitFor("the machine", func() bool { return u.sess != nil })
	u.sess.Do(func(m *c64emu.Machine) { m.Poke(0x0200, 1) })
	h.waitFor("the JAM", func() bool { return u.sess.Jammed() })
	if h.s.emuStateText() != h.s.tr.T("emu_jammed") {
		t.Fatalf("state %q", h.s.emuStateText())
	}
	dir := t.TempDir()
	prg := filepath.Join(dir, "main.prg")
	if err := os.WriteFile(prg, []byte{0x01, 0x08, 0x00, 0x00}, 0o644); err != nil {
		t.Fatal(err)
	}
	u.sess.Do(func(m *c64emu.Machine) { m.Poke(0x0200, 0) }) // Reset clears RAM anyway
	h.s.emuStartProgram(prg)
	h.waitFor("the machine runs", func() bool { return !u.sess.Jammed() && !u.sess.Paused() })
	if st := h.s.emuStateText(); st == h.s.tr.T("emu_jammed") {
		t.Fatalf("state %q after Run", st)
	}
	// Hide and show: it resumes.
	h.s.emuHide()
	h.s.emuShow()
	if u.sess.Paused() {
		t.Fatal("show did not resume the machine")
	}
}

func TestEmuROMChangeAppliesAtTheNextStart(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := newHarness(t, "", nil)
	u := &h.s.emu
	t.Cleanup(h.s.emuShutdown)
	if got := h.s.emuROMsChanged(); got != h.s.tr.T("settings_saved_emu") {
		t.Fatalf("no machine: %q", got)
	}
	h.s.emuShow()
	h.waitFor("the machine", func() bool { return u.sess != nil })
	first := u.sess
	// Hidden: the machine ends and the next open makes a new one.
	h.s.emuHide()
	if got := h.s.emuROMsChanged(); got != h.s.tr.T("settings_saved_emu") || u.sess != nil {
		t.Fatalf("hidden: %q, machine %v", got, u.sess)
	}
	h.s.emuShow()
	h.waitFor("a new machine", func() bool { return u.sess != nil })
	if u.sess == first {
		t.Fatal("the old machine came back")
	}
	// Visible: it starts again at once and says so.
	if got := h.s.emuROMsChanged(); got != h.s.tr.T("settings_saved_emu_restarted") {
		t.Fatalf("visible: %q", got)
	}
	h.waitFor("the restarted machine", func() bool { return u.sess != nil })
	// A change while the machine is made drops the stale one.
	h.s.emuROMsChanged()
	h.s.emuStart(nil)
	h.s.emuROMsChanged()
	h.waitFor("a current machine", func() bool { return u.sess != nil && !u.starting })
}

func TestEmuProjectChangeTakesTheFolderOut(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := newHarness(t, "", nil)
	u := &h.s.emu
	t.Cleanup(h.s.emuShutdown)
	old := t.TempDir()
	h.s.emuMountFolder(old)
	h.waitFor("the machine", func() bool { return u.sess != nil })
	if !strings.Contains(u.info, filepath.Base(old)) {
		t.Fatalf("info %q does not say what drive 8 serves", u.info)
	}
	h.s.emuProjectChanged(old) // the same project: stays
	if u.mountDir == "" {
		t.Fatal("the folder of the same project was taken out")
	}
	h.s.emuProjectChanged(t.TempDir())
	if u.mountDir != "" || u.mountName != "" || !strings.Contains(h.s.status, filepath.Base(old)) {
		t.Fatalf("mount %q, status %q", u.mountDir, h.s.status)
	}
	got := make(chan bool, 1)
	u.sess.Do(func(m *c64emu.Machine) { got <- m.Drive().Mounted() })
	select {
	case mounted := <-got:
		if mounted {
			t.Fatal("drive 8 still serves the old folder")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the machine did not answer")
	}
}

func TestEmuImageSaveMessages(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := newHarness(t, "", nil)
	u := &h.s.emu
	t.Cleanup(h.s.emuShutdown)
	h.s.emuShow()
	h.waitFor("the machine", func() bool { return u.sess != nil })
	u.mountName = "game.d64"
	write := func(err error) {
		done := make(chan struct{})
		u.sess.Do(func(m *c64emu.Machine) { m.Drive().OnImageWrite("game.d64", err); close(done) })
		<-done
	}
	poll := func(want string) {
		t.Helper()
		h.s.status = ""
		h.s.emuPollNotes()
		if !strings.Contains(h.s.status, want) {
			t.Fatalf("status %q, want %q", h.s.status, want)
		}
	}
	write(nil)
	poll("Saved to game.d64.")
	h.s.status = ""
	h.s.emuPollNotes() // no change: no message
	if h.s.status != "" {
		t.Fatalf("repeated message %q", h.s.status)
	}
	write(fmt.Errorf("%w: denied", c64emu.ErrImageReadOnly))
	poll("read-only")
	write(fmt.Errorf("%w: gone", c64emu.ErrImageGone))
	poll("moved or deleted")
	write(fmt.Errorf("%w: %w", c64emu.ErrImageWrite, &os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}))
	poll("the disk is full")
	if strings.Contains(h.s.status, "c64emu:") {
		t.Fatalf("status %q", h.s.status)
	}
	h.s.setUILanguage("pl", false)
	write(fmt.Errorf("%w: x", c64emu.ErrImageGone))
	poll("przeniesiony lub usunięty")
}
