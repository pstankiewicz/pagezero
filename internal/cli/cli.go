// Package cli is PageZero's command-line mode: pagezero build, test and run
// work on a project folder without a window. The commands use the same
// build, 6502 test and launch code as the IDE; this package only reads the
// arguments, applies the trusted-folder rules and prints the results. It
// imports no window code.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"pagezero/internal/build"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// Exit codes of the commands.
const (
	ExitOK     = 0   // the command did what it was asked to
	ExitFailed = 1   // the build or a test failed, or a tool is missing
	ExitUsage  = 2   // wrong arguments, no usable project, an untrusted folder
	ExitSignal = 130 // ended by Ctrl+C or a termination signal
)

// Commands are the names that start the command-line mode.
var Commands = []string{"build", "test", "run", "mcp", "lsp", "dap", "help"}

// IsCommand reports whether the first argument of the program names a
// command. A folder with such a name is opened as ./build.
func IsCommand(arg string) bool {
	for _, c := range Commands {
		if arg == c {
			return true
		}
	}
	return false
}

// UsageText lists the commands, for pagezero -h and pagezero help.
const UsageText = `commands (no window opens):
  pagezero build [project-dir] [-target name] [-rebuild] [-json]
      Build a target of the project. Default: the first target.
  pagezero test  [project-dir] [-target name] [-run pattern] [-json]
      Run the 6502 unit tests (the "; @test" lines of the assembler sources).
  pagezero run   [project-dir] [-target name]
      Build, then run the program in the emulator and wait until it ends.
  pagezero mcp   [project-dir]
      Serve the project to an AI agent over the Model Context Protocol on
      standard input and output (no network). See the manual, section 3.5.
  pagezero lsp   [project-dir]
      Serve the project to other editors (VS Code, Neovim, Zed, Helix) over
      the Language Server Protocol on standard input and output (no network).
      See the manual, section 3.6.
  pagezero dap   [project-dir]
      Debug the project in VICE from VS Code, Neovim, Zed or another editor
      over the Debug Adapter Protocol on standard input and output (no
      network). See the manual, section 3.7.
  pagezero help [command]

The project directory defaults to the current directory. Problems print as
"file:line:col: severity: message", with the file relative to the project.
Exit codes: 0 ok, 1 build or tests failed, 2 usage or project error.`

// Env is everything the commands need from the outside world. Run fills it
// with the real thing; tests replace parts of it.
type Env struct {
	Stdout, Stderr io.Writer
	// Getwd is the current directory (os.Getwd).
	Getwd func() (string, error)
	// LoadSettings reads the user's settings; nil means settings.LoadDefault.
	LoadSettings func() (settings.Settings, error)
	// Build builds one target; nil means build.Build.
	Build func(ctx context.Context, p *project.Project, target string, o build.Options) (*build.Result, error)
	// NewController makes the controller of a run, given the function it
	// calls when its status changes; nil means the IDE's own
	// (ide.DefaultDeps).
	NewController func(wake func()) *ide.Controller
	// Ctx ends the command early (Ctrl+C); nil means never.
	Ctx context.Context
}

// Run runs the command args[0] with the real environment and returns the
// exit code of the process. Ctrl+C and a termination signal cancel it.
func Run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	return Main(args, Env{Stdout: stdout, Stderr: stderr, Ctx: ctx})
}

// Main runs the command args[0] (build, test, run or help) and returns the
// exit code.
func Main(args []string, env Env) int {
	env = env.withDefaults()
	c := &cmd{env: env}
	if len(args) == 0 {
		return c.usageError("no command given")
	}
	switch args[0] {
	case "build":
		return c.build(args[1:])
	case "test":
		return c.test(args[1:])
	case "run":
		return c.run(args[1:])
	case "mcp":
		// The program starts the server itself (package mcp, which needs
		// this one); here it has no meaning.
		return c.usageError("mcp is not available in this build")
	case "lsp":
		return c.usageError("lsp is not available in this build")
	case "dap":
		// Started by the program itself, like mcp (package dapserver).
		return c.usageError("dap is not available in this build")
	case "help":
		return c.help(args[1:])
	}
	return c.usageError("unknown command " + quote(args[0]))
}

// withDefaults fills in what env leaves nil with the real thing.
func (env Env) withDefaults() Env {
	if env.Getwd == nil {
		env.Getwd = os.Getwd
	}
	if env.LoadSettings == nil {
		env.LoadSettings = func() (settings.Settings, error) {
			s, _, err := settings.LoadDefault()
			return s, err
		}
	}
	if env.Build == nil {
		env.Build = build.Build
	}
	if env.Ctx == nil {
		env.Ctx = context.Background()
	}
	return env
}

