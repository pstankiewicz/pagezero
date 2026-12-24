package ui

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/c64emu"
	"pagezero/internal/disk"
	"pagezero/internal/emu"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/sid"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The built-in emulator panel (docs/emulator.md): a panel under the editor,
// like the SID panel, that shows the screen of the built-in C64 at an
// integer scale, with a toolbar (run or pause, reset, warp, the joystick
// port, mount a disk image or the project folder). Nothing of it exists
// before it is used: no session, no ROM read, no goroutine, no timer. The
// session's goroutine asks for a frame only while the panel is visible and
// the machine runs; hiding the panel pauses the machine.
//
// The screen takes the keyboard only while it has the focus. Cmd shortcuts
// on macOS stay with the IDE; every other key that maps to the C64 goes to
// it (see emuKeys).

type emuUI struct {
	visible bool
	pane    sidUI // the painter's state: controls, focus, metrics
	tag     struct{}

	sess     *emu.Session
	starting bool
	// ready brings the session made on a goroutine (the ROMs are read
	// there) back to the UI goroutine.
	ready chan emuReady
	// then runs once the session exists (an autostart, a mount).
	then []func(*emu.Session)
	// reads brings a program or disk image file read on a goroutine back
	// to the UI goroutine (emuReadFile); readSeq is the newest request,
	// an older one that ends later is dropped.
	reads   chan func()
	readSeq uint64

	img   *image.RGBA
	seq   uint64
	shown atomic.Bool // the panel is visible: the session asks for frames

	joyPort int // 0 off, 1 or 2: the cursor keys and Space are the joystick
	joy     byte
	held    map[key.Name][]emuPos // host keys down and the matrix keys they hold
	count   [8][8]int8            // how many host keys hold each matrix key
	note    string
	// symTest forces the symbolic keyboard mapping in tests.
	symTest bool

	// The run target: a build for the built-in emulator is waited for.
	runPending bool
	runSeq     uint64
	// A debug run on the built-in machine (emu_debug.go): VICE takes what
	// the machine cannot debug (dbgFallback), and the info line is set once
	// it runs (dbgPending).
	dbgFallback bool
	dbgPending  bool

	// gen counts the changes of the ROM settings: a machine made for an older
	// count is dropped when it arrives.
	gen int
	// What the panel says under the screen (see emuRefreshInfo).
	noSound      bool
	romNotes     []emuROMNote // the ROMs that are not known images
	driveOff     atomic.Int32 // set on the machine's goroutine: 1 drive on, 2 off
	driveChecked bool
	driveNote    bool   // the KERNAL's LOAD and SAVE are not known: drive 8 is off
	mountName    string // what drive 8 serves, for the info line
	mountDir     string // the folder when drive 8 serves a folder
	imgSaves     uint64 // Session.ImageSaves as last shown
	imgErr       error  // Session.ImageError as last shown
	info         string
}

type emuReady struct {
	sess  *emu.Session
	err   error
	gen   int
	notes []emuROMNote
}

// emuROMNote is a ROM image that is not a known one.
type emuROMNote struct {
	kind string
	crc  uint32
}

// emuPos is a key of the C64 matrix: the row (CIA 1 port A bit) and the
// column (port B bit).
type emuPos struct{ row, col int8 }

var (
	emuShift   = emuPos{1, 7}
	emuCRSRLR  = emuPos{0, 2}
	emuCRSRUD  = emuPos{0, 7}
	emuRestore = key.NamePageUp
)

// emuGOOS is the OS the key mapping is built for; tests swap it.
var emuGOOS = runtime.GOOS

// emuCommodoreFor is the host key that is the C64's C= key: Ctrl on a Mac
// (the IDE's keys use Cmd there), Alt on Windows and Linux (Ctrl is the IDE's
// shortcut key there: Ctrl+S, Ctrl+F). Gio does not tell the left Alt from
// the right one. The C64's CTRL is Tab on every OS.
func emuCommodoreFor(goos string) key.Name {
	if goos == "darwin" {
		return key.NameCtrl
	}
	return key.NameAlt
}

// emuKeyModsFor are the modifiers a C64 key may come with: Shift and the C=
// key (see emuCommodoreFor). Cmd never goes to the C64, and on Windows and
// Linux neither does Ctrl, so the IDE keeps them.
func emuKeyModsFor(goos string) key.Modifiers {
	if goos == "darwin" {
		return key.ModShift | key.ModCtrl
	}
	return key.ModShift | key.ModAlt
}

var (
	emuCommodore = emuCommodoreFor(emuGOOS)
	emuKeyMods   = emuKeyModsFor(emuGOOS)
)

// emuAltGr says a key event is AltGr, which Windows reports as Ctrl+Alt (the
// right Alt key of the Polish and German layouts types characters with it).
// On Windows and Linux Alt is C=, so the mapping must not take AltGr for C=:
// the event is dropped and the character it types comes as text (symbolic
// mode). A Mac has Ctrl as C= and Option types characters with no Alt/Ctrl
// pair, so nothing there is AltGr. The price: a Ctrl+Alt chord never reaches
// the C64 on Windows and Linux.
func emuAltGr(m key.Modifiers) bool {
	return emuGOOS != "darwin" && m.Contain(key.ModCtrl|key.ModAlt)
}

// emuKeyMap is the positional mapping of the host keys to the C64's: the
// keys are where they are on a US keyboard. Tab is CTRL, C= is emuCommodore, Esc is
// RUN/STOP, Home is CLR/HOME, End is £, Delete is the up arrow, Page Up is
// RESTORE (not in the matrix), ` is the left arrow. Left and Up are SHIFT
// with the cursor keys, F2, F4, F6 and F8 SHIFT with F1, F3, F5 and F7.
var emuKeyMap = buildEmuKeyMap(emuGOOS)

