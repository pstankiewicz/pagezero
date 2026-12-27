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
	"strconv"
	"strings"
	"syscall"

	"pagezero/internal/build"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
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

// Distance is the edit distance (insert, delete, replace, swap of two
// neighbours) between a and b, counted in runes. It is linear in memory and
// quadratic only in the two short words it is given.
func Distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	prev2 := make([]int, len(y)+1)
	prev := make([]int, len(y)+1)
	cur := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(y)]
}

// NearCommand returns the command that word is a likely typo of (within edit
// distance 2), or "". A path-like word (a dot or a separator) is never one.
func NearCommand(word string) string {
	if word == "" || len(word) > 16 || strings.ContainsAny(word, "./\\:") {
		return ""
	}
	best, bestD := "", 3
	for _, c := range Commands {
		if d := Distance(word, c); d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

// TypoHint is the one stderr line for pagezero <word> when no file or folder
// <word> exists and word is near a command; "" otherwise.
func TypoHint(word string) string {
	c := NearCommand(word)
	if c == "" {
		return ""
	}
	if _, err := os.Lstat(word); err == nil {
		return ""
	}
	return appLocalizer().TF("cli_typo_hint", map[string]any{"Word": quote(word), "Cmd": quote(c)})
}

// appLocalizer is the localizer of the texts that need no project: the
// language of the app ([ui] language, else the system, else English).
func appLocalizer() *i18n.Localizer {
	setting := ""
	if s, _, err := settings.LoadDefault(); err == nil {
		setting = s.UI.Language
	}
	return localizerFor(setting)
}

func localizerFor(setting string) *i18n.Localizer {
	tag := i18n.Choose(langPinned, setting)
	if tag == "" {
		tag = "en"
	}
	if tr, err := i18n.New(tag); err == nil {
		return tr
	}
	tr, _ := i18n.New("en")
	return tr
}

// UsageText lists the commands, for pagezero -h and pagezero help, in the
// language of the app.
func UsageText() string { return appLocalizer().T("cli_usage_commands") }

// WindowUsage is the first lines of pagezero -h, in the language of the app.
func WindowUsage() string { return appLocalizer().T("cli_usage_window") }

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
	// One language for the whole run: the settings, else the system.
	if set, err := env.LoadSettings(); err == nil {
		c.tr = c.translator(&loaded{set: set})
	}
	if len(args) == 0 {
		return c.usageError(c.T("cli_err_no_command"))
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
		return c.usageError(c.TF("cli_err_not_built", map[string]any{"Name": "mcp"}))
	case "lsp":
		return c.usageError(c.TF("cli_err_not_built", map[string]any{"Name": "lsp"}))
	case "dap":
		// Started by the program itself, like mcp (package dapserver).
		return c.usageError(c.TF("cli_err_not_built", map[string]any{"Name": "dap"}))
	case "help":
		return c.help(args[1:])
	}
	return c.usageError(c.TF("cli_err_unknown_command", map[string]any{"Name": quote(args[0])}))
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
	// counts as in the app: [ui] language, else the system language, else
	// English.
	english bool
	// tr is the localizer of the texts of pagezero test, set when it runs.
	tr *i18n.Localizer
}

// translator is the localizer of the texts that come from the IDE's
// translations (the 6502 test rows). It never fails: when a language cannot
// be loaded, English is used.
func (c *cmd) translator(l *loaded) *i18n.Localizer {
	tag := "en"
	if !c.english {
		// The rule of the app: [ui] language, else the system language.
		setting := ""
		if l != nil {
			setting = l.set.UI.Language
		}
		if t := i18n.Choose("", setting); t != "" {
			tag = t
		}
	}
	if tr, err := i18n.New(tag); err == nil {
		return tr
	}
	tr, _ := i18n.New("en")
	return tr
}

// T and TF word a text of the command line in the language of the settings
// (English until a command has read them).
func (c *cmd) T(id string) string {
	return c.TF(id, nil)
}

func (c *cmd) TF(id string, data map[string]any) string {
	return c.loc().TF(id, data)
}

// loc is the localizer of the run.
func (c *cmd) loc() *i18n.Localizer {
	if c.tr == nil {
		c.tr = c.translator(nil)
	}
	return c.tr
}

// plCount is 0 for the Polish singular, 1 for the "few" form, 2 for "many".
func plCount(n int) int {
	switch {
	case n == 1:
		return 0
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return 1
	}
	return 2
}

// count words the error and warning counts ("errors: 2") and a byte count
// with the right plural.
func (c *cmd) count(kind string, n int) string {
	d := map[string]any{"N": n}
	i := plCount(n)
	switch kind {
	case "error":
		return c.TF("cli_errors_n", d)
	case "warning":
		return c.TF("cli_warnings_n", d)
	}
	return [3]string{c.TF("bytes_one", d), c.TF("bytes_few", d), c.TF("bytes_many", d)}[i]
}

func (c *cmd) out(format string, a ...any) { fmt.Fprintf(c.env.Stdout, format, a...) }
func (c *cmd) err(format string, a ...any) { fmt.Fprintf(c.env.Stderr, format, a...) }

// usageError says what is wrong with the command line and where the help is.
func (c *cmd) usageError(msg string) int {
	c.err("pagezero: %s\n%s\n", msg, c.T("cli_err_hint"))
	return ExitUsage
}

// ServerUsage is the help text of the protocol servers mcp, lsp and dap, the
// same for pagezero help <command> and for <command> -h, in the language of
// the app (settings, else the system). It is empty for any other name.
func ServerUsage(name string) string {
	return serverUsage(appLocalizer(), name)
}

func serverUsage(tr *i18n.Localizer, name string) string {
	switch name {
	case "mcp":
		return tr.T("cli_usage_mcp")
	case "lsp":
		return tr.T("cli_usage_lsp")
	case "dap":
		return tr.T("cli_usage_dap")
	}
	return ""
}

// ServerFlagError is the error line of a flag a server does not know.
func ServerFlagError(name, flag string) string {
	return "pagezero " + name + ": " + appLocalizer().TF("cli_err_unknown_flag", map[string]any{"Flag": quote(flag)})
}

// ServerFoldersError is the error line of two project folders given to a server.
func ServerFoldersError(name, a, b string) string {
	return "pagezero " + name + ": " + appLocalizer().TF("cli_err_more_folders_server", map[string]any{"A": quote(a), "B": quote(b)})
}

// NoFolderText is what a project folder that does not exist is told.
func NoFolderText(dir string) string {
	return appLocalizer().TF("cli_open_no_folder", map[string]any{"Dir": quote(dir), "File": project.FileName})
}

func (c *cmd) help(args []string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "-help" || args[0] == "--help") {
		args = nil
	}
	if len(args) > 1 {
		return c.usageError(c.T("cli_err_help_args"))
	}
	if len(args) == 1 && args[0] == "help" {
		args = nil
	}
	if len(args) == 1 {
		if !IsCommand(args[0]) {
			return c.usageError(c.TF("cli_err_unknown_command", map[string]any{"Name": quote(args[0])}))
		}
		if u := serverUsage(c.loc(), args[0]); u != "" {
			c.out("%s\n", u)
			return ExitOK
		}
		c.printUsage(c.env.Stdout, args[0])
		return ExitOK
	}
	c.out("%s\n\n%s\n", c.T("cli_usage_window"), c.T("cli_usage_commands"))
	return ExitOK
}

