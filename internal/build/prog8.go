package build

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/debuginfo"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Message keys of the problems PageZero reports itself for Prog8; the UI
// translates them (see Diagnostic.Key).
const (
	KeyProg8NoJava    = "prog8_no_java"
	KeyProg8BadJava   = "prog8_bad_java"
	KeyProg8NoCompile = "prog8_no_prog8c"
	KeyProg8NoTass    = "prog8_no_64tass"
	KeyProg8BadJar    = "prog8_bad_jar"
)

// javaProbe says whether a java program works. It is a variable for tests.
var javaProbe = probeJava

// javaProbeMax caps how much output of "java -version" is kept.
const javaProbeMax = 4096

// cappedWriter keeps the first max bytes written and drops the rest, so a
// program that prints without end cannot use up memory. Write is safe for the
// two copies exec makes (stdout and stderr share one writer, exec serialises
// them when the writers are equal).
type cappedWriter struct {
	max int
	buf []byte
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	if room := w.max - len(w.buf); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		w.buf = append(w.buf, p[:room]...)
	}
	return len(p), nil
}

// probeJava runs "java -version". On macOS /usr/bin/java is a stub when no
// Java is installed: it exits with an error and prints that no Java runtime
// is present, so a program that does not run, or does not say it is a Java
// version, is not accepted.
func probeJava(path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	cmd.WaitDelay = time.Second
	out := &cappedWriter{max: javaProbeMax}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		return false
	}
	low := strings.ToLower(string(out.buf))
	if strings.Contains(low, "no java runtime") || strings.Contains(low, "unable to locate a java runtime") {
		return false
	}
	return strings.Contains(low, "version")
}

// findJava finds a working java: the settings value (a path or a name in
// PATH), then JAVA_HOME/bin, then PATH. bad is set when the settings value was
// given but does not work.
func findJava(setting string) (path string, bad bool) {
	if setting != "" {
		p, err := settings.Resolve(setting, "java")
		if err == nil && javaProbe(p) {
			return p, false
		}
		return "", true
	}
	if home := os.Getenv("JAVA_HOME"); home != "" && filepath.IsAbs(home) {
		if p, err := settings.Resolve(filepath.Join(home, "bin", "java"), ""); err == nil && javaProbe(p) {
			return p, false
		}
	}
	if p, err := settings.Resolve("", "java"); err == nil && javaProbe(p) {
		return p, false
	}
	return "", false
}

func prog8Problem(key, msg, arg string) *toolchain.Diagnostic {
	return &toolchain.Diagnostic{Severity: toolchain.Error, Tool: "prog8c", Message: msg, Key: key, Arg: arg}
}

// ErrNeedsTrustProg8 is ErrNeedsTrust for a prog8c jar the project names
// (target.prog8c): the jar is Java code of the project, so it runs only in a
// folder the user trusts.
var ErrNeedsTrustProg8 error = needsTrustProg8{}

type needsTrustProg8 struct{}

func (needsTrustProg8) Error() string {
	return "this target runs a prog8c jar from the project and this folder is not trusted: choose File > Trust Project Folder, or set the prog8c jar in the Tools window (Tools > Tools and Emulators)"
}

func (needsTrustProg8) Is(t error) bool { return t == ErrNeedsTrust }