func buildEmuKeyMap(goos string) map[key.Name][]emuPos {
	m := map[key.Name][]emuPos{}
	put := func(n key.Name, ps ...emuPos) { m[n] = ps }
	rows := [8]string{
		"\x00\r\x00\x00\x00\x00\x00\x00", // DEL RETURN CRSR F7 F1 F3 F5 CRSR
		"3WA4ZSE\x00",
		"5RD6CFTX",
		"7YG8BHUV",
		"9IJ0MKON",
		"=PL-.;[,",              // host = is C64 +, - is -, ; is :, [ is @
		"\x00]'\x00\x00\\\x00/", // ] is *, ' is ;, \ is =
		"1`\x002 \x00Q\x00",
	}
	for r, row := range rows {
		for c := 0; c < 8; c++ {
			ch := row[c]
			if ch == 0 || ch == '\r' {
				continue
			}
			name := key.Name(string(rune(ch)))
			if ch == ' ' {
				name = key.NameSpace
			}
			put(name, emuPos{int8(r), int8(c)})
		}
	}
	// Positional: the key right of 0 is +, the next one is -.
	put("-", emuPos{5, 0})
	put("=", emuPos{5, 3})
	put(key.NameReturn, emuPos{0, 1})
	put(key.NameEnter, emuPos{0, 1})
	put(key.NameDeleteBackward, emuPos{0, 0})
	put(key.NameRightArrow, emuCRSRLR)
	put(key.NameDownArrow, emuCRSRUD)
	put(key.NameLeftArrow, emuShift, emuCRSRLR)
	put(key.NameUpArrow, emuShift, emuCRSRUD)
	put(key.NameF1, emuPos{0, 4})
	put(key.NameF2, emuShift, emuPos{0, 4})
	put(key.NameF3, emuPos{0, 5})
	put(key.NameF4, emuShift, emuPos{0, 5})
	put(key.NameF5, emuPos{0, 6})
	put(key.NameF6, emuShift, emuPos{0, 6})
	put(key.NameF7, emuPos{0, 3})
	put(key.NameF8, emuShift, emuPos{0, 3})
	put(key.NameShift, emuShift)
	put(key.NameTab, emuPos{7, 2})           // CTRL
	put(emuCommodoreFor(goos), emuPos{7, 5}) // C=
	put(key.NameEscape, emuPos{7, 7})        // RUN/STOP
	put(key.NameHome, emuPos{6, 3})          // CLR/HOME
	put(key.NameEnd, emuPos{6, 0})           // £
	put(key.NameDeleteForward, emuPos{6, 6}) // up arrow
	return m
}

// emuJoyKeys are the joystick directions on the cursor keys, fire on Space.
var emuJoyKeys = map[key.Name]byte{
	key.NameUpArrow: c64emu.JoyUp, key.NameDownArrow: c64emu.JoyDown,
	key.NameLeftArrow: c64emu.JoyLeft, key.NameRightArrow: c64emu.JoyRight,
	key.NameSpace: c64emu.JoyFire,
}

// ---- commands ----

func (s *state) registerEmuCommands() {
	d := &s.disp
	d.On(ide.CmdEmuToggle, s.emuToggle)
	d.On(ide.CmdRunBuiltin, s.emuRunBuiltin)
	d.On(ide.CmdDebugBuiltin, func() { s.emuDebugBuiltin(false) })
	d.On(ide.CmdEmuPause, s.emuPauseToggle)
	d.On(ide.CmdEmuReset, s.emuReset)
	d.On(ide.CmdEmuWarp, s.emuWarpToggle)
	d.On(ide.CmdEmuJoyPort, s.emuJoyCycle)
	d.On(ide.CmdEmuMountDisk, s.emuMountDisk)
	d.On(ide.CmdEmuMountFolder, s.emuMountProject)
}

// emuCmdState is cmdState for the emulator's commands.
func (s *state) emuCmdState(c ide.Command) (on bool, why string, ok bool) {
	u := &s.emu
	switch c {
	case ide.CmdEmuToggle, ide.CmdEmuJoyPort, ide.CmdEmuMountDisk:
		return true, "", true
	case ide.CmdEmuPause, ide.CmdEmuReset, ide.CmdEmuWarp:
		return u.sess != nil, whyGeneric, true
	case ide.CmdEmuMountFolder:
		return s.wsLoaded && s.ws.Project != nil, whyProject, true
	case ide.CmdRunBuiltin:
		if s.builtinDebugging() {
			return false, whyGeneric, true
		}
		return s.wsLoaded && s.ws.Project != nil, whyProject, true
	case ide.CmdDebugBuiltin:
		return s.wsLoaded && s.ws.Project != nil && !s.dbgStatus.Active, whyProject, true
	}
	return false, "", false
}

// emuReason is the specific text of a refused emulator command.
func (s *state) emuReason(c ide.Command) string {
	switch c {
	case ide.CmdEmuPause, ide.CmdEmuReset, ide.CmdEmuWarp:
		if s.emu.sess == nil {
			return s.tr.T("why_emu_not_started")
		}
	case ide.CmdDebugBuiltin:
		if s.dbgStatus.Active {
			return s.tr.T("why_debug_busy")
		}
	case ide.CmdRunBuiltin:
		if s.builtinDebugging() {
			return s.tr.T("why_emu_debugging")
		}
	}
	return ""
}

func (s *state) emuToggle() {
	if s.emu.visible {
		s.emuHide()
		return
	}
	s.emuShow()
}

// emuShow shows the panel, gives it the keyboard and starts the machine
// (making it the first time).
func (s *state) emuShow() {
	u := &s.emu
	u.visible = true
	u.pane.focusReq = true
	s.focus = false
	u.shown.Store(true)
	if u.sess == nil {
		s.emuStart(nil)
	} else if !u.sess.Jammed() {
		u.sess.SetPaused(false)
	}
	s.touch()
}

// emuHide hides the panel and pauses the machine.
func (s *state) emuHide() {
	u := &s.emu
	u.visible = false
	u.shown.Store(false)
	u.pane.focusReq = false
	s.focus = true
	if u.sess != nil {
		s.emuReleaseAll()
		if !s.builtinDebugging() {
			// Under the debugger the machine runs on: the debugger, not
			// the panel, says when it stops.
			u.sess.SetPaused(true)
		}
	}
	s.touch()
}

// emuStart makes the session in the background (the ROMs are read from
// disk) and runs then once it is there.
func (s *state) emuStart(then func(*emu.Session)) {
	u := &s.emu
	if then != nil {
		u.then = append(u.then, then)
	}
	if u.sess != nil {
		s.emuRunThen()
		return
	}
	if u.starting {
		return
	}
	u.starting = true
	u.note = s.tr.T("emu_starting")
	if u.ready == nil {
		u.ready = make(chan emuReady, 1)
	}
	set := s.userSettings()
	wake := s.wake
	shown := &u.shown
	sound := set.Emulator.Sound
	model := sid.MOS6581
	if set.Emulator.SID8580() {
		model = sid.CSG8580
	}
	newOut := emuNewOutput
	std := emuStandard(set.Emulator.NTSC())
	ch := u.ready
	gen := u.gen
	go func() {
		r := emuReady{gen: gen}
		defer func() {
			if p := recover(); p != nil {
				r = emuReady{err: errors.New("the emulator failed to start")}
			}
			ch <- r
			wake()
		}()
		roms, err := emuLoadROMs(set)
		if err != nil {
			r.err = err
			return
		}
		r.notes = emuROMNotes(roms)
		cfg := emu.Config{ROMs: roms, Sound: sound, SIDModel: model, Standard: std, NewOutput: newOut, OnFrame: func() {
			if shown.Load() {
				wake()
			}
		}}
		r.sess, r.err = emu.NewSession(cfg, !shown.Load())
	}()
}

// emuNewOutput replaces the sound output; tests set it (nil: the device).
var emuNewOutput func() (emu.Output, error)

// emuLoadROMs reads the ROMs; tests replace it.
var emuLoadROMs = emu.LoadROMs

