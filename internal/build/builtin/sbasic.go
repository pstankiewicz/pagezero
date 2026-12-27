package builtin

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"

	"pagezero/internal/build"
	"pagezero/internal/debuginfo"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// SBASIC builds a structured BASIC (.sbas) file: it compiles to numbered
// BASIC V2, tokenizes that, and maps every message back to the .sbas file and
// line that produced it.
type SBASIC struct{}

// projectFS gives sbasic's include the files of the project, and only those:
// every path is confined to the project folder (symbolic links resolved).
type projectFS struct{ p *project.Project }

// ReadFile implements sbasic.FS. path is normalized (forward slashes).
func (f projectFS) ReadFile(path string) ([]byte, error) {
	rel, ok := f.p.Rel(filepath.FromSlash(path))
	if !ok {
		return nil, fmt.Errorf("%s is outside the project folder", path)
	}
	abs, err := f.p.Resolve(rel)
	if err != nil {
		return nil, err
	}
	return readSource(abs)
}

// Compile implements build.Compiler.
func (SBASIC) Compile(ctx context.Context, req build.CompileRequest) (build.CompileResult, error) {
	const tool = "sbasic"
	var res build.CompileResult
	src, bad := oneSource(req, tool)
	if bad != nil {
		res.Diagnostics = []toolchain.Diagnostic{*bad}
		return res, nil
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	data, err := readSource(src)
	if err != nil {
		return res, err
	}
	p := req.Project

	var dialect *basic.Dialect // the target's dialect; a #dialect line in the source wins
	if id := req.Target.Dialect; id != "" {
		dialect, _ = basic.DialectByID(id)
	}
	out, sdiags := sbasic.Compile(data, sbasic.Options{
		Dialect:     dialect,
		Path:        src,
		Root:        p.Root,
		FS:          projectFS{p},
		LoadAddress: int(req.Machine.BasicStart),
		Defines:     req.Defines,
		Overrides:   req.Overrides,
	})
	// A diagnostic's file is the main source or an included one.
	fileDiag := func(name string, line, col int, sev toolchain.Severity, msg, tool, key string, args []string) toolchain.Diagnostic {
		rel, ok := p.Rel(filepath.FromSlash(name))
		where := ""
		if !ok {
			rel = ""
			if name != "" {
				msg = name + ": " + msg
				where = name // the UI words it again, in front of the translated text
			}
		}
		return toolchain.Diagnostic{File: rel, Line: line, Col: col, Severity: sev, Message: msg, Tool: tool, Key: key, Arg: toolchain.PackArgs(args), Where: where}
	}
	for _, d := range sdiags {
		res.Diagnostics = append(res.Diagnostics, fileDiag(d.File, d.Line, d.Col, sbasicSeverity(d.Severity), d.Message, tool, d.Key, d.Args))
	}
	if sbasic.HasErrors(sdiags) {
		return res, nil
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}

	if !out.Dialect.IsV2() {
		res.Dialect = out.Dialect.ID
	}
	if len(out.Text) <= basic.MaxAssistBytes {
		res.Listing = out.Text
	}
	prg, lines, tdiags := basic.Tokenize([]byte(out.Text), basic.Options{LoadAddress: req.Machine.BasicStart, Dialect: out.Dialect})
	reported := map[string]bool{} // "file:line" of messages sbasic gave about line length
	for _, d := range sdiags {
		if d.Code == sbasic.CodeLong || d.Code == sbasic.CodeScreen {
			reported[d.File+":"+strconv.Itoa(d.Line)] = true
		}
	}
	for _, d := range tdiags {
		file, line := sbasic.NormalizePath(src), 0
		if d.Code != basic.CodeProgramSize {
			file, line = sourceOfLine(out, d.Line, d.Col, file)
		}
		if (d.Code == basic.CodeLongLine || d.Code == basic.CodeScreenLine) && reported[file+":"+strconv.Itoa(line)] {
			continue // the same problem, already reported from the source
		}
		// The column in the generated text means nothing in the source.
		res.Diagnostics = append(res.Diagnostics, fileDiag(file, line, 0, basicSeverity(d.Severity), d.Message, tool, d.Key, d.Args))
	}
	// The assistant's findings (run time errors the text shows) are
	// warnings at most: the C64 takes these programs in.
	for _, f := range sbasic.AssistResult(&out) {
		sev := basicSeverity(f.Severity)
		if sev == toolchain.Error {
			sev = toolchain.Warning
		}
		res.Diagnostics = append(res.Diagnostics, fileDiag(f.File, f.Line+1, 0, sev, f.Message, tool, f.Key, f.Args))
	}
	if basic.HasErrors(tdiags) {
		return res, nil
	}
	if prg == nil { // cannot happen without an error diagnostic; be safe
		res.Diagnostics = append(res.Diagnostics, fileDiag(src, 0, 0, toolchain.Error, "the program could not be converted", tool, "bld_not_converted", nil))
		return res, nil
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	srcRel, _ := p.Rel(src)
	mem, mdiags := basicMemory(req, out.Dialect, []byte(out.Text), prg, req.Machine.BasicStart, srcRel, tool)
	res.BasicMemory = mem
	res.Diagnostics = append(res.Diagnostics, mdiags...)
	if hasError(mdiags) {
		return res, nil
	}
	if err := writeFile(req.Output, prg); err != nil {
		return res, err
	}
	res.Artifacts.PRG = req.Output
	b := debuginfo.NewBuilder(build.DebugResolver(p, filepath.Dir(src)))
	b.AddSBasic(&out, lines)
	res.Debug = b.Info()
	return res, nil
}

// sourceOfLine maps a place in the generated text (0-based line and byte
// column, counting the line number and its space) to the source file and
// 1-based line it came from. Several source lines can share one BASIC line;
// the column tells which. When the line has no origin it returns fallback and
// 0.
func sourceOfLine(out sbasic.Result, textLine, col int, fallback string) (string, int) {
	if textLine < 0 || textLine >= len(out.Lines) {
		return fallback, 0
	}
	l := out.Lines[textLine]
	if len(l.Parts) == 0 {
		return fallback, 0
	}
	off := col - (len(strconv.Itoa(l.Number)) + 1)
	best := l.Parts[0]
	for _, p := range l.Parts {
		if off >= p.Start {
			best = p
		}
	}
	return best.File, best.Line
}

func sbasicSeverity(s sbasic.Severity) toolchain.Severity {
	switch s {
	case sbasic.Error:
		return toolchain.Error
	case sbasic.Warning:
		return toolchain.Warning
	}
	return toolchain.Info
}
