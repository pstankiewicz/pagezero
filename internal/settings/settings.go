// Package settings holds the user's settings: where the external tools are and
// the UI language override.
//
// The file is TOML at os.UserConfigDir()/pagezero/settings.toml:
//
//	Linux:   $XDG_CONFIG_HOME/pagezero/settings.toml (default ~/.config/pagezero/settings.toml)
//	macOS:   ~/Library/Application Support/pagezero/settings.toml
//	Windows: %AppData%\pagezero\settings.toml
//
// External programs come only from here (or from PATH by plain name), never
// from a project file.
package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"pagezero/internal/fsutil"
	"pagezero/internal/ultimate"
	"pagezero/internal/vice"
)

const (
	dirName  = "pagezero"
	fileName = "settings.toml"
	// MaxFileSize bounds how much of a settings file is read.
	MaxFileSize = 1 << 20
)

// UI holds interface settings.
type UI struct {
	// Language is a BCP 47 tag overriding the system language; empty means
	// "use the system language".
	Language string `toml:"language"`
	// Theme is the ID of the colour theme ("pagezero-dark",
	// "pagezero-light", "solarized-dark", "solarized-light",
	// "gruvbox-dark", "nord", "c64"), or "system" (also empty) to follow the
	// light or dark look of the system (PageZero Light or Dark; Dark where
	// the system look cannot be read). An unknown ID means PageZero Dark.
	Theme string `toml:"theme"`
	// ReduceMotion turns the short transitions of the window off ("on"),
	// keeps them ("off") or follows the system's preference ("system", the
	// default; also an empty or unknown value). The system's preference is
	// read on macOS and Windows; elsewhere "system" keeps the transitions.
	ReduceMotion string `toml:"reduce_motion"`
}

// Values of UI.ReduceMotion.
const (
	MotionSystem = "system"
	MotionReduce = "on"
	MotionFull   = "off"
)

// Motion returns ReduceMotion as one of MotionSystem, MotionReduce and
// MotionFull.
func (u UI) Motion() string {
	switch strings.ToLower(strings.TrimSpace(u.ReduceMotion)) {
	case MotionReduce, "true", "yes":
		return MotionReduce
	case MotionFull, "false", "no":
		return MotionFull
	}
	return MotionSystem
}

// Tools holds the external program locations. An empty value means "look the
// program up in PATH by its plain name".
type Tools struct {
	Acme       string `toml:"acme"`
	Tass64     string `toml:"64tass"`
	KickAssJar string `toml:"kickass_jar"` // KickAss.jar, needs Java
	Java       string `toml:"java"`
	Ca65       string `toml:"ca65"`
	Ld65       string `toml:"ld65"`
	Cl65       string `toml:"cl65"`
	CC65       string `toml:"cc65"`      // the cc65 C compiler proper (the C build runs it with ca65 and ld65)
	CC65Home   string `toml:"cc65_home"` // cc65 data directory (cfg, lib, asminc, include); empty: derived
	Oscar64    string `toml:"oscar64"`
	// LLVMMOS is the llvm-mos driver for the C64, mos-c64-clang; its C++
	// sibling (mos-c64-clang++) is looked up next to it.
	LLVMMOS string `toml:"llvm_mos"`
	Dasm    string `toml:"dasm"`
	// Clangd is the clangd language server used for C completion and
	// diagnostics; empty means "clangd" in PATH.
	Clangd string `toml:"clangd"`
	// Git is the git program of the change markers in the gutter and of the
	// Git panel; empty means "git" in PATH.
	Git string `toml:"git"`
	// Prog8c is the Prog8 compiler: the path of its jar (needs Java) or of a
	// launcher; empty means "prog8c" in PATH.
	Prog8c string `toml:"prog8c"`
	// Trse is the TRSE program (Turbo Rascal SE) that builds .ras projects;
	// empty means "trse" in PATH.
	Trse string `toml:"trse"`
	// MoSpeedJar is the absolute path of MOSpeed's jar (basicv2.jar); it
	// needs Java (tools.java). Empty means MOSpeed is not set up.
	MoSpeedJar string `toml:"mospeed_jar"`
	// Sidreloc is the sidreloc program that relocates a .sid file; empty
	// means "sidreloc" in PATH. It runs only when the user asks for a
	// relocation.
	Sidreloc string `toml:"sidreloc"`
	// Exomizer is the exomizer program that packs a PRG (a target with
	// pack = "exomizer"); empty means "exomizer" in PATH. Other packers are
	// set up in Settings.Packers.
	Exomizer string `toml:"exomizer"`
	// TSCrunch, Dali and ZX0 are the programs of the packers of those names
	// (a target with pack = "tscrunch" or "dali"; zx0 only takes part in
	// "Compare Packers"); empty means the plain name in PATH.
	TSCrunch string `toml:"tscrunch"`
	Dali     string `toml:"dali"`
	ZX0      string `toml:"zx0"`
	// D64Copy and CbmCtrl are the OpenCBM programs that write a .d64 to a
	// real 1541 and look for the drive; empty means the plain name in PATH.
	D64Copy string `toml:"d64copy"`
	CbmCtrl string `toml:"cbmctrl"`
	// Spindle is the spin program of Spindle (a disk target with loader =
	// "spindle"); empty means "spin" in PATH.
	Spindle string `toml:"spindle"`
	// DefaultAssembler is "" or "auto", or an assembler ID used when a source
	// gives no hint (see the toolchain package).
	DefaultAssembler string `toml:"default_assembler"`
	// DefaultCompiler is "" or "auto", or a C compiler ID ("cc65", "oscar64",
	// "llvm-mos") used when a target does not name one.
	DefaultCompiler string `toml:"default_compiler"`
}