// emuROMNotes lists the ROMs that are not known images. A known image needs
// no word. It runs off the UI goroutine, so it makes no text.
func emuROMNotes(roms *c64emu.ROMSet) []emuROMNote {
	var out []emuROMNote
	for _, in := range roms.Info {
		if in.Known == "" {
			out = append(out, emuROMNote{kind: in.Kind.String(), crc: in.CRC})
		}
	}
	return out
}

// emuRunThen runs the queued actions on the session.
func (s *state) emuRunThen() {
	u := &s.emu
	for _, f := range u.then {
		f(u.sess)
	}
	u.then = nil
}

// emuFrame runs at the start of every frame: it takes in a session made in
// the background and follows a build for the built-in run target.
func (s *state) emuFrame() {
	u := &s.emu
	for done := false; !done && u.reads != nil; {
		select {
		case f := <-u.reads:
			f()
		default:
			done = true
		}
	}
	if u.ready != nil {
		select {
		case r := <-u.ready:
			u.starting = false
			switch {
			case r.gen != u.gen:
				// The ROM settings changed while the machine was made.
				if r.sess != nil {
					r.sess.Close()
				}
				if u.visible || len(u.then) > 0 {
					s.emuStart(nil)
				}
			case r.err != nil:
				u.note = s.emuStartErrText(r.err)
				u.then = nil
				s.status = u.note
				s.notify(notice{kind: toastError, key: "emu-roms", text: u.note, acts: []toastAct{
					{label: s.tr.T("emu_open_settings"), primary: true, act: func() { s.openSettingsAt(setKernalROM) }},
				}})
			default:
				u.sess, u.note = r.sess, ""
				s.emuFollowVideo(r.sess)
				u.romNotes = r.notes
				// The pause state was chosen when the machine was made; the
				// panel may have been shown or hidden since.
				r.sess.SetPaused(!u.visible)
				r.sess.Do(func(m *c64emu.Machine) {
					if m.DriveTrapsOn() {
						u.driveOff.Store(1)
					} else {
						u.driveOff.Store(2)
					}
				})
				s.emuRunThen()
			}
			s.emuRefreshInfo()
			s.touch()
		default:
		}
	}
	s.emuPollNotes()
	if u.runPending {
		s.emuRunPoll()
	}
	s.emuDebugFrame()
}

// emuPollNotes takes in what the machine's goroutine found out after it
// started: whether the sound output opened (the device is opened with the
// first sound frames, not with the session) and whether the KERNAL's LOAD
// and SAVE are the usual ones.
func (s *state) emuPollNotes() {
	u := &s.emu
	if u.sess == nil {
		return
	}
	changed := false
	if !u.noSound && u.sess.SoundErr() != nil {
		u.noSound, changed = true, true
	}
	s.emuPollImage()
	if !u.driveChecked {
		if v := u.driveOff.Load(); v != 0 {
			u.driveChecked = true
			if v == 2 {
				u.driveNote = true
			}
			changed = true
		}
	}
	if changed {
		s.emuRefreshInfo()
		s.touch()
	}
}

// emuPollImage says when a SAVE reached the mounted disk image file (once per
// change) or could not be written. BASIC has already printed its error then
// and the image is as it was.
func (s *state) emuPollImage() {
	u := &s.emu
	if n := u.sess.ImageSaves(); n != u.imgSaves {
		u.imgSaves = n
		if n > 0 {
			s.status = s.tr.TF("emu_image_saved", map[string]any{"Name": u.mountName})
			s.touch()
		}
	}
	err := u.sess.ImageError()
	if err == u.imgErr {
		return
	}
	u.imgErr = err
	if err == nil {
		return
	}
	args := map[string]any{"Name": u.mountName}
	switch {
	case errors.Is(err, emu.ErrImageReadOnly):
		s.status = s.tr.TF("emu_image_read_only", args)
	case errors.Is(err, emu.ErrImageGone):
		s.status = s.tr.TF("emu_image_gone", args)
	default:
		args["Detail"] = s.osErrText(err)
		s.status = s.tr.TF("emu_image_write_failed", args)
	}
	s.notify(notice{kind: toastError, key: "emu_image", text: s.status})
	s.touch()
}

// emuRefreshInfo rebuilds the line under the screen: what the user should
// know about this machine (no sound, a KERNAL the virtual drive does not
// know, ROM images that are not known ones, what drive 8 serves).
func (s *state) emuRefreshInfo() {
	u := &s.emu
	var parts []string
	if u.noSound {
		parts = append(parts, s.tr.T("emu_no_sound"))
	}
	if u.driveNote {
		parts = append(parts, s.tr.T("emu_note_drive_off"))
	}
	if len(u.romNotes) > 0 {
		// One short line; the checksums are in the tooltip of the Settings button.
		kinds := make([]string, len(u.romNotes))
		for i, n := range u.romNotes {
			kinds[i] = n.kind
		}
		parts = append(parts, s.tr.TF("emu_note_rom_unknown", map[string]any{"Kinds": strings.Join(kinds, ", ")}))
	}
	if u.mountName != "" && u.sess != nil {
		parts = append(parts, s.tr.TF("emu_drive_serves", map[string]any{"Name": u.mountName}))
	}
	u.info = strings.Join(parts, "  ·  ")
}

// emuStartErrText says why the machine could not start and how to fix it.
func (s *state) emuStartErrText(err error) string {
	var re *emu.ROMError
	if errors.As(err, &re) {
		if re.Problem == emu.ROMsBadFile && re.Path != "" {
			if re.Size > 0 {
				return s.tr.TF("emu_err_rom_size", map[string]any{"Name": filepath.Base(re.Path), "Size": re.Size})
			}
			return s.tr.TF("emu_err_rom_file", map[string]any{"Name": filepath.Base(re.Path), "Detail": s.osErrText(re.Err)})
		}
		return s.tr.T("emu_err_no_roms")
	}
	return s.tr.TF("emu_err_start", map[string]any{"Detail": s.osErrText(err)})
}

// emuShutdown ends the machine at exit: no goroutine or sound is left.
func (s *state) emuShutdown() {
	u := &s.emu
	if u.sess != nil {
		u.sess.Close()
		u.sess = nil
	}
}

func (s *state) emuPauseToggle() {
	u := &s.emu
	if u.sess == nil {
		return
	}
	if s.builtinDebugging() {
		// The debugger holds the machine or lets it run: the panel's
		// Run and Pause are its Continue and Pause, so both agree.
		if u.sess.Held() {
			s.disp.Do(ide.CmdContinue)
		} else {
			s.disp.Do(ide.CmdPause)
		}
		s.touch()
		return
	}
	p := !u.sess.Paused()
	if !p && !u.visible {
		s.emuShow()
		return
	}
	u.sess.SetPaused(p)
	s.touch()
}

func (s *state) emuReset() {
	if u := &s.emu; u.sess != nil {
		u.sess.Reset()
		if u.visible {
			u.sess.SetPaused(false)
		}
		s.status = s.tr.T("emu_reset_done")
	}
}

