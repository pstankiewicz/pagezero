package cli

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Workspace is a project opened for a caller that is not the command line,
// the MCP server. It runs the same build and test code as the commands, with
// the same trusted-folder rules, and returns the documents the -json output
// prints instead of printing them.
type Workspace struct {
	c *cmd
	l *loaded
}

// Open loads the project in dir (the folder or its pagezero.toml) and picks
// the target ("" is the first). On failure the problems say what is wrong.
// The settings are read again by every Open, so a change of the trusted
// folders counts at once.
func Open(dir, target string, env Env) (*Workspace, []Problem) {
	c := &cmd{env: env.withDefaults()}
	l, probs := c.open(&options{dir: dir, target: target})
	if l == nil {
		return nil, probs
	}
	return &Workspace{c: c, l: l}, nil
}

// Project is the loaded project.
func (w *Workspace) Project() *project.Project { return w.l.p }

// Target is the name of the target the workspace works on.
func (w *Workspace) Target() string { return w.l.target }

// Settings are the user's settings as read by Open.
func (w *Workspace) Settings() settings.Settings { return w.l.set }

// Trusted says whether the user trusts the project folder.
func (w *Workspace) Trusted() bool { return w.l.trusted }

// SetProfile picks the build profile that Build and Test use: one of the
// project's profiles ("debug" or "release"). Empty keeps the project's
// default. An unknown name is an error that lists the profiles.
func (w *Workspace) SetProfile(name string) error {
	if name == "" {
		w.l.profile = ""
		return nil
	}
	if _, ok := w.l.p.Profiles[name]; !ok {
		return fmt.Errorf("unknown profile %q: the project has %s", name, strings.Join(w.ProfileNames(), ", "))
	}
	w.l.profile = name
	return nil
}

// SetDefines sets numeric defines for the builds of this workspace, on top of
// the profile's: they replace the const of the same name of a structured
// BASIC program (the name must be a numeric const there) and are symbols of
// an assembler or C target. nil or empty clears them. The names and values
// are checked by the build, which reports a bad one as its error.
func (w *Workspace) SetDefines(d map[string]int64) {
	if len(d) == 0 {
		w.l.defines = nil
		return
	}
	w.l.defines = make(map[string]int64, len(d))
	for k, v := range d {
		w.l.defines[k] = v
	}
}

// Defines returns the defines set by SetDefines (nil for none).
func (w *Workspace) Defines() map[string]int64 { return w.l.defines }

// ProfileNames lists the project's build profiles, sorted.
func (w *Workspace) ProfileNames() []string {
	names := make([]string, 0, len(w.l.p.Profiles))
	for n := range w.l.p.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Build builds the target the way pagezero build does.
func (w *Workspace) Build(rebuild bool) BuildDoc {
	doc, _ := w.c.buildReport(w.l, rebuild)
	return doc
}

// Test runs the 6502 tests the way pagezero test does: of the target of the
// workspace, or of every target when all is set. Only the tests whose name
// contains pattern run (any case).
func (w *Workspace) Test(all bool, pattern string) TestDoc {
	target := w.l.target
	if all {
		target = ""
	}
	// The MCP tools speak English, whatever the language of the IDE.
	c := &cmd{env: w.c.env, english: true}
	doc, _, _ := c.runTests(w.l, target, pattern)
	return doc
}

// DescribeRun words why a run that went through the controller did not start
// or ended badly, as pagezero run says it. It is empty for a run that is
// going well.
func (w *Workspace) DescribeRun(st ide.Status) string {
	var buf bytes.Buffer
	c := &cmd{env: w.c.env}
	c.env.Stdout, c.env.Stderr = &buf, &buf
	switch st.Kind {
	case ide.KindBuildFailed, ide.KindCancelled, ide.KindError, ide.KindNoVice, ide.KindNoDialect,
		ide.KindNotC64, ide.KindC64Only, ide.KindBadSIDChips, ide.KindCrashed:
		c.runFailed(st, w.l)
	}
	return oneLine(buf.String(), 4*maxMessage)
}

// ProblemsOf converts the diagnostics of a tool to problems, as the commands
// print them.
// AllProblemsOf converts the diagnostics of a tool without a cap, for a caller
// that filters before it caps (see CapProblems).
func AllProblemsOf(ds []toolchain.Diagnostic) []Problem { return problemsOf(ds) }

// CapProblems bounds a list as the commands do, errors first.
func CapProblems(ps []Problem) []Problem { return capProblems(ps) }

func ProblemsOf(ds []toolchain.Diagnostic) []Problem { return capProblems(problemsOf(ds)) }

// OneLine makes text from outside fit one line, cut after max bytes.
func OneLine(s string, max int) string { return oneLine(s, max) }
