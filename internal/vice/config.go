// Package vice starts the VICE emulator for a built program and holds the
// one running session of the IDE.
//
// The emulator binary comes from the caller (it is a user setting, never
// found by searching the project), the monitor listens only on 127.0.0.1 on
// a port picked here, and the process never outlives the IDE (see
// [Session] for how, per OS).
package vice

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"pagezero/internal/machine"
)

// Video is the video standard of the emulated machine.
type Video int

const (
	PAL Video = iota // the default
	NTSC
)

func (v Video) String() string {
	if v == NTSC {
		return "NTSC"
	}
	return "PAL"
}

// Config says how to run VICE. Only Exe is required.
type Config struct {
	// Exe is the absolute path of the emulator: x64sc on Linux and macOS,
	// x64sc.exe on Windows (see [DefaultExeName]). It is never looked up on
	// PATH or in the project here; resolve it from the user's settings first.
	Exe string

	Video Video

	// Model, when not empty, replaces the -model value derived from Video:
	// the model names differ per emulator (x128 takes "c128", xplus4 takes
	// "plus4"). The caller picks it from the machine, never from a project
	// file.
	Model string

	// Memory, when not empty, is the -memory value of xvic (the VIC-20's
	// RAM expansion: "none", "3k", "8k", "16k", "24k" or "1,2,3,5"). It
	// comes from the machine profile, never from a project file, and only
	// the values ValidMemory accepts are taken.
	Memory string

	// WarpUntilStart runs the machine at full speed while VICE boots and
	// loads the program (VICE's own default), then drops to 100 %. When
	// false, the emulation stays at 100 % throughout, as the C64 Studio
	// plugin does.
	WarpUntilStart bool

	// Warp starts the emulator at FastSpeed percent (-speed); the guest
	// boot of the IDE sets the limit back to 100 % through the monitor (see
	// SetWarp) once the program starts.
	Warp bool

	// SoundDevice is passed as -sounddev when not empty. Tests use "dummy";
	// VICE can hang in audio initialisation on machines without a device.
	SoundDevice string

	// VICIIModel is passed as -VICIImodel when not empty: one of
	// VICIIModels. Empty leaves the model of Model/Video (the VICE default).
	VICIIModel string

	// NoHostKeys makes VICE ignore the host keyboard: a keymap with no keys
	// and no keyboard joystick (see noKeysArgs). The program is then driven
	// only through the monitor (keys fed by a tool) and the autostart, so
	// keys meant for another program cannot reach the C64 while a window
	// that a tool opened has the focus. The IDE's own interactive run
	// leaves it false.
	NoHostKeys bool

	// noKeysFile is the keymap file of NoHostKeys; launch sets it.
	noKeysFile string

	// ConfirmOnExit keeps VICE's own question when its window is closed.
	// False (the zero value) passes +confirmonexit, so closing the window
	// quits at once.
	ConfirmOnExit bool

	// Mute starts VICE with its sound off (+sound). A running VICE is
	// muted through the monitor instead, see [SetSound].
	Mute bool

	// Window is where VICE's first window opens; an invalid (zero) Window
	// leaves the placement to VICE.
	Window Geometry

	// WorkDir is VICE's working directory, an absolute path: where VICE
	// saves what the user saves from its own menus under a relative or
	// default name (screenshots, snapshots, new disk images), and what
	// relative paths in ExtraArgs resolve against. The IDE sets the project
	// root. Empty: the user's home directory, never the IDE's own working
	// directory (which can be anything, "/" for an app started from the
	// Finder). It is never created or removed here.
	WorkDir string

	// ExtraArgs are VICE options from the user's settings. They come after
	// the options set here, so they win (VICE takes the last of a repeated
	// option). The project file never supplies these.
	ExtraArgs []string
	// JamMonitor makes a JAM opcode stop the CPU and report it through the
	// monitor (-jamaction 2), instead of VICE's dialog.
	JamMonitor bool
	// InjectPRG sets -autostartprgmode 1 when VICE starts without the
	// program because the IDE autostarts a PRG through the monitor later
	// (a watched run sets its checkpoints first). Without it VICE loads that
	// PRG from its emulated drive at real speed.
	InjectPRG bool

	// SIDChips are the base addresses of the SID chips besides the one at
	// $D400, for -sidextra and -sid2address... (see SIDArgs). They are
	// addresses only: they come from the project's tunes and the project's
	// sid_chips, checked against what VICE takes.
	SIDChips []uint16

	// Cartridge is an extension image attached at start (Simons' BASIC, TSB).
	Cartridge Cartridge

	// Disk8 is a disk image attached to unit 8 at start without autostart
	// (-8): for a language that runs inside the emulator, whose interpreter
	// (the Cartridge) loads the files itself. An absolute path of an existing
	// file; empty attaches nothing.
	Disk8 string

	// Disk8RO attaches Disk8 read only (-attach8ro): the disk of an
	// interpreter that the program must not write to.
	Disk8RO bool

	// NoDrive8 starts without drive 8 (-drive8type 0): a program that must
	// not find a disk. It cannot go with Disk8 or a disk image as program.
	NoDrive8 bool

	// Disk9 is a disk image attached to unit 9 at start (-9), read write.
	Disk9 string

	// TrueDrive turns true drive emulation of unit 8 on (-drive8truedrive):
	// a disk made by an IRQ loader (Spindle) runs its own code on the
	// drive's CPU. Options of the user's settings come after and win.
	TrueDrive bool

	// TextMonitor also starts VICE's text monitor (-remotemonitor) on a
	// second free loopback port; [Session.TextAddr] is its address. Only the
	// debugger wants it (for the CPU history, which the binary monitor
	// lacks); a plain run leaves it off. Measured with VICE 3.10: a client
	// that connects while the binary monitor holds the CPU does not release
	// the stop, but one that disconnects does.
	TextMonitor bool

	// StartTimeout bounds the wait for the monitor to come up. Default 30 s.
	StartTimeout time.Duration
	// StopTimeout is how long [Session.Stop] waits for VICE to quit before
	// killing it. Default 3 s.
	StopTimeout time.Duration
}