func (s *state) emuWarpToggle() {
	if u := &s.emu; u.sess != nil {
		u.sess.SetWarp(!u.sess.Warp())
		s.touch()
	}
}

// emuJoyCycle moves the joystick on the keys: off, port 2, port 1.
func (s *state) emuJoyCycle() {
	u := &s.emu
	switch u.joyPort {
	case 0:
		u.joyPort = 2
	case 2:
		u.joyPort = 1
	default:
		u.joyPort = 0
	}
	s.emuReleaseAll()
	s.status = s.emuJoyText()
	s.touch()
}

func (s *state) emuJoyText() string {
	switch s.emu.joyPort {
	case 1:
		return s.tr.T("emu_joy_port1")
	case 2:
		return s.tr.T("emu_joy_port2")
	}
	return s.tr.T("emu_joy_off")
}

// emuMountDisk asks for a D64, D71 or D81 and mounts it as drive 8.
func (s *state) emuMountDisk() {
	s.ask1(s.dlg.chooseFile, func(p string) { s.emuMountImageFile(p) })
}

// emuMaxImage bounds a disk image read from disk (a D81 is 819200 bytes
// with its error table).
const emuMaxImage = 1 << 20

// emuFileData is a program or disk image file read off the UI goroutine.
type emuFileData struct {
	img, name, prg []byte
	err            error
}

// emuReadFile reads a file on a goroutine (a slow share or a sleeping disk
// must not stall the window, UX 3.2) and runs done with it on the UI
// goroutine; the status line says what is being read meanwhile. A newer
// request makes an older one that is still reading void.
func (s *state) emuReadFile(path string, read func() emuFileData, done func(emuFileData)) {
	u := &s.emu
	if u.reads == nil {
		u.reads = make(chan func(), 4)
	}
	u.readSeq++
	seq, ch, wake := u.readSeq, u.reads, s.wake
	s.status = s.tr.TF("emu_reading", map[string]any{"Name": filepath.Base(path)})
	go func() {
		var r emuFileData
		func() {
			defer func() {
				if p := recover(); p != nil {
					r = emuFileData{err: errors.New("the file could not be read")}
				}
			}()
			r = read()
		}()
		ch <- func() {
			if seq == s.emu.readSeq {
				done(r)
			}
		}
		wake()
	}()
}

// emuReadImage reads and checks a disk image file (off the UI goroutine).
func emuReadImage(p string) emuFileData {
	data, err := fsutil.ReadCapped(p, emuMaxImage)
	if err == nil {
		_, err = disk.Open(data)
	}
	return emuFileData{img: data, err: err}
}

func (s *state) emuMountImageFile(p string) {
	s.emuReadFile(p, func() emuFileData { return emuReadImage(p) }, func(r emuFileData) {
		s.emuMountImageData(p, r)
	})
}

// emuMountImageData mounts a disk image read by emuReadImage.
func (s *state) emuMountImageData(p string, r emuFileData) {
	if r.err != nil {
		s.status = s.tr.TF("emu_mount_failed", map[string]any{"Name": filepath.Base(p), "Detail": s.osErrText(r.err)})
		return
	}
	data := r.img
	name := filepath.Base(p)
	s.emuStart(func(sess *emu.Session) {
		sess.Do(func(m *c64emu.Machine) { _ = m.Drive().MountImageFile(p, data) })
	})
	s.emuMounted(name, "")
	s.status = s.tr.TF("emu_mounted", map[string]any{"Name": name})
	if !s.emu.visible {
		s.emuShow()
	}
}

// emuMounted records what drive 8 serves (a folder has dir set), for the info
// line and for the switch of the project.
func (s *state) emuMounted(name, dir string) {
	u := &s.emu
	u.mountName, u.mountDir = name, dir
	s.emuRefreshInfo()
}

// emuProjectChanged runs when another project is opened: a folder of the old
// project is taken out of drive 8, so a running program cannot read or SAVE
// into a closed project. A disk image the user chose stays.
func (s *state) emuProjectChanged(root string) {
	u := &s.emu
	if u.mountDir == "" {
		return
	}
	if root != "" {
		if rel, err := filepath.Rel(root, u.mountDir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return // the folder belongs to the new project
		}
	}
	name := u.mountName
	u.mountName, u.mountDir = "", ""
	if u.sess != nil {
		u.sess.Do(func(m *c64emu.Machine) { m.Drive().Unmount() })
		s.status = s.tr.TF("emu_unmounted_project", map[string]any{"Name": name})
	} else if u.starting {
		u.then = append(u.then, func(sess *emu.Session) {
			sess.Do(func(m *c64emu.Machine) { m.Drive().Unmount() })
		})
	}
	s.emuRefreshInfo()
}

// emuMountProject mounts the project folder as drive 8.
func (s *state) emuMountProject() {
	if !s.wsLoaded || s.ws.Project == nil {
		return
	}
	s.emuMountFolder(s.ws.Project.Root)
}

func (s *state) emuMountFolder(dir string) {
	name := filepath.Base(dir)
	s.emuStart(func(sess *emu.Session) {
		sess.Do(func(m *c64emu.Machine) { _ = m.Drive().MountFolder(dir) })
	})
	s.emuMounted(name, dir)
	s.status = s.tr.TF("emu_mounted", map[string]any{"Name": name})
	if !s.emu.visible {
		s.emuShow()
	}
}

// ---- the run target ----

// runOrBuiltin is Run: in VICE, or in the built-in emulator when the
// settings choose it for a C64 project.
func (s *state) runOrBuiltin() {
	if s.userSettings().Emulator.RunBuiltin() && s.wsLoaded && s.ws.Project != nil && s.machineProfile().IsC64() {
		s.emuRunBuiltin()
		return
	}
	s.startJob(jobRun)
}

// emuRunBuiltin builds the project like Run does and starts the program in
// the built-in emulator: the output folder is drive 8 and the program is
// started with RUN or SYS.
func (s *state) emuRunBuiltin() {
	u := &s.emu
	if s.recordingBlocks() {
		return
	}
	if s.wsLoaded && s.ws.Project != nil && !s.machineProfile().IsC64() {
		s.status = s.tr.T("emu_c64_only")
		return
	}
	if s.builtinDebugging() {
		// A reset and an autostart under the held debugger would never
		// run; the debug session owns the machine.
		s.status = s.tr.T("emu_run_debugging")
		return
	}
	u.runSeq = s.ctl.Status().Seq
	u.runPending = true
	s.startJob(jobBuild)
	if !s.ctl.Status().Busy {
		u.runPending = false // the build did not start (the status says why)
	}
}

// emuRunPoll waits for the build of emuRunBuiltin to end.
func (s *state) emuRunPoll() {
	u := &s.emu
	st := s.ctl.Status()
	if st.Seq == u.runSeq || st.Busy {
		return
	}
	u.runPending = false
	if st.Kind != ide.KindBuilt || st.Result == nil || !st.Result.OK {
		return // the build failed: its problems are shown
	}
	s.emuStartProgram(st.Result.Output)
}