// Emulator holds how the emulator is started. The program itself is in
// Settings.Vice.
type Emulator struct {
	// Video is "pal" (the default when empty) or "ntsc".
	Video string `toml:"video"`
	// WarpUntilStart runs the emulator at full speed while it boots and
	// loads the program.
	WarpUntilStart bool `toml:"warp_until_start"`
	// FastGuestBoot runs the emulator in warp while the interpreter of a
	// guest language (Logo, COMAL, Forth, Pascal) boots and reads the
	// program, and at normal speed once the program starts. On by default.
	FastGuestBoot bool `toml:"fast_guest_boot"`
	// HotReloadJump is where Apply Changes (Alt+F5) makes the program continue: an
	// address ($0810) or a label of the program. Empty means the program
	// goes on where it was. It is a user setting only.
	HotReloadJump string `toml:"hot_reload_jump"`
	// ConfirmOnExit keeps the emulator's own question when its window is
	// closed. Off (the default): closing the window quits at once.
	ConfirmOnExit bool `toml:"confirm_on_exit"`
	// Sound is whether the emulator starts with sound on (the default).
	// The command Toggle VICE Sound flips it and applies it to the
	// running emulator.
	Sound bool `toml:"sound"`
	// Reuse makes Run reuse the emulator of the last run when it is still
	// there and was started with the same options (the default), instead
	// of quitting it and starting another.
	Reuse bool `toml:"reuse"`
	// RememberWindow reopens the emulator window where and as large as it
	// was last time (the default).
	RememberWindow bool `toml:"remember_window"`
	// KernalROM, BasicROM and CharROM are optional ROM image files for the
	// built-in emulator (8192, 8192 and 4096 bytes). An empty one is read
	// from the data folder of the VICE installation. PageZero never ships
	// ROM data. They are user settings only.
	KernalROM string `toml:"kernal_rom"`
	BasicROM  string `toml:"basic_rom"`
	CharROM   string `toml:"char_rom"`
	// RunTarget is where Run starts a C64 program: "vice" (the default when
	// empty) or "builtin", the built-in emulator. A user setting only.
	RunTarget string `toml:"run_target"`
	// SIDModel is the SID chip of the built-in emulator: "6581" (the
	// default when empty) or "8580". A user setting only.
	SIDModel string `toml:"sid_model"`
	// Keyboard is how the host keyboard maps to the built-in emulator's:
	// "positional" (the default when empty: the key in the same place) or
	// "symbolic" (the character typed is the character the C64 gets). A user
	// setting only.
	Keyboard string `toml:"keyboard"`
	// SoundDevice is the sound device VICE started by the IDE uses: empty
	// or "default" (VICE's own choice) or "none" (-sounddev dummy: no audio
	// device is opened, nothing is heard). A user setting only.
	SoundDevice string `toml:"sound_device"`
	// VICIIModel is the VIC-II chip of VICE started by the IDE (-VICIImodel):
	// 6569, 6569r1, 8565, 6567, 8562, 6567r56a or 6572; empty is VICE's own
	// default for the video standard. An NTSC model has NTSC timing whatever
	// Video says. A user setting only.
	VICIIModel string `toml:"vicii_model"`
}

// Sound devices of VICE (see Emulator.SoundDevice).
const (
	SoundDeviceDefault = "default"
	SoundDeviceNone    = "none"
)

// ViceSoundDevice is the value of VICE's -sounddev for the setting: "dummy"
// for "none", empty (VICE's own device) otherwise.
func (e Emulator) ViceSoundDevice() string {
	if strings.EqualFold(e.SoundDevice, SoundDeviceNone) {
		return "dummy"
	}
	return ""
}

// SID models of the built-in emulator.
const (
	SID6581 = "6581"
	SID8580 = "8580"
)

// SID8580 reports whether the built-in emulator uses the 8580.
func (e Emulator) SID8580() bool { return e.SIDModel == SID8580 }

