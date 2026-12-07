package mcassist

import (
	"sort"
	"strings"
)

// What the checks need to know about the other files of a target: the names
// they define, the files they pull in, and whether one of them switches
// undocumented opcodes on. Scan reads these from one file; the caller
// (internal/build) joins the scans of a target's files into AsmOptions.External
// and AsmOptions.IllegalOK.

// MaxScanNames bounds the names one Scan returns.
const MaxScanNames = 20000

// MaxIncludes bounds the files one Scan names.
const MaxIncludes = 64

// Scan is what the target-wide checks need from one source file.
type Scan struct {
	Names    []string // labels and constants the file defines, sorted, without duplicates
	Includes []string // the source files it includes, as written (slashes as in the text)
	Illegal  bool     // it switches undocumented opcodes on for the assembler of d
}

// ScanAsm reads the names, includes and CPU directive of an assembler source.
func ScanAsm(src []byte, d Dialect) Scan {
	var sc Scan
	if len(src) > MaxBytes || len(src) == 0 {
		return sc
	}
	u := newUnit(src, AsmOptions{Dialect: d})
	for n := range u.defs {
		if len(sc.Names) >= MaxScanNames {
			break
		}
		sc.Names = append(sc.Names, n)
	}
	sort.Strings(sc.Names)
	sc.Illegal = u.enablesIllegal()
	for i := range u.lines {
		if len(sc.Includes) >= MaxIncludes {
			break
		}
		if p := includeOf(&u.lines[i]); p != "" {
			sc.Includes = append(sc.Includes, p)
		}
	}
	return sc
}

// includeOf is the file a line includes as source, "" for another line.
func includeOf(s *sline) string {
	w := firstWordAfterLabel(s)
	if w == "" {
		return ""
	}
	name := strings.ToLower(strings.TrimLeft(w, ".!#"))
	switch name {
	case "include", "source", "src", "import":
	default:
		return ""
	}
	i := strings.Index(s.code, w)
	if i < 0 {
		return ""
	}
	rest := s.code[i+len(w):]
	if name == "import" && w[0] != '#' {
		// KickAssembler: `.import source "x"`; binary, c64 and text files are data
		r := strings.TrimLeft(rest, " \t")
		if !strings.HasPrefix(strings.ToLower(r), "source") {
			return ""
		}
		rest = r[len("source"):]
	}
	a := strings.IndexByte(rest, '"')
	if a < 0 {
		return ""
	}
	b := strings.IndexByte(rest[a+1:], '"')
	if b <= 0 || b > 255 {
		return ""
	}
	return rest[a+1 : a+1+b]
}

// enablesIllegal reports a CPU directive that makes the assembler take the
// undocumented opcodes (checkIllegal's rule, per assembler).
func (u *unit) enablesIllegal() bool {
	switch u.opt.Dialect {
	case ACME:
		return u.hasDirective("cpu", "6510")
	case Tass64:
		return u.hasDirective("cpu", "6502i")
	case CA65:
		return u.hasDirective("setcpu", "6502x")
	}
	return false // KickAssembler and DASM take them by default: nothing to enable
}