// emuStartProgram starts a built file in the built-in emulator.
func (s *state) emuStartProgram(path string) {
	if s.builtinDebugging() {
		s.status = s.tr.T("emu_run_debugging")
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".prg":
	case ".d64", ".d71", ".d81":
		s.emuStartDisk(path)
		return
	default:
		s.status = s.tr.TF("emu_not_supported", map[string]any{"Name": filepath.Base(path)})
		return
	}
	s.emuReadFile(path, func() emuFileData {
		prg, err := fsutil.ReadCapped(path, 0x10002)
		return emuFileData{prg: prg, err: err}
	}, func(r emuFileData) { s.emuRunPRG(path, r) })
}

// emuRunPRG starts a PRG read by emuStartProgram.
func (s *state) emuRunPRG(path string, r emuFileData) {
	if s.builtinDebugging() {
		s.status = s.tr.T("emu_run_debugging")
		return
	}
	prg, err := r.prg, r.err
	if err != nil {
		s.status = s.tr.TF("emu_mount_failed", map[string]any{"Name": filepath.Base(path), "Detail": s.osErrText(err)})
		return
	}
	dir := filepath.Dir(path)
	name := filepath.Base(path)
	cbm, _ := disk.FromHostName(name)
	s.emuStart(func(sess *emu.Session) {
		sess.SetWarp(false)
		// Session.Reset also clears a JAM, so the panel does not go on
		// saying the CPU stopped.
		sess.Reset()
		sess.Do(func(m *c64emu.Machine) {
			_ = m.Drive().MountFolder(dir)
			_ = m.AutostartNamed(cbm, prg, c64emu.StartAuto, 0)
		})
		sess.SetPaused(false)
	})
	s.emuMounted(name, dir)
	s.status = s.tr.TF("emu_running", map[string]any{"Name": name})
	if !s.emu.visible {
		s.emuShow()
	}
}

// emuSetSID switches the SID of the running machine to the model of the
// setting ("6581" or "8580"); a machine that is not there yet reads the
// setting when it starts.
func (s *state) emuSetSID(v string) {
	if s.emu.sess == nil {
		return
	}
	m := sid.MOS6581
	if v == settings.SID8580 {
		m = sid.CSG8580
	}
	s.emu.sess.SetSIDModel(m)
}

// emuStartDisk mounts a built disk image as drive 8 and starts its first PRG
// like LOAD"name",8,1 and RUN or SYS do. An image without a PRG is only
// mounted.
func (s *state) emuStartDisk(path string) {
	s.emuReadFile(path, func() emuFileData {
		img, cbm, prg, err := disk.ReadFirstProgram(path)
		if errors.Is(err, disk.ErrNoProgram) {
			r := emuReadImage(path)
			if r.err == nil {
				r.err = disk.ErrNoProgram // mounted only
			}
			return r
		}
		return emuFileData{img: img, name: cbm, prg: prg, err: err}
	}, func(r emuFileData) { s.emuRunDisk(path, r) })
}

// emuRunDisk mounts and starts a disk image read by emuStartDisk.
func (s *state) emuRunDisk(path string, r emuFileData) {
	if s.builtinDebugging() {
		s.status = s.tr.T("emu_run_debugging")
		return
	}
	name := filepath.Base(path)
	img, cbm, prg, err := r.img, r.name, r.prg, r.err
	if errors.Is(err, disk.ErrNoProgram) && img != nil {
		s.emuMountImageData(path, emuFileData{img: img})
		s.status = s.tr.TF("emu_disk_built", map[string]any{"Name": name})
		return
	}
	if err != nil {
		s.status = s.tr.TF("emu_mount_failed", map[string]any{"Name": name, "Detail": s.osErrText(err)})
		return
	}
	s.emuStart(func(sess *emu.Session) {
		sess.SetWarp(false)
		sess.Reset()
		sess.Do(func(m *c64emu.Machine) {
			_ = m.Drive().MountImageFile(path, img)
			_ = m.AutostartNamed(cbm, prg, c64emu.StartAuto, 0)
		})
		sess.SetPaused(false)
	})
	s.emuMounted(name, "")
	s.status = s.tr.TF("emu_running", map[string]any{"Name": name})
	if !s.emu.visible {
		s.emuShow()
	}
}

// ---- ROM settings ----

func emuROMKey(kind int) string {
	switch kind {
	case setKernalROM:
		return "kernal_rom"
	case setBasicROM:
		return "basic_rom"
	}
	return "char_rom"
}

func emuROMPatch(kind int, v string) func(*settings.Settings) {
	return func(x *settings.Settings) {
		switch kind {
		case setKernalROM:
			x.Emulator.KernalROM = v
		case setBasicROM:
			x.Emulator.BasicROM = v
		default:
			x.Emulator.CharROM = v
		}
	}
}

// emuROMPick asks for a ROM image file and writes it in the settings.
func (s *state) emuROMPick(kind int) {
	if s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.ask1(s.dlg.chooseFile, func(p string) {
		if s.settingsWrite(emuROMPatch(kind, p), func() error { return settings.SetEmulatorROM(path, emuROMKey(kind), p) }) {
			s.setd.note = s.emuROMsChanged()
		}
	})
}

// emuROMClear goes back to the ROM of the VICE installation.
func (s *state) emuROMClear(kind int) {
	if s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	if s.settingsWrite(emuROMPatch(kind, ""), func() error { return settings.SetEmulatorROM(path, emuROMKey(kind), "") }) {
		s.setd.note = s.emuROMsChanged()
	}
}

// emuROMsChanged ends the running machine, if there is one, so the next start
// reads the ROMs again (a machine keeps the images it was made with). With the
// panel open the machine starts again at once. It returns the note for the
// settings dialog, which says what happened.
func (s *state) emuROMsChanged() string {
	u := &s.emu
	u.gen++
	if u.sess != nil {
		s.emuReleaseAll()
		u.sess.Close()
		u.sess = nil
		u.noSound, u.romNotes, u.driveNote, u.driveChecked = false, nil, false, false
		u.driveOff.Store(0)
		u.mountName, u.mountDir = "", ""
		u.imgSaves, u.imgErr = 0, nil
		s.emuRefreshInfo()
		if u.visible {
			s.emuStart(nil)
			return s.tr.T("settings_saved_emu_restarted")
		}
	} else if u.starting && u.visible {
		return s.tr.T("settings_saved_emu_restarted")
	}
	return s.tr.T("settings_saved_emu")
}

func (s *state) emuROMValue(p string) string {
	if p == "" {
		return s.tr.T("settings_rom_from_vice")
	}
	return filepath.Base(p)
}

// ---- keyboard ----

// emuReleaseAll lets go of every key and the joystick.
func (s *state) emuReleaseAll() {
	u := &s.emu
	u.held = nil
	u.count = [8][8]int8{}
	u.joy = 0
	if u.sess != nil {
		u.sess.ReleaseKeys()
	}
}

