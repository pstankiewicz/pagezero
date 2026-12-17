package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"pagezero/internal/cli"
)

// windowFlags are the flags of the window mode.
type windowFlags struct {
	fs                                      *flag.FlagSet
	benchStartup, benchProject, showVersion *bool
	showLibs                                *bool
	benchIdle                               *time.Duration
	benchKeys, benchLayout                  *int
	benchReport, smokeReport, lang          *string
}

// newWindowFlags defines the flags; their descriptions are in the language of
// the app (see cli.SetLang). Errors are returned by Parse, not printed.
func newWindowFlags(out io.Writer) *windowFlags {
	fs := flag.NewFlagSet("pagezero", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	w := &windowFlags{fs: fs}
	w.benchStartup = fs.Bool("bench-startup", false, cli.T("cli_wflag_bench_startup"))
	w.benchIdle = fs.Duration("bench-idle", 0, cli.T("cli_wflag_bench_idle"))
	w.benchKeys = fs.Int("bench-keys", 0, cli.T("cli_wflag_bench_keys"))
	w.benchLayout = fs.Int("bench-layout", 0, cli.T("cli_wflag_bench_layout"))
	w.benchProject = fs.Bool("bench-project", false, cli.T("cli_wflag_bench_project"))
	w.benchReport = fs.String("bench-report", "", cli.T("cli_wflag_bench_report"))
	w.showVersion = fs.Bool("version", false, cli.T("cli_wflag_version"))
	w.showLibs = fs.Bool("version-libs", false, cli.T("cli_wflag_version_libs"))
	w.smokeReport = fs.String("smoke-report", "", cli.T("cli_wflag_smoke_report"))
	w.lang = fs.String("lang", "", cli.T("cli_wflag_lang"))
	return w
}

// usage prints the help of the window mode to out.
func (w *windowFlags) usage(out io.Writer) {
	fmt.Fprintln(out, cli.WindowUsage())
	fmt.Fprintln(out)
	cli.PrintFlags(out, w.fs)
	fmt.Fprintln(out)
	fmt.Fprintln(out, cli.UsageText())
}

// parse reads args. help is true for -h; err is a localized message.
func (w *windowFlags) parse(args []string) (help bool, err error) {
	if e := w.fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return true, nil
		}
		return false, errors.New(cli.FlagError(e))
	}
	return false, nil
}

// pinLang makes the texts of the command line follow -lang, which is read
// from the arguments before they are parsed (so a bad flag is worded in it).
func pinLang(args []string) {
	for i, a := range args {
		for _, p := range []string{"-lang", "--lang"} {
			if a == p && i+1 < len(args) {
				cli.SetLang(args[i+1])
			} else if len(a) > len(p)+1 && a[:len(p)+1] == p+"=" {
				cli.SetLang(a[len(p)+1:])
			}
		}
	}
}
