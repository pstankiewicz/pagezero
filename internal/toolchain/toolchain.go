// Package toolchain drives the external 6502 assemblers (ACME, 64tass,
// KickAssembler, ca65+ld65, DASM) and C compilers (cc65, llvm-mos, oscar64;
// see compilers.go): it detects which one a source is written
// for, builds the command lines, runs them with a timeout and an output limit,
// and turns what they print into validated diagnostics.
//
// Programs are never chosen here: the caller passes the resolved Programs
// (from the user's settings). Nothing from a project file reaches a command
// line except file paths that the project package has confined to the project
// folder and numeric symbol definitions.
package toolchain

import (
	"fmt"
	"sort"
	"strings"
)

// Kind identifies an assembler.
type Kind string

// The supported assemblers. The values are the identifiers used in project
// files and settings.
const (
	ACME    Kind = "acme"
	Tass64  Kind = "64tass"
	KickAss Kind = "kickass"
	CA65    Kind = "ca65"
	DASM    Kind = "dasm"
	// ZPAsm is the built-in assembler; the dialect is chosen from the
	// source. ZPAsmACME and ZPAsm64tass force the dialect.
	ZPAsm       Kind = "zpasm"
	ZPAsmACME   Kind = "zpasm-acme"
	ZPAsm64tass Kind = "zpasm-64tass"
)

// IsBuiltin reports whether k is the built-in assembler (any dialect).
func (k Kind) IsBuiltin() bool { return k == ZPAsm || k == ZPAsmACME || k == ZPAsm64tass }

// Severity of a diagnostic.
type Severity int

const (
	Error Severity = iota
	Warning
	Info
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	case Info:
		return "info"
	}
	return fmt.Sprintf("severity(%d)", int(s))
}

// Diagnostic is one message from a tool, validated and mapped into the project.
type Diagnostic struct {
	// File is the project-relative, slash-separated path the message refers to.
	// It is empty when the tool gave no place or named a file outside the
	// project (the message then carries the original name).
	File     string
	Line     int // 1-based; 0 when unknown
	Col      int // 1-based, in bytes of the line like the editor's offsets; 0 when unknown
	Severity Severity
	Message  string
	Tool     string // "acme", "64tass", "kickass", "ca65", "ld65", "dasm", "prog8c"
	// Key is the ID of a localized message for problems PageZero itself
	// reports (a missing tool); the UI shows it in the user's language with
	// Arg as {{.Value}}. Message is the English fallback. Empty for text
	// that comes from a tool.
	Key string
	Arg string
	// Where is the file the message is about when it lies outside the project
	// (File is empty then); the UI puts it in front of the translated text.
	Where string
}

// ArgSep separates the values in Arg of a message with several (see PackArgs).
const ArgSep = "\x1f"

// PackArgs joins message values into one Arg, so a Diagnostic stays comparable.
func PackArgs(args []string) string { return strings.Join(args, ArgSep) }

// ArgList returns the values packed in Arg (shown as {{.Arg1}}, {{.Arg2}} and
// so on; {{.Value}} is the whole Arg).
func (d Diagnostic) ArgList() []string {
	if d.Arg == "" {
		return nil
	}
	return strings.Split(d.Arg, ArgSep)
}

func (d Diagnostic) String() string {
	loc := d.File
	if d.Line > 0 {
		loc = fmt.Sprintf("%s:%d", loc, d.Line)
		if d.Col > 0 {
			loc = fmt.Sprintf("%s:%d", loc, d.Col)
		}
	}
	if loc != "" {
		loc += ": "
	}
	return fmt.Sprintf("%s%s: %s [%s]", loc, d.Severity, d.Message, d.Tool)
}

// Programs holds the resolved absolute paths of the external programs. An
// empty field means the program was not found.
type Programs struct {
	Acme       string
	Tass64     string
	Java       string
	KickAssJar string
	Ca65       string
	Ld65       string
	CC65Home   string // directory holding cfg/, lib/, asminc/, include/
	Dasm       string
	CC65       string // the cc65 compiler proper
	Oscar64    string
	LLVMMOS    string // mos-c64-clang
}