// emuKey handles a key of the focused screen; it reports whether the key
// was the C64's.
func (s *state) emuKey(e key.Event) bool {
	u := &s.emu
	if u.held == nil {
		u.held = map[key.Name][]emuPos{}
	}
	if u.joyPort != 0 {
		if bit, ok := emuJoyKeys[e.Name]; ok {
			if e.State == key.Press {
				u.joy |= bit
			} else {
				u.joy &^= bit
			}
			if u.sess != nil {
				u.sess.Joystick(u.joyPort, u.joy)
			}
			return true
		}
	}
	if e.Name == emuLeave {
		// F12 gives the keyboard back to the editor; the C64 has no F12, so
		// it never reaches the matrix.
		if e.State == key.Press {
			s.emuLeaveFocus()
		}
		return true
	}
	if e.Name == emuRestore {
		if e.State == key.Press && u.sess != nil {
			u.sess.Restore()
		}
		return true
	}
	ps, ok := emuKeyMap[e.Name]
	if !ok {
		return false
	}
	if emuAltGr(e.Modifiers) && e.State == key.Press {
		return true // AltGr is no C= (see emuAltGr); its text is typed
	}
	if s.emuSymbolic() {
		if emuTextKey(e.Name) {
			// The character comes as text (emuText); only C= with a key is
			// positional, as the text of a chord with C= is not a character.
			if e.State == key.Press && e.Modifiers&emuKeyMods&^key.ModShift != 0 {
				if _, down := u.held[e.Name]; !down {
					u.held[e.Name] = ps
					s.emuHold(ps)
				}
			} else if e.State == key.Release {
				s.emuLetGo(e.Name)
			}
			return true
		}
		if e.Name == key.NameShift {
			return true // the typed character says if the C64 gets SHIFT
		}
		if e.State == key.Press && e.Modifiers.Contain(key.ModShift) && !slices.Contains(ps, emuShift) {
			ps = append([]emuPos{emuShift}, ps...)
		}
	}
	if e.State == key.Press {
		if _, down := u.held[e.Name]; down {
			return true // the system repeats a held key
		}
		u.held[e.Name] = ps
		s.emuHold(ps)
		return true
	}
	s.emuLetGo(e.Name)
	return true
}

// emuHold presses the matrix keys of a host key.
func (s *state) emuHold(ps []emuPos) {
	u := &s.emu
	for _, p := range ps {
		u.count[p.row][p.col]++
		if u.count[p.row][p.col] == 1 && u.sess != nil {
			u.sess.Key(int(p.row), int(p.col), true)
		}
	}
}

// emuLetGo releases the matrix keys a host key held.
func (s *state) emuLetGo(n key.Name) {
	u := &s.emu
	ps, down := u.held[n]
	if !down {
		return
	}
	delete(u.held, n)
	for _, p := range ps {
		if u.count[p.row][p.col] > 0 {
			u.count[p.row][p.col]--
			if u.count[p.row][p.col] == 0 && u.sess != nil {
				u.sess.Key(int(p.row), int(p.col), false)
			}
		}
	}
}

// emuSymbolic says the keyboard mapping is the symbolic one.
func (s *state) emuSymbolic() bool {
	return s.emu.symTest || s.userSettings().Emulator.SymbolicKeys()
}

// emuTextKey says a host key name is a character key (a letter, a digit or a
// sign), the keys the symbolic mapping takes from the typed text. Space is
// held like a key, as it is the joystick's fire button too.
func emuTextKey(n key.Name) bool {
	r, size := utf8.DecodeRuneInString(string(n))
	return size == len(n) && r != utf8.RuneError && r > ' ' && r < 0x7F
}

// emuText is text typed on the focused screen in the symbolic mapping: each
// character the C64 has a key for is queued as a tap of that key (with SHIFT
// when the C64 has the character shifted); the others (a Polish letter, a
// control character, a space, which is a key) are dropped.
func (s *state) emuText(text string) {
	u := &s.emu
	if u.sess == nil || !s.emuSymbolic() || u.count[7][5] != 0 {
		return
	}
	for _, r := range text {
		if r == ' ' {
			continue
		}
		if chord, ok := c64emu.SymbolicKeys(r); ok {
			u.sess.Tap(chord)
		}
	}
}

// emuLeave is the key that releases the keyboard from the screen. Ctrl+Alt
// alone is not used: Gio reports no events for a modifier-only chord.
const emuLeave = key.NameF12

// emuLeaveFocus takes the keyboard from the screen and gives it back to the
// editor.
func (s *state) emuLeaveFocus() {
	s.emuReleaseAll()
	s.emu.pane.blurReq = true
	s.focus = true
	s.touch()
}

// emuTakes says the C64 screen reads the key of a window filter itself: a
// key of the C64 matrix (F1 to F8 too), RESTORE or the key that gives the
// keyboard back, with no modifier beyond emuKeyMods. Ctrl+Tab stays the IDE's
// on a Mac.
func emuTakes(kf key.Filter) bool {
	if kf.Name == emuLeave {
		return true
	}
	if _, ok := emuKeyMap[kf.Name]; !ok && kf.Name != emuRestore {
		return false
	}
	if kf.Name == key.NameTab && kf.Required&key.ModCtrl != 0 {
		return false
	}
	return kf.Required&^emuKeyMods == 0
}

// emuHasKeys says the C64 screen has the keyboard.
func (s *state) emuHasKeys(gtx layout.Context) bool {
	return s.emu.visible && gtx.Source.Focused(&s.emu.tag)
}

func (s *state) emuFilters() []event.Filter {
	u := &s.emu
	fs := make([]event.Filter, 0, len(emuKeyMap)+4)
	fs = append(fs, key.FocusFilter{Target: &u.tag},
		pointer.Filter{Target: &u.tag, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Enter | pointer.Leave})
	for n := range emuKeyMap {
		fs = append(fs, key.Filter{Focus: &u.tag, Name: n, Optional: emuKeyMods})
	}
	fs = append(fs, key.Filter{Focus: &u.tag, Name: emuRestore, Optional: emuKeyMods},
		key.Filter{Focus: &u.tag, Name: emuLeave, Optional: emuKeyMods})
	// A key that is down is released whatever modifiers are down by then
	// (Cmd or Ctrl pressed for an IDE key before the C64 key is let go);
	// the window only gets new presses with those modifiers.
	for n := range u.held {
		fs = append(fs, key.Filter{Focus: &u.tag, Name: n, Optional: emuAnyMods})
	}
	if u.joyPort != 0 && u.joy != 0 {
		for n, bit := range emuJoyKeys {
			if u.joy&bit != 0 {
				fs = append(fs, key.Filter{Focus: &u.tag, Name: n, Optional: emuAnyMods})
			}
		}
	}
	return fs
}