// cmd is one invocation.
type cmd struct {
	env Env
	// english forces English texts (the MCP tools); otherwise the language
	// of the user's settings counts, and English when it is not set.
	english bool
	// tr is the localizer of the texts of pagezero test, set when it runs.
	tr *i18n.Localizer
}

// translator is the localizer of the texts that come from the IDE's
// translations (the 6502 test rows). It never fails: when a language cannot
// be loaded, English is used.
func (c *cmd) translator(l *loaded) *i18n.Localizer {
	tag := "en"
	if !c.english && l != nil && l.set.UI.Language != "" {
		tag = l.set.UI.Language
	}
	if tr, err := i18n.New(tag); err == nil {
		return tr
	}
	tr, _ := i18n.New("en")
	return tr
}

func (c *cmd) out(format string, a ...any) { fmt.Fprintf(c.env.Stdout, format, a...) }
func (c *cmd) err(format string, a ...any) { fmt.Fprintf(c.env.Stderr, format, a...) }

// usageError says what is wrong with the command line and where the help is.
func (c *cmd) usageError(msg string) int {
	c.err("pagezero: %s\nRun \"pagezero help\" for the list of commands.\n", msg)
	return ExitUsage
}

// ServerUsage is the help text of the protocol servers mcp, lsp and dap, the
// same for pagezero help <command> and for <command> -h. It is empty for any
// other name.
func ServerUsage(name string) string {
	switch name {
	case "mcp":
		return "usage: pagezero mcp [-h] [project-dir]\nServes the project to an AI agent over the Model Context Protocol on standard\ninput and output (no network). See the manual, section 3.5."
	case "lsp":
		return "usage: pagezero lsp [--stdio] [-h] [project-dir]\nServes PageZero's language features to an editor over the Language Server\nProtocol on standard input and output (no network). The editor names the\nproject folder; project-dir is used when it names none. See the manual,\nsection 3.6."
	case "dap":
		return "usage: pagezero dap [-h] [project-dir]\nDebugs the project in VICE over the Debug Adapter Protocol on standard input\nand output (no network). See the manual, section 3.7."
	}
	return ""
}

// NoFolderText is what a project folder that does not exist is told.
func NoFolderText(dir string) string {
	return "The folder " + quote(dir) + " does not exist. Give the folder that holds " + project.FileName + "."
}

func (c *cmd) help(args []string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "-help" || args[0] == "--help") {
		args = nil
	}
	if len(args) > 1 {
		return c.usageError("help takes at most one command name")
	}
	if len(args) == 1 {
		if !IsCommand(args[0]) || args[0] == "help" {
			return c.usageError("unknown command " + quote(args[0]))
		}
		if u := ServerUsage(args[0]); u != "" {
			c.out("%s\n", u)
			return ExitOK
		}
		fs, _ := newFlags(args[0])
		c.out("usage: pagezero %s [project-dir]%s\n", args[0], flagSummary(fs))
		fs.SetOutput(c.env.Stdout)
		fs.PrintDefaults()
		return ExitOK
	}
	c.out("usage: pagezero [flags] [file | project folder]   open the window\n       pagezero <command> ...\n\n%s\n", UsageText)
	return ExitOK
}

// options are the flags of the commands.
type options struct {
	target  string
	json    bool
	rebuild bool
	pattern string
	dir     string // the project directory argument, "" for the current one
}

// newFlags makes the flag set of a command. The returned options are filled
// by Parse.
func newFlags(name string) (*flag.FlagSet, *options) {
	o := &options{}
	fs := flag.NewFlagSet("pagezero "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.target, "target", "", "the target to use (default: the first target of pagezero.toml)")
	switch name {
	case "build":
		fs.BoolVar(&o.json, "json", false, "print one JSON document instead of text")
		fs.BoolVar(&o.rebuild, "rebuild", false, "build even when nothing changed since the last build")
	case "test":
		fs.BoolVar(&o.json, "json", false, "print one JSON document instead of text")
		fs.StringVar(&o.pattern, "run", "", "run only the tests whose name contains this text (any case)")
	}
	return fs, o
}

func flagSummary(fs *flag.FlagSet) string {
	var b strings.Builder
	fs.VisitAll(func(f *flag.Flag) {
		b.WriteString(" [-" + f.Name)
		if _, isBool := f.Value.(interface{ IsBoolFlag() bool }); !isBool {
			b.WriteString(" value")
		}
		b.WriteString("]")
	})
	return b.String()
}