// ResolveProg8 finds the programs of a Prog8 build. When something is
// missing it returns a problem to show instead (never an empty answer):
// Java is looked for only here, so every other language works without it.
func ResolveProg8(s settings.Settings, p *project.Project, t *project.Target) (toolchain.Prog8Tools, *toolchain.Diagnostic) {
	var tools toolchain.Prog8Tools
	tass, err := settings.Resolve(s.Tools.Tass64, "64tass")
	if err != nil {
		return tools, prog8Problem(KeyProg8NoTass,
			"Prog8 needs 64tass: locate it in the Tools window (Tools > Tools and Emulators) or put 64tass in PATH", "")
	}
	tools.Tass64 = tass

	switch {
	case t.Prog8c != "": // a jar inside the project
		abs, err := p.Resolve(t.Prog8c)
		if err != nil || !isFile(abs) {
			return tools, prog8Problem(KeyProg8BadJar, fmt.Sprintf("prog8c jar %q of this target was not found in the project", t.Prog8c), t.Prog8c)
		}
		tools.Prog8c, tools.Jar = abs, true
	case strings.EqualFold(filepath.Ext(s.Tools.Prog8c), ".jar"):
		if !filepath.IsAbs(s.Tools.Prog8c) || !isFile(s.Tools.Prog8c) {
			return tools, prog8Problem(KeyProg8BadJar, fmt.Sprintf("tools.prog8c %q is not an existing jar file (use an absolute path)", s.Tools.Prog8c), s.Tools.Prog8c)
		}
		tools.Prog8c, tools.Jar = s.Tools.Prog8c, true
	default:
		c, err := settings.Resolve(s.Tools.Prog8c, "prog8c")
		if err != nil {
			return tools, prog8Problem(KeyProg8NoCompile,
				"prog8c not found: locate it in the Tools window (Tools > Tools and Emulators) (the prog8c jar or a prog8c launcher) or put prog8c in PATH", "")
		}
		tools.Prog8c = c
	}
	if tools.Jar {
		j, bad := findJava(s.Tools.Java)
		switch {
		case j != "":
			tools.Java = j
		case bad:
			return tools, prog8Problem(KeyProg8BadJava, fmt.Sprintf("tools.java %q is not a working Java runtime", s.Tools.Java), s.Tools.Java)
		default:
			return tools, prog8Problem(KeyProg8NoJava,
				"Prog8 needs Java, and no working Java runtime was found: locate it in the Tools window (Tools > Tools and Emulators), set JAVA_HOME or put java in PATH", "")
		}
	}
	return tools, nil
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// buildProg8 compiles a .p8 target with prog8c and 64tass.
func buildProg8(ctx context.Context, p *project.Project, t *project.Target, sources []string, output string,
	opts Options, res *Result) error {

	res.Tool = "prog8c"
	if len(sources) != 1 {
		return oneSourceErr("Prog8", t.Name, len(sources))
	}
	// A jar the project names is code the project supplies: it runs only in
	// a trusted folder (a jar from the settings is the user's own).
	if t.Prog8c != "" && !opts.Trusted {
		return ErrNeedsTrustProg8
	}
	tools := opts.Prog8Tools
	if tools == nil {
		tl, problem := ResolveProg8(opts.Settings, p, t)
		if problem != nil {
			res.Diagnostics = []toolchain.Diagnostic{*problem}
			return nil
		}
		tools = &tl
	}
	plan, files, err := toolchain.PlanProg8(toolchain.Prog8Request{Source: sources[0], Output: output, Args: t.Prog8Args}, *tools)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolMissing, err)
	}
	for _, f := range append(artifactPaths(plan.Artifacts), plan.Dirs...) {
		if err := confine(p, f); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	res.Artifacts = plan.Artifacts
	// A stale file must not pass for this build's output.
	for _, f := range []string{files.Asm, files.Prg, files.List, files.Vice} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return replaceErr(filepath.Base(f), err)
		}
	}

	run, runErr := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: opts.Timeout})
	res.ToolOutput = run.Output()
	m := toolchain.NewMapper(p.Root, files.Dir, project.FoldCase())
	var diags []toolchain.Diagnostic
	for _, st := range run.Steps {
		if !st.Skipped {
			diags = append(diags, toolchain.Prog8Parse(st.Command.Tool, st.Output, m)...)
		}
	}
	res.Diagnostics = mapGenerated(p, files.Asm, diags, m)
	if runErr != nil {
		return fmt.Errorf("build: %w", runErr)
	}
	if !run.OK && !res.HasErrors() {
		res.addError(failureText(run))
	}
	if run.OK && !res.HasErrors() {
		if err := toolchain.FinishProg8(files, output); err != nil {
			res.addError(err.Error())
		}
	}
	return nil
}

// mapGenerated points diagnostics about the generated assembly (64tass
// errors) at the .p8 line the failing assembly belongs to, when a source
// comment comes before it. Other diagnostics stay as they are.
func mapGenerated(p *project.Project, asm string, ds []toolchain.Diagnostic, m toolchain.Mapper) []toolchain.Diagnostic {
	rel, ok := p.Rel(asm)
	if !ok {
		return ds
	}
	var sm *debuginfo.Prog8Map
	for i := range ds {
		d := &ds[i]
		if d.Line == 0 || !sameName(d.File, rel) {
			continue
		}
		if sm == nil {
			data, err := debuginfo.ReadFile(asm)
			if err != nil {
				return ds
			}
			sm = debuginfo.ParseProg8Asm(data)
		}
		file, line, ok := sm.At(d.Line)
		if !ok {
			continue
		}
		if mapped := m.Map(file); mapped != "" {
			d.File, d.Line, d.Col = mapped, line, 0
		}
	}
	return ds
}

func sameName(a, b string) bool {
	if project.FoldCase() {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// prog8DebugInfo reads the generated assembly, the listing and the labels
// of a Prog8 build.
func prog8DebugInfo(p *project.Project, a toolchain.Artifacts, dir string) *debuginfo.Info {
	b := debuginfo.NewBuilder(DebugResolver(p, dir))
	for _, f := range []string{a.GeneratedAsm, a.Listing, a.Labels} {
		if err := confine(p, f); err != nil {
			b.Warn(filepath.Base(f) + ": " + err.Error())
			return b.Info()
		}
	}
	b.LoadProg8(a.GeneratedAsm, a.Listing)
	b.LoadFile(debuginfo.VICELabels, a.Labels)
	return b.Info()
}