// Run targets.
const (
	RunTargetVICE    = "vice"
	RunTargetBuiltin = "builtin"
)

// Keyboard mappings of the built-in emulator.
const (
	KeyboardPositional = "positional"
	KeyboardSymbolic   = "symbolic"
)

// SymbolicKeys reports whether the built-in emulator types the characters the
// host keyboard produces (see Keyboard).
func (e Emulator) SymbolicKeys() bool { return strings.EqualFold(e.Keyboard, KeyboardSymbolic) }

// RunBuiltin reports whether Run starts C64 programs in the built-in
// emulator.
func (e Emulator) RunBuiltin() bool { return strings.EqualFold(e.RunTarget, RunTargetBuiltin) }

// NTSC reports whether the video standard is NTSC.
func (e Emulator) NTSC() bool { return strings.EqualFold(e.Video, "ntsc") }

// Limits of Debug.HistoryLength.
const (
	DefaultHistoryLength = 64
	MaxHistoryLength     = 1024
)

// MaxUltimateTimeout is the longest ultimate.timeout_seconds.
const MaxUltimateTimeout = 120

// Ultimate says where an Ultimate 64 or 1541 Ultimate II+ is, for running a
// program on real hardware. It is a user setting only: a project file never
// names a host. A password written in the settings file is moved to the
// system credential store on first use (see ResolveUltimatePassword); where
// the system has none (Linux) it stays in the file as plain text.
type Ultimate struct {
	// Host is "host" or "host:port" on the local network.
	Host string `toml:"host"`
	// Password is sent as the X-Password header when not empty.
	Password string `toml:"password"`
	// Secret is the password as resolved from the credential store. It is
	// never read from or written to the settings file.
	Secret string `toml:"-"`
	// TimeoutSeconds bounds one request; 0 means the default (10 s).
	TimeoutSeconds int `toml:"timeout_seconds"`
}

// Debug holds how debugging behaves.
type Debug struct {
	// HistoryLength is how many instructions of execution history the
	// debugger shows before a stop: 0 for the default
	// ([DefaultHistoryLength]), at most [MaxHistoryLength].
	HistoryLength int `toml:"history_length"`
	// MeasureCalls is how many calls "measure function" runs: 0 for one, at
	// most [MaxMeasureCalls].
	MeasureCalls int `toml:"measure_calls"`
	// LivePreview shows the memory and the screen tabs of the debug dock
	// while the program runs (every read stops the emulator for about a
	// frame, see the manual). Off by default. LivePreviewHz is the number of
	// reads per second: 0 for the default ([DefaultLiveHz]), at most
	// [MaxLiveHz].
	LivePreview   bool `toml:"live_preview"`
	LivePreviewHz int  `toml:"live_preview_hz"`
	// BasicErrorStop keeps a BASIC program stopped at a run time error in
	// a plain run (the emulator waits) instead of letting BASIC go on to
	// READY, which is the default.
	BasicErrorStop bool `toml:"basic_error_stop"`
	// ErrorHelp opens the help panel with the explanation when a program
	// stops with a run time error (BASIC or machine code). On by default;
	// the error is marked at its source line either way.
	ErrorHelp bool `toml:"error_help"`
	// RaiseOnStop brings the PageZero window to the front when the program
	// stops at a breakpoint, a watchpoint or an error, so the user lands in
	// the editor and not in the emulator. On by default. Some window
	// systems refuse to move a window to the front; nothing happens then.
	RaiseOnStop bool `toml:"raise_on_stop"`
	// InlineValues shows the values of the registers and addresses a source
	// line uses at its end while the program is stopped. On by default.
	InlineValues bool `toml:"inline_values"`
	// Rewind records a timeline of VICE snapshots while debugging, for Step
	// Back, Step Back Over, Run Back and the Rewind tab (see
	// docs/reverse-debugging.md). On by default. RewindMemoryMB bounds the
	// snapshot files (on disk, not in memory): 0 for 64, 8 to 1024.
	Rewind         bool `toml:"rewind"`
	RewindMemoryMB int  `toml:"rewind_memory_mb"`
}

// Limits of Debug.LivePreviewHz.
const (
	DefaultLiveHz = 5
	MaxLiveHz     = 25
)

// LiveHz returns the number of live preview reads per second, 0 when the
// preview is off.
func (d Debug) LiveHz() int {
	if !d.LivePreview {
		return 0
	}
	if d.LivePreviewHz <= 0 {
		return DefaultLiveHz
	}
	return min(d.LivePreviewHz, MaxLiveHz)
}

// MaxMeasureCalls is the most calls one measurement takes.
const MaxMeasureCalls = 1000

// Calls returns the number of calls to measure.
func (d Debug) Calls() int {
	if d.MeasureCalls <= 0 {
		return 1
	}
	return min(d.MeasureCalls, MaxMeasureCalls)
}

