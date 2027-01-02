// Package project reads and validates pagezero.toml, the project file.
//
// A project file only describes what to build: targets, their sources and
// link order, segments, build profiles. It can never name a program, a command
// line or a place to write outside the project folder; those belong to the
// user's settings. Unknown keys are errors, so a cloned repository cannot smuggle
// in an "exe" or "args" setting that a newer build might honour.
//
// Example:
//
//	name = "demo"
//	machine = "c64"
//	default_profile = "debug"
//
//	[[targets]]
//	name = "main"
//	output = "build/main.prg"      # default: build/<name>.prg
//	language = "auto"              # auto, asm, basic, sbasic, c
//	assembler = "auto"             # auto, zpasm (built in), zpasm-acme, zpasm-64tass, acme, 64tass, kickass, ca65, dasm
//	sources = ["src/main.asm"]     # link order for linking assemblers (ca65)
//
// A C target lists C and assembly sources together and names a compiler by
// its ID only; the program itself is in the user's settings:
//
//	[[targets]]
//	name = "game"
//	language = "c"
//	compiler = "cc65"              # auto, cc65, oscar64, llvm-mos
//	optimize = "speed"             # default, none, size, speed
//	include_dirs = ["inc"]
//	sources = ["src/main.c", "src/irq.s"]
//
//	[[targets.segments]]
//	name = "code"
//	start = 0x0810
//	size = 0x2000                  # optional
//
// A BASIC target can be built with MOSpeed (the Java BASIC compiler, set up in
// the user's settings) instead of the built-in tokenizer; only whitelisted
// options can be given:
//
//	[[targets]]
//	name = "fast"
//	language = "basic"
//	compiler = "mospeed"
//	mospeed_options = ["nlangopt=true", "compactlevel=4"]
//	sources = ["src/main.bas"]
//
// A disk target (language "disk", or an output that ends in .d64, .d71,
// .d81, .t64 or .tap) writes a disk image or a tape with the built-in
// writers; the extension of the output chooses the format. A tape (.t64 or
// .tap) holds PRG files only; disk_name is the tape name of a .t64 (up to 24
// characters), tape_ntsc picks the NTSC timing of a .tap, and disk_id, tracks
// and error_info do not apply. It lists the targets whose PRG goes
// on the disk and the data files, and needs no sources:
//
//	[[targets]]
//	name = "game"
//	output = "build/game.d64"
//	disk_name = "my game"          # default: the target name; up to 16 characters
//	disk_id = "01"                 # two characters
//	tracks = 35                    # .d64: 35 (default) or 40; .d71: 70; .d81: 80
//	error_info = false             # append the error bytes (all "no error")
//	interleave = 10                # sector interleave of the files (default: the DOS one)
//	programs = [{ target = "main", name = "game" }]   # name is optional
//	files = [{ path = "data/level1.bin", name = "level1", type = "seq", interleave = 15 }]
//
// A cartridge target (language "cart", or an output that ends in .crt) writes
// a .crt image with the built-in writer (internal/cart). It lists what goes
// in which bank and chip: a target's PRG (placed at its load address) or a
// file of the project (placed at address, default the start of the chip).
// Everything not covered is filled with $FF. The type decides the EXROM and
// GAME lines:
//
//	[[targets]]
//	name = "cart"
//	output = "build/game.crt"
//	cart_type = "8k"               # 8k (default), 16k, ultimax, magic-desk, easyflash, ocean, dinamic, funplay, gmod2
//	cart_name = "my game"          # up to 32 ASCII characters; default: the target name
//	chips = [
//	  { target = "rom" },                                  # bank 0, at the PRG's load address
//	  { bank = 1, chip = "romh", path = "data/x.bin" },    # a file, at the start of the chip
//	  { bank = 1, path = "data/y.bin", address = 0x8100 },
//	]
//	eapi = "lib/eapi.bin"          # easyflash only: your EAPI image, placed at $B800 of bank 0
//
// A tune of the project (see Music) is listed with its tracker song, if any;
// a tracker is named by ID and its programs are in the user's settings:
//
//	[[music]]
//	file = "music/title.sid"
//	song = "music/title.sng"
//	tracker = "goattracker"
//
// A CharPad project is exported to files an assembler or a C compiler
// includes (see Tiles); the build writes them again when the .ctm is newer:
//
//	[[tiles]]
//	file = "gfx/level.ctm"
//	out = "gfx/level"
//	include = "acme"
//
//	[profiles.debug]
//	defines = { DEBUG = 1 }
//
//	[profiles.release]
package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"pagezero/internal/cart"
	"pagezero/internal/disk"
	"pagezero/internal/fsutil"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/pascal"
	"pagezero/internal/machine"
	"pagezero/internal/toolchain"
)

// FileName is the name of the project file inside a project folder.
const FileName = "pagezero.toml"

// MaxFileSize bounds how much of a project file is read.
const MaxFileSize = 1 << 20

// Language selects how a target is built.
type Language string

const (
	LangAuto    Language = "auto"
	LangASM     Language = "asm"
	LangBASIC   Language = "basic"
	LangSBASIC  Language = "sbasic"
	LangC       Language = "c"
	LangProg8   Language = "prog8"
	LangTrse    Language = "trse" // Turbo Rascal, built by TRSE
	LangDisk    Language = "disk"
	LangCart    Language = "cart"
	LangForth   Language = "forth"
	LangLogo    Language = "logo" // C64 Logo, runs inside the emulator
	LangComal   Language = "comal"
	LangPascal  Language = "pascal" // Oxford Pascal runs inside the emulator; Pascal 64 is editor only
	defaultName          = "main"
)

// Assemblers a target may name. "auto" detects from the source.
var Assemblers = []string{"auto", "zpasm", "zpasm-acme", "zpasm-64tass", "acme", "64tass", "kickass", "ca65", "dasm"}

// Compilers a C target may name. "auto" takes the user's default compiler,
// else the first one installed.
var Compilers = []string{"auto", "cc65", "oscar64", "llvm-mos"}

// CompilerMoSpeed is the compiler a BASIC target may name to build with
// MOSpeed instead of the built-in tokenizer.
const CompilerMoSpeed = "mospeed"

// Optimizations a C target may ask for. Each compiler maps them to its own
// flags; a project can never pass raw flags.
var Optimizations = []string{"default", "none", "size", "speed"}

// Profile names the build profiles. Only these two exist.
const (
	ProfileDebug   = "debug"
	ProfileRelease = "release"
)

// Segment is a named address range of a target.
type Segment struct {
	Name  string `toml:"name"`
	Start int    `toml:"start"`
	Size  int    `toml:"size"` // 0: unspecified
}