// Geometry is the position and size of VICE's window in pixels, as VICE's
// resources Window0Xpos, Window0Ypos, Window0Width and Window0Height hold
// them. The zero value means "not known".
type Geometry struct{ X, Y, W, H int }

// Limits of a window geometry that is taken from a file.
const (
	minWindowSize = 64
	maxWindowSize = 16384
	maxWindowPos  = 65536
)

// Valid reports whether g is a size and position worth passing to VICE.
func (g Geometry) Valid() bool {
	return g.W >= minWindowSize && g.W <= maxWindowSize && g.H >= minWindowSize && g.H <= maxWindowSize &&
		g.X >= -maxWindowPos && g.X <= maxWindowPos && g.Y >= -maxWindowPos && g.Y <= maxWindowPos
}

// Kind of a program file.
type Kind int

const (
	// KindAuto picks by the file extension.
	KindAuto Kind = iota
	// KindPRG is injected into RAM (-autostartprgmode 1): fast, no drive.
	KindPRG
	// KindDisk is attached as a disk image and loaded from the emulated drive.
	KindDisk
	// KindCart is attached as a cartridge image (-cartcrt); the machine
	// starts it by itself.
	KindCart
	// KindTape is attached as a tape image (.t64, .tap) and loaded from the
	// emulated datasette (VICE autostart presses play).
	KindTape
)

// Program is what to run. An empty Path starts the emulator with no program,
// which is what the debugger wants when it sets breakpoints first.
type Program struct {
	Path string // .prg, .d64, .d71, .d81, .t64 or .tap
	Kind Kind
}

const (
	defaultStartTimeout = 30 * time.Second
	defaultStopTimeout  = 3 * time.Second
)

// DefaultExeName is the file name of the default machine's emulator on this
// OS (x64sc, x64sc.exe). Use it when scanning a folder the user chose, not to
// search PATH.
func DefaultExeName() string { return ExeName(machine.Default().ViceBinary) }

// ExeName is the file name of a VICE program (a profile's ViceBinary) on
// this OS: with .exe on Windows.
func ExeName(binary string) string {
	if runtime.GOOS == "windows" {
		return binary + ".exe"
	}
	return binary
}

