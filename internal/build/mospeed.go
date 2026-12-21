package build

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/debuginfo"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Message keys of the problems PageZero reports itself for MOSpeed; the UI
// translates them (see Diagnostic.Key).
const (
	KeyMoSpeedNoJar   = "mospeed_no_jar"
	KeyMoSpeedBadJar  = "mospeed_bad_jar"
	KeyMoSpeedNoJava  = "mospeed_no_java"
	KeyMoSpeedBadJava = "mospeed_bad_java"
)

// maxBasicSource is the largest BASIC source read to map error lines.
const maxBasicSource = 4 << 20

func mospeedProblem(key, msg, arg string) *toolchain.Diagnostic {
	return &toolchain.Diagnostic{Severity: toolchain.Error, Tool: "mospeed", Message: msg, Key: key, Arg: arg}
}

// ResolveMoSpeed finds the programs of a MOSpeed build: the jar of
// tools.mospeed_jar (an absolute path) and a working Java. They come from the
// user's settings only, never from the project. When something is missing it
// returns the problem to show instead; Java is looked for only here.
func ResolveMoSpeed(s settings.Settings) (toolchain.MoSpeedTools, *toolchain.Diagnostic) {
	var tools toolchain.MoSpeedTools
	jar := s.Tools.MoSpeedJar
	switch {
	case jar == "":
		return tools, mospeedProblem(KeyMoSpeedNoJar,
			"MOSpeed is not set up: locate basicv2.jar in the Tools window (Tools > Tools and Emulators)", "")
	case !filepath.IsAbs(jar) || !isFile(jar):
		return tools, mospeedProblem(KeyMoSpeedBadJar,
			fmt.Sprintf("tools.mospeed_jar %q is not an existing file (use an absolute path)", jar), jar)
	}
	tools.Jar = jar
	j, bad := findJava(s.Tools.Java)
	switch {
	case j != "":
		tools.Java = j
	case bad:
		return tools, mospeedProblem(KeyMoSpeedBadJava, fmt.Sprintf("tools.java %q is not a working Java runtime", s.Tools.Java), s.Tools.Java)
	default:
		return tools, mospeedProblem(KeyMoSpeedNoJava,
			"MOSpeed needs Java, and no working Java runtime was found: locate it in the Tools window (Tools > Tools and Emulators), set JAVA_HOME or put java in PATH", "")
	}
	return tools, nil
}

// buildMoSpeed compiles a BASIC target with MOSpeed. MOSpeed only reads the
// source and writes the program; it starts nothing (the options that would
// start a program or reach the network are not in the project whitelist), so
// the build is not gated on a trusted folder.
func buildMoSpeed(ctx context.Context, p *project.Project, t *project.Target, sources []string, output string,
	debug bool, opts Options, res *Result) error {

	res.Tool = string(toolchain.MoSpeed)
	if len(sources) != 1 {
		return fmt.Errorf("build: MOSpeed takes one BASIC file (target %q has %d sources)", t.Name, len(sources))
	}
	tools := opts.MoSpeedTools
	if tools == nil {
		tl, problem := ResolveMoSpeed(opts.Settings)
		if problem != nil {
			res.Diagnostics = []toolchain.Diagnostic{*problem}
			return nil
		}
		tools = &tl
	}
	// A debug build also asks MOSpeed for its assembly and the address of
	// every assembled line (-generatesrc), which gives the debugger the
	// address of each BASIC line.
	plan, files, err := toolchain.PlanMoSpeed(toolchain.MoSpeedRequest{
		Source: sources[0], Output: output, Args: t.MoSpeedOptions, GenerateSrc: debug,
	}, *tools)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolMissing, err)
	}
	for _, f := range append(artifactPaths(plan.Artifacts), plan.Dirs...) {
		if err := confine(p, f); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	res.Artifacts = plan.Artifacts
	if debug {
		res.Artifacts.DebugInfo = files.DBG
		if err := confine(p, files.DBG); err != nil {
			return fmt.Errorf("build: %w", err)
		}
		// A stale listing must not pass for this build's.
		for _, f := range []string{files.DBG, files.NL, files.IL, files.ASC} {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("build: cannot replace %q: %w", filepath.Base(f), err)
			}
		}
	}

	var lines *toolchain.BasicLines
	if rel, ok := p.Rel(sources[0]); ok {
		if f, err := fsutil.OpenRegular(sources[0]); err == nil {
			data, _ := io.ReadAll(io.LimitReader(f, maxBasicSource))
			f.Close()
			lines = toolchain.NewBasicLines(rel, data)
		}
	}

	run, runErr := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: opts.Timeout})
	res.ToolOutput = run.Output()
	res.Diagnostics = toolchain.MoSpeedParse(run.Output(), lines)
	if runErr != nil {
		return fmt.Errorf("build: %w", runErr)
	}
	if !run.OK && !res.HasErrors() {
		res.addError(failureText(run))
	}
	// A run that exits 0 but wrote no program is caught by finishOutput.
	if debug && run.OK && !res.HasErrors() {
		res.Debug = moSpeedDebugInfo(p, sources[0], files.DBG, lines)
	}
	return nil
}

// maxMoSpeedDbg is the largest ".dbg" file read for the debug information.
const maxMoSpeedDbg = 8 << 20

// moSpeedDebugInfo maps the addresses of the BASIC lines of a MOSpeed build
// to the source lines: every BASIC line n owns the code between its
// "LINE_<n>:" label and the next one in the generated ".dbg" file, and n is
// found in the source by its number. A source that uses labels instead of
// line numbers has no map (a warning says so). Problems are warnings in the
// Info.
func moSpeedDebugInfo(p *project.Project, source, dbg string, lines *toolchain.BasicLines) *debuginfo.Info {
	b := debuginfo.NewBuilder(DebugResolver(p, p.Root))
	st, err := os.Stat(dbg)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxMoSpeedDbg {
		b.Warn("mospeed: no assembly listing was written, or it is too big: no source lines")
		return b.Info()
	}
	data, err := fsutil.ReadRegular(dbg)
	if err != nil {
		b.Warn("mospeed: " + err.Error())
		return b.Info()
	}
	rel, ok := p.Rel(source)
	if !ok {
		return b.Info()
	}
	blocks := toolchain.MoSpeedBlocks(toolchain.ParseMoSpeedDbg(data))
	mapped := 0
	for _, bl := range blocks {
		if line, ok := lines.Line(bl.Line); ok {
			if b.AddLine(debuginfo.Line{File: rel, Line: line, Start: uint32(bl.Start), End: uint32(bl.End), Basic: bl.Line}) {
				mapped++
			}
		}
	}
	if mapped == 0 {
		b.Warn("mospeed: no BASIC line could be placed in the program: no source lines (a source with labels instead of line numbers is renumbered by MOSpeed)")
	}
	return b.Info()
}

// rejectMoSpeed refuses compiler = "mospeed" on a target that is not BASIC.
func rejectMoSpeed(t *project.Target, lang project.Language) error {
	if t.Compiler == project.CompilerMoSpeed && lang != project.LangBASIC {
		return fmt.Errorf("build: compiler %q builds BASIC (.bas) targets only, not %q", t.Compiler, lang)
	}
	return nil
}