// Target is one build product.
type Target struct {
	Name      string    `toml:"name"`
	Output    string    `toml:"output"`
	Language  Language  `toml:"language"`
	Assembler string    `toml:"assembler"`
	Sources   []string  `toml:"sources"`
	Segments  []Segment `toml:"segments"`
	// Needs names targets that are built first, each once, in dependency
	// order (a needed target may need others). A failing needed target stops
	// the build.
	Needs []string `toml:"needs"`
	// The next three apply to C targets (language "c", or "auto" with a .c
	// entry source).
	Compiler    string   `toml:"compiler"`     // see Compilers; "" means "auto"
	Optimize    string   `toml:"optimize"`     // see Optimizations; "" means "default"
	IncludeDirs []string `toml:"include_dirs"` // project-relative folders searched for headers
	// Prog8c is the path (inside the project) of a prog8c jar to use for
	// this target instead of the one in the user's settings. Only a .jar is
	// accepted: a project file never names a program to start.
	Prog8c string `toml:"prog8c"`
	// Prog8Args are extra prog8c switches; only those of
	// toolchain.Prog8SafeFlag are accepted.
	Prog8Args []string `toml:"prog8_args"`
	// Dialect is the BASIC dialect of a "basic" target: "v2", "simons", "tsb"
	// or "tsbneo"; empty takes it from the source (a #dialect directive or
	// the .sbs and .tsb extensions). A #dialect directive in the source wins.
	Dialect string `toml:"dialect"`
	// BasicStart is the address of the first BASIC line of a "basic" target:
	// 0 takes it from the dialect's machine ($0801, $1001 for BASIC 3.5,
	// $1C01 for BASIC 7.0). A BASIC 7.0 program saved after GRAPHIC has
	// allocated the bitmap starts at $4001.
	BasicStart int `toml:"basic_start"`
	// MoSpeedOptions are MOSpeed options ("nlangopt=false") for a BASIC
	// target whose compiler is "mospeed"; only those of
	// toolchain.MoSpeedOption are accepted.
	MoSpeedOptions []string `toml:"mospeed_options"`
	// Pack names the packer that packs the PRG after the build: "exomizer"
	// or the ID of a packer of the user's settings ([packers.<id>]). Only
	// the name is here; the program and its command line are never in a
	// project file. Disk and cartridge targets cannot be packed (pack their
	// programs instead).
	Pack string `toml:"pack"`
	// PackStart is the address the packed program starts at (exomizer sfx);
	// 0 means it is not given: exomizer follows the SYS line of the program.
	PackStart int `toml:"pack_start"`
	// PackOptions are exomizer options; only those of
	// toolchain.ExomizerOption are accepted, and only with pack = "exomizer".
	PackOptions []string `toml:"pack_options"`
	// The next six apply to disk targets (language "disk").
	DiskName  string `toml:"disk_name"`  // default: the target name
	DiskID    string `toml:"disk_id"`    // default "01"
	Tracks    int    `toml:"tracks"`     // .d64: 35 (default) or 40; .d71: 70; .d81: 80
	ErrorInfo bool   `toml:"error_info"` // append the error bytes to the image
	// Interleave is the sector interleave of the files of a disk target;
	// 0 is the DOS default. A program or file can set its own.
	Interleave int           `toml:"interleave"`
	Programs   []DiskProgram `toml:"programs"` // PRG outputs of other targets
	Files      []DiskFile    `toml:"files"`    // data files of the project
	// TapeNTSC records a .tap with NTSC pulse lengths (default PAL).
	TapeNTSC bool `toml:"tape_ntsc"`
	// The next three apply to cartridge targets (language "cart").
	CartType string      `toml:"cart_type"` // see cart.Kinds; default "8k"
	CartName string      `toml:"cart_name"` // up to 32 ASCII characters; default: the target name
	Chips    []CartInput `toml:"chips"`     // what goes where
	// EAPI is a file of the project with the EasyFlash API image (768 bytes,
	// "eapi" first); only for cart_type "easyflash". It goes to $B800 of bank 0.
	EAPI string `toml:"eapi"`
	// Start is the word a "forth" target runs after it has loaded its main
	// source (the first of sources); empty runs nothing more. It is typed
	// into durexForth inside the emulator, never started on the host.
	Start string `toml:"start"`
	// Loader names the IRQ loader that links a disk target's parts into a
	// .d64 ("spindle"). Only the name is here; the program is the user's
	// tools.<loader> setting. With a loader the disk lists parts instead of
	// programs and files.
	Loader string `toml:"loader"`
	// Parts are the chunks of a loader disk, in loading order.
	Parts []LoaderPart `toml:"parts"`
	// Entry is the address the boot program jumps to (0: the load address of
	// the first part). ResidentPage and BufferPage are the loader's pages
	// (0: $02 and $03), ZeroPage the start of its five zero page bytes (0:
	// $F4). Squeeze compresses a little better and loads a little slower.
	Entry        int  `toml:"entry"`
	ResidentPage int  `toml:"resident_page"`
	BufferPage   int  `toml:"buffer_page"`
	ZeroPage     int  `toml:"zero_page"`
	Squeeze      bool `toml:"squeeze"`
	// Preload names targets (programs that write a .prg) whose output a run
	// of this target puts into RAM after the machine's reset and before the
	// program starts: the machine code part of a game that BASIC loads
	// later. It applies to a run on VICE or the built-in emulator, a game
	// test, basic_cost and profile. A target is built when it is needed. An
	// entry can also be bytes at an address, {address = 0xCF2D, bytes = "46
	// 32"}, written to RAM as they are.
	Preload []PreloadItem `toml:"preload"`
	// Disk8 attaches a disk image to drive 8 of a run of this target, a
	// game test and the like, beside the program: the name of a disk target
	// (built first) or a path of the project to a .d64, .d71, .d81 or .g64.
	// Not for a disk target. A game that saves on a disk uses it, also
	// from a cartridge.
	Disk8 string `toml:"disk8"`
	// Drive8 is "none" to start without drive 8 (VICE -drive8type 0).
	Drive8 string `toml:"drive8"`
}

// CartInput puts a built program or a file of the project in a cartridge.
// Exactly one of Target and Path is set.
type CartInput struct {
	Bank int `toml:"bank"`
	// Chip is "roml" or "romh"; empty lets the address decide. A chip named
	// here must hold the whole input.
	Chip string `toml:"chip"`
	// Target is a target whose PRG goes in at its load address (or at
	// Address); Path is a file of the project, a .prg like a target, any
	// other file as raw bytes.
	Target string `toml:"target"`
	Path   string `toml:"path"`
	// Address is where the first byte goes in the CPU's address space. Zero
	// means the load address of a PRG, or the start of the chip for raw bytes.
	Address int `toml:"address"`
	// Offset and Length take a piece of the input: Length bytes from Offset
	// of its data (for a PRG, counted after the 2-byte load address). Length
	// 0 means up to the end. A piece is not a whole program, so its debug
	// information is not carried into the cartridge.
	Offset int `toml:"offset"`
	Length int `toml:"length"`
	// Spread fills the chip (ROML unless Chip says otherwise) of consecutive
	// banks, from Bank on, one after the other; each bank gets the next 8K
	// at the start of the chip. A PRG's load address is not used, and
	// Address is not allowed.
	Spread bool `toml:"spread"`
}

// MaxCartInputs bounds the inputs of one cartridge target.
const MaxCartInputs = 256

