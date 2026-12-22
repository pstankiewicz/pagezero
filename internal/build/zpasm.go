package build

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
	"pagezero/internal/m6502"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
	"pagezero/internal/zpasm"
)

// maxZPAsmFile bounds one source file read for the built-in assembler.
const maxZPAsmFile = 4 << 20

// ZPAsmDialect picks the zpasm dialect for a source: the one the
// assembler it is written for would be (see toolchain.Detect); ACME syntax
// when nothing decides, except for the .tas suffix, which is 64tass's.
func ZPAsmDialect(kind toolchain.Kind, head, ext string) zpasm.Dialect {
	switch kind {
	case toolchain.ZPAsmACME:
		return zpasm.ACME
	case toolchain.ZPAsm64tass:
		return zpasm.Tass64
	}
	switch toolchain.Detect(head, ext) {
	case toolchain.Tass64:
		return zpasm.Tass64
	case toolchain.ACME:
		return zpasm.ACME
	}
	if ext == ".tas" {
		return zpasm.Tass64
	}
	return zpasm.ACME
}

// projectSource reads project files for zpasm. Every name goes through the
// project's own path check (symbolic links that lead out of the project are
// refused), and a file may not be larger than maxZPAsmFile.
type projectSource struct{ p *project.Project }

// ProjectSource returns the source reader a zpasm build uses for p: names
// are confined to the project and files are size-limited. The editor uses it
// for the files that have no unsaved buffer.
func ProjectSource(p *project.Project) zpasm.Source { return projectSource{p} }

// LanguageOf is the language a target with language "auto" gets from the
// path of its first source.
func LanguageOf(path string) project.Language { return languageOf(path) }

func (s projectSource) ReadFile(name string) ([]byte, error) {
	abs, err := s.p.Resolve(name)
	if err != nil {
		return nil, err
	}
	f, err := fsutil.OpenRegular(abs)
	if errors.Is(err, fsutil.ErrNotRegular) {
		return nil, toolchain.NewKeyed("bld_not_regular", name, "%s is not a regular file", name)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, toolchain.NewKeyed("bld_not_regular", name, "%s is not a regular file", name)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxZPAsmFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxZPAsmFile {
		return nil, toolchain.NewKeyed("bld_too_large", fmt.Sprintf("%s (%d MB)", name, maxZPAsmFile>>20), "%s is larger than %d MB", name, maxZPAsmFile>>20)
	}
	return data, nil
}

// MachineCPU is the processor of the project's machine for the assemblers
// ("65c02"), empty for the 6502 family.
func MachineCPU(p *project.Project) string {
	if m, ok := p.MachineProfile(); ok && (m.CPU == toolchain.CPU65C02 || m.CPU == toolchain.CPU45GS02) {
		return m.CPU
	}
	return ""
}

// buildZPAsm assembles with the built-in assembler and writes the PRG, the
// VICE label file and the zpasm debug file.
func buildZPAsm(ctx context.Context, p *project.Project, kind toolchain.Kind, t *project.Target, sources []string, output string,
	defines map[string]int64, res *Result) error {

	if len(sources) != 1 {
		return oneSourceErr("zpasm", t.Name, len(sources))
	}
	entry, ok := p.Rel(sources[0])
	if !ok {
		return toolchain.NewKeyed("bld_outside", sources[0], "build: %q is outside the project folder", sources[0])
	}
	src := projectSource{p}
	head, _ := src.ReadFile(entry)
	if len(head) > 32*1024 {
		head = head[:32*1024]
	}
	ext := strings.ToLower(filepath.Ext(entry))
	dialect := ZPAsmDialect(kind, string(head), ext)
	// assumed is set when nothing in the source or the target chose ACME.
	assumed := dialect == zpasm.ACME && kind != toolchain.ZPAsmACME && toolchain.Detect(string(head), ext) == ""

	b := strings.TrimSuffix(output, filepath.Ext(output))
	arts := toolchain.Artifacts{PRG: output, Labels: b + ".vs", DebugInfo: b + ".zdbg"}
	for _, f := range []string{arts.PRG, arts.Labels, arts.DebugInfo} {
		if err := confine(p, f); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	res.Tool = "zpasm"
	res.Artifacts = arts

	if err := ctx.Err(); err != nil {
		return err
	}
	cpu, _ := m6502.ParseCPU(MachineCPU(p))
	r := zpasm.Assemble(zpasm.Options{Dialect: dialect, Entry: entry, Files: src, Defines: defines, CPU: cpu})
	for _, d := range r.Diagnostics {
		sev := toolchain.Error
		if d.Severity == zpasm.SevWarning {
			sev = toolchain.Warning
		}
		td := toolchain.Diagnostic{
			File: d.File, Line: d.Line, Col: d.Col, Severity: sev, Message: d.Message, Tool: "zpasm",
		}
		if dir := assumedDialectDirective(assumed, d, src); dir != "" {
			td.Key, td.Arg = "bld_zpasm_assumed_acme", dir
			td.Message = dir + " is a 64tass directive, but this source has no dialect sign, so it was read as ACME syntax. " +
				"Add a .cpu line to the source or set assembler = \"64tass\" on the target."
		}
		res.Diagnostics = append(res.Diagnostics, td)
	}
	if !r.OK() {
		return nil
	}
	prg := r.PRG()
	if prg == nil {
		res.addKeyed("bld_nothing", "", "nothing was assembled: the source produced no bytes")
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	for _, f := range []struct {
		path string
		data []byte
	}{{arts.PRG, prg}, {arts.Labels, r.ViceLabels()}, {arts.DebugInfo, r.DebugFile()}} {
		if err := writeFileAtomic(f.path, f.data); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	return nil
}

// assumedDialectDirective returns the 64tass directive (".byte") a syntax
// error of an assumed ACME source is about, or "" for any other diagnostic.
// An indented directive is named by the error itself. At column 1 ACME reads
// it as a label, so the directive comes from the first token of the line.
func assumedDialectDirective(assumed bool, d zpasm.Diagnostic, src projectSource) string {
	const prefix = "syntax error: unexpected '"
	if !assumed || d.Severity != zpasm.SevError || !strings.HasPrefix(d.Message, "syntax error") {
		return ""
	}
	if strings.HasPrefix(d.Message, prefix) && strings.HasSuffix(d.Message, "'") {
		if name := d.Message[len(prefix) : len(d.Message)-1]; zpasm.IsTass64Directive(name) {
			return name
		}
	}
	if d.Line < 1 || d.File == "" {
		return ""
	}
	data, err := src.ReadFile(d.File)
	if err != nil {
		return ""
	}
	// find line d.Line without splitting the whole file
	line, start := 1, 0
	for line < d.Line {
		i := bytes.IndexByte(data[start:], '\n')
		if i < 0 {
			return ""
		}
		start += i + 1
		line++
	}
	rest := data[start:]
	end := 0
	for end < len(rest) && rest[end] != ' ' && rest[end] != '\t' && rest[end] != '\r' && rest[end] != '\n' && rest[end] != ';' {
		end++
	}
	if name := string(rest[:end]); name != "" && name[0] == '.' && zpasm.IsTass64Directive(name) {
		return name
	}
	return ""
}

// writeFileAtomic writes through a temporary file in the same folder.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := fsutil.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".pagezero-*", path)
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
