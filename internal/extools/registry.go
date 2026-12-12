// Package extools is the list of every external program and data file
// PageZero can use (emulators, assemblers, compilers, Java, packers,
// trackers, language images, the HVSC folder), how each one is found, how
// its version is read, under which licence it is distributed and how a user
// can get it. The Tools window (package ui) shows this list; nothing here
// draws.
//
// Rules this package keeps:
//   - Nothing touches the network unless the user asked for an install, and
//     then only the one HTTPS address of the chosen recipe (see Fetch).
//   - Programs are started with an argument list, never through a shell.
//   - Every read of an external program's output is capped and parsed by a
//     hand-written linear scanner.
//   - Commercial software has no recipe at all: the user locates a copy they
//     own.
package extools

import (
	"runtime"
	"strings"
	"time"
)

// Group sorts the list of the window.
type Group string

// The groups, in display order.
const (
	GroupEmulator  Group = "emulator"
	GroupAssembler Group = "assembler"
	GroupCompiler  Group = "compiler"
	GroupRuntime   Group = "runtime"
	GroupSupport   Group = "support"
	GroupMusic     Group = "music"
	GroupData      Group = "data"
	GroupLanguage  Group = "language"
)

// Groups lists the groups in display order.
var Groups = []Group{GroupEmulator, GroupAssembler, GroupCompiler, GroupRuntime, GroupSupport, GroupMusic, GroupData, GroupLanguage}

// Kind is what the settings value names.
type Kind uint8

const (
	// KindProgram is an executable program.
	KindProgram Kind = iota
	// KindJar is a Java archive (run with the Java of tools.java).
	KindJar
	// KindFile is a data file: a cartridge or disk image.
	KindFile
	// KindFolder is a folder (the HVSC).
	KindFolder
)

// Access says whether a tool may be installed by PageZero.
type Access uint8

const (
	// Free software or freeware: it may have install recipes.
	Free Access = iota
	// LocateOnly is commercial or proprietary software: no recipe, the user
	// locates a copy they own.
	LocateOnly
)

// ProbeKind is how a tool is checked.
type ProbeKind uint8

const (
	// ProbeExec runs the program with Args and reads its version from the
	// output. The exit status is ignored when the output has a version
	// (some tools print their banner and exit 1).
	ProbeExec ProbeKind = iota
	// ProbeFile checks that the value names a regular file of at most
	// MaxSize bytes; nothing is run. Used for jars, images and GUI programs
	// that must not be started just to look at them.
	ProbeFile
	// ProbeFolder checks that the value names a folder that has Marker (or
	// Marker inside one of its sub-folders, for the HVSC parent folder).
	ProbeFolder
	// ProbeROM checks that the C64 VICE install has the KERNAL ROM.
	ProbeROM
)

// Probe says how to check a tool.
type Probe struct {
	Kind ProbeKind
	// Args are the arguments of ProbeExec.
	Args []string
	// Parse reads the version out of the (capped) output; "" when none.
	Parse func(out string) string
	// Timeout bounds a ProbeExec run (0: DefaultProbeTimeout).
	Timeout time.Duration
	// MaxSize bounds the file of ProbeFile (0: no file is too big).
	MaxSize int64
	// Marker is the entry a ProbeFolder folder must have.
	Marker string
	// NeedVersion: a program that prints no version is not the tool (the
	// macOS java stub).
	NeedVersion bool
}

// DefaultProbeTimeout bounds one version probe.
const DefaultProbeTimeout = 5 * time.Second

// Method is how a recipe installs.
type Method string

// The install methods.
const (
	Brew     Method = "brew"     // Homebrew, macOS
	Winget   Method = "winget"   // Windows Package Manager
	Scoop    Method = "scoop"    // Scoop, Windows (shown, not run: it is a PowerShell script)
	Apt      Method = "apt"      // Debian, Ubuntu (shown, not run: needs root)
	Dnf      Method = "dnf"      // Fedora (shown, not run: needs root)
	Download Method = "download" // an official HTTPS archive, checked against a pinned SHA-256
)

// Runs reports whether PageZero runs this method itself after the user
// confirms. The others are shown with a Copy Command button: apt and dnf
// need root, and PageZero never asks for a password or runs sudo; Scoop is
// a PowerShell script, and PageZero starts no shell.
func (m Method) Runs() bool { return m == Brew || m == Winget || m == Download }

// Format is the file type of a download.
type Format string

// The download formats.
const (
	FormatZip   Format = "zip"
	FormatTarGz Format = "tar.gz"
	FormatFile  Format = "file" // a single file, kept as it is
)