// Issue keys of the cartridge fields; the UI translates them (Arg is the
// value of the message).
const (
	KeyCartType    = "crt_cfg_type"
	KeyCartName    = "crt_cfg_name"
	KeyCartNoInput = "crt_cfg_no_input"
	KeyCartInput   = "crt_cfg_input"
	KeyCartChip    = "crt_cfg_chip"
	KeyCartBank    = "crt_cfg_bank"
	KeyCartAddress = "crt_cfg_address"
	KeyCartTarget  = "crt_cfg_target"
	KeyCartFields  = "crt_cfg_fields"
	KeyCartSources = "crt_cfg_sources"
	KeyCartMany    = "crt_cfg_many"
	KeyCartEAPI    = "crt_cfg_eapi"
	KeyCartRange   = "crt_cfg_range"
	KeyCartSpread  = "crt_cfg_spread"
)

// DiskProgram puts the PRG of another target on a disk.
type DiskProgram struct {
	Target string `toml:"target"`
	Name   string `toml:"name"` // name on the disk; default: the target name
	// Interleave overrides the target's sector interleave; 0 keeps it.
	Interleave int `toml:"interleave"`
}

// DiskFile puts a project file on a disk.
type DiskFile struct {
	Path string `toml:"path"`
	Name string `toml:"name"` // name on the disk; default: the file name without its extension
	Type string `toml:"type"` // prg, seq, usr or del; default prg for .prg files, else seq
	// Interleave overrides the target's sector interleave; 0 keeps it.
	Interleave int `toml:"interleave"`
}

// DiskFormat is the image format of a disk target: the extension of its
// output (.d64 when there is none or it is not a disk extension).
func (t *Target) DiskFormat() disk.Format {
	if f, ok := disk.FormatForPath(t.Output); ok {
		return f
	}
	return disk.D64
}

// validStartWord reports a word that can be typed as the start word.
func validStartWord(s string) bool {
	if s == "" || len(s) > 31 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] >= 0x7F {
			return false
		}
	}
	return true
}

func isDiskExt(ext string) bool { _, ok := disk.FormatForExt(ext); return ok }

// TapeFormat is "t64" or "tap" when the output of a disk target is a tape,
// else "".
func (t *Target) TapeFormat() string { return tapeExt(filepath.Ext(t.Output)) }

func tapeExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".t64":
		return "t64"
	case ".tap":
		return "tap"
	}
	return ""
}

// MaxDiskFiles bounds the files of one disk target (of the .d64 and .d71
// formats; a .d81 holds more).
const MaxDiskFiles = disk.MaxEntries

// Profile holds build settings that differ between debug and release.
type Profile struct {
	// Defines are numeric symbols handed to the assembler (name -> value).
	Defines map[string]int64 `toml:"defines"`
}

// Project is a validated project.
type Project struct {
	Root    string `toml:"-"` // absolute folder holding pagezero.toml
	Name    string `toml:"name"`
	Machine string `toml:"machine"`
	// Expansion is the RAM expansion of a VIC-20 project ("none", "3k",
	// "8k", "16k", "24k", "32k"); "none" when the file names none. Other
	// machines have none ("").
	Expansion      string `toml:"expansion"`
	DefaultProfile string `toml:"default_profile"`
	Targets        []Target
	Music          []Music
	Tiles          []Tiles
	// SIDChips are the base addresses of the SID chips besides the one at
	// $D400 that VICE gets for a run (see sidchips.go). Addresses only.
	SIDChips []int              `toml:"sid_chips"`
	Profiles map[string]Profile `toml:"profiles"`
	// Debug holds the debugger's settings (see debug.go).
	Debug Debug `toml:"debug"`
}

// rawProject mirrors the file; Targets uses the TOML name "targets".
type rawProject struct {
	Name           string             `toml:"name"`
	Machine        string             `toml:"machine"`
	Expansion      string             `toml:"expansion"`
	DefaultProfile string             `toml:"default_profile"`
	Targets        []Target           `toml:"targets"`
	Music          []Music            `toml:"music"`
	Tiles          []Tiles            `toml:"tiles"`
	SIDChips       []int              `toml:"sid_chips"`
	Profiles       map[string]Profile `toml:"profiles"`
	Debug          Debug              `toml:"debug"`
}

// Issue is one problem found in a project file.
type Issue struct {
	Field   string // dotted location such as "targets[0].output"; may be empty
	Message string
	// Key is the ID of a localized message for the issues PageZero words
	// itself (the cartridge fields) and Arg its value; Message is the English
	// text. Both are empty for other issues.
	Key, Arg string
	// Line and Col place a TOML syntax mistake (1-based); zero when unknown.
	Line, Col int
}

func (i Issue) String() string {
	if i.Field == "" {
		return i.Message
	}
	return i.Field + ": " + i.Message
}

// ValidationError lists every problem found in a project file.
type ValidationError struct{ Issues []Issue }

func (e *ValidationError) Error() string {
	var b strings.Builder
	for n, i := range e.Issues {
		if n > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(i.String())
	}
	return b.String()
}

// Load reads and validates dir/pagezero.toml.
func Load(dir string) (*Project, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	f, err := fsutil.OpenRegular(filepath.Join(root, FileName))
	if err != nil {
		return nil, &toolchain.Keyed{Key: "prj_open", Arg: err.Error(), Msg: "project: " + err.Error(), Cause: err}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, &toolchain.Keyed{Key: "prj_open", Arg: err.Error(), Msg: "project: " + err.Error(), Cause: err}
	}
	if len(data) > MaxFileSize {
		return nil, toolchain.NewKeyed("prj_too_big", fmt.Sprint(MaxFileSize), "project: %s is larger than %d bytes", FileName, MaxFileSize)
	}
	return Parse(data, root)
}

// Parse decodes and validates project data for the folder root, which must
// exist. Defaults are filled in.
func Parse(data []byte, root string) (*Project, error) {
	return parse(data, root, FoldCase())
}

var forbiddenKeys = map[string]bool{
	"program": true, "exe": true, "executable": true, "command": true, "cmd": true,
	"args": true, "arguments": true, "flags": true, "tool": true, "compiler": true,
	"script": true, "shell": true, "env": true, "emulator": true, "vice": true,
}