// History returns the number of history instructions to read.
func (d Debug) History() int {
	if d.HistoryLength <= 0 {
		return DefaultHistoryLength
	}
	return min(d.HistoryLength, MaxHistoryLength)
}

// Limits of Profiler.TimelineCaptures.
const (
	DefaultTimelineCaptures = 4
	MaxTimelineCaptures     = 16
)

// Profiler holds how the profiler and the raster timeline behave.
type Profiler struct {
	// TimelineCaptures is how many times the raster timeline reads the CPU
	// history of the running program (the program stops for a moment for each
	// read; one read holds one to three frames): 0 for the default
	// ([DefaultTimelineCaptures]), at most [MaxTimelineCaptures].
	TimelineCaptures int `toml:"timeline_captures"`
}

// Captures returns the number of history reads of one timeline.
func (p Profiler) Captures() int {
	if p.TimelineCaptures <= 0 {
		return DefaultTimelineCaptures
	}
	return min(p.TimelineCaptures, MaxTimelineCaptures)
}

// Limits of the game tests (package gametest).
const (
	DefaultGameTestFrames = 60000
	MaxGameTestFrames     = 216000 // gametest.HardMaxFrames
	DefaultGameTestKB     = 512
	MaxGameTestKB         = 8192
)

// GameTest holds the caps of the recorded-input game tests.
type GameTest struct {
	// MaxFrames is the frame limit of a game test without its own max_frames
	// (50 a second on PAL): 0 for the default, at most [MaxGameTestFrames];
	// a larger value in an old file is lowered to it. A test that sets
	// max_frames keeps its own, whatever this is.
	MaxFrames int `toml:"max_frames"`
	// MaxFileKB is the largest test file read, in KiB: 0 for the default,
	// at most [MaxGameTestKB].
	MaxFileKB int `toml:"max_file_kb"`
}

// Frames returns the frame cap.
func (g GameTest) Frames() int {
	if g.MaxFrames <= 0 {
		return DefaultGameTestFrames
	}
	return min(g.MaxFrames, MaxGameTestFrames)
}

// FileBytes returns the file size cap in bytes.
func (g GameTest) FileBytes() int {
	if g.MaxFileKB <= 0 {
		return DefaultGameTestKB << 10
	}
	return min(g.MaxFileKB, MaxGameTestKB) << 10
}

// Editor holds text editor settings.
type Editor struct {
	// Minimap shows the overview strip at the right edge of the editor
	// (view.Editor.SetMinimap).
	Minimap bool `toml:"minimap"`
	// AsmInfo shows the address, cycles and byte count of each line in the
	// gutter of assembler files (on by default).
	AsmInfo bool `toml:"asm_info"`
	// BasicCost shows the cost of each line of BASIC in the gutter of BASIC
	// and structured BASIC files: the address of its BASIC line, its LIST
	// length and its bytes (on by default).
	BasicCost bool `toml:"basic_cost"`
	// GitMarkers shows the change markers relative to git (added, modified,
	// deleted lines) in the gutter; on by default.
	GitMarkers bool `toml:"git_markers"`
	// StickyScroll pins the headers of the enclosing scopes at the top of the
	// editor; Breadcrumbs shows the path and scope bar above it. Both are on
	// by default.
	StickyScroll bool `toml:"sticky_scroll"`
	Breadcrumbs  bool `toml:"breadcrumbs"`
	// PixelFont draws the editor text with the built-in C64-style font.
	PixelFont bool `toml:"pixel_font"`
	// PetsciiGlyphs shows {clr}-style escapes and the letters of strings as
	// C64 characters in BASIC (and 64tass) strings; on by default.
	PetsciiGlyphs bool `toml:"petscii_glyphs"`
	// PetsciiCharset is "lower" (the default: letters look as typed) or
	// "upper" (the C64's power-on set: letters show as capitals and
	// graphics) for those characters.
	PetsciiCharset string `toml:"petscii_charset"`
	// Vim turns the Vim mode of the editor on (off by default); vim.toml
	// next to this file configures it.
	Vim bool `toml:"vim"`
	// InlayHints shows short hints after a line (the address of a label, the
	// value of a constant, the BASIC name of a variable); on by default.
	InlayHints bool `toml:"inlay_hints"`
	// WordWrap says which files open with soft word wrap on: "text" (the
	// default: plain text and Markdown, not code), "on" (all) or "off"
	// (none). Word Wrap in the View menu changes it for one tab.
	WordWrap string `toml:"word_wrap"`
	// AutoNumber makes Enter at the end of a numbered BASIC line start the
	// next line with the next line number (on by default); AutoNumberStep is
	// the distance between the numbers (0: [DefaultAutoNumberStep], at most
	// [MaxAutoNumberStep]).
	AutoNumber     bool `toml:"auto_number"`
	AutoNumberStep int  `toml:"auto_number_step"`
}