// parse reads the arguments of a command. Flags and the project directory
// may come in any order; "--" ends the flags. ok is false when the command
// must end with the returned code (an error, or -h).
func (c *cmd) parse(name string, args []string) (o *options, code int, ok bool) {
	fs, o := newFlags(name)
	var tail []string
	for i, a := range args {
		if a == "--" {
			args, tail = args[:i], args[i+1:]
			break
		}
	}
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return o, c.help([]string{name}), false
			}
			return o, c.usageError(name + ": " + cleanFlagError(err)), false
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	pos = append(pos, tail...)
	if len(pos) > 1 {
		return o, c.usageError(name + ": more than one project folder given (" + quote(pos[0]) + " and " + quote(pos[1]) + ")"), false
	}
	if len(pos) == 1 {
		o.dir = pos[0]
	}
	return o, 0, true
}

// cleanFlagError turns the flag package's messages into plain ones.
func cleanFlagError(err error) string {
	s := err.Error()
	s = strings.TrimPrefix(s, "flag provided but not defined: ")
	if s != err.Error() {
		return "unknown flag " + quote(s)
	}
	return s
}

// quote shows an argument from the command line in a message.
func quote(s string) string { return "\"" + oneLine(s, 200) + "\"" }

// loaded is a project ready for a command.
type loaded struct {
	p       *project.Project
	target  string
	set     settings.Settings
	trusted bool
}

// open finds and loads the project, picks the target, and reads the user's
// settings and the trusted folders. On failure it returns the problems to
// show (the exit code is ExitUsage).
func (c *cmd) open(o *options) (*loaded, []Problem) {
	fail := func(msg string) (*loaded, []Problem) {
		return nil, []Problem{{Severity: "error", Message: msg}}
	}
	dir := o.dir
	if dir == "" {
		wd, err := c.env.Getwd()
		if err != nil {
			return fail("Cannot tell the current directory: " + oneLine(err.Error(), 300) + ". Give the project folder as an argument.")
		}
		dir = wd
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fail("Bad project folder " + quote(dir) + ".")
	}
	st, err := os.Stat(abs)
	if err == nil && !st.IsDir() && strings.EqualFold(filepath.Base(abs), project.FileName) {
		abs = filepath.Dir(abs)
		st, err = os.Stat(abs)
	}
	switch {
	case err != nil:
		return fail(NoFolderText(dir))
	case !st.IsDir():
		return fail(quote(dir) + " is a file. Give the project folder that holds " + project.FileName + ".")
	}
	ws := ide.Discover(abs)
	if ws.Err != nil {
		return nil, projectProblems(ws.Err)
	}
	if ws.Project == nil {
		return fail("There is no " + project.FileName + " in " + quote(abs) +
			". Run the command in a project folder, or create the project in PageZero (File > New Project).")
	}
	p := ws.Project
	target := o.target
	if target == "" {
		target = ide.PickBuildTarget(p, "")
	} else if _, found := p.Target(target); !found {
		names := make([]string, 0, len(p.Targets))
		for _, t := range p.Targets {
			names = append(names, t.Name)
		}
		return fail("The project has no target " + quote(target) + ". Targets: " + strings.Join(names, ", ") + ".")
	}
	if target == "" {
		return fail(project.FileName + " has no target. Add a [[targets]] entry to it.")
	}
	set, err := c.env.LoadSettings()
	if err != nil {
		return fail("PageZero's settings file cannot be read: " + oneLine(err.Error(), 300) +
			". Open PageZero and check File > Settings.")
	}
	return &loaded{p: p, target: target, set: set, trusted: set.Trusts(p.Root)}, nil
}

// projectProblems turns a pagezero.toml that cannot be loaded into one
// problem per mistake.
func projectProblems(err error) []Problem {
	var ve *project.ValidationError
	if !errors.As(err, &ve) {
		return []Problem{{File: project.FileName, Severity: "error", Message: oneLine(err.Error(), 500)}}
	}
	out := make([]Problem, 0, len(ve.Issues))
	for _, is := range ve.Issues {
		msg := is.Message
		if is.Field != "" {
			msg = is.Field + ": " + msg
		}
		out = append(out, Problem{File: project.FileName, Line: is.Line, Col: is.Col, Severity: "error", Message: oneLine(msg, 500)})
	}
	return out
}

// trustMessage is what an untrusted folder is told: the next step.
func trustMessage(root string) string {
	return "This build runs programs named by the project's sources (KickAssembler or TRSE), so it needs a trusted folder, and " +
		quote(MiddleEllipsis(root, 160)) + " is not trusted. Open the folder in PageZero and choose File > Trust Project Folder, then run the command again."
}

// oneLine makes text from outside fit one line: line breaks and control
// characters become blanks, and the text is cut after max bytes.
func oneLine(s string, max int) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r < ' ' || r == 0x7f {
			r = ' '
		}
		if r == ' ' {
			if space {
				continue
			}
			space = true
		} else {
			space = false
		}
		if b.Len()+len(string(r)) > max {
			b.WriteString("...")
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}