func parse(data []byte, root string, fold bool) (*Project, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("project: root must be an absolute path")
	}
	var raw rawProject
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&raw)
	if err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			msg := fmt.Sprintf("line %d: %s", pe.Position.Line, pe.Message)
			// Arg is "line:column" for the UI to say in its own language; the
			// English text of the TOML library stays in Message only.
			arg := fmt.Sprintf("%d:%d", pe.Position.Line, pe.Position.Col)
			return nil, &ValidationError{Issues: []Issue{{Message: msg, Key: "prj_syntax", Arg: arg, Line: pe.Position.Line, Col: pe.Position.Col}}}
		}
		return nil, &ValidationError{Issues: []Issue{{Message: err.Error(), Key: "prj_syntax", Arg: err.Error()}}}
	}
	var issues []Issue
	var unknown []string
	for _, k := range md.Undecoded() {
		unknown = append(unknown, k.String())
	}
	sort.Strings(unknown)
	for _, k := range unknown {
		leaf := k[strings.LastIndexByte(k, '.')+1:]
		msg, key := "unknown key", "prj_unknown_key"
		if forbiddenKeys[strings.ToLower(leaf)] {
			msg = "unknown key; a project cannot choose programs or command lines, set them in the user settings"
			key = "prj_forbidden_key"
		}
		issues = append(issues, Issue{Field: k, Message: msg, Key: key, Arg: k})
	}

	p := &Project{
		Root: root, Name: raw.Name, Machine: raw.Machine, Expansion: raw.Expansion, DefaultProfile: raw.DefaultProfile,
		Targets: raw.Targets, Music: raw.Music, Tiles: raw.Tiles, SIDChips: raw.SIDChips, Profiles: raw.Profiles,
		Debug: raw.Debug,
	}
	add := func(field, key, arg, format string, args ...any) {
		issues = append(issues, newIssue(field, key, arg, format, args...))
	}
	addErr := func(field string, err error) {
		issues = append(issues, errIssue(field, err))
	}

	if p.Name == "" {
		p.Name = filepath.Base(root)
	}
	if !validName(p.Name, 128, " ") {
		add("name", "prj_name", p.Name, "invalid project name")
	}
	if p.Machine == "" {
		p.Machine = machine.Default().ID
	}
	if m, ok := machine.Get(p.Machine); ok && !m.Runs {
		// The Plus/4 and the C128 are syntax for porting (BASIC 3.5, 7.0
		// through a dialect); nothing is built or run for them.
		add("machine", "prj_machine_syntax", fmt.Sprintf("%q", p.Machine), "machine %q is syntax only: projects build for %s; select its BASIC with a dialect", p.Machine, strings.Join(machine.IDs(), ", "))
	} else if !ok {
		add("machine", "prj_machine", fmt.Sprintf("%q (%s)", p.Machine, strings.Join(machine.IDs(), ", ")), "unknown machine %q (known: %s)", p.Machine, strings.Join(machine.IDs(), ", "))
	}
	checkExpansion(p, add)
	if p.DefaultProfile == "" {
		p.DefaultProfile = ProfileDebug
	}
	if p.DefaultProfile != ProfileDebug && p.DefaultProfile != ProfileRelease {
		add("default_profile", "prj_default_profile", "", "must be %q or %q", ProfileDebug, ProfileRelease)
	}
	if p.Profiles == nil {
		p.Profiles = map[string]Profile{}
	}
	names := make([]string, 0, len(p.Profiles))
	for n := range p.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		field := "profiles." + n
		if n != ProfileDebug && n != ProfileRelease {
			add(field, "prj_profile", n, "unknown profile (only %q and %q exist)", ProfileDebug, ProfileRelease)
			continue
		}
		defs := make([]string, 0, len(p.Profiles[n].Defines))
		for d := range p.Profiles[n].Defines {
			defs = append(defs, d)
		}
		sort.Strings(defs)
		for _, d := range defs {
			if !validIdent(d, 64) {
				add(field+".defines", "prj_define", fmt.Sprintf("%q", d), "invalid symbol name %q", d)
			}
		}
	}
	for _, n := range []string{ProfileDebug, ProfileRelease} {
		if _, ok := p.Profiles[n]; !ok {
			p.Profiles[n] = Profile{}
		}
	}

	if len(p.Targets) == 0 {
		add("targets", "prj_no_targets", "", "at least one target is required")
	}
	if len(p.Targets) > 64 {
		add("targets", "prj_many_targets", "64", "too many targets (limit 64)")
	}
	outputs := map[int]string{}
	for i := range p.Targets {
		t := &p.Targets[i]
		field := fmt.Sprintf("targets[%d]", i)
		if t.Name == "" {
			t.Name = defaultName
			if i > 0 {
				t.Name = fmt.Sprintf("%s%d", defaultName, i+1)
			}
		}
		if !validName(t.Name, 64, "") {
			add(field+".name", "prj_target_name", fmt.Sprintf("%q", t.Name), "invalid target name %q (letters, digits, '.', '_' and '-' only)", t.Name)
		}
		for j := 0; j < i; j++ {
			if samePath(p.Targets[j].Name, t.Name, fold) {
				add(field+".name", "prj_target_dup", fmt.Sprintf("%q", t.Name), "duplicate target name %q", t.Name)
			}
		}
		if t.Language == "" {
			t.Language = LangAuto
		}
		if _, isDisk := disk.FormatForExt(filepath.Ext(t.Output)); t.Language == LangAuto && (isDisk || tapeExt(filepath.Ext(t.Output)) != "") {
			t.Language = LangDisk
		}
		if t.Language == LangAuto && strings.EqualFold(filepath.Ext(t.Output), ".crt") {
			t.Language = LangCart
		}
		if t.Output == "" && validName(t.Name, 64, "") {
			t.Output = "build/" + t.Name + ".prg"
			if t.Language == LangDisk {
				t.Output = "build/" + t.Name + ".d64"
			}
			if t.Language == LangCart {
				t.Output = "build/" + t.Name + ".crt"
			}
			if t.Language == LangForth || t.Language == LangLogo || t.Language == LangComal || t.Language == LangPascal {
				t.Output = "build/" + t.Name + ".d64"
			}
		}
		switch t.Language {
		case LangAuto, LangASM, LangBASIC, LangSBASIC, LangC, LangProg8, LangTrse, LangDisk, LangCart, LangForth, LangLogo, LangComal, LangPascal:
		default:
			add(field+".language", "prj_language", fmt.Sprintf("%q", t.Language), "unknown language %q (auto, asm, basic, sbasic, c, prog8, trse, forth, logo, comal, pascal, disk, cart)", t.Language)
		}
		pasDialect := t.Language == LangPascal || t.Language == LangAuto && len(t.Sources) > 0 && strings.EqualFold(filepath.Ext(t.Sources[0]), ".pas")
		if t.Dialect != "" && pasDialect {
			if !pascal.ValidDialect(t.Dialect) {
				add(field+".dialect", "prj_dialect_pascal", fmt.Sprintf("%q", t.Dialect), "unknown Pascal dialect %q (oxford, pascal64)", t.Dialect)
			}
		} else if t.Dialect != "" {
			if _, ok := basic.DialectByID(t.Dialect); !ok {
				add(field+".dialect", "prj_dialect", fmt.Sprintf("%q", t.Dialect), "unknown BASIC dialect %q (v2, simons, tsb, tsbneo, basic35, basic7)", t.Dialect)
			} else if t.Language != LangBASIC && t.Language != LangAuto {
				add(field+".dialect", "prj_dialect_lang", "", "a dialect applies to language \"basic\" only")
			}
		}
		if t.BasicStart != 0 {
			if t.Language != LangBASIC && t.Language != LangAuto {
				add(field+".basic_start", "prj_basic_start_lang", "", "basic_start applies to language \"basic\" only")
			} else if t.BasicStart < 0x0400 || t.BasicStart > 0xfeff {
				add(field+".basic_start", "prj_basic_start", fmt.Sprint(t.BasicStart), "basic_start %d is outside $0400-$FEFF", t.BasicStart)
			}
		}
		if t.Assembler == "" {
			t.Assembler = "auto"
		}
		if !contains(Assemblers, t.Assembler) {
			add(field+".assembler", "prj_assembler", fmt.Sprintf("%q (%s)", t.Assembler, strings.Join(Assemblers, ", ")), "unknown assembler %q (%s)", t.Assembler, strings.Join(Assemblers, ", "))
		} else if t.Assembler != "auto" && (t.Language == LangBASIC || t.Language == LangSBASIC || t.Language == LangC || t.Language == LangProg8 || t.Language == LangTrse || t.Language == LangDisk || t.Language == LangCart || t.Language == LangForth || t.Language == LangLogo || t.Language == LangComal || t.Language == LangPascal) {
			add(field+".assembler", "prj_assembler_lang", fmt.Sprintf("%q", t.Language), "an assembler cannot be set for language %q", t.Language)
		}
		if t.Compiler == "" {
			t.Compiler = "auto"
		}
		if t.Optimize == "" {
			t.Optimize = "default"
		}
		mospeed := t.Compiler == CompilerMoSpeed && (t.Language == LangBASIC || t.Language == LangAuto)
		if !contains(Compilers, t.Compiler) && !mospeed {
			add(field+".compiler", "prj_compiler", fmt.Sprintf("%q (%s)", t.Compiler, strings.Join(Compilers, ", ")), "unknown compiler %q (%s)", t.Compiler, strings.Join(Compilers, ", "))
		}
		if !contains(Optimizations, t.Optimize) {
			add(field+".optimize", "prj_optimize", fmt.Sprintf("%q (%s)", t.Optimize, strings.Join(Optimizations, ", ")), "unknown optimization %q (%s)", t.Optimize, strings.Join(Optimizations, ", "))
		}
		if t.Language != LangC && t.Language != LangAuto {
			switch {
			case t.Compiler != "auto" && !mospeed:
				add(field+".compiler", "prj_compiler_lang", fmt.Sprintf("%q", t.Language), "a compiler cannot be set for language %q", t.Language)
			case t.Optimize != "default":
				add(field+".optimize", "prj_optimize_lang", "", "optimize applies to language \"c\" only")
			case len(t.IncludeDirs) > 0:
				add(field+".include_dirs", "prj_include_lang", "", "include_dirs applies to language \"c\" only")
			}
		}
		if len(t.IncludeDirs) > 64 {
			add(field+".include_dirs", "prj_include_many", "64", "too many include folders (limit 64)")
			t.IncludeDirs = t.IncludeDirs[:64]
		}
		for j, d := range t.IncludeDirs {
			df := fmt.Sprintf("%s.include_dirs[%d]", field, j)
			if _, err := resolveIn(root, d, fold); err != nil {
				addErr(df, err)
			}
		}

		if t.Loader != "" && t.Language != LangDisk {
			add(field+".loader", "prj_loader_lang", "", "loader applies to language \"disk\" only")
		} else if t.Loader == "" && t.loaderFieldsSet() {
			add(field, "prj_loader_fields", "", "parts, entry, resident_page, buffer_page, zero_page and squeeze need loader")
		}
		if t.Language == LangDisk {
			if len(t.Sources) > 0 {
				add(field+".sources", "prj_disk_sources", "", "a disk target has no sources; list targets in programs and data files in files")
				t.Sources = nil
			}
			checkDisk(t, field, root, fold, add, addErr)
		} else if t.DiskName != "" || t.DiskID != "" || t.Tracks != 0 || t.ErrorInfo || t.Interleave != 0 || t.TapeNTSC || len(t.Programs) > 0 || len(t.Files) > 0 {
			add(field, "prj_disk_fields", "", "disk_name, disk_id, tracks, error_info, interleave, tape_ntsc, programs and files apply to language \"disk\" only")
		}
		if t.Language == LangCart {
			if len(t.Sources) > 0 {
				add(field+".sources", KeyCartSources, "", "a cartridge target has no sources; list what goes in it in chips")
				t.Sources = nil
			}
			checkCart(t, field, root, fold, add, addErr)
		} else if t.CartType != "" || t.CartName != "" || len(t.Chips) > 0 || t.EAPI != "" {
			add(field, KeyCartFields, "", "cart_type, cart_name, chips and eapi apply to language \"cart\" only")
		}
		if t.Start != "" && (t.Language != LangForth && t.Language != LangLogo || !validStartWord(t.Start)) {
			add(field+".start", "prj_start", fmt.Sprintf("%q", t.Start), "start is one word (1 to 31 printable characters) and applies to languages \"forth\" and \"logo\" only")
		}
		if len(t.Sources) == 0 && t.Language != LangDisk && t.Language != LangCart {
			add(field+".sources", "prj_no_sources", "", "at least one source is required")
		}
		if len(t.Sources) > 256 {
			add(field+".sources", "prj_many_sources", "256", "too many sources (limit 256)")
			t.Sources = t.Sources[:256]
		}
		for j, s := range t.Sources {
			sf := fmt.Sprintf("%s.sources[%d]", field, j)
			if _, err := resolveIn(root, s, fold); err != nil {
				addErr(sf, err)
				continue
			}
			for k := 0; k < j; k++ {
				if samePath(t.Sources[k], s, fold) {
					add(sf, "prj_source_dup", fmt.Sprintf("%q", s), "duplicate source %q", s)
				}
			}
		}

		if t.Output != "" {
			if _, err := resolveIn(root, t.Output, fold); err != nil {
				addErr(field+".output", err)
			} else {
				switch ext := strings.ToLower(filepath.Ext(t.Output)); {
				case t.Language == LangDisk && !isDiskExt(ext) && tapeExt(ext) == "":
					add(field+".output", "prj_output_disk", "", "a disk target writes a .d64, .d71, .d81, .t64 or .tap file")
				case t.Language == LangCart && ext != ".crt":
					add(field+".output", "prj_output_cart", "", "a cartridge target writes a .crt file")
				case (t.Language == LangForth || t.Language == LangLogo) && ext != ".d64":
					add(field+".output", "prj_output_forth", "", "a forth target writes a .d64 file")
				case t.Language == LangComal && ext != ".d64":
					add(field+".output", "prj_output_comal", "", "a comal target writes a .d64 file")
				case t.Language == LangPascal && ext != ".d64":
					add(field+".output", "prj_output_pascal", "", "a pascal target writes a .d64 file")
				case t.Language != LangDisk && t.Language != LangCart && t.Language != LangForth && t.Language != LangLogo && t.Language != LangComal && t.Language != LangPascal && ext != ".prg":
					add(field+".output", "prj_output_ext", "", "only .prg outputs (.d64, .d71, .d81, .t64 or .tap for disk targets, .crt for cartridge targets) are supported")
				}
				for _, s := range t.Sources {
					if samePath(s, t.Output, fold) {
						add(field+".output", "prj_output_overwrites", fmt.Sprintf("%q", s), "the output overwrites the source %q", s)
					}
				}
				for j := 0; j < i; j++ {
					if o, ok := outputs[j]; ok && samePath(o, t.Output, fold) {
						add(field+".output", "prj_output_same", fmt.Sprintf("%q", p.Targets[j].Name), "same output as target %q", p.Targets[j].Name)
					}
				}
				outputs[i] = t.Output
			}
		}

		if t.Prog8c != "" {
			if !strings.EqualFold(filepath.Ext(t.Prog8c), ".jar") {
				add(field+".prog8c", "prj_prog8c", "", "only a .jar inside the project can be named here; set the program in the user's settings")
			} else if _, err := resolveIn(root, t.Prog8c, fold); err != nil {
				addErr(field+".prog8c", err)
			}
		}
		if len(t.MoSpeedOptions) > 0 && !mospeed {
			add(field+".mospeed_options", "prj_mospeed_lang", CompilerMoSpeed, "mospeed_options apply to a BASIC target with compiler = %q only", CompilerMoSpeed)
		}
		if len(t.MoSpeedOptions) > 64 {
			add(field+".mospeed_options", "prj_mospeed_many", "64", "too many options (limit 64)")
			t.MoSpeedOptions = t.MoSpeedOptions[:64]
		}
		for j, a := range t.MoSpeedOptions {
			if _, ok := toolchain.MoSpeedOption(a); !ok {
				add(fmt.Sprintf("%s.mospeed_options[%d]", field, j), "prj_mospeed_option", fmt.Sprintf("%q", a), "MOSpeed option %q is not allowed in a project file", a)
			}
		}
		checkPack(t, field, add)
		for j, a := range t.Prog8Args {
			if !toolchain.Prog8SafeFlag(a) {
				add(fmt.Sprintf("%s.prog8_args[%d]", field, j), "prj_prog8_arg", fmt.Sprintf("%q", a), "prog8c option %q is not allowed in a project file", a)
			}
		}

		for j, s := range t.Segments {
			sf := fmt.Sprintf("%s.segments[%d]", field, j)
			if !validName(s.Name, 64, "") {
				add(sf+".name", "prj_segment_name", fmt.Sprintf("%q", s.Name), "invalid segment name %q: use letters, digits, '.', '_' and '-' only (no spaces), at most 64 characters, not starting with '.' or '-'", s.Name)
			}
			for k := 0; k < j; k++ {
				if samePath(t.Segments[k].Name, s.Name, fold) {
					add(sf+".name", "prj_segment_dup", fmt.Sprintf("%q", s.Name), "duplicate segment name %q", s.Name)
				}
			}
			if s.Start < 0 || s.Start > 0xffff {
				add(sf+".start", "prj_segment_start", fmt.Sprint(s.Start), "address %d is outside 0-65535", s.Start)
			}
			if s.Size < 0 || s.Start >= 0 && s.Start <= 0xffff && s.Start+s.Size > 0x10000 {
				add(sf+".size", "prj_segment_size", fmt.Sprint(s.Size), "size %d does not fit in memory", s.Size)
			}
			for k := 0; k < j; k++ {
				o := t.Segments[k]
				if s.Size > 0 && o.Size > 0 && s.Start < o.Start+o.Size && o.Start < s.Start+s.Size {
					add(sf, "prj_segment_overlap", fmt.Sprintf("%q", o.Name), "overlaps segment %q", o.Name)
				}
			}
		}
	}
	checkLoaderTargets(p, fold, add)
	checkNeeds(p, add)
	checkDisk8(p, fold, add)
	checkMusic(p.Music, root, fold, add, addErr)
	checkTiles(p.Tiles, root, fold, add, addErr)
	checkSIDChips(p.SIDChips, add)
	checkDebug(&p.Debug, add, addErr)
	checkC64Only(p, add)
	for i := range p.Targets {
		t := &p.Targets[i]
		for j, pr := range t.Programs {
			f := fmt.Sprintf("targets[%d].programs[%d].target", i, j)
			ref, ok := p.target(pr.Target, fold)
			switch {
			case pr.Target == "":
				// reported by checkDisk
			case !ok:
				add(f, "prj_disk_no_target", fmt.Sprintf("%q", pr.Target), "no target %q", pr.Target)
			case ref.Language == LangDisk:
				add(f, "prj_disk_in_disk", fmt.Sprintf("%q", pr.Target), "target %q is a disk; a disk cannot hold a disk", pr.Target)
			case writesDisk(ref):
				add(f, "prj_loader_not_prg", fmt.Sprintf("%q", pr.Target), "target %q does not write a .prg program", pr.Target)
			}
		}
		for j, it := range t.Preload {
			f := fmt.Sprintf("targets[%d].preload[%d]", i, j)
			checkPreloadItem(it, f, add)
			if it.Bad || it.Data {
				continue
			}
			name := it.Target
			ref, ok := p.target(name, fold)
			switch {
			case !ok:
				add(f, "prj_disk_no_target", fmt.Sprintf("%q", name), "no target %q", name)
			case ref.Language == LangDisk || ref.Language == LangCart || writesDisk(ref):
				add(f, "prj_loader_not_prg", fmt.Sprintf("%q", name), "target %q does not write a .prg program", name)
			}
		}
		for j, in := range t.Chips {
			f := fmt.Sprintf("targets[%d].chips[%d].target", i, j)
			if in.Target == "" {
				continue // reported by checkCart
			}
			ref, ok := p.target(in.Target, fold)
			switch {
			case !ok:
				add(f, KeyCartTarget, in.Target, "no target %q", in.Target)
			case ref.Language == LangDisk || ref.Language == LangCart:
				add(f, KeyCartTarget, in.Target, "target %q is a disk or a cartridge, not a program", in.Target)
			case writesDisk(ref):
				add(f, KeyCartTarget, in.Target, "target %q writes a disk, not a program", in.Target)
			}
		}
	}
	if len(issues) > 0 {
		return nil, &ValidationError{Issues: issues}
	}
	return p, nil
}