// Limits of Editor.AutoNumberStep.
const (
	DefaultAutoNumberStep = 10
	MaxAutoNumberStep     = 1000
)

// AutoStep returns the step of the automatic BASIC line numbers.
func (e Editor) AutoStep() int {
	if e.AutoNumberStep <= 0 {
		return DefaultAutoNumberStep
	}
	return min(e.AutoNumberStep, MaxAutoNumberStep)
}

// Guide holds the hint strip of the editor (next steps and hints after
// events); on by default.
type Guide struct {
	Enabled bool `toml:"enabled"`
}

// Format holds the settings of the Format Document command.
type Format struct {
	// AsmMnemonic, AsmOperand and AsmComment are the 0-based columns of the
	// assembler alignment; 0 means 8, 16 and 32.
	AsmMnemonic int `toml:"asm_mnemonic"`
	AsmOperand  int `toml:"asm_operand"`
	AsmComment  int `toml:"asm_comment"`
	// BasicIndent is the width of one block level of structured BASIC (0: 2).
	BasicIndent int `toml:"basic_indent"`
	// BasicKeywordCase is "lower" (the default), "upper" or "keep".
	BasicKeywordCase string `toml:"basic_keyword_case"`
}

// LSP holds how the C language server (clangd) is used. It is on whenever
// clangd is configured or found in PATH.
type LSP struct {
	// Disabled turns the language server off.
	Disabled bool `toml:"disabled"`
	// IdleSeconds is how long clangd is kept after the last C file closed;
	// 0 means the default (60).
	IdleSeconds int `toml:"idle_seconds"`
	// FlagsInProject writes a compile_flags.txt into the project folder (when
	// there is none) instead of keeping the flags only in the user's cache.
	FlagsInProject bool `toml:"flags_in_project"`
	// CheckOnSave compiles a saved C file with cc65 in a temporary folder and
	// shows its messages next to the live ones (on by default). It is a user
	// setting only: a project cannot turn it on, as it runs a program.
	CheckOnSave bool `toml:"check_on_save"`
}

// Limits of LSP.IdleSeconds.
const (
	DefaultLSPIdleSeconds = 60
	MaxLSPIdleSeconds     = 24 * 3600
)

// Idle returns how long to keep the language server without C files.
func (l LSP) Idle() time.Duration {
	if l.IdleSeconds <= 0 {
		return DefaultLSPIdleSeconds * time.Second
	}
	return time.Duration(min(l.IdleSeconds, MaxLSPIdleSeconds)) * time.Second
}

// SID holds the SID player settings.
type SID struct {
	// HVSCPath is the folder of the user's local copy of the High Voltage SID
	// Collection (the folder that holds DOCUMENTS and MUSICIANS, or its parent).
	// It is a user setting only: a project file cannot name it. Nothing is
	// downloaded; empty means the HVSC browser is off.
	HVSCPath string `toml:"hvsc_path"`
}

// Git holds how the Git panel behaves. The program itself is Tools.Git.
type Git struct {
	// Pull is how a pull joins the upstream: "ff-only" (the default when
	// empty: only fast-forward, never a surprise merge), "rebase" or "merge".
	Pull string `toml:"pull"`
}

// History holds the local history: the copies of a file kept before a save
// or a change PageZero makes (see package localhist). The history is in
// PageZero's own cache folder, never in a project.
type History struct {
	// Enabled turns the history on (the default).
	Enabled bool `toml:"enabled"`
	// MaxVersions is how many versions are kept per file; MaxDays how long;
	// MaxMB how much all files take together. 0 means the default (50, 30
	// days, 200 MB).
	MaxVersions int `toml:"max_versions"`
	MaxDays     int `toml:"max_days"`
	MaxMB       int `toml:"max_mb"`
}

// Bounds of the [history] numbers.
const (
	MaxHistoryVersions = 1000
	MaxHistoryDays     = 3650
	MaxHistoryMB       = 20000
)

// Run holds how runs in the emulator behave.
type Run struct {
	// HotReloadOnSave applies the changes of a saved project file to the
	// running program (Apply Changes to Running Program) when one runs.
	// Off by default; an unsafe change is refused, never restarted.
	HotReloadOnSave bool `toml:"hot_reload_on_save"`
}

