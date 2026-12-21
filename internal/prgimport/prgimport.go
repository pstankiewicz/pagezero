// Package prgimport turns a C64 program file (.prg) into an editable,
// rebuildable PageZero project: the machine code is walked from its entry
// points (the SYS target of a BASIC stub, the load address, the vectors the
// code installs and, when a trace of the running program is given, every
// instruction that ran) and written as assembler source with labels, text
// and data rows; a pure BASIC program becomes a .bas file. Names of KERNAL
// routines and chip registers come from the memory documentation
// (internal/memdoc).
//
// The import is a guess about which bytes are code, and the guess can be
// wrong, but never in a way that changes the bytes: whatever is not known to
// be code is written as data, and an instruction an assembler would encode
// differently is written as its bytes. Verify builds the project and
// compares the result with the original program.
//
// Everything read from the program is bounded: the walks are linear in the
// size of the program (at most 64 KB) and no pattern matching of text is
// involved.
package prgimport

import (
	"errors"
	"fmt"
	"hash/crc32"
	"strings"

	"pagezero/internal/lang/basic"
	"pagezero/internal/m6502"
	"pagezero/internal/machine"
	"pagezero/internal/prginfo"
	"pagezero/internal/templates"
)

// The assemblers a project can be written for.
const (
	// Builtin is the assembler of PageZero (ACME syntax).
	Builtin = "zpasm"
	ACME    = "acme"
	Tass64  = "64tass"
)

// Assemblers lists the assemblers Options.Assembler takes.
var Assemblers = []string{Builtin, ACME, Tass64}

// Machines lists the machines Options.Machine takes.
var Machines = []string{machine.C64.ID, machine.VIC20ID, machine.Plus4ID, machine.C128ID, machine.X16ID}

// Kinds of project.
const (
	KindAsm   = "asm"
	KindBasic = "basic"
)

// Names of the files of a project.
const (
	MainAsm     = "src/main.asm"
	EquatesAsm  = "src/equates.asm"
	MainBasic   = "src/main.bas"
	ReadmeFile  = "README.md"
	maxProgram  = prginfo.MaxSize
	defaultName = "program"
)

// Errors of Convert; callers pick the message with errors.Is.
var (
	ErrTooShort  = errors.New("the file is shorter than a load address")
	ErrNoData    = errors.New("the file has a load address and nothing else")
	ErrTooBig    = errors.New("the file is larger than a C64 program can be")
	ErrAssembler = errors.New("unknown assembler")
	ErrMachine   = errors.New("unknown machine")
)

// Options say how a program is imported.
type Options struct {
	// Name is the name of the project; empty takes "program". It is made fit
	// to be a folder name (see ProjectName).
	Name string
	// Source is the file name of the program, for the comments.
	Source string
	// Assembler is Builtin (the default), ACME or Tass64; it matters for
	// machine code only.
	Assembler string
	// Machine is "" to guess it from the load address and the code, or one of
	// Machines.
	Machine string
	// Executed are addresses where an instruction was seen to run (see
	// Trace). They are taken as code for certain.
	Executed []uint16
	// Traced says a trace was made, for the note in the README, even when it
	// found nothing.
	Traced bool
	// TraceFailed says a trace was asked for and failed.
	TraceFailed bool
}

// Warning is something the import could not do or is not sure about. The
// IDs are stable; the UI has a message for each.
type Warning struct {
	ID   string
	N    int    // how many times it happened
	Addr uint16 // where it happened the first time
}

// Stats counts what was written.
type Stats struct {
	Instructions int
	CodeBytes    int
	DataBytes    int // all bytes not written as code, text included
	TextBytes    int
	Labels       int
	Equates      int
	RawCode      int // instructions written as bytes
	BasicLines   int
}

// File is one file of the project.
type File struct {
	Path string // project-relative, slash separated
	Data []byte
}