// checkCart validates the cartridge fields of a target and fills in defaults.
// The targets the inputs name are checked once all targets are known.
func checkCart(t *Target, field, root string, fold bool, add addFunc, addErr func(field string, err error)) {
	if t.CartType == "" {
		t.CartType = string(cart.Kind8K)
	}
	kind, ok := cart.ParseKind(t.CartType)
	if !ok {
		names := make([]string, 0, 6)
		for _, k := range cart.Kinds() {
			names = append(names, string(k))
		}
		add(field+".cart_type", KeyCartType, t.CartType, fmt.Sprintf("unknown cartridge type %q (%s)", t.CartType, strings.Join(names, ", ")))
	}
	if t.CartName == "" {
		t.CartName = "PageZero"
		if _, err := cart.NewBuilder(cart.Kind8K, t.Name); err == nil {
			t.CartName = t.Name
		}
	}
	if _, err := cart.NewBuilder(cart.Kind8K, t.CartName); err != nil {
		add(field+".cart_name", KeyCartName, t.CartName, fmt.Sprintf("invalid cartridge name %q (up to %d printable ASCII characters)", t.CartName, cart.MaxNameLen))
	}
	if t.EAPI != "" {
		if ok && kind != cart.KindEasyFlash {
			add(field+".eapi", KeyCartEAPI, t.EAPI, "eapi applies to cart_type \"easyflash\" only")
		} else if _, err := resolveIn(root, t.EAPI, fold); err != nil {
			addErr(field+".eapi", err)
		}
	}
	if len(t.Chips) == 0 {
		add(field+".chips", KeyCartNoInput, "", "a cartridge target needs at least one entry in chips")
	}
	if len(t.Chips) > MaxCartInputs {
		add(field+".chips", KeyCartMany, fmt.Sprint(MaxCartInputs), fmt.Sprintf("too many chips entries (limit %d)", MaxCartInputs))
		return
	}
	for j := range t.Chips {
		in := &t.Chips[j]
		f := fmt.Sprintf("%s.chips[%d]", field, j)
		switch {
		case in.Target == "" && in.Path == "", in.Target != "" && in.Path != "":
			add(f, KeyCartInput, "", "name exactly one of target and path")
		case in.Path != "":
			if _, err := resolveIn(root, in.Path, fold); err != nil {
				addErr(f+".path", err)
			}
		}
		if in.Address < 0 || in.Address > 0xFFFF {
			add(f+".address", KeyCartAddress, fmt.Sprint(in.Address), fmt.Sprintf("address %d is outside 0-65535", in.Address))
		}
		if in.Offset < 0 || in.Length < 0 {
			add(f, KeyCartRange, fmt.Sprintf("%d, %d", in.Offset, in.Length), "offset and length must not be negative")
		}
		if in.Spread && in.Address != 0 {
			add(f+".address", KeyCartSpread, "address", "spread places each bank at the start of the chip: leave address out")
		}
		if ok && !in.Spread && in.Length > 0 {
			if limit := cart.Capacity(kind, in.Chip); limit > 0 && in.Length > limit {
				add(f+".length", KeyCartRange, fmt.Sprintf("%d (up to %d)", in.Length, limit),
					fmt.Sprintf("length %d is more than a chip of a %s cartridge holds (%d); use spread to fill several banks", in.Length, kind, limit))
			}
		}
		if ok {
			if in.Bank < 0 || in.Bank > cart.MaxBank(kind) {
				add(f+".bank", KeyCartBank, fmt.Sprintf("%d (0 to %d)", in.Bank, cart.MaxBank(kind)),
					fmt.Sprintf("bank %d does not exist in a %s cartridge (0 to %d)", in.Bank, kind, cart.MaxBank(kind)))
			}
			if in.Chip != "" {
				if _, _, has := cart.Window(kind, in.Chip); !has {
					add(f+".chip", KeyCartChip, in.Chip, fmt.Sprintf("a %s cartridge has no chip %q", kind, in.Chip))
				}
			}
		}
	}
}