// Request describes one assembler run.
type Request struct {
	// Root is the absolute project folder; diagnostics are mapped into it.
	Root string
	// Sources are absolute paths, entry source first. Assemblers that take a
	// single file use Sources[0] (the rest are expected to be included by it);
	// ca65 assembles every file and links them in this order.
	Sources []string
	// Output is the absolute path of the .prg to write. Side files (labels,
	// listing, debug info) are written next to it.
	Output string
	// Defines are numeric symbols given on the command line.
	Defines map[string]int64
	// DebugInfo asks for debug information where the tool can write it.
	DebugInfo bool
	// FoldCase makes path mapping case-insensitive (Windows, macOS).
	FoldCase bool
	// CPU is the processor of the project's machine for the assemblers:
	// "65c02" (Commander X16) or empty for the 6502 (6510, 8502, 7501).
	// ACME, 64tass and ca65 get their CPU option from it; ca65 also links
	// for the cx16 target then.
	CPU string
	// The fields below are used by the C compilers only.
	//
	// Machine is the machine ID ("c64"); empty means "c64".
	Machine string
	// Optimize is how hard the compiler tries; the zero value is OptDefault.
	Optimize Optimize
	// IncludeDirs are absolute header search folders, in order.
	IncludeDirs []string
}

// Optimize is a compiler-independent optimisation request; every compiler
// maps it to its own flags.
type Optimize int

// The optimisation levels.
const (
	OptDefault Optimize = iota
	OptNone
	OptSize
	OptSpeed
)

// ParseOptimize converts the identifier used in project files.
func ParseOptimize(s string) (Optimize, bool) {
	switch s {
	case "", "default":
		return OptDefault, true
	case "none":
		return OptNone, true
	case "size":
		return OptSize, true
	case "speed":
		return OptSpeed, true
	}
	return OptDefault, false
}

// Command is one process to run.
type Command struct {
	Path string
	Args []string
	Dir  string
	Tool string // label for diagnostics
	// NeedsPrevious skips the command when an earlier command failed (a link
	// step after failed assembly steps); other commands always run so that all
	// errors are collected.
	NeedsPrevious bool
	// Env are extra "NAME=value" variables added to the environment.
	Env []string
}

// Artifacts lists the files a successful run writes. Empty means not written.
type Artifacts struct {
	PRG       string
	Labels    string // VICE monitor label file
	Listing   string // address per source line
	Symbols   string
	DebugInfo string
	Map       string
	// Asm lists the assembly the C compiler generated (one file per C source
	// for cc65 and llvm-mos, one for the whole program for oscar64), for the
	// 6502 code view.
	Asm []string
	// ELF is the linked ELF file with DWARF debug information (llvm-mos).
	ELF string
	// GeneratedAsm is the assembly a compiler wrote (Prog8).
	GeneratedAsm string
}

// Plan is what to run for a Request.
type Plan struct {
	Kind      Kind
	Steps     []Command
	Artifacts Artifacts
	// Dirs are directories (inside the project) to create before running.
	Dirs []string
}

// Adapter knows one assembler.
type Adapter interface {
	Kind() Kind
	// Name is the display name.
	Name() string
	// Plan builds the command lines or says why the tool cannot run.
	Plan(req Request, p Programs) (Plan, error)
	// Parse reads the combined output of one step run for tool (the Tool of
	// its Command) into validated diagnostics.
	Parse(tool, output string, m Mapper) []Diagnostic
}

var adapters = []Adapter{acmeAdapter{}, tassAdapter{}, kickAdapter{}, ca65Adapter{}, dasmAdapter{}}

// Adapters returns every adapter in a stable order (ACME, 64tass, KickAssembler,
// ca65, DASM).
func Adapters() []Adapter { return append([]Adapter(nil), adapters...) }