// Recipe is one way to install a tool on one OS.
type Recipe struct {
	Method Method
	// OS is a GOOS value ("darwin", "windows", "linux").
	OS string
	// Packages are the formula, package ID or package names. Scoop
	// packages may be "bucket/name"; Bucket then names the bucket to add.
	Packages []string
	Bucket   string
	// NoteKey is the i18n key of a note the confirmation shows (for example
	// that Debian's VICE has no ROMs); "" for none.
	NoteKey string
	// Download only: the pinned release.
	URL     string
	SHA256  string // lower-case hex
	Size    int64  // the exact size in bytes
	Version string
	Format  Format
	// Dir is the folder under the tools folder the release is unpacked in
	// (several tools of one archive share it, such as the VICE emulators).
	Dir string
	// Binary is the slash path, inside the unpacked folder, of the file the
	// settings key is set to.
	Binary string
	// SearchAfter are folders where the package manager puts the program
	// when they are not in PATH (keg-only Homebrew formulas, winget
	// portable packages): patterns with $HOME, %LOCALAPPDATA%,
	// %ProgramFiles% and * (see ExpandSearch).
	SearchAfter []string
	// Verified says how the recipe was checked (kept for the reviewers;
	// the window does not show it).
	Verified string
}

// Setting is the settings key of a tool: "tools.acme", "vice.c64",
// "trackers.goattracker.program".
type Setting string

// Tool is one entry of the list.
type Tool struct {
	// ID is the stable name ("vice_c64"); it is part of i18n keys
	// (xt_purpose_<id>).
	ID string
	// Name is the product name, never translated.
	Name  string
	Group Group
	Kind  Kind
	// Setting is where the path is kept in the user's settings.
	Setting Setting
	// Program is the plain name looked up in PATH when the setting is
	// empty ("" when the tool is never looked up in PATH).
	Program string
	Probe   Probe
	// MinVersion is the oldest version PageZero supports ("" for any).
	MinVersion string
	// Licence is a short licence text (an SPDX expression where one fits).
	Licence  string
	Homepage string
	Access   Access
	// WhereKey is the i18n key of where a legal copy can be had (locate
	// only); "" means "your own copy".
	WhereKey string
	// Needs lists the IDs of tools this one needs to run (Java).
	Needs   []string
	Recipes []Recipe
}

// ByID returns the tool with that ID.
func ByID(id string) (Tool, bool) {
	for _, t := range All() {
		if t.ID == id {
			return t, true
		}
	}
	return Tool{}, false
}

// BySetting returns the tool whose settings key is key ("vice.c64").
func BySetting(key string) (Tool, bool) {
	for _, t := range All() {
		if string(t.Setting) == key {
			return t, true
		}
	}
	return Tool{}, false
}

// RecipesFor returns the recipes of t for goos, in the order the window
// offers them: the ones PageZero runs (package manager first, then a
// download), then the ones it only shows.
func (t Tool) RecipesFor(goos string) []Recipe {
	if t.Access == LocateOnly {
		return nil
	}
	var run, show []Recipe
	for _, r := range t.Recipes {
		if r.OS != goos {
			continue
		}
		if r.Method.Runs() {
			run = append(run, r)
		} else {
			show = append(show, r)
		}
	}
	// A package manager before a download: it also updates the tool later.
	for i := 1; i < len(run); i++ {
		for j := i; j > 0 && run[j-1].Method == Download && run[j].Method != Download; j-- {
			run[j-1], run[j] = run[j], run[j-1]
		}
	}
	return append(run, show...)
}

// Recipes returns the recipes for the running OS.
func (t Tool) RecipesHere() []Recipe { return t.RecipesFor(runtime.GOOS) }

// Command returns the argument list a package manager recipe runs, without
// the program's path (argv[0] is the plain name: "brew"). Scoop recipes
// with a bucket give two commands. A download has none.
func (r Recipe) Commands() [][]string {
	switch r.Method {
	case Brew:
		return [][]string{append([]string{"brew", "install"}, r.Packages...)}
	case Winget:
		var out [][]string
		for _, p := range r.Packages {
			out = append(out, []string{"winget", "install", "--id", p, "--exact", "--source", "winget", "--disable-interactivity", "--accept-source-agreements"})
		}
		return out
	case Scoop:
		var out [][]string
		if r.Bucket != "" {
			out = append(out, []string{"scoop", "bucket", "add", r.Bucket})
		}
		return append(out, append([]string{"scoop", "install"}, r.Packages...))
	case Apt:
		return [][]string{append([]string{"sudo", "apt", "install"}, r.Packages...)}
	case Dnf:
		return [][]string{append([]string{"sudo", "dnf", "install"}, r.Packages...)}
	}
	return nil
}

// Display returns a command as a user would type it. It is only shown and
// copied; PageZero never hands it to a shell.
func Display(argv []string) string {
	var b strings.Builder
	for i, a := range argv {
		if i > 0 {
			b.WriteByte(' ')
		}
		if a == "" || strings.ContainsAny(a, " \t\"'$&|;<>()*?`\\") {
			b.WriteByte('"')
			b.WriteString(strings.ReplaceAll(a, `"`, `\"`))
			b.WriteByte('"')
			continue
		}
		b.WriteString(a)
	}
	return b.String()
}