// checkDisk validates the disk fields of a target and fills in defaults.
func checkDisk(t *Target, field, root string, fold bool, add addFunc, addErr func(field string, err error)) {
	if t.Loader != "" {
		checkLoader(t, field, root, fold, add, addErr)
		return
	}
	if t.TapeFormat() != "" {
		checkTape(t, field, root, fold, add, addErr)
		return
	}
	if t.TapeNTSC {
		add(field+".tape_ntsc", "prj_tape_ntsc", "", "tape_ntsc applies to a .tap output only")
	}
	if t.DiskName == "" {
		t.DiskName = t.Name
		if len(t.DiskName) > disk.MaxNameLen {
			t.DiskName = t.DiskName[:disk.MaxNameLen]
		}
	}
	if t.DiskID == "" {
		t.DiskID = "01"
	}
	format := t.DiskFormat()
	if t.Tracks == 0 {
		t.Tracks = format.DefaultTracks()
	}
	maxInter := disk.MaxInterleave(format)
	checkInter := func(f string, n int) {
		if n < 0 || n > maxInter {
			add(f, "prj_disk_interleave", fmt.Sprint(maxInter), "interleave must be 1 to %d", maxInter)
		}
	}
	checkInter(field+".interleave", t.Interleave)
	if _, err := disk.New(disk.Options{Name: t.DiskName, ID: t.DiskID, Tracks: t.Tracks, Format: format}); err != nil {
		switch {
		case errors.Is(err, disk.ErrBadTracks):
			addErr(field+".tracks", disk.Problem(err))
		case strings.HasPrefix(err.Error(), "disk ID"):
			addErr(field+".disk_id", disk.Problem(err))
		default:
			addErr(field+".disk_name", disk.Problem(err))
		}
	}
	if len(t.Programs)+len(t.Files) == 0 {
		add(field, "prj_disk_empty", "", "a disk target needs at least one entry in programs or files")
	}
	if max := disk.MaxFiles(format); len(t.Programs)+len(t.Files) > max {
		add(field, "prj_disk_many", fmt.Sprint(max), "too many files on a disk (limit %d)", max)
		return
	}
	names := map[string]string{}
	use := func(f, name string) {
		pn, err := disk.FileName(name)
		if err != nil {
			addErr(f, disk.Problem(err))
			return
		}
		if prev, dup := names[string(pn)]; dup {
			add(f, "prj_disk_name_used", fmt.Sprintf("%q (%s)", name, prev), "the name %q is already used by %s", name, prev)
			return
		}
		names[string(pn)] = f
	}
	for j := range t.Programs {
		pr := &t.Programs[j]
		f := fmt.Sprintf("%s.programs[%d]", field, j)
		if pr.Target == "" {
			add(f+".target", "prj_disk_target_required", "", "a target name is required")
			continue
		}
		if samePath(pr.Target, t.Name, fold) {
			add(f+".target", "prj_disk_self", "", "a disk cannot hold itself")
		}
		if pr.Name == "" {
			pr.Name = pr.Target
		}
		use(f+".name", pr.Name)
		checkInter(f+".interleave", pr.Interleave)
	}
	for j := range t.Files {
		df := &t.Files[j]
		f := fmt.Sprintf("%s.files[%d]", field, j)
		if _, err := resolveIn(root, df.Path, fold); err != nil {
			addErr(f+".path", err)
			continue
		}
		base := df.Path[strings.LastIndexByte(df.Path, '/')+1:]
		ext := strings.ToLower(filepath.Ext(base))
		if df.Name == "" {
			df.Name = strings.TrimSuffix(base, filepath.Ext(base))
		}
		if df.Type == "" {
			df.Type = "seq"
			if ext == ".prg" {
				df.Type = "prg"
			}
		}
		if _, ok := disk.ParseType(df.Type); !ok {
			add(f+".type", "prj_disk_type", fmt.Sprintf("%q", df.Type), "unknown file type %q (prg, seq, usr, del)", df.Type)
		}
		use(f+".name", df.Name)
		checkInter(f+".interleave", df.Interleave)
	}
}