// Settings is the whole settings file.
type Settings struct {
	UI       UI       `toml:"ui"`
	Tools    Tools    `toml:"tools"`
	Emulator Emulator `toml:"emulator"`
	Run      Run      `toml:"run"`
	Debug    Debug    `toml:"debug"`
	Profiler Profiler `toml:"profiler"`
	GameTest GameTest `toml:"gametest"`
	Editor   Editor   `toml:"editor"`
	Format   Format   `toml:"format"`
	SID      SID      `toml:"sid"`
	Git      Git      `toml:"git"`
	History  History  `toml:"history"`
	LSP      LSP      `toml:"lsp"`
	Guide    Guide    `toml:"guide"`
	// Ultimate is the real hardware to run on (user settings only).
	Ultimate Ultimate `toml:"ultimate"`
	// Hardware is the real hardware to copy to (user settings only).
	Hardware Hardware `toml:"hardware"`
	// Trust lists the folders the user trusts (see AddTrustedFolder). It is
	// a user setting only: a project file cannot name it.
	Trust Trust `toml:"trust"`
	// Vice maps a machine ID ("c64") to the VICE emulator program for it.
	Vice map[string]string `toml:"vice"`
	// Dialects maps a BASIC dialect ID ("simons", "tsb", "tsbneo") to the
	// image of its extension (a .crt, or a raw 16 KiB Simons' BASIC image),
	// which VICE loads to run a program in that dialect. The user supplies
	// the file; it is never part of PageZero or of a project.
	Dialects map[string]string `toml:"dialects"`
	// Trackers maps a tracker ID (see TrackerIDs) to its programs. They are
	// started only when the user asks; a project names a tracker by ID only.
	Trackers map[string]Tracker `toml:"trackers"`
	// Packers maps a packer ID to a packer other than exomizer (see Packer).
	// A project names a packer by ID only (pack = "myid"); the program and
	// its arguments are here, never in the project.
	Packers map[string]Packer `toml:"packers"`
	// Images maps the ID of a language system that runs inside the emulator
	// ("comal80", "logo", "durexforth", "oxford_pascal", "pascal64") to the
	// image the user supplies for it (a .crt, .d64 or .prg). It is a user
	// setting only, like Dialects; PageZero never ships such an image.
	Images map[string]string `toml:"images"`
}

// Default returns the settings used when no file exists.
func Default() Settings {
	return Settings{Emulator: Emulator{Sound: true, Reuse: true, RememberWindow: true, FastGuestBoot: true}, Vice: map[string]string{}, Dialects: map[string]string{}, Trackers: map[string]Tracker{}, Packers: map[string]Packer{}, Images: map[string]string{}, Editor: Editor{AsmInfo: true, BasicCost: true, GitMarkers: true, StickyScroll: true, Breadcrumbs: true, PetsciiGlyphs: true, InlayHints: true, AutoNumber: true, AutoNumberStep: DefaultAutoNumberStep}, LSP: LSP{CheckOnSave: true}, Guide: Guide{Enabled: true}, History: History{Enabled: true}, Debug: Debug{ErrorHelp: true, RaiseOnStop: true, InlineValues: true, Rewind: true}}
}

// Path returns the location of the settings file for this OS.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("settings: no user config directory: %w", err)
	}
	return filepath.Join(dir, dirName, fileName), nil
}

// LoadDefault loads the settings from Path.
func LoadDefault() (Settings, []string, error) {
	p, err := Path()
	if err != nil {
		return Default(), nil, err
	}
	return Load(p)
}

// Load reads the settings file at path. A missing file yields the defaults.
// The second result lists unknown keys (dotted names) found in the file; they
// are not an error so that an older build can read a newer file.
func Load(path string) (Settings, []string, error) {
	observeLoad(path)
	f, err := fsutil.OpenRegular(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil, nil
	}
	if err != nil {
		return Default(), nil, fmt.Errorf("settings: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return Default(), nil, fmt.Errorf("settings: %w", err)
	}
	if len(data) > MaxFileSize {
		return Default(), nil, fmt.Errorf("settings: %s is larger than %d bytes", path, MaxFileSize)
	}
	return Parse(data)
}

// Parse decodes settings from TOML data (see Load).
func Parse(data []byte) (Settings, []string, error) {
	s := Default()
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&s)
	if err != nil {
		return Default(), nil, fmt.Errorf("settings: %w", err)
	}
	var unknown []string
	for _, k := range md.Undecoded() {
		unknown = append(unknown, k.String())
	}
	if s.Vice == nil {
		s.Vice = map[string]string{}
	}
	if s.Dialects == nil {
		s.Dialects = map[string]string{}
	}
	if s.Trackers == nil {
		s.Trackers = map[string]Tracker{}
	}
	if s.Packers == nil {
		s.Packers = map[string]Packer{}
	}
	if s.Images == nil {
		s.Images = map[string]string{}
	}
	if err := s.Validate(); err != nil {
		return Default(), unknown, err
	}
	return s, unknown, nil
}