// printUsage writes the usage of the command name (build, test or run) and
// the description of its flags.
func (c *cmd) printUsage(w io.Writer, name string) {
	fs, _ := newFlags(c, name)
	fmt.Fprintf(w, "%s\n", c.TF("cli_usage_cmd", map[string]any{"Name": name, "Flags": flagSummary(c, fs)}))
	fs.VisitAll(func(f *flag.Flag) {
		fmt.Fprintf(w, "  -%s\n    \t%s\n", f.Name, f.Usage)
	})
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
func newFlags(c *cmd, name string) (*flag.FlagSet, *options) {
	o := &options{}
	fs := flag.NewFlagSet("pagezero "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.target, "target", "", c.T("cli_flag_target"))
	switch name {
	case "build":
		fs.BoolVar(&o.json, "json", false, c.T("cli_flag_json"))
		fs.BoolVar(&o.rebuild, "rebuild", false, c.T("cli_flag_rebuild"))
	case "test":
		fs.BoolVar(&o.json, "json", false, c.T("cli_flag_json"))
		fs.StringVar(&o.pattern, "run", "", c.T("cli_flag_run"))
	}
	return fs, o
}

func flagSummary(c *cmd, fs *flag.FlagSet) string {
	var b strings.Builder
	fs.VisitAll(func(f *flag.Flag) {
		b.WriteString(" [-" + f.Name)
		if _, isBool := f.Value.(interface{ IsBoolFlag() bool }); !isBool {
			b.WriteString(" " + c.T("cli_flag_value"))
		}
		b.WriteString("]")
	})
	return b.String()
}

// parse reads the arguments of a command. Flags and the project directory
// may come in any order; "--" ends the flags. ok is false when the command
// must end with the returned code (an error, or -h).
func (c *cmd) parse(name string, args []string) (o *options, code int, ok bool) {
	fs, o := newFlags(c, name)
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
			// The error line and the usage of the command, like mcp, lsp and dap.
			c.err("pagezero: %s\n", c.cleanFlagError(name, err))
			c.printUsage(c.env.Stderr, name)
			return o, ExitUsage, false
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
		return o, c.usageError(c.TF("cli_err_more_folders", map[string]any{"Cmd": name, "A": quote(pos[0]), "B": quote(pos[1])})), false
	}
	if len(pos) == 1 {
		o.dir = pos[0]
	}
	return o, 0, true
}