// emuAnyMods are all the modifiers: the release of a held key comes with
// any of them.
const emuAnyMods = key.ModShift | key.ModCtrl | key.ModAlt | key.ModCommand | key.ModSuper

func (s *state) emuHandle(gtx layout.Context) {
	u := &s.emu
	fs := s.emuFilters()
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			u.pane.hasFocus = e.Focus
			if !e.Focus {
				s.emuReleaseAll()
			}
			gtx.Execute(op.InvalidateCmd{})
		case key.Event:
			s.emuKey(e)
		case key.EditEvent:
			s.emuText(e.Text)
		case pointer.Event:
			s.emuPointer(gtx, e)
		}
	}
}

func (s *state) emuPointer(gtx layout.Context, e pointer.Event) {
	u := &s.emu.pane
	pos := e.Position.Round()
	switch e.Kind {
	case pointer.Move, pointer.Enter:
		before := u.ctlAt(u.mouse)
		was := u.mouseIn
		u.mouse, u.mouseIn = pos, true
		if after := u.ctlAt(pos); !was || after != before {
			gtx.Execute(op.InvalidateCmd{})
		}
	case pointer.Leave:
		u.mouseIn = false
		gtx.Execute(op.InvalidateCmd{})
	case pointer.Press:
		gtx.Execute(key.FocusCmd{Tag: &s.emu.tag})
		if e.Buttons != pointer.ButtonPrimary {
			return
		}
		if c := u.ctlAt(pos); c != nil {
			u.grab = c.id
			if c.act != nil {
				c.act()
			}
		}
	case pointer.Release:
		u.grab = ""
	}
}

// ---- layout ----

// emuScale is the largest integer scale of the PAL screen that fits (w, h),
// or the fraction that fits when even 1 does not.
func emuScale(w, h int) float32 { return emuScaleFor(w, h, emu.Width, emu.Height) }

// emuScaleFor is emuScale for a screen of fw by fh pixels (NTSC is shorter).
func emuScaleFor(w, h, fw, fh int) float32 {
	if w <= 0 || h <= 0 || fw <= 0 || fh <= 0 {
		return 0
	}
	k := min(w/fw, h/fh)
	if k >= 1 {
		return float32(k)
	}
	return min(float32(w)/float32(fw), float32(h)/float32(fh))
}

func (s *state) layoutEmu(gtx layout.Context) layout.Dimensions {
	u := &s.emu
	pu := &u.pane
	pu.measure(gtx, s.th)
	if pu.focusReq {
		pu.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &u.tag})
	}
	s.emuHandle(gtx)
	if pu.blurReq {
		pu.blurReq = false
		gtx.Execute(key.FocusCmd{Tag: nil})
	}
	pu.ctls = pu.ctls[:0]

	// The notes about this machine, wrapped to the width and put under the
	// toolbar, with the way to fix a ROM or drive note (audit 60c, P1).
	var infoLines []string
	infoH := 0
	infoAct := u.driveNote || len(u.romNotes) > 0
	if u.info != "" {
		infoLines = wrapMono(u.info, max((gtx.Constraints.Max.X-gtx.Dp(16))/max(pu.cw, 1), 8), 4)
		infoH = len(infoLines)*pu.rowH + gtx.Dp(4)
		if infoAct {
			infoH += pu.rowH
		}
	}
	h := min(max(gtx.Constraints.Max.Y*3/5, pu.rowH*8), pu.rowH*2+emu.Height*2+infoH)
	h = min(h, gtx.Constraints.Max.Y)
	size := image.Pt(gtx.Constraints.Max.X, h)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	p := &sidPainter{gtx: gtx, th: s.th, u: pu, s: s}
	p.fill(image.Rectangle{Max: size}, tok().Base)
	panelSem(s.tr.T("a11y_panel_emu"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &u.tag)

	// The toolbar.
	top := gtx.Dp(2)
	stripH := pu.rowH + gtx.Dp(2)
	p.fill(image.Rect(0, 0, size.X, stripH+top), tok().Chrome)
	x := gtx.Dp(6)
	running := u.sess != nil && !u.sess.Paused() && !u.sess.Held()
	playIc, playTip := icons.Play, s.tr.T("emu_run")
	if running {
		playIc, playTip = icons.Pause, s.tr.T("emu_pause")
	}
	// Close and Back to editor are on the right; the controls take the rest.
	closeLbl := s.tr.T("emu_close")
	// They are kit buttons like the rest of the toolbar.
	closeTool := emuTool{"close", icons.X, closeLbl, closeLbl, "", false, s.emuHide}
	backLbl := s.tr.T("emu_back")
	backTool := emuTool{"back", icons.ArrowLeft, backLbl, backLbl, "", false, s.emuLeaveFocus}
	closeW := s.btnW(gtx, p.toolSpec(closeTool, true))
	rx := size.X - gtx.Dp(6) - closeW
	if pu.hasFocus {
		rx -= s.btnW(gtx, p.toolSpec(backTool, true)) + pu.cw/2
	}
	runLbl := s.tr.T("emu_run")
	if running {
		runLbl = s.tr.T("emu_pause")
	}
	warp := u.sess != nil && u.sess.Warp()
	tb := []emuTool{
		{"run", playIc, runLbl, playTip, ide.CmdEmuPause, running, func() {
			if u.sess == nil {
				s.emuShow()
				return
			}
			s.emuPauseToggle()
		}},
		{"reset", icons.RotateCcw, s.tr.T("emu_btn_reset"), s.tr.T("cmd_emu_reset"), ide.CmdEmuReset, false, s.emuReset},
		{"warp", icons.Gauge, s.tr.T("emu_btn_warp"), s.tr.T("cmd_emu_warp"), ide.CmdEmuWarp, warp, s.emuWarpToggle},
		{"joy", icons.Keyboard, s.emuJoyText(), s.tr.T("cmd_emu_joyPort"), "", u.joyPort != 0, s.emuJoyCycle},
		{"disk", icons.HardDrive, s.tr.T("emu_btn_disk"), s.tr.T("cmd_emu_mountDisk"), ide.CmdEmuMountDisk, false, s.emuMountDisk},
	}
	if s.wsLoaded && s.ws.Project != nil {
		tb = append(tb, emuTool{"folder", icons.FolderOpen, s.tr.T("emu_btn_folder"), s.tr.T("cmd_emu_mountFolder"), ide.CmdEmuMountFolder, false, s.emuMountProject})
	}
	// Icons with labels, like the debug bar; icons alone when they do not fit.
	labelled := true
	if need := p.toolsWidth(tb, true) + gtx.Dp(6); need > rx-gtx.Dp(120) {
		labelled = false
	}
	x = p.tools(tb, x, top, labelled)
	p.tools([]emuTool{closeTool}, size.X-gtx.Dp(6)-closeW, top, true)
	if pu.hasFocus {
		// The way back to the editor that needs no key.
		p.tools([]emuTool{backTool}, rx, top, true)
	}
	if msg := s.emuToolbarText(); msg != "" {
		nx := x + pu.cw
		p.text(nx, top+1, max(rx-nx-pu.cw, 0), msg, tok().TextSecondary)
	}

	// The notes, then the screen, centred, at an integer scale.
	area := image.Rect(0, stripH+top+infoH, size.X, size.Y)
	for i, l := range infoLines {
		p.text(gtx.Dp(8), stripH+top+gtx.Dp(2)+i*pu.rowH, size.X-gtx.Dp(16), l, tok().TextSecondary)
	}
	if infoAct {
		y := stripH + top + gtx.Dp(2) + len(infoLines)*pu.rowH
		p.tools([]emuTool{{"settings", icons.Settings, s.tr.T("dbg_act_open_settings"), s.emuSettingsTip(), "", false, func() { s.openSettingsAt(setKernalROM) }}}, gtx.Dp(8), y, true)
	}
	fw, fh := emu.Width, emu.Height
	if u.sess != nil {
		fw, fh = u.sess.Size() // NTSC frames are shorter
	}
	scale := emuScaleFor(area.Dx()-gtx.Dp(8), area.Dy()-gtx.Dp(4), fw, fh)
	if u.sess != nil && scale > 0 {
		if u.img == nil || u.img.Rect.Dx() != fw || u.img.Rect.Dy() != fh {
			u.img = image.NewRGBA(image.Rect(0, 0, fw, fh))
			u.seq = 0 // draw the frame into the new picture
		}
		u.seq = u.sess.FrameRGBA(u.img, u.seq)
		w, hh := int(float32(fw)*scale), int(float32(fh)*scale)
		org := image.Pt(area.Min.X+(area.Dx()-w)/2, area.Min.Y+(area.Dy()-hh)/2)
		func() {
			defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(f32.Pt(float32(org.X), float32(org.Y)))).Push(gtx.Ops).Pop()
			io := paint.NewImageOp(u.img)
			io.Filter = paint.FilterNearest
			io.Add(gtx.Ops)
			defer clip.Rect{Max: image.Pt(fw, fh)}.Push(gtx.Ops).Pop()
			paint.PaintOp{}.Add(gtx.Ops)
		}()
		if pu.hasFocus {
			outline(gtx, image.Rect(org.X-1, org.Y-1, org.X+w+1, org.Y+hh+1), tok().Accent)
		}
		// The screen's name and state for a screen reader.
		func() {
			defer clip.Rect(image.Rect(org.X, org.Y, org.X+w, org.Y+hh)).Push(gtx.Ops).Pop()
			sem{label: s.tr.T("a11y_emu_screen"), desc: s.emuStateText()}.add(gtx.Ops)
		}()
	} else {
		hint := u.note
		if hint == "" {
			hint = s.tr.T("emu_empty")
		}
		p.text(gtx.Dp(8), area.Min.Y+pu.rowH, area.Dx()-gtx.Dp(16), hint, tok().TextSecondary)
	}
	return layout.Dimensions{Size: size}
}