func (c *Config) validate() error {
	if c.Exe == "" {
		return errors.New("vice: emulator path is empty")
	}
	if c.WorkDir != "" && !filepath.IsAbs(c.WorkDir) {
		return fmt.Errorf("vice: working directory %q is not absolute", c.WorkDir)
	}
	if !filepath.IsAbs(c.Exe) {
		return fmt.Errorf("vice: emulator path %q is not absolute", c.Exe)
	}
	st, err := os.Stat(c.Exe)
	if err != nil {
		return fmt.Errorf("vice: emulator: %w", err)
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("vice: emulator %q is not a file", c.Exe)
	}
	if c.Video != PAL && c.Video != NTSC {
		return fmt.Errorf("vice: unknown video standard %d", int(c.Video))
	}
	if c.Model != "" && (strings.HasPrefix(c.Model, "-") || strings.ContainsAny(c.Model, "\x00\r\n \t")) {
		return errors.New("vice: bad model name")
	}
	if c.Memory != "" && !ValidMemory(c.Memory) {
		return fmt.Errorf("vice: bad memory configuration %q", c.Memory)
	}
	if c.VICIIModel != "" && !ValidVICIIModel(c.VICIIModel) {
		return fmt.Errorf("vice: unknown VIC-II model %q", c.VICIIModel)
	}
	if strings.ContainsAny(c.SoundDevice, "\x00\r\n") {
		return errors.New("vice: bad sound device name")
	}
	if _, err := c.Cartridge.args(); err != nil {
		return err
	}
	if _, err := SIDArgs(c.SIDChips); err != nil {
		return err
	}
	if c.NoDrive8 && c.Disk8 != "" {
		return errors.New("vice: drive 8 is off, so no disk can be attached to it")
	}
	for _, d := range []string{c.Disk8, c.Disk9} {
		if d == "" {
			continue
		}
		if !filepath.IsAbs(d) || strings.ContainsAny(d, "\x00\r\n") {
			return fmt.Errorf("vice: disk path %q is not an absolute path", d)
		}
		if st, err := os.Stat(d); err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("vice: disk %q is not a file", d)
		}
	}
	for _, a := range c.ExtraArgs {
		if strings.ContainsRune(a, 0) {
			return errors.New("vice: NUL in an extra argument")
		}
	}
	return nil
}

func (c Config) startTimeout() time.Duration {
	if c.StartTimeout > 0 {
		return c.StartTimeout
	}
	return defaultStartTimeout
}

func (c Config) stopTimeout() time.Duration {
	if c.StopTimeout > 0 {
		return c.StopTimeout
	}
	return defaultStopTimeout
}

// resolve returns p with an absolute path and a concrete kind. A path that
// is not an existing regular file is an error here, so the user gets it
// before an emulator window opens.
func (p Program) resolve() (Program, error) {
	if p.Path == "" {
		return p, nil
	}
	abs, err := filepath.Abs(p.Path)
	if err != nil {
		return p, fmt.Errorf("vice: program path: %w", err)
	}
	if strings.ContainsRune(abs, 0) {
		return p, errors.New("vice: NUL in the program path")
	}
	st, err := os.Stat(abs)
	if err != nil {
		return p, fmt.Errorf("vice: program: %w", err)
	}
	if !st.Mode().IsRegular() {
		return p, fmt.Errorf("vice: program %q is not a file", abs)
	}
	p.Path = abs
	if p.Kind == KindAuto {
		switch strings.ToLower(filepath.Ext(abs)) {
		case ".prg":
			p.Kind = KindPRG
		case ".d64", ".d71", ".d81":
			p.Kind = KindDisk
		case ".t64", ".tap":
			p.Kind = KindTape
		case ".crt":
			p.Kind = KindCart
		default:
			return p, fmt.Errorf("vice: cannot run %q: expected .prg, .d64, .d71, .d81, .t64, .tap or .crt", filepath.Base(abs))
		}
	}
	return p, nil
}