// ByKind returns the adapter for kind.
func ByKind(k Kind) (Adapter, bool) {
	for _, a := range adapters {
		if a.Kind() == k {
			return a, true
		}
	}
	return nil, false
}

// ParseKind converts a project/settings identifier to a Kind.
func ParseKind(s string) (Kind, bool) {
	k := Kind(s)
	if k.IsBuiltin() {
		return k, true
	}
	_, ok := ByKind(k)
	return k, ok
}

// Available reports which adapters can be planned with p, in adapter order.
func Available(p Programs) []Kind {
	var out []Kind
	for _, a := range adapters {
		if err := checkPrograms(a.Kind(), p); err == nil {
			out = append(out, a.Kind())
		}
	}
	return out
}

func checkPrograms(k Kind, p Programs) error {
	switch k {
	case ACME:
		if p.Acme == "" {
			return &CompilerProblem{ACME, PartTool, "ACME not found: locate it in the Tools window (Tools > Tools and Emulators) or put acme in PATH"}
		}
	case Tass64:
		if p.Tass64 == "" {
			return &CompilerProblem{Tass64, PartTool, "64tass not found: locate it in the Tools window (Tools > Tools and Emulators) or put 64tass in PATH"}
		}
	case KickAss:
		if p.KickAssJar == "" {
			return &CompilerProblem{KickAss, PartJar, "KickAssembler needs its jar: locate it in the Tools window (Tools > Tools and Emulators)"}
		}
		if p.Java == "" {
			return &CompilerProblem{KickAss, PartJava, "java not found: locate it in the Tools window (Tools > Tools and Emulators) or put java in PATH"}
		}
	case CA65:
		if p.Ca65 == "" || p.Ld65 == "" {
			return &CompilerProblem{CA65, PartBinutils, "ca65 and ld65 not found: locate it in the Tools window (Tools > Tools and Emulators) or put them in PATH"}
		}
		if p.CC65Home == "" {
			return &CompilerProblem{CA65, PartHome, "cc65 data directory not found: locate it in the Tools window (Tools > Tools and Emulators) or CC65_HOME"}
		}
	case DASM:
		if p.Dasm == "" {
			return &CompilerProblem{DASM, PartTool, "DASM not found: locate it in the Tools window (Tools > Tools and Emulators) or put dasm in PATH"}
		}
	default:
		return fmt.Errorf("unknown assembler %q", k)
	}
	return nil
}

// sortedDefines returns the defines as sorted name/value pairs so command
// lines are deterministic. Names must be identifiers (checked by the caller's
// project validation; re-checked here because they reach a command line).
func sortedDefines(d map[string]int64) ([]define, error) {
	out := make([]define, 0, len(d))
	for n, v := range d {
		if !isIdent(n) {
			return nil, fmt.Errorf("invalid symbol name %q", n)
		}
		out = append(out, define{n, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

type define struct {
	name  string
	value int64
}

func isIdent(s string) bool {
	if s == "" || len(s) > 64 {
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

// Keyed is an error that PageZero words itself (a bad project file, a failed
// build step). Key is the ID of its localized message and Arg the one value
// of that message ({{.Value}}); Msg is the English text, which Error returns.
// The UI shows it in the user's language wherever it finds one in an error
// chain (errors.As), so wrapping it with fmt.Errorf("...: %w", err) is fine.
type Keyed struct {
	Key, Arg, Msg string
	// Cause is the error behind it, if any; errors.Is and As look through it.
	Cause error
}

func (e *Keyed) Error() string { return e.Msg }
func (e *Keyed) Unwrap() error { return e.Cause }

// NewKeyed makes a Keyed error with the English text format and args.
func NewKeyed(key, arg, format string, args ...any) *Keyed {
	return &Keyed{Key: key, Arg: arg, Msg: fmt.Sprintf(format, args...)}
}