// emuStateText is the state shown in the toolbar.
func (s *state) emuStateText() string {
	u := &s.emu
	switch {
	case u.note != "":
		return u.note
	case u.sess == nil:
		return ""
	case u.sess.Jammed():
		return s.tr.T("emu_jammed")
	case u.sess.Held():
		return s.tr.T("emu_held")
	case u.sess.Paused():
		return s.tr.T("emu_paused")
	case u.sess.Warp():
		return s.tr.T("emu_warp_on")
	case !u.pane.hasFocus:
		return s.tr.T("emu_click_for_keys")
	}
	return s.tr.T("emu_has_keys")
}

// emuToolbarText is the state in the toolbar: the long sentence about the
// keyboard is only in the status bar, here a short badge (audit 60c, B7).
func (s *state) emuToolbarText() string {
	msg := s.emuStateText()
	if msg == s.tr.T("emu_has_keys") {
		return s.tr.T("emu_has_keys_short")
	}
	return msg
}

// emuTool is a control of the emulator toolbar.
type emuTool struct {
	id    string
	icon  icons.Icon
	label string
	tip   string
	cmd   ide.Command
	on    bool
	act   func()
}

func (p *sidPainter) toolSpec(t emuTool, labelled bool) btnSpec {
	b := btnSpec{icon: t.icon, variant: kit.Ghost, size: kit.Small, textSp: 12, noTip: true,
		focused: p.u.hasFocus && p.u.focusID == t.id, on: t.on}
	if t.on {
		b.variant = kit.Toggle
	}
	if labelled {
		b.label = t.label
	}
	return b
}

// toolsWidth is the width of the controls with or without their labels.
func (p *sidPainter) toolsWidth(ts []emuTool, labelled bool) int {
	w := 0
	for _, t := range ts {
		w += p.s.btnW(p.gtx, p.toolSpec(t, labelled)) + p.u.cw/2
	}
	return w
}

// tools draws the controls from x and returns the right edge.
func (p *sidPainter) tools(ts []emuTool, x, y int, labelled bool) int {
	for _, t := range ts {
		spec := p.toolSpec(t, labelled)
		w := p.s.btnW(p.gtx, spec)
		r := image.Rect(x, y+1, x+w, y+p.u.rowH-1)
		p.s.paintBtn(p.gtx, r, spec, p.hoverAt(r), p.u.grab == t.id)
		p.u.ctls = append(p.u.ctls, sidCtl{id: t.id, r: r, act: t.act})
		p.tip(t.id, r, t.tip, t.cmd)
		x = r.Max.X + p.u.cw/2
	}
	return x
}

// wrapMono breaks text into lines of at most cols runes at spaces (a longer
// word is cut), at most max lines; the last one ends in an ellipsis when the
// text goes on.
func wrapMono(text string, cols, max int) []string {
	var lines []string
	rs := []rune(text)
	for len(rs) > 0 {
		if len(lines) == max-1 || len(rs) <= cols {
			if len(rs) > cols {
				rs = append(rs[:cols-1:cols-1], '…')
			}
			lines = append(lines, string(rs))
			break
		}
		cut := cols
		for i := cols; i > cols/2; i-- {
			if rs[i] == ' ' {
				cut = i
				break
			}
		}
		lines = append(lines, string(rs[:cut]))
		rs = rs[cut:]
		for len(rs) > 0 && rs[0] == ' ' {
			rs = rs[1:]
		}
	}
	return lines
}

// emuSettingsTip is the tooltip of the Settings button under the notes: what
// the button does and, for ROMs that are not known images, their checksums.
func (s *state) emuSettingsTip() string {
	tip := s.tr.T("emu_open_settings_tip")
	if len(s.emu.romNotes) == 0 {
		return tip
	}
	list := make([]string, len(s.emu.romNotes))
	for i, n := range s.emu.romNotes {
		list[i] = fmt.Sprintf("%s CRC32 %08X", n.kind, n.crc)
	}
	return tip + ". " + s.tr.TF("emu_note_rom_details", map[string]any{"List": strings.Join(list, ", ")})
}
