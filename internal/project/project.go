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
// A disk target (language "disk", or an output that ends in .d64) writes a
// .d64 image with the built-in disk writer. It lists the targets whose PRG goes
// on the disk and the data files, and needs no sources:
//
//	[[targets]]
//	name = "game"
//	output = "build/game.d64"
//	disk_name = "my game"          # default: the target name; up to 16 characters
//	disk_id = "01"                 # two characters
//	tracks = 35                    # 35 (default) or 40
//	programs = [{ target = "main", name = "game" }]   # name is optional
//	files = [{ path = "data/level1.bin", name = "level1", type = "seq" }]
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
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"pagezero/internal/disk"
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
	LangDisk    Language = "disk"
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
	// MoSpeedOptions are MOSpeed options ("nlangopt=false") for a BASIC
	// target whose compiler is "mospeed"; only those of
	// toolchain.MoSpeedOption are accepted.
	MoSpeedOptions []string `toml:"mospeed_options"`
	// The next five apply to disk targets (language "disk").
	DiskName string        `toml:"disk_name"` // default: the target name
	DiskID   string        `toml:"disk_id"`   // default "01"
	Tracks   int           `toml:"tracks"`    // 35 (default) or 40
	Programs []DiskProgram `toml:"programs"`  // PRG outputs of other targets
	Files    []DiskFile    `toml:"files"`     // data files of the project
}

// DiskProgram puts the PRG of another target on a disk.
type DiskProgram struct {
	Target string `toml:"target"`
	Name   string `toml:"name"` // name on the disk; default: the target name
}

// DiskFile puts a project file on a disk.
type DiskFile struct {
	Path string `toml:"path"`
	Name string `toml:"name"` // name on the disk; default: the file name without its extension
	Type string `toml:"type"` // prg, seq, usr or del; default prg for .prg files, else seq
}

// MaxDiskFiles bounds the files of one disk target.
const MaxDiskFiles = disk.MaxEntries

// Profile holds build settings that differ between debug and release.
type Profile struct {
	// Defines are numeric symbols handed to the assembler (name -> value).
	Defines map[string]int64 `toml:"defines"`
}

// Project is a validated project.
type Project struct {
	Root           string `toml:"-"` // absolute folder holding pagezero.toml
	Name           string `toml:"name"`
	Machine        string `toml:"machine"`
	DefaultProfile string `toml:"default_profile"`
	Targets        []Target
	Profiles       map[string]Profile `toml:"profiles"`
}

// rawProject mirrors the file; Targets uses the TOML name "targets".
type rawProject struct {
	Name           string             `toml:"name"`
	Machine        string             `toml:"machine"`
	DefaultProfile string             `toml:"default_profile"`
	Targets        []Target           `toml:"targets"`
	Profiles       map[string]Profile `toml:"profiles"`
}