// cleanFlagError words the flag package's errors for the command name.
func (c *cmd) cleanFlagError(name string, err error) string {
	return name + ": " + flagErrorWith(c.loc(), err)
}

// FlagError words an error of the flag package (an unknown flag, a missing
// value, a value that does not fit) in the language of the app, naming the
// flag and the bad value.
func FlagError(err error) string { return flagErrorWith(appLocalizer(), err) }

func flagErrorWith(tr *i18n.Localizer, err error) string {
	s := err.Error()
	if f, ok := strings.CutPrefix(s, "flag provided but not defined: "); ok {
		return tr.TF("cli_err_unknown_flag", map[string]any{"Flag": quote(f)})
	}
	if f, ok := strings.CutPrefix(s, "flag needs an argument: "); ok {
		return tr.TF("cli_err_flag_needs_value", map[string]any{"Flag": quote(f)})
	}
	// invalid value "x" for flag -name: reason
	// invalid boolean value "x" for -name: reason
	if i := strings.Index(s, `"`); i >= 0 {
		rest := s[i+1:]
		if j := strings.LastIndex(rest, `" for `); j >= 0 {
			val := rest[:j]
			fl := strings.TrimPrefix(rest[j+len(`" for `):], "flag ")
			fl, _, _ = strings.Cut(fl, ":")
			return tr.TF("cli_err_flag_bad", map[string]any{"Flag": quote(fl), "Value": quote(val)})
		}
	}
	return tr.TF("cli_err_flag_bad", map[string]any{"Flag": quote("?"), "Value": quote("?")})
}

// PrintFlags lists the flags of fs with their descriptions, in the language
// of the app (the flag package would print its English type names).
func PrintFlags(w io.Writer, fs *flag.FlagSet) {
	tr := appLocalizer()
	fs.VisitAll(func(f *flag.Flag) {
		v := ""
		if _, isBool := f.Value.(interface{ IsBoolFlag() bool }); !isBool {
			v = " " + tr.T("cli_flag_value")
		}
		fmt.Fprintf(w, "  -%s%s\n    \t%s\n", f.Name, v, f.Usage)
	})
}

// SetLang pins the language of the texts of this package (the -lang flag of
// the window mode); "" leaves the settings and the system to decide.
func SetLang(tag string) { langPinned = tag }

var langPinned string

// T and TF word a text of the program's own command line in the
// language of the app.
func T(id string) string { return appLocalizer().T(id) }

func TF(id string, data map[string]any) string { return appLocalizer().TF(id, data) }

