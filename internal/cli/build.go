package cli

import (
	"errors"
	"path/filepath"
	"strconv"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/debuginfo"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// BuildDoc is the JSON document of pagezero build -json. See the manual,
// section "Command line", for the meaning of the fields.
type BuildDoc struct {
	Command string `json:"command"` // "build"
	OK      bool   `json:"ok"`
	Project string `json:"project,omitempty"` // absolute path of the project folder
	Target  string `json:"target,omitempty"`
	Profile string `json:"profile,omitempty"`
	// Defines are the overrides the build used (the profile's own defines
	// are not listed).
	Defines map[string]int64 `json:"defines,omitempty"`
	// Language is the language the target was built as ("asm", "basic", ...).
	Language string `json:"language,omitempty"`
	Tool     string `json:"tool,omitempty"`
	// Output is the program, relative to the project with forward slashes.
	Output      string `json:"output,omitempty"`
	Size        int    `json:"size,omitempty"`
	LoadAddress *int   `json:"load_address,omitempty"`
	UpToDate    bool   `json:"up_to_date,omitempty"`
	DurationMS  int64  `json:"duration_ms,omitempty"`
	Errors      int    `json:"errors"`
	Warnings    int    `json:"warnings"`
	// Error says why the build could not even start (a missing tool, an
	// untrusted folder).
	Error    string    `json:"error,omitempty"`
	Problems []Problem `json:"problems"`
	// BasicMemory is the memory estimate of a BASIC V2 build for the C64.
	BasicMemory *build.BasicMemory `json:"basic_memory,omitempty"`
	// Debug is the address-to-source information of the build (not in the
	// JSON); nil when the build had none or was up to date.
	Debug *debuginfo.Info `json:"-"`
}

// buildOutcome is what building one target gave.
type buildOutcome struct {
	res      *build.Result // nil when the build could not start
	problems []Problem
	// failure is the message of a build that could not start, "" otherwise.
	failure string
	code    int
}

// buildTarget builds the target the way the IDE's Build command does: the
// same options, the built-in compilers, the user's settings and the trusted
// folders.
func (c *cmd) buildTarget(l *loaded, rebuild bool) buildOutcome {
	opts := build.Options{Settings: l.set, Compilers: builtin.Compilers(), Trusted: l.trusted,
		Incremental: true, Rebuild: rebuild, Profile: l.profile, Defines: l.defines}
	res, err := c.env.Build(c.env.Ctx, l.p, l.target, opts)
	if c.env.Ctx.Err() != nil {
		return buildOutcome{failure: c.T("cli_test_cancelled"), code: ExitSignal}
	}
	if err != nil {
		return buildOutcome{failure: c.buildErrText(err, l), code: buildErrCode(err)}
	}
	out := buildOutcome{res: res, problems: c.problems(res.Diagnostics)}
	if !res.OK {
		out.code = ExitFailed
	}
	return out
}

// buildErrCode is the exit code of a build that could not start: an
// untrusted folder is a usage problem, a missing tool a failed build.
func buildErrCode(err error) int {
	if errors.Is(err, build.ErrNeedsTrust) {
		return ExitUsage
	}
	return ExitFailed
}

// buildErrText words an error of build.Build with the next step.
func (c *cmd) buildErrText(err error, l *loaded) string {
	var cp *toolchain.CompilerProblem
	var keyed *toolchain.Keyed
	switch {
	case errors.Is(err, build.ErrNeedsTrust):
		return c.trustMessage(l.p.Root)
	case errors.As(err, &keyed) && c.keyedText(keyed.Key, keyed.Arg) != "":
		return c.keyedText(keyed.Key, keyed.Arg)
	case errors.Is(err, build.ErrToolMissing), errors.Is(err, build.ErrNoCompiler), errors.Is(err, build.ErrCompilerMissing),
		errors.As(err, &cp):
		return oneLine(err.Error(), maxMessage) + c.T("cli_err_locate")
	case errors.Is(err, build.ErrNoAssembler):
		return oneLine(err.Error(), maxMessage) + c.T("cli_err_assembler")
	}
	return oneLine(err.Error(), maxMessage)
}

// rel is a path as the outputs show it: inside the project relative to it
// with forward slashes, else as it is.
func rel(p *project.Project, abs string) string {
	if abs == "" {
		return ""
	}
	if r, ok := p.Rel(abs); ok {
		return r
	}
	return filepath.ToSlash(abs)
}

// buildReport builds the target of l and describes the result as the JSON
// document of pagezero build -json.
func (c *cmd) buildReport(l *loaded, rebuild bool) (BuildDoc, buildOutcome) {
	out := c.buildTarget(l, rebuild)
	doc := BuildDoc{Command: "build", Project: l.p.Root, Target: l.target, Problems: capProblems(out.problems)}
	doc.Errors, doc.Warnings = count(out.problems)
	if r := out.res; r != nil {
		doc.OK = r.OK
		doc.Profile, doc.Language, doc.Tool = r.Profile, string(r.Language), r.Tool
		doc.Defines = r.Defines
		doc.DurationMS = r.Duration.Milliseconds()
		doc.BasicMemory = r.BasicMemory // also when it does not fit: the numbers say by how much
		if r.OK {
			doc.Output, doc.Size, doc.UpToDate = rel(l.p, r.Output), r.Size, r.Skipped
			doc.Debug = r.Debug
			if r.LoadAddress != 0 {
				la := int(r.LoadAddress)
				doc.LoadAddress = &la
			}
		}
	}
	doc.Error = out.failure
	return doc, out
}

// build is the command pagezero build.
func (c *cmd) build(args []string) int {
	o, code, ok := c.parse("build", args)
	if !ok {
		return code
	}
	l, probs := c.open(o)
	if l == nil {
		return c.projectFailed("build", o, probs)
	}
	doc, out := c.buildReport(l, o.rebuild)
	if o.json {
		c.printJSON(doc)
		return out.code
	}
	c.printProblems(out.problems)
	switch {
	case out.failure != "":
		c.err("%s: %s\n", l.target, out.failure)
	case !doc.OK:
		c.err("%s\n", c.TF("cli_build_failed", map[string]any{"Target": l.target, "Errors": c.count("error", doc.Errors), "Warnings": c.count("warning", doc.Warnings)}))
	case doc.UpToDate:
		c.out("%s\n", c.TF("cli_build_uptodate", map[string]any{"Target": l.target, "Output": doc.Output}))
	default:
		c.out("%s\n", c.TF("cli_build_built", map[string]any{"Target": l.target, "Output": doc.Output, "Size": c.count("byte", doc.Size), "With": c.builtWith(doc)}))
	}
	return out.code
}

// builtWith says which tool built what, for the summary line.
func (c *cmd) builtWith(d BuildDoc) string {
	s := d.Tool
	if s == "" {
		s = string(d.Language)
	}
	if d.Profile != "" {
		s += c.TF("cli_with_profile", map[string]any{"Profile": d.Profile})
	}
	if d.LoadAddress != nil {
		s += c.TF("cli_with_loads", map[string]any{"Addr": hex4(*d.LoadAddress)})
	}
	return s
}

func hex4(n int) string {
	s := strconv.FormatInt(int64(n), 16)
	for len(s) < 4 {
		s = "0" + s
	}
	return s
}

// projectFailed prints a project that cannot be used, as problems (text) or
// as a document (JSON), and returns the exit code.
func (c *cmd) projectFailed(command string, o *options, probs []Problem) int {
	if o.json {
		if command == "build" {
			c.printJSON(BuildDoc{Command: command, Problems: capProblems(probs), Errors: len(probs)})
		} else {
			c.printJSON(TestDoc{Command: command, Problems: capProblems(probs), Tests: []TestRow{}, Errors: len(probs)})
		}
		return ExitUsage
	}
	c.printProblems(probs)
	return ExitUsage
}