// Issue is one problem found in a project file.
type Issue struct {
	Field   string // dotted location such as "targets[0].output"; may be empty
	Message string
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
	f, err := os.Open(filepath.Join(root, FileName))
	if err != nil {
		return nil, fmt.Errorf("project: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("project: %w", err)
	}
	if len(data) > MaxFileSize {
		return nil, fmt.Errorf("project: %s is larger than %d bytes", FileName, MaxFileSize)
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
			return nil, &ValidationError{Issues: []Issue{{Message: fmt.Sprintf("line %d: %s", pe.Position.Line, pe.Message)}}}
		}
		return nil, &ValidationError{Issues: []Issue{{Message: err.Error()}}}
	}
	var issues []Issue
	var unknown []string
	for _, k := range md.Undecoded() {
		unknown = append(unknown, k.String())
	}
	sort.Strings(unknown)
	for _, k := range unknown {
		leaf := k[strings.LastIndexByte(k, '.')+1:]
		msg := "unknown key"
		if forbiddenKeys[strings.ToLower(leaf)] {
			msg = "unknown key; a project cannot choose programs or command lines, set them in the user settings"
		}
		issues = append(issues, Issue{Field: k, Message: msg})
	}

	p := &Project{
		Root: root, Name: raw.Name, Machine: raw.Machine, DefaultProfile: raw.DefaultProfile,
		Targets: raw.Targets, Profiles: raw.Profiles,
	}
	add := func(field, format string, args ...any) {
		issues = append(issues, Issue{Field: field, Message: fmt.Sprintf(format, args...)})
	}

	if p.Name == "" {
		p.Name = filepath.Base(root)
	}
	if !validName(p.Name, 128, " ") {
		add("name", "invalid project name")
	}
	if p.Machine == "" {
		p.Machine = machine.Default().ID
	}
	if _, ok := machine.Get(p.Machine); !ok {
		add("machine", "unknown machine %q (known: %s)", p.Machine, strings.Join(machine.IDs(), ", "))
	}
	if p.DefaultProfile == "" {
		p.DefaultProfile = ProfileDebug
	}
	if p.DefaultProfile != ProfileDebug && p.DefaultProfile != ProfileRelease {
		add("default_profile", "must be %q or %q", ProfileDebug, ProfileRelease)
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
			add(field, "unknown profile (only %q and %q exist)", ProfileDebug, ProfileRelease)
			continue
		}
		defs := make([]string, 0, len(p.Profiles[n].Defines))
		for d := range p.Profiles[n].Defines {
			defs = append(defs, d)
		}
		sort.Strings(defs)
		for _, d := range defs {
			if !validIdent(d, 64) {
				add(field+".defines", "invalid symbol name %q", d)
			}
		}
	}
	for _, n := range []string{ProfileDebug, ProfileRelease} {
		if _, ok := p.Profiles[n]; !ok {
			p.Profiles[n] = Profile{}
		}
	}

	if len(p.Targets) == 0 {
		add("targets", "at least one target is required")
	}
	if len(p.Targets) > 64 {
		add("targets", "too many targets (limit 64)")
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
			add(field+".name", "invalid target name %q (letters, digits, '.', '_' and '-' only)", t.Name)
		}
		for j := 0; j < i; j++ {
			if samePath(p.Targets[j].Name, t.Name, fold) {
				add(field+".name", "duplicate target name %q", t.Name)
			}
		}
		if t.Language == "" {
			t.Language = LangAuto
		}
		if t.Language == LangAuto && strings.EqualFold(filepath.Ext(t.Output), ".d64") {
			t.Language = LangDisk
		}
		if t.Output == "" && validName(t.Name, 64, "") {
			t.Output = "build/" + t.Name + ".prg"
			if t.Language == LangDisk {
				t.Output = "build/" + t.Name + ".d64"
			}
		}
		switch t.Language {
		case LangAuto, LangASM, LangBASIC, LangSBASIC, LangC, LangProg8, LangDisk:
		default:
			add(field+".language", "unknown language %q (auto, asm, basic, sbasic, c, prog8, disk)", t.Language)
		}
		if t.Assembler == "" {
			t.Assembler = "auto"
		}
		if !contains(Assemblers, t.Assembler) {
			add(field+".assembler", "unknown assembler %q (%s)", t.Assembler, strings.Join(Assemblers, ", "))
		} else if t.Assembler != "auto" && (t.Language == LangBASIC || t.Language == LangSBASIC || t.Language == LangC || t.Language == LangProg8 || t.Language == LangDisk) {
			add(field+".assembler", "an assembler cannot be set for language %q", t.Language)
		}
		if t.Compiler == "" {
			t.Compiler = "auto"
		}
		if t.Optimize == "" {
			t.Optimize = "default"
		}
		mospeed := t.Compiler == CompilerMoSpeed && (t.Language == LangBASIC || t.Language == LangAuto)
		if !contains(Compilers, t.Compiler) && !mospeed {
			add(field+".compiler", "unknown compiler %q (%s)", t.Compiler, strings.Join(Compilers, ", "))
		}
		if !contains(Optimizations, t.Optimize) {
			add(field+".optimize", "unknown optimization %q (%s)", t.Optimize, strings.Join(Optimizations, ", "))
		}
		if t.Language != LangC && t.Language != LangAuto {
			switch {
			case t.Compiler != "auto" && !mospeed:
				add(field+".compiler", "a compiler cannot be set for language %q", t.Language)
			case t.Optimize != "default":
				add(field+".optimize", "optimize applies to language \"c\" only")
			case len(t.IncludeDirs) > 0:
				add(field+".include_dirs", "include_dirs applies to language \"c\" only")
			}
		}
		if len(t.IncludeDirs) > 64 {
			add(field+".include_dirs", "too many include folders (limit 64)")
			t.IncludeDirs = t.IncludeDirs[:64]
		}
		for j, d := range t.IncludeDirs {
			df := fmt.Sprintf("%s.include_dirs[%d]", field, j)
			if _, err := resolveIn(root, d, fold); err != nil {
				add(df, "%v", err)
			}
		}

		if t.Language == LangDisk {
			if len(t.Sources) > 0 {
				add(field+".sources", "a disk target has no sources; list targets in programs and data files in files")
				t.Sources = nil
			}
			checkDisk(t, field, root, fold, add)
		} else if t.DiskName != "" || t.DiskID != "" || t.Tracks != 0 || len(t.Programs) > 0 || len(t.Files) > 0 {
			add(field, "disk_name, disk_id, tracks, programs and files apply to language \"disk\" only")
		}
		if len(t.Sources) == 0 && t.Language != LangDisk {
			add(field+".sources", "at least one source is required")
		}
		if len(t.Sources) > 256 {
			add(field+".sources", "too many sources (limit 256)")
			t.Sources = t.Sources[:256]
		}
		for j, s := range t.Sources {
			sf := fmt.Sprintf("%s.sources[%d]", field, j)
			if _, err := resolveIn(root, s, fold); err != nil {
				add(sf, "%v", err)
				continue
			}
			for k := 0; k < j; k++ {
				if samePath(t.Sources[k], s, fold) {
					add(sf, "duplicate source %q", s)
				}
			}
		}

		if t.Output != "" {
			if _, err := resolveIn(root, t.Output, fold); err != nil {
				add(field+".output", "%v", err)
			} else {
				switch ext := strings.ToLower(filepath.Ext(t.Output)); {
				case t.Language == LangDisk && ext != ".d64":
					add(field+".output", "a disk target writes a .d64 file")
				case t.Language != LangDisk && ext != ".prg":
					add(field+".output", "only .prg outputs (and .d64 for disk targets) are supported yet")
				}
				for _, s := range t.Sources {
					if samePath(s, t.Output, fold) {
						add(field+".output", "the output overwrites the source %q", s)
					}
				}
				for j := 0; j < i; j++ {
					if o, ok := outputs[j]; ok && samePath(o, t.Output, fold) {
						add(field+".output", "same output as target %q", p.Targets[j].Name)
					}
				}
				outputs[i] = t.Output
			}
		}

		if t.Prog8c != "" {
			if !strings.EqualFold(filepath.Ext(t.Prog8c), ".jar") {
				add(field+".prog8c", "only a .jar inside the project can be named here; set the program in the user's settings")
			} else if _, err := resolveIn(root, t.Prog8c, fold); err != nil {
				add(field+".prog8c", "%v", err)
			}
		}
		if len(t.MoSpeedOptions) > 0 && !mospeed {
			add(field+".mospeed_options", "mospeed_options apply to a BASIC target with compiler = %q only", CompilerMoSpeed)
		}
		if len(t.MoSpeedOptions) > 64 {
			add(field+".mospeed_options", "too many options (limit 64)")
			t.MoSpeedOptions = t.MoSpeedOptions[:64]
		}
		for j, a := range t.MoSpeedOptions {
			if _, ok := toolchain.MoSpeedOption(a); !ok {
				add(fmt.Sprintf("%s.mospeed_options[%d]", field, j), "MOSpeed option %q is not allowed in a project file", a)
			}
		}
		for j, a := range t.Prog8Args {
			if !toolchain.Prog8SafeFlag(a) {
				add(fmt.Sprintf("%s.prog8_args[%d]", field, j), "prog8c option %q is not allowed in a project file", a)
			}
		}

		for j, s := range t.Segments {
			sf := fmt.Sprintf("%s.segments[%d]", field, j)
			if !validName(s.Name, 64, "") {
				add(sf+".name", "invalid segment name %q", s.Name)
			}
			for k := 0; k < j; k++ {
				if samePath(t.Segments[k].Name, s.Name, fold) {
					add(sf+".name", "duplicate segment name %q", s.Name)
				}
			}
			if s.Start < 0 || s.Start > 0xffff {
				add(sf+".start", "address %d is outside 0-65535", s.Start)
			}
			if s.Size < 0 || s.Start >= 0 && s.Start <= 0xffff && s.Start+s.Size > 0x10000 {
				add(sf+".size", "size %d does not fit in memory", s.Size)
			}
			for k := 0; k < j; k++ {
				o := t.Segments[k]
				if s.Size > 0 && o.Size > 0 && s.Start < o.Start+o.Size && o.Start < s.Start+s.Size {
					add(sf, "overlaps segment %q", o.Name)
				}
			}
		}
	}
	for i := range p.Targets {
		t := &p.Targets[i]
		for j, pr := range t.Programs {
			f := fmt.Sprintf("targets[%d].programs[%d].target", i, j)
			ref, ok := p.target(pr.Target, fold)
			switch {
			case pr.Target == "":
				// reported by checkDisk
			case !ok:
				add(f, "no target %q", pr.Target)
			case ref.Language == LangDisk:
				add(f, "target %q is a disk; a disk cannot hold a disk", pr.Target)
			}
		}
	}
	if len(issues) > 0 {
		return nil, &ValidationError{Issues: issues}
	}
	return p, nil
}