// Validate checks the values for sanity.
func (s Settings) Validate() error {
	if l := s.UI.Language; l != "" {
		if len(l) > 35 {
			return errors.New("settings: ui.language is too long")
		}
		for _, r := range l {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return fmt.Errorf("settings: ui.language %q is not a language tag", l)
			}
		}
	}
	if err := checkThemeID(s.UI.Theme); err != nil {
		return err
	}
	switch strings.ToLower(s.Emulator.Video) {
	case "", "pal", "ntsc":
	default:
		return fmt.Errorf("settings: emulator.video %q must be \"pal\" or \"ntsc\"", s.Emulator.Video)
	}
	switch strings.ToLower(s.Emulator.RunTarget) {
	case "", RunTargetVICE, RunTargetBuiltin:
	default:
		return fmt.Errorf("settings: emulator.run_target %q must be \"vice\" or \"builtin\"", s.Emulator.RunTarget)
	}
	switch s.Emulator.SIDModel {
	case "", SID6581, SID8580:
	default:
		return fmt.Errorf("settings: emulator.sid_model %q must be \"6581\" or \"8580\"", s.Emulator.SIDModel)
	}

	switch strings.ToLower(s.Emulator.Keyboard) {
	case "", KeyboardPositional, KeyboardSymbolic:
	default:
		return fmt.Errorf("settings: emulator.keyboard %q must be \"positional\" or \"symbolic\"", s.Emulator.Keyboard)
	}
	switch strings.ToLower(s.Emulator.SoundDevice) {
	case "", SoundDeviceDefault, SoundDeviceNone:
	default:
		return fmt.Errorf("settings: emulator.sound_device %q must be \"default\" or \"none\"", s.Emulator.SoundDevice)
	}
	if m := s.Emulator.VICIIModel; m != "" && !vice.ValidVICIIModel(m) {
		return fmt.Errorf("settings: emulator.vicii_model %q must be one of %s", m, strings.Join(vice.VICIIModels, ", "))
	}
	if err := checkValue(s.Emulator.HotReloadJump); err != nil {
		return fmt.Errorf("settings: emulator.hot_reload_jump: %w", err)
	}
	for name, v := range map[string]string{
		"emulator.kernal_rom": s.Emulator.KernalROM, "emulator.basic_rom": s.Emulator.BasicROM, "emulator.char_rom": s.Emulator.CharROM,
	} {
		if err := checkValue(v); err != nil {
			return fmt.Errorf("settings: %s: %w", name, err)
		}
	}
	if n := s.Editor.AutoNumberStep; n < 0 || n > MaxAutoNumberStep {
		return fmt.Errorf("settings: editor.auto_number_step %d must be between 1 and %d", n, MaxAutoNumberStep)
	}
	if n := s.LSP.IdleSeconds; n < 0 || n > MaxLSPIdleSeconds {
		return fmt.Errorf("settings: lsp.idle_seconds %d must be between 0 and %d", n, MaxLSPIdleSeconds)
	}
	if n := s.Debug.MeasureCalls; n < 0 || n > MaxMeasureCalls {
		return fmt.Errorf("settings: debug.measure_calls %d must be between 0 and %d", n, MaxMeasureCalls)
	}
	if n := s.Debug.LivePreviewHz; n < 0 || n > MaxLiveHz {
		return fmt.Errorf("settings: debug.live_preview_hz %d must be between 0 and %d", n, MaxLiveHz)
	}
	if n := s.Debug.HistoryLength; n < 0 || n > MaxHistoryLength {
		return fmt.Errorf("settings: debug.history_length %d must be between 0 and %d", n, MaxHistoryLength)
	}
	if n := s.History.MaxVersions; n < 0 || n > MaxHistoryVersions {
		return fmt.Errorf("settings: history.max_versions %d must be between 0 and %d", n, MaxHistoryVersions)
	}
	if n := s.History.MaxDays; n < 0 || n > MaxHistoryDays {
		return fmt.Errorf("settings: history.max_days %d must be between 0 and %d", n, MaxHistoryDays)
	}
	if n := s.History.MaxMB; n < 0 || n > MaxHistoryMB {
		return fmt.Errorf("settings: history.max_mb %d must be between 0 and %d", n, MaxHistoryMB)
	}
	switch strings.ToLower(s.Git.Pull) {
	case "", "ff-only", "rebase", "merge":
	default:
		return fmt.Errorf("settings: git.pull %q must be \"ff-only\", \"rebase\" or \"merge\"", s.Git.Pull)
	}
	if err := checkValue(s.SID.HVSCPath); err != nil {
		return fmt.Errorf("settings: sid.hvsc_path: %w", err)
	}
	if err := s.Ultimate.validate(); err != nil {
		return err
	}
	if err := s.Hardware.validate(); err != nil {
		return err
	}
	if n := s.Profiler.TimelineCaptures; n < 0 || n > MaxTimelineCaptures {
		return fmt.Errorf("settings: profiler.timeline_captures %d must be between 0 and %d", n, MaxTimelineCaptures)
	}
	// Above MaxGameTestFrames is not an error: Frames lowers it, so a file
	// written when the cap was 1000000 still loads.
	if n := s.GameTest.MaxFrames; n < 0 {
		return fmt.Errorf("settings: gametest.max_frames %d must be between 0 and %d", n, MaxGameTestFrames)
	}
	if n := s.GameTest.MaxFileKB; n < 0 || n > MaxGameTestKB {
		return fmt.Errorf("settings: gametest.max_file_kb %d must be between 0 and %d", n, MaxGameTestKB)
	}
	if err := s.Trust.validate(); err != nil {
		return err
	}
	if err := s.validateDialects(); err != nil {
		return err
	}
	if err := s.validateTrackers(); err != nil {
		return err
	}
	if err := s.validatePackers(); err != nil {
		return err
	}
	for name, v := range map[string]string{
		"tools.acme": s.Tools.Acme, "tools.64tass": s.Tools.Tass64, "tools.kickass_jar": s.Tools.KickAssJar,
		"tools.java": s.Tools.Java, "tools.ca65": s.Tools.Ca65, "tools.ld65": s.Tools.Ld65,
		"tools.cl65": s.Tools.Cl65, "tools.cc65_home": s.Tools.CC65Home, "tools.dasm": s.Tools.Dasm, "tools.prog8c": s.Tools.Prog8c, "tools.trse": s.Tools.Trse, "tools.mospeed_jar": s.Tools.MoSpeedJar,
		"tools.default_assembler": s.Tools.DefaultAssembler,
		"tools.cc65":              s.Tools.CC65, "tools.oscar64": s.Tools.Oscar64, "tools.llvm_mos": s.Tools.LLVMMOS,
		"tools.default_compiler": s.Tools.DefaultCompiler, "tools.clangd": s.Tools.Clangd, "tools.git": s.Tools.Git,
		"tools.sidreloc": s.Tools.Sidreloc, "tools.exomizer": s.Tools.Exomizer,
		"tools.d64copy": s.Tools.D64Copy, "tools.cbmctrl": s.Tools.CbmCtrl,
		"tools.tscrunch": s.Tools.TSCrunch, "tools.dali": s.Tools.Dali, "tools.zx0": s.Tools.ZX0, "tools.spindle": s.Tools.Spindle,
	} {
		if err := checkValue(v); err != nil {
			return fmt.Errorf("settings: %s: %w", name, err)
		}
	}
	for id, v := range s.Vice {
		if err := checkValue(v); err != nil {
			return fmt.Errorf("settings: vice.%s: %w", id, err)
		}
	}
	for id, v := range s.Images {
		if !KnownImage(id) {
			return fmt.Errorf("settings: images.%s: unknown language image (%s)", id, strings.Join(ImageIDs(), ", "))
		}
		if err := checkValue(v); err != nil {
			return fmt.Errorf("settings: images.%s: %w", id, err)
		}
	}
	return nil
}

