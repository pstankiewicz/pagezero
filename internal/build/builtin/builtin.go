// Package builtin holds the compilers PageZero ships for its own languages:
// BASIC V2 (the petcat-exact tokenizer) and structured BASIC (.sbas). They
// plug into the build package through its Compiler interface and need no
// external program.
//
// Both write the PRG file only when there is no error diagnostic, so a failed
// build never leaves a half-written output behind.
package builtin

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"pagezero/internal/build"
	"pagezero/internal/debuginfo"
	"pagezero/internal/fsutil"
	"pagezero/internal/lang/basic"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// MaxSourceSize bounds one source file read by the compilers.
const MaxSourceSize = 4 << 20

// Compilers returns the built-in compilers by language, ready for
// build.Options.Compilers.
func Compilers() map[project.Language]build.Compiler {
	return map[project.Language]build.Compiler{
		project.LangBASIC:  BASIC{},
		project.LangSBASIC: SBASIC{},
	}
}

// readSource reads a source file, refusing one over MaxSourceSize.
func readSource(path string) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSourceSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxSourceSize {
		return nil, fmt.Errorf("%s is larger than %d MB", filepath.Base(path), MaxSourceSize>>20)
	}
	return data, nil
}

// writeFile writes data to path through a temporary file in the same folder,
// so the output appears complete or not at all.
func writeFile(path string, data []byte) error {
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

// oneSource returns the only source of a request, or an error diagnostic.
func oneSource(req build.CompileRequest, tool string) (string, *toolchain.Diagnostic) {
	if len(req.Sources) != 1 {
		return "", &toolchain.Diagnostic{
			Severity: toolchain.Error, Tool: tool,
			Message: fmt.Sprintf("target %q has %d sources; a %s target takes exactly one (use include for the rest)", req.Target.Name, len(req.Sources), req.Language),
		}
	}
	return req.Sources[0], nil
}

// BASIC builds a .bas file (petcat text) with the built-in tokenizer.
type BASIC struct{}

// Compile implements build.Compiler.
func (BASIC) Compile(ctx context.Context, req build.CompileRequest) (build.CompileResult, error) {
	const tool = "basic"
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
	rel, _ := req.Project.Rel(src)

	dialect := basic.DialectForMachine(src, req.Machine) // BASIC 3.5 in a Plus/4 project
	if id := req.Target.Dialect; id != "" {
		if d, ok := basic.DialectByID(id); ok {
			dialect = d
		}
	}
	dialect = basic.ResolveDialect(data, dialect) // a #dialect directive wins
	if !dialect.IsV2() {
		res.Dialect = dialect.ID
	}
	load := req.Machine.BasicStart
	if dialect.IsMachine() {
		load = 0 // the program starts where its own machine's BASIC does
	}
	if req.Target.BasicStart != 0 { // the target says (BASIC 7.0 after GRAPHIC: $4001)
		load = uint16(req.Target.BasicStart)
	}
	prg, lines, diags := basic.Tokenize(data, basic.Options{LoadAddress: load, Dialect: dialect})
	// The checks beyond petcat's (a GOTO into the void, names BASIC V2 reads
	// as one variable, keywords inside names and in capitals) and those of
	// the assistant (run time errors the text shows). The C64 takes all of
	// these programs in, so they are warnings at most and never stop a
	// build.
	all := append([]basic.Diagnostic(nil), diags...)
	for _, f := range basic.Assist(data, dialect) {
		d := f.Diagnostic
		if d.Severity == basic.Error {
			d.Severity = basic.Warning
		}
		all = append(all, d)
	}
	for _, d := range all {
		td := toolchain.Diagnostic{
			File: rel, Line: d.Line + 1, Col: d.Col + 1,
			Severity: basicSeverity(d.Severity), Message: d.Message, Tool: tool,
			Key: d.Key, Arg: toolchain.PackArgs(d.Args),
		}
		if d.Code == basic.CodeProgramSize { // about the whole program
			td.Line, td.Col = 0, 0
		}
		res.Diagnostics = append(res.Diagnostics, td)
	}
	if dm := dialect.Machine(); dialect.IsMachine() && dm.ID != req.Machine.ID {
		res.Diagnostics = append(res.Diagnostics, toolchain.Diagnostic{
			File: rel, Line: 1, Col: 1, Severity: toolchain.Info, Tool: tool, Key: "bld_machine_dialect",
			Message: dialect.Name + " is the BASIC of the " + dm.ShortName + ": the program is written with its load address, but this project runs on the " + req.Machine.ShortName + ".",
			Arg:     toolchain.PackArgs([]string{dialect.Name, dm.ShortName, req.Machine.ShortName}),
		})
	}
	if basic.HasErrors(diags) {
		return res, nil
	}
	if prg == nil { // cannot happen without an error diagnostic; be safe
		res.Diagnostics = append(res.Diagnostics, toolchain.Diagnostic{
			File: rel, Severity: toolchain.Error, Message: "the program could not be converted", Tool: tool, Key: "bld_not_converted",
		})
		return res, nil
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	mem, mdiags := basicMemory(req, dialect, data, prg, load, rel, tool)
	res.BasicMemory = mem
	res.Diagnostics = append(res.Diagnostics, mdiags...)
	if hasError(mdiags) {
		return res, nil
	}
	if err := writeFile(req.Output, prg); err != nil {
		return res, err
	}
	res.Artifacts.PRG = req.Output
	b := debuginfo.NewBuilder(build.DebugResolver(req.Project, filepath.Dir(src)))
	b.AddBasic(src, lines)
	res.Debug = b.Info()
	return res, nil
}

func basicSeverity(s basic.Severity) toolchain.Severity {
	switch s {
	case basic.Error:
		return toolchain.Error
	case basic.Warning:
		return toolchain.Warning
	}
	return toolchain.Info
}

// basicMemory estimates the memory of a tokenized BASIC V2 program for the C64
// (nil for any other target) and the diagnostics about it: a warning under
// basic.LowMemory bytes free, an error when the program does not fit, and an
// info when the program moves the top of BASIC in a way the build cannot read.
// text is the program text, prg the PRG and load its load address; rel is the
// file the diagnostics name.
func basicMemory(req build.CompileRequest, dialect *basic.Dialect, text, prg []byte, load uint16, rel, tool string) (*build.BasicMemory, []toolchain.Diagnostic) {
	if !req.Machine.IsC64() || !dialect.IsV2() {
		return nil, nil
	}
	top := int(req.Machine.BasicEnd)
	e := basic.EstimateMemory(text, dialect, len(prg), int(load), top)
	m := &build.BasicMemory{
		Program: e.Program, Variables: e.Variables, Arrays: e.Arrays, Free: e.Free, Limit: e.Limit,
		Unknown: append([]string{}, e.Unknown...), TopAssumed: !e.TopKnown, TopMoved: e.TopMoved,
	}
	diag := func(sev toolchain.Severity, key, msg string, args ...string) toolchain.Diagnostic {
		return toolchain.Diagnostic{File: rel, Severity: sev, Tool: tool, Key: key, Message: msg, Arg: toolchain.PackArgs(args)}
	}
	var ds []toolchain.Diagnostic
	free, limit := strconv.Itoa(e.Free), strconv.Itoa(e.Limit)
	switch {
	case e.Certain():
		over := strconv.Itoa(-e.Free)
		ds = append(ds, diag(toolchain.Error, "bas_mem_over",
			"the program needs about "+over+" bytes more than BASIC has ("+limit+"): program, variables and arrays do not fit (strings not counted)", over, limit))
	case e.Free < basic.LowMemory:
		ds = append(ds, diag(toolchain.Warning, "bas_mem_low",
			"estimate: about "+free+" bytes of BASIC memory left after program, variables and arrays (of "+limit+"; strings not counted): the program may stop with ?OUT OF MEMORY", free, limit))
	}
	if !e.TopKnown {
		ds = append(ds, diag(toolchain.Info, "bas_mem_top",
			"the program changes the top of BASIC (POKE 55 or 56) with a value the build cannot read: the memory estimate assumes the default top", limit))
	}
	return m, ds
}

func hasError(ds []toolchain.Diagnostic) bool {
	for _, d := range ds {
		if d.Severity == toolchain.Error {
			return true
		}
	}
	return false
}