// checkDisk validates the disk fields of a target and fills in defaults.
func checkDisk(t *Target, field, root string, fold bool, add func(field, format string, args ...any)) {
	if t.DiskName == "" {
		t.DiskName = t.Name
		if len(t.DiskName) > disk.MaxNameLen {
			t.DiskName = t.DiskName[:disk.MaxNameLen]
		}
	}
	if t.DiskID == "" {
		t.DiskID = "01"
	}
	if t.Tracks == 0 {
		t.Tracks = disk.Tracks35
	}
	if _, err := disk.New(disk.Options{Name: t.DiskName, ID: t.DiskID, Tracks: t.Tracks}); err != nil {
		switch {
		case errors.Is(err, disk.ErrBadTracks):
			add(field+".tracks", "%v", err)
		case strings.HasPrefix(err.Error(), "disk ID"):
			add(field+".disk_id", "%v", err)
		default:
			add(field+".disk_name", "%v", err)
		}
	}
	if len(t.Programs)+len(t.Files) == 0 {
		add(field, "a disk target needs at least one entry in programs or files")
	}
	if len(t.Programs)+len(t.Files) > MaxDiskFiles {
		add(field, "too many files on a disk (limit %d)", MaxDiskFiles)
		return
	}
	names := map[string]string{}
	use := func(f, name string) {
		pn, err := disk.FileName(name)
		if err != nil {
			add(f, "%v", err)
			return
		}
		if prev, dup := names[string(pn)]; dup {
			add(f, "the name %q is already used by %s", name, prev)
			return
		}
		names[string(pn)] = f
	}
	for j := range t.Programs {
		pr := &t.Programs[j]
		f := fmt.Sprintf("%s.programs[%d]", field, j)
		if pr.Target == "" {
			add(f+".target", "a target name is required")
			continue
		}
		if samePath(pr.Target, t.Name, fold) {
			add(f+".target", "a disk cannot hold itself")
		}
		if pr.Name == "" {
			pr.Name = pr.Target
		}
		use(f+".name", pr.Name)
	}
	for j := range t.Files {
		df := &t.Files[j]
		f := fmt.Sprintf("%s.files[%d]", field, j)
		if _, err := resolveIn(root, df.Path, fold); err != nil {
			add(f+".path", "%v", err)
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
			add(f+".type", "unknown file type %q (prg, seq, usr, del)", df.Type)
		}
		use(f+".name", df.Name)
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