// args builds the command line (without argv[0]). The program path is the
// value of -autostart, so a name that begins with a dash cannot be taken
// for an option.
//
//	-binarymonitor -binarymonitoraddress ip4://127.0.0.1:PORT
//	    the debugger channel; loopback only, port chosen by the IDE
//	-remotemonitor -remotemonitoraddress ip4://127.0.0.1:PORT
//	    the text monitor, only when Config.TextMonitor is set (debugging)
//	-model c64|ntsc        video standard (sets the VIC-II and CIA variants too);
//	                       the machine's own model names for other emulators
//	-memory SPEC           the VIC-20's RAM expansion (xvic only, Config.Memory)
//	+warp                  never start in warp
//	-autostart-warp / +autostart-warp   warp while booting, or not
//	-raminitrandomchance 0 power-on RAM without random bit flips: every reset
//	                       gives the same RAM, so the run time watch can compare
//	                       the program's memory with a snapshot taken earlier
//	-autostartprgmode 1    inject PRGs into RAM instead of the host file system
//	                       (also for a PRG autostarted later, Config.InjectPRG)
//	-drive8truedrive       only when Config.TrueDrive is set (a disk with an IRQ loader)
//	-cartcrt FILE          the BASIC dialect extension, when the program needs one
//	                       (-cartsimon FILE for a raw Simons' BASIC image)
//	-VICIImodel NAME       only when Config.VICIIModel is set (after -model)
//	-sounddev NAME         only when asked (tests: dummy)
//	+confirmonexit         closing the window quits without a question
//	                       (unless Config.ConfirmOnExit)
//	-keymap 2 -symkeymap F, -joydev1 0, -joydev2 0, +keyset
//	                       the host keyboard does nothing (Config.NoHostKeys)
//	+sound                 start muted (Config.Mute)
//	-windowxpos/-windowypos/-windowwidth/-windowheight
//	                       the remembered window (Config.Window)
//	-cartcrt FILE          a cartridge image, instead of -autostart
//	+easyflashcrtwrite ... cartridge write-back off (cartWriteOffArgs)
//	-autostart FILE        the program
func (c Config) args(port, textPort int, p Program) []string {
	a := []string{
		"-binarymonitor", "-binarymonitoraddress", "ip4://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
	}
	if c.TextMonitor && textPort > 0 {
		a = append(a, "-remotemonitor", "-remotemonitoraddress", "ip4://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(textPort)))
	}
	if c.SoundDevice != "" {
		a = append(a, "-sounddev", c.SoundDevice)
	}
	if !c.ConfirmOnExit {
		a = append(a, "+confirmonexit")
	}
	if c.NoHostKeys && c.noKeysFile != "" {
		a = append(a, noKeysArgs(c.noKeysFile)...)
	}
	if c.Mute {
		a = append(a, "+sound")
	}
	if c.Window.Valid() {
		a = append(a, "-windowxpos", strconv.Itoa(c.Window.X), "-windowypos", strconv.Itoa(c.Window.Y),
			"-windowwidth", strconv.Itoa(c.Window.W), "-windowheight", strconv.Itoa(c.Window.H))
	}
	// The default machine's model for the video standard (x64sc: c64, ntsc).
	model := machine.Default().ViceModelFor(c.Video == NTSC)
	if c.Model != "" {
		model = c.Model
	}
	a = append(a, "-model", model, "+warp", "-raminitrandomchance", "0")
	if ValidVICIIModel(c.VICIIModel) {
		// after -model, which sets the VIC-II model itself
		a = append(a, "-VICIImodel", c.VICIIModel)
	}
	if c.Warp {
		// VICE 3.10 has no resource to turn warp on or off while it runs;
		// the speed limit does the same (measured: 0 is refused, 10000
		// percent runs 13 times faster than real time on a laptop).
		a = append(a, "-speed", strconv.Itoa(FastSpeed))
	}
	if c.Memory != "" && ValidMemory(c.Memory) {
		a = append(a, "-memory", c.Memory)
	}
	if c.WarpUntilStart {
		a = append(a, "-autostart-warp")
	} else {
		a = append(a, "+autostart-warp")
	}
	if p.Kind == KindPRG || p.Path == "" && c.InjectPRG {
		a = append(a, "-autostartprgmode", "1")
	}
	if cart, err := c.Cartridge.args(); err == nil {
		a = append(a, cart...)
	}
	if c.Cartridge.Path != "" || p.Kind == KindCart {
		a = append(a, cartWriteOffArgs...)
	}
	if c.NoDrive8 {
		a = append(a, "-drive8type", "0")
	}
	if c.Disk8 != "" {
		if c.Disk8RO {
			// -attach8ro takes no value: it makes the next -8 read only
			// (measured with VICE 3.10).
			a = append(a, "-attach8ro")
		}
		a = append(a, "-8", c.Disk8)
	}
	if c.TrueDrive {
		a = append(a, "-drive8truedrive")
	}
	if c.Disk9 != "" {
		// VICE takes -9 only when the drive exists (measured with VICE 3.10).
		a = append(a, "-drive9type", "1541", "-9", c.Disk9)
	}
	if sid, err := SIDArgs(c.SIDChips); err == nil {
		a = append(a, sid...)
	}
	if c.JamMonitor {
		a = append(a, "-jamaction", "2")
	}
	a = append(a, c.ExtraArgs...)
	if p.Kind == KindCart && p.Path != "" {
		return append(a, "-cartcrt", p.Path)
	}
	if p.Path != "" {
		a = append(a, "-autostart", p.Path)
	}
	return a
}

// ValidMemory reports whether v is an xvic -memory value PageZero passes:
// the one of a VIC-20 expansion of package machine.
func ValidMemory(v string) bool {
	for _, e := range machine.Expansions(machine.VIC20ID) {
		if p, ok := machine.VIC20For(e); ok && p.ViceMemory == v {
			return true
		}
	}
	return false
}

// freePort asks the OS for a free loopback TCP port. There is a short window
// between closing the probe and VICE binding it; Launch reports a VICE that
// dies in that window with the emulator's own output.
func freePort() (int, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// workDir returns VICE's working directory: WorkDir, or the user's home.
func (c Config) workDir() (string, error) {
	if c.WorkDir != "" {
		return c.WorkDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("vice: working directory: %w", err)
	}
	return home, nil
}

// EndWait is the longest a [Session.Stop] with this configuration can take:
// the StopTimeout for VICE to quit, then the wait for the killed process,
// and a margin. A new launch waits this long for the old session's slot.
func (c Config) EndWait() time.Duration {
	return c.stopTimeout() + killWait + time.Second
}

// VICIIModels are the values of x64sc's -VICIImodel PageZero passes, as
// `x64sc -help` lists them: PAL (6569, 6569r1, 8565), PAL-N (6572) and NTSC
// (6567, 8562, 6567r56a). The model also sets the video standard.
var VICIIModels = []string{"6569", "6569r1", "8565", "6567", "8562", "6567r56a", "6572"}

// ValidVICIIModel reports whether v is one of VICIIModels (exact, lower case).
func ValidVICIIModel(v string) bool {
	for _, m := range VICIIModels {
		if v == m {
			return true
		}
	}
	return false
}

// VICIIModelNTSC reports whether the (valid) VIC-II model is an NTSC one:
// 263 lines of 65 cycles (6567r56a: 262 lines of 64 cycles), not PAL's 312
// lines of 63 cycles.
func VICIIModelNTSC(v string) bool {
	return v == "6567" || v == "8562" || v == "6567r56a"
}

// noKeysMap is a VICE keymap file that maps no key: "!CLEAR" drops every
// entry and nothing follows.
const noKeysMap = "# PageZero: no host keys\n!CLEAR\n"

// noKeysArgs are the VICE options that cut the host keyboard off: the user
// symbolic keymap (index 2) set to the empty map in file, and no joystick
// on the numpad or the key sets.
func noKeysArgs(file string) []string {
	return []string{"-keymap", "2", "-symkeymap", file, "-joydev1", "0", "-joydev2", "0", "+keyset"}
}

// writeNoKeysMap writes the empty keymap into a new private folder and
// returns the folder and the file in it. The caller removes the folder once
// VICE has ended.
func writeNoKeysMap() (dir, file string, err error) {
	dir, err = os.MkdirTemp("", "pagezero-keys-")
	if err != nil {
		return "", "", err
	}
	file = filepath.Join(dir, "nokeys.vkm")
	if err := os.WriteFile(file, []byte(noKeysMap), 0o600); err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	return dir, file, nil
}
