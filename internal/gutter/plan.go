// Package gutter computes the info columns of the editor gutter for
// assembler files: the address, the 6502 cycles and the byte count of each
// source line, from a zpasm assembly of the unsaved buffers. It has no UI
// code. The Service assembles off the caller's goroutine, one job at a
// time, and publishes immutable Snapshots.
package gutter

import (
	"strings"

	"pagezero/internal/build"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// maxCandidates bounds how many entry sources are tried to find the one
// that includes a file.
const maxCandidates = 8

// Candidate is an entry source a file may be assembled from and the
// assembler kind that decides the dialect.
type Candidate struct {
	Entry string // project-relative, slash separated
	Kind  toolchain.Kind
}

// zpasmKind says how zpasm treats a target's assembler setting. ok is false
// when zpasm would not assemble the target: it names an assembler that has
// its own syntax (KickAssembler, ca65, DASM). A project that names ACME or
// 64tass gets zpasm in that dialect, as the spec says.
func zpasmKind(assembler string) (toolchain.Kind, bool) {
	switch assembler {
	case "", "auto", "zpasm":
		return toolchain.ZPAsm, true
	case "zpasm-acme", "acme":
		return toolchain.ZPAsmACME, true
	case "zpasm-64tass", "64tass":
		return toolchain.ZPAsm64tass, true
	}
	return "", false
}

// Candidates lists, in the order to try them, the entry sources that may
// assemble the project-relative file doc. A file that is itself the entry
// of a target is the only candidate. Otherwise the entries of the project's
// assembler targets come first (the file is probably included by one) and
// the file on its own is the last resort. owner, when not empty, is the
// entry that included doc the last time and goes first.
func Candidates(p *project.Project, doc, owner string) []Candidate {
	if p == nil || doc == "" {
		return nil
	}
	var entries []Candidate
	for i := range p.Targets {
		t := &p.Targets[i]
		if len(t.Sources) != 1 {
			continue // zpasm builds one entry source
		}
		abs, err := p.Resolve(t.Sources[0])
		if err != nil {
			continue
		}
		rel, ok := p.Rel(abs)
		if !ok {
			continue
		}
		lang := t.Language
		if lang == project.LangAuto {
			lang = build.LanguageOf(rel)
		}
		if lang != project.LangASM {
			continue
		}
		kind, ok := zpasmKind(t.Assembler)
		if !ok {
			continue
		}
		if sameFile(rel, doc) {
			return []Candidate{{Entry: doc, Kind: kind}}
		}
		entries = append(entries, Candidate{Entry: rel, Kind: kind})
	}
	var out []Candidate
	if owner != "" {
		for _, c := range entries {
			if c.Entry == owner {
				out = append(out, c)
			}
		}
	}
	for _, c := range entries {
		if len(out) >= maxCandidates {
			break
		}
		if c.Entry != owner {
			out = append(out, c)
		}
	}
	return append(out, Candidate{Entry: doc, Kind: toolchain.ZPAsm})
}

// sameFile compares two project-relative paths the way the OS does.
func sameFile(a, b string) bool {
	if project.FoldCase() {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// key is the map key of a project-relative path: folded to lower case where
// the file system ignores case, so that the name an include was written with
// finds the file of an open tab.
func key(rel string) string {
	if project.FoldCase() {
		return strings.ToLower(rel)
	}
	return rel
}

// ZPAsmKind is zpasmKind for other packages: the assembler kind zpasm
// assembles a target with, and false when the target's assembler has its own
// syntax (KickAssembler, ca65, DASM).
func ZPAsmKind(assembler string) (toolchain.Kind, bool) { return zpasmKind(assembler) }