// Project is the result of an import: the files and what is known about them.
type Project struct {
	Name      string
	Kind      string // KindAsm or KindBasic
	Machine   string
	Expansion string // the VIC-20's RAM expansion
	Assembler string
	Dialect   string // the BASIC dialect of a .bas project ("" is V2 or the machine's own)
	Main      string // the file to open
	Files     []File
	Warnings  []Warning
	Stats     Stats

	Load     uint16
	Size     int // bytes of the original, with the load address
	CRC      uint32
	Entry    uint16 // where the program starts, when HasEntry
	HasEntry bool
	// Exact is set for a BASIC project whose listing was tokenized again to
	// the bytes of the original.
	Exact bool
	// Traced says the instructions of a trace were used.
	Traced bool
	// Original is the program as the project has to rebuild it (cut to what a
	// C64 can load).
	Original []byte
}

// ProjectName makes a folder name out of the name of a file: the extension
// goes, anything a project name may not have becomes an underscore.
func ProjectName(file string) string {
	if i := strings.LastIndexAny(file, `/\`); i >= 0 {
		file = file[i+1:]
	}
	if i := strings.LastIndexByte(file, '.'); i > 0 {
		file = file[:i]
	}
	var b strings.Builder
	n := 0
	for _, r := range file {
		if n >= templates.MaxNameLen {
			break
		}
		ok := r == '.' || r == '_' || r == '-' || r == ' ' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f && isLetter(r)
		if !ok {
			r = '_'
		}
		b.WriteRune(r)
		n++
	}
	name := strings.Trim(b.String(), " .-")
	for templates.ValidateName(name) != nil {
		if name == "" || name == defaultName {
			return defaultName
		}
		name = defaultName
	}
	return name
}

func isLetter(r rune) bool {
	return strings.ContainsRune("ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖØÙÚÛÜÝÞßàáâãäåæçèéêëìíîïðñòóôõöøùúûüýþÿĄąĆćĘęŁłŃńŚśŹźŻż", r)
}

// Convert reads a program file and makes the files of a project from it.
func Convert(prg []byte, o Options) (*Project, error) {
	if len(prg) < 2 {
		return nil, ErrTooShort
	}
	if len(prg) == 2 {
		return nil, ErrNoData
	}
	if len(prg) > maxProgram {
		return nil, ErrTooBig
	}
	asm := o.Assembler
	if asm == "" {
		asm = Builtin
	}
	if !contains(Assemblers, asm) {
		return nil, fmt.Errorf("%w %q", ErrAssembler, asm)
	}
	if o.Machine != "" && !contains(Machines, o.Machine) {
		return nil, fmt.Errorf("%w %q", ErrMachine, o.Machine)
	}
	name := o.Name
	if name == "" {
		name = defaultName
	}
	if templates.ValidateName(name) != nil {
		name = ProjectName(name)
	}

	info, err := prginfo.Analyze(prg)
	if err != nil {
		return nil, ErrTooShort
	}
	data := prg[2:]
	if room := 0x10000 - int(info.Load); len(data) > room {
		data = data[:room]
	}
	orig := append(append([]byte{}, prg[:2]...), data...)
	p := &Project{
		Name: name, Assembler: asm, Load: info.Load, Size: len(orig), CRC: crc32.ChecksumIEEE(orig),
		Original: orig, Traced: len(o.Executed) > 0,
	}
	if o.TraceFailed {
		p.Warnings = append(p.Warnings, Warning{ID: "trace_failed", N: 1})
	} else if o.Traced && len(o.Executed) == 0 {
		p.Warnings = append(p.Warnings, Warning{ID: "trace_empty", N: 1})
	}
	if info.Wrapped {
		p.Warnings = append(p.Warnings, Warning{ID: "wrapped", N: 1, Addr: info.Load})
	}
	load := int(info.Load)
	bl := scanBasic(data, load)
	isBasic := info.Basic && bl.End > 0

	// A program that is only BASIC becomes a .bas file; one with a SYS or
	// with bytes after its lines becomes assembler source.
	if isBasic && len(bl.Sys) == 0 && bl.End == len(data) {
		return convertBasic(p, o, orig, bl)
	}

	mach := o.Machine
	if mach == "" {
		mach = guessMachine(info.Load, isBasic, bl, data, o.Executed)
	}
	prof, _ := machine.Target(mach)
	cpu := m6502.NMOS6502
	if c, ok := m6502.ParseCPU(prof.CPU); ok && prof.CPU != "" {
		cpu = c
	}
	p.Machine = mach
	if mach == machine.VIC20ID {
		p.Expansion = vic20Expansion(info.Load)
	}

	an := newAnalysis(load, data, cpu)
	// What ran is code for certain; the entry points follow.
	var seen []int
	for _, a := range o.Executed {
		if off, ok := an.inRange(int(a)); ok {
			seen = append(seen, off)
		}
	}
	an.discover(seen, 0)
	var entries []int
	switch {
	case isBasic:
		for _, t := range bl.Sys {
			if off, ok := an.inRange(t); ok && off >= bl.End {
				entries = append(entries, off)
			} else {
				an.warn("entry_outside", t)
			}
		}
	default:
		entries = append(entries, 0)
		an.warn("entry_assumed", load)
	}
	if len(entries) > 0 {
		p.Entry, p.HasEntry = uint16(load+entries[0]), true
		an.labels[entries[0]] |= lEntry
		an.discover(entries, lLoc)
	} else if len(seen) == 0 {
		an.warn("no_entry", load)
	}

	r := &renderer{a: an, syn: acmeSyntax}
	if asm == Tass64 {
		r.syn = tassSyntax
	}
	r.names = map[int]string{}
	taken := map[string]bool{}
	for off, kinds := range an.labels {
		if kinds == 0 || an.kind[off] == kBody {
			continue
		}
		n := labelName(kinds, load+off)
		r.names[off] = n
		taken[n] = true
	}
	r.nm = newNamer(mach, taken)
	r.body()
	body := r.b.String()
	r.b.Reset()
	r.header(p, o, prof, bl, isBasic)
	r.b.WriteString(body)

	main := []byte(r.b.String())
	p.Files = append(p.Files, File{Path: MainAsm, Data: main})
	if eq := r.nm.equates(prof.Name); eq != nil {
		p.Files = append(p.Files, File{Path: EquatesAsm, Data: eq})
		p.Stats.Equates = len(r.nm.used)
	}
	p.Stats.Instructions, p.Stats.CodeBytes = r.stats.Instructions, r.stats.CodeBytes
	p.Stats.DataBytes, p.Stats.TextBytes = r.stats.DataBytes, r.stats.TextBytes
	p.Stats.Labels, p.Stats.RawCode = len(r.names), r.rawIns
	p.Stats.BasicLines = bl.Lines
	if r.rawIns > 0 {
		p.Warnings = append(p.Warnings, Warning{ID: "raw_code", N: r.rawIns})
	}
	for _, id := range an.order {
		p.Warnings = append(p.Warnings, *an.warns[id])
	}
	p.Kind, p.Main = KindAsm, MainAsm
	p.Files = append(p.Files, projectFiles(p, o)...)
	return p, nil
}

// header writes the comment lines, the include, the CPU and the origin.
func (r *renderer) header(p *Project, o Options, prof machine.Profile, bl basicLines, isBasic bool) {
	src := cleanSource(o.Source)
	r.line("; Imported from %s by PageZero: %d bytes, loads at $%04x.", src, p.Size, p.Load)
	r.line("; Which bytes are code was found by following the program from its")
	r.line("; entry points; everything else is data. See README.md.")
	if len(r.nm.used) > 0 {
		r.line("%s", r.syn.include("equates.asm"))
	}
	if prof.CPU == "65c02" {
		r.line("%s", r.syn.cpu("65c02"))
	}
	r.line("")
	r.line("* = $%04x", p.Load)
	if isBasic && bl.End > 0 {
		if text, err := basic.DetokenizeDialect(p.Original, nil); err == nil || len(text) > 0 {
			for _, l := range strings.Split(strings.TrimRight(string(text), "\n"), "\n") {
				r.line("; BASIC:%s", l)
			}
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// maxSource is the longest file name written into generated text.
const maxSource = 100

// cleanSource makes the name of the program file safe to write into a
// comment line or a Markdown code span: control characters, line separators
// and backticks become "_", and the length is capped. Unix file names may
// hold a line break, which would otherwise start a new line of the source.
func cleanSource(s string) string {
	if s == "" {
		return "a program file"
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= maxSource {
			b.WriteString("...")
			break
		}
		switch {
		case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0, r == 0x2028, r == 0x2029, r == '`', r == 0xfffd:
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
		n++
	}
	return b.String()
}