// target finds a target by name.
func (p *Project) target(name string, fold bool) (*Target, bool) {
	for i := range p.Targets {
		if samePath(p.Targets[i].Name, name, fold) {
			return &p.Targets[i], true
		}
	}
	return nil, false
}

// Target returns the target with the given name.
func (p *Project) Target(name string) (*Target, bool) {
	for i := range p.Targets {
		if samePath(p.Targets[i].Name, name, FoldCase()) {
			return &p.Targets[i], true
		}
	}
	return nil, false
}

// Resolve turns a project-relative slash path into an absolute path, checking
// again (symbolic links can change after Load) that it stays inside the
// project folder.
func (p *Project) Resolve(rel string) (string, error) {
	return resolveIn(p.Root, rel, FoldCase())
}

// Rel turns an absolute path inside the project into a project-relative slash
// path, keeping the spelling of abs. It reports false for a path outside the
// project folder.
func (p *Project) Rel(abs string) (string, bool) {
	abs = filepath.Clean(abs)
	if !filepath.IsAbs(abs) {
		return "", false
	}
	fold := FoldCase()
	root := strings.Split(filepath.Clean(p.Root), string(filepath.Separator))
	path := strings.Split(abs, string(filepath.Separator))
	if len(path) <= len(root) {
		return "", false
	}
	for i, el := range root {
		if !samePath(el, path[i], fold) {
			return "", false
		}
	}
	return strings.Join(path[len(root):], "/"), true
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// validName accepts letters, digits, '.', '_', '-' and the extra characters.
func validName(s string, max int, extra string) bool {
	if s == "" || len(s) > max || s[0] == '.' || s[0] == '-' {
		return false
	}
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '.' || r == '_' || r == '-' || strings.ContainsRune(extra, r) || r > 0x7f && r != 0xfffd
		if !ok {
			return false
		}
	}
	return true
}