// quote shows an argument from the command line in a message.
func quote(s string) string { return "\"" + oneLine(s, 200) + "\"" }

// loaded is a project ready for a command.
type loaded struct {
	p       *project.Project
	target  string
	set     settings.Settings
	trusted bool
	// profile is the build profile to use; empty is the project's default.
	profile string
	// defines are the per-build overrides (see Workspace.SetDefines).
	defines map[string]int64
}

// open finds and loads the project, picks the target, and reads the user's
// settings and the trusted folders. On failure it returns the problems to
// show (the exit code is ExitUsage).
func (c *cmd) open(o *options) (*loaded, []Problem) {
	fail := func(msg string) (*loaded, []Problem) {
		return nil, []Problem{{Severity: "error", Message: msg}}
	}
	// The settings come first, so every text that follows speaks their language.
	set, setErr := c.env.LoadSettings()
	if setErr == nil {
		c.tr = c.translator(&loaded{set: set})
	}
	dir := o.dir
	if dir == "" {
		wd, err := c.env.Getwd()
		if err != nil {
			return fail(c.TF("cli_open_no_cwd", map[string]any{"Err": oneLine(err.Error(), 300)}))
		}
		dir = wd
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fail(c.TF("cli_open_bad_folder", map[string]any{"Dir": quote(dir)}))
	}
	st, err := os.Stat(abs)
	if err == nil && !st.IsDir() && strings.EqualFold(filepath.Base(abs), project.FileName) {
		abs = filepath.Dir(abs)
		st, err = os.Stat(abs)
	}
	switch {
	case err != nil:
		return fail(c.TF("cli_open_no_folder", map[string]any{"Dir": quote(dir), "File": project.FileName}))
	case !st.IsDir():
		return fail(c.TF("cli_open_is_file", map[string]any{"Dir": quote(dir), "File": project.FileName}))
	}
	ws := ide.Discover(abs)
	if ws.Err != nil {
		return nil, projectProblems(ws.Err)
	}
	if ws.Project == nil {
		return fail(c.TF("cli_open_no_project", map[string]any{"File": project.FileName, "Dir": quote(abs)}))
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
		return fail(c.TF("cli_open_no_target", map[string]any{"Target": quote(target), "Names": strings.Join(names, ", ")}))
	}
	if target == "" {
		return fail(c.TF("cli_open_target_none", map[string]any{"File": project.FileName}))
	}
	if setErr != nil {
		return fail(c.TF("cli_open_settings", map[string]any{"Err": oneLine(setErr.Error(), 300)}))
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
func (c *cmd) trustMessage(root string) string {
	return c.TF("cli_trust", map[string]any{"Root": quote(MiddleEllipsis(root, 160))})
}

// unsafeRune reports C1 controls (U+009B is a one-character CSI of 8-bit
// terminals), line and paragraph separators and the bidi controls, which can
// change a terminal or make text look different from what it is.
func unsafeRune(r rune) bool {
	return r >= 0x80 && r <= 0x9f || r == 0x061C || r == 0x200E || r == 0x200F ||
		r == 0x2028 || r == 0x2029 || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

// oneLine makes text from outside fit one line: line breaks and control
// characters (C1 and bidi ones too) become blanks, and the text is cut after max bytes.
func oneLine(s string, max int) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r < ' ' || r == 0x7f || unsafeRune(r) {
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

// keyedText words a message PageZero reports itself (a missing tool) in the
// language of the settings: key is the ID of a locale entry whose {{.Value}}
// is arg. It is "" when the key is unknown or needs more than one value.
func (c *cmd) keyedText(key, arg string) string {
	if key == "" {
		return ""
	}
	if c.tr == nil {
		c.tr = c.translator(nil)
	}
	data := map[string]any{"Value": arg}
	for i, a := range strings.Split(arg, toolchain.ArgSep) {
		data["Arg"+strconv.Itoa(i+1)] = a
	}
	txt := c.tr.TF(key, data)
	if txt == key || strings.Contains(txt, "<no value>") || strings.Contains(txt, "{{") {
		return ""
	}
	return oneLine(txt, maxMessage)
}