func (u Ultimate) validate() error {
	if u.Host != "" {
		if err := checkValue(u.Host); err != nil {
			return fmt.Errorf("settings: ultimate.host: %w", err)
		}
		if _, err := ultimate.ParseAddress(u.Host); err != nil {
			return fmt.Errorf("settings: ultimate.host: %w", err)
		}
	}
	if len(u.Password) > 256 || strings.ContainsAny(u.Password, "\x00\r\n") {
		return errors.New("settings: ultimate.password is too long or has a control character")
	}
	if n := u.TimeoutSeconds; n < 0 || n > MaxUltimateTimeout {
		return fmt.Errorf("settings: ultimate.timeout_seconds %d must be between 0 and %d", n, MaxUltimateTimeout)
	}
	return nil
}

// Config returns the client configuration.
func (u Ultimate) Config() ultimate.Config {
	pw := u.Secret
	if pw == "" {
		pw = u.Password
	}
	return ultimate.Config{Host: u.Host, Password: pw, Timeout: time.Duration(u.TimeoutSeconds) * time.Second}
}

func checkValue(v string) error {
	if len(v) > 4096 {
		return errors.New("value too long")
	}
	if strings.ContainsAny(v, "\x00\r\n") {
		return errors.New("value contains a control character")
	}
	return nil
}

// Save writes the settings to path atomically (temporary file in the same
// directory, then rename), creating the directory when needed.
func (s Settings) Save(path string) error {
	if err := s.Validate(); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(s); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	name := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}

// MaxThemeIDLength bounds ui.theme.
const MaxThemeIDLength = 40

// checkThemeID accepts an empty theme or an ID of lower case letters,
// digits and dashes. An ID no theme has is not an error: the window falls
// back to the default, so a file written by a newer PageZero still loads.
func checkThemeID(id string) error {
	if len(id) > MaxThemeIDLength {
		return errors.New("settings: ui.theme is too long")
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return fmt.Errorf("settings: ui.theme %q is not a theme name", id)
		}
	}
	return nil
}