func validIdent(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

// addFunc records one issue of a project file: where it is, the ID of its
// localized message, the value of that message and the English text (a
// format with its arguments).
type addFunc func(field, key, arg, format string, args ...any)

// newIssue makes an issue. With no args the format is the text as it is.
func newIssue(field, key, arg, format string, args ...any) Issue {
	msg := format
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	}
	return Issue{Field: field, Message: msg, Key: key, Arg: arg}
}

// errIssue makes an issue of an error; a toolchain.Keyed error brings its own
// message ID and value.
func errIssue(field string, err error) Issue {
	var k *toolchain.Keyed
	if errors.As(err, &k) {
		return Issue{Field: field, Message: err.Error(), Key: k.Key, Arg: k.Arg}
	}
	return Issue{Field: field, Message: err.Error()}
}

// checkTape validates a target whose output is a .t64 or a .tap and fills in
// defaults. A tape holds PRG files only.
func checkTape(t *Target, field, root string, fold bool, add addFunc, addErr func(field string, err error)) {
	if t.DiskID != "" || t.Tracks != 0 || t.ErrorInfo || t.Interleave != 0 {
		add(field, "prj_tape_fields", "", "disk_id, tracks, error_info and interleave do not apply to a tape")
	}
	switch t.TapeFormat() {
	case "t64":
		if t.DiskName == "" {
			t.DiskName = t.Name
			if len(t.DiskName) > disk.MaxTapeName {
				t.DiskName = t.DiskName[:disk.MaxTapeName]
			}
		}
		if t.TapeNTSC {
			add(field+".tape_ntsc", "prj_tape_ntsc", "", "tape_ntsc applies to a .tap output only")
		}
		if _, err := disk.TapeName(t.DiskName); err != nil {
			addErr(field+".disk_name", disk.Problem(err))
		}
	case "tap":
		if t.DiskName != "" {
			add(field+".disk_name", "prj_tap_name", "", "a .tap has no tape name; disk_name applies to a .t64")
		}
	}
	if len(t.Programs)+len(t.Files) == 0 {
		add(field, "prj_tape_empty", "", "a tape target needs at least one entry in programs or files")
	}
	if max := MaxTapeFiles(t.TapeFormat()); len(t.Programs)+len(t.Files) > max {
		add(field, "prj_tape_many", fmt.Sprint(max), "too many files on a tape (limit %d)", max)
		return
	}
	names := map[string]string{}
	use := func(f, name string) {
		pn, err := disk.FileName(name)
		if err != nil {
			addErr(f, disk.Problem(err))
			return
		}
		if prev, dup := names[string(pn)]; dup {
			add(f, "prj_disk_name_used", fmt.Sprintf("%q (%s)", name, prev), "the name %q is already used by %s", name, prev)
			return
		}
		names[string(pn)] = f
	}
	for j := range t.Programs {
		pr := &t.Programs[j]
		f := fmt.Sprintf("%s.programs[%d]", field, j)
		if pr.Target == "" {
			add(f+".target", "prj_disk_target_required", "", "a target name is required")
			continue
		}
		if samePath(pr.Target, t.Name, fold) {
			add(f+".target", "prj_disk_self", "", "a disk cannot hold itself")
		}
		if pr.Name == "" {
			pr.Name = pr.Target
		}
		use(f+".name", pr.Name)
		if pr.Interleave != 0 {
			add(f+".interleave", "prj_tape_fields", "", "disk_id, tracks, error_info and interleave do not apply to a tape")
		}
	}
	for j := range t.Files {
		df := &t.Files[j]
		f := fmt.Sprintf("%s.files[%d]", field, j)
		if _, err := resolveIn(root, df.Path, fold); err != nil {
			addErr(f+".path", err)
			continue
		}
		base := df.Path[strings.LastIndexByte(df.Path, '/')+1:]
		if df.Name == "" {
			df.Name = strings.TrimSuffix(base, filepath.Ext(base))
		}
		if df.Type == "" {
			df.Type = "prg"
		}
		if !strings.EqualFold(df.Type, "prg") {
			add(f+".type", "prj_tape_type", fmt.Sprintf("%q", df.Type), "only PRG files can go on a tape, not %q", df.Type)
		}
		use(f+".name", df.Name)
		if df.Interleave != 0 {
			add(f+".interleave", "prj_tape_fields", "", "disk_id, tracks, error_info and interleave do not apply to a tape")
		}
	}
}

// MaxTapeFiles bounds the files of a tape target of the format ("t64" or
// "tap").
func MaxTapeFiles(format string) int {
	if format == "tap" {
		return disk.MaxTapeFiles
	}
	return disk.MaxT64Files
}

// writesDisk reports whether a target of the language writes a .d64 (Forth,
// Logo, COMAL and Pascal do) instead of a .prg: such a target cannot be a
// part of a disk, a tape or a cartridge.
func writesDisk(t *Target) bool {
	switch t.Language {
	case LangForth, LangLogo, LangComal, LangPascal:
		return true
	}
	return false
}
