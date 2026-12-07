package debuginfo

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

// Prog8 line mapping.
//
// prog8c writes the generated 64tass assembly with a comment before the code
// of every source line:
//
//	<TAB>; source: <file>:<line>   <text of the line>
//
// (AsmGen6502Internal.outputSourceLine in Prog8's source; verified from the
// source, not from running prog8c). The comment is repeated only when the
// line changes, so it applies to every assembly line up to the next comment.
// 64tass's listing (with --line-numbers) gives the address of each assembly
// line, so the two files together give the addresses of each .p8 line.

const prog8Marker = "; source: "

// prog8Library starts the source names of prog8c's built-in library modules
// ("library:/prog8lib/c64/syslib.p8"), which are not files of the project.
const prog8Library = "library:"

// Prog8Map is the table of "; source:" comments of one generated assembly
// file: which .p8 line each assembly line belongs to.
type Prog8Map struct {
	marks []prog8Mark // in assembly line order
	files []string
}

type prog8Mark struct {
	asmLine int32
	file    int32
	line    int32
}

// ParseProg8Asm reads the generated assembly. Lines that are not source
// comments are ignored; a comment that does not parse is ignored.
func ParseProg8Asm(data []byte) *Prog8Map {
	m := &Prog8Map{}
	idx := map[string]int32{}
	eachLine(data, func(n int, line []byte) bool {
		t := bytes.TrimLeft(line, " \t")
		rest, ok := bytes.CutPrefix(t, []byte(prog8Marker))
		if !ok {
			return true
		}
		file, ln, ok := prog8SourceRef(rest)
		if !ok {
			return true
		}
		if len(m.marks) >= MaxEntries {
			return false
		}
		id, seen := idx[file]
		if !seen {
			if len(m.files) >= MaxFiles {
				return true
			}
			id = int32(len(m.files))
			m.files = append(m.files, file)
			idx[file] = id
		}
		m.marks = append(m.marks, prog8Mark{asmLine: int32(n), file: id, line: int32(ln)})
		return true
	})
	return m
}

// prog8SourceRef splits "<file>:<line>   <text>" (the text is optional). The
// file is up to the first ':' that is followed by digits and then by a blank
// or the end, so a drive letter ("C:\x\a.p8:12") does not end it.
func prog8SourceRef(s []byte) (file string, line int, ok bool) {
	for i := 1; i < len(s); i++ {
		if s[i] != ':' {
			continue
		}
		j := i + 1
		for j < len(s) && isDigit(s[j]) {
			j++
		}
		if j == i+1 || (j < len(s) && !isSpace(s[j])) {
			continue
		}
		n, good := parseDec(s[i+1 : j])
		if !good || n < 1 {
			return "", 0, false
		}
		if i > maxPath {
			return "", 0, false
		}
		return string(s[:i]), n, true
	}
	return "", 0, false
}

// Len is the number of source comments found.
func (m *Prog8Map) Len() int { return len(m.marks) }

// At returns the source file (as written by prog8c) and line of an assembly
// line (1-based). ok is false when no source comment comes before it.
func (m *Prog8Map) At(asmLine int) (file string, line int, ok bool) {
	i := sort.Search(len(m.marks), func(i int) bool { return int(m.marks[i].asmLine) > asmLine })
	if i == 0 {
		return "", 0, false
	}
	k := m.marks[i-1]
	return m.files[k.file], int(k.line), true
}

// ParseProg8 reads the generated assembly together with the 64tass listing
// of that same file (made with -L and --line-numbers) and adds the address
// range of every .p8 line to the Builder. Only code is mapped: data bytes
// (variables, strings) would be wrongly given to the last source line before
// them. Code before the first source comment (the BASIC stub, the entry
// point), code of prog8c's library modules ("library:/...") and code of
// files outside the project is not mapped.
func (b *Builder) ParseProg8(asm, listing []byte) {
	m := ParseProg8Asm(asm)
	if m.Len() == 0 {
		b.Warn("Prog8: the generated assembly has no \"; source:\" comments, so .p8 lines cannot be mapped to addresses")
		return
	}
	mainFile, cur := "", ""
	prev := -1
	var prevFile string
	var prevLine int
	skipped := eachLine(listing, func(_ int, line []byte) bool {
		if name, ok := tassFile(line); ok {
			cur = name
			if mainFile == "" {
				mainFile = name
			}
			prev = -1
			return true
		}
		if cur == "" || cur != mainFile {
			return true // lines of other files are not the generated source
		}
		ln, kind, addr, size, ok := tassLine(line)
		if !ok {
			return true
		}
		if ln == 0 { // more bytes of the previous line
			if prev >= 0 && b.ents[prev].end == addr {
				b.ents[prev].end = min(addr+size, 0x10000)
			}
			return true
		}
		p := prev
		prev = -1
		if kind != '.' {
			return true
		}
		file, pl, ok := m.At(ln)
		if !ok || strings.HasPrefix(file, prog8Library) {
			return true
		}
		if p >= 0 && file == prevFile && pl == prevLine && b.ents[p].end == addr {
			b.ents[p].end = min(addr+size, 0x10000)
			prev = p
			return true
		}
		if b.AddLine(Line{File: file, Line: pl, Start: addr, End: addr + size}) {
			prev = len(b.ents) - 1
			prevFile, prevLine = file, pl
		}
		return true
	})
	if skipped > 0 {
		b.Warn("Prog8: skipped overlong lines")
	}
}

// LoadProg8 reads the generated assembly and its listing from files; see
// ParseProg8. A failure is also noted as a warning in the Info.
func (b *Builder) LoadProg8(asmPath, listPath string) error {
	asm, err := ReadFile(asmPath)
	var list []byte
	if err == nil {
		list, err = ReadFile(listPath)
	}
	if err != nil {
		b.Warn(fmt.Sprintf("Prog8 line map: %v", err))
		return err
	}
	b.ParseProg8(asm, list)
	return nil
}
