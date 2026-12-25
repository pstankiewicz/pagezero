// Command pagezero is the PageZero IDE for the Commodore 64.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"gioui.org/app"

	"pagezero/internal/audio"
	"pagezero/internal/buildinfo"
	"pagezero/internal/cli"
	"pagezero/internal/crashlog"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/sid"
	"pagezero/internal/ui"
	"pagezero/internal/vice"
	"pagezero/internal/x16emu"
	"pagezero/internal/xmega65"
)

// version is the release version. Release builds set it with
// -ldflags "-X main.version=...".
var version = "dev"

func main() {
	// The command-line mode (build, test, run, help) needs no window and none
	// of the setup below.
	if len(os.Args) > 1 && cli.IsCommand(os.Args[1]) {
		attachConsole()
		// A server's standard output is the protocol and nothing else:
		// anything that prints by accident goes to standard error.
		out := os.Stdout
		if isServer(os.Args[1]) {
			os.Stdout = os.Stderr
		}
		os.Exit(runCommand(os.Args[1:], os.Stdin, out, os.Stderr, version))
	}
	start := time.Now()

	pinLang(os.Args[1:])
	w := newWindowFlags(os.Stderr)
	help, err := w.parse(os.Args[1:])
	if help {
		w.usage(os.Stdout)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pagezero:", err)
		fmt.Fprintln(os.Stderr, cli.T("cli_err_hint_window"))
		os.Exit(2)
	}
	flag := w.fs
	benchStartup, benchIdle, benchKeys, benchLayout, benchProject := w.benchStartup, w.benchIdle, w.benchKeys, w.benchLayout, w.benchProject
	benchReport, showVersion, showLibs, smokeReport, lang := w.benchReport, w.showVersion, w.showLibs, w.smokeReport, w.lang
	if *showVersion {
		fmt.Println("pagezero", buildinfo.Get(version))
		return
	}
	if *showLibs {
		// Naming the libraries here also keeps them linked, which the budget
		// bench needs to measure; nothing of them runs at startup.
		fmt.Printf("reSIDfp %s, miniaudio %s\n", orNone(sid.Version()), orNone(audio.Version()))
		return
	}
	if flag.NArg() > 1 {
		w.usage(os.Stderr)
		os.Exit(2)
	}

	bench := *benchStartup || *benchIdle > 0 || *benchKeys > 0
	if *benchProject && (*benchIdle <= 0 || flag.NArg() != 1) {
		fmt.Fprintln(os.Stderr, "pagezero: "+cli.T("cli_err_bench_project"))
		os.Exit(2)
	}
	if (bench || *benchLayout > 0) && *benchReport == "" {
		fmt.Fprintln(os.Stderr, "pagezero: "+cli.T("cli_err_bench_report"))
		os.Exit(2)
	}
	if *benchLayout > 0 {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "pagezero: "+cli.T("cli_err_bench_layout"))
			os.Exit(2)
		}
		if err := ui.BenchLayout(flag.Arg(0), *benchLayout, *benchReport); err != nil {
			fmt.Fprintln(os.Stderr, "pagezero:", err)
			os.Exit(1)
		}
		return
	}

	if flag.NArg() == 1 && !bench {
		if h := cli.TypoHint(flag.Arg(0)); h != "" {
			fmt.Fprintln(os.Stderr, h)
		}
	}

	startCPUProfile()

	// A crash of the app started from the Finder or the Start menu has no
	// stderr to land on: keep its stack in crash.log in the PageZero folder.
	// A crash of an earlier run is said once in the window (crashLog).
	crashLog := ""
	if !bench {
		if cfg := ide.DefaultUserConfig(); cfg != nil {
			done, crashed := crashlog.Install(cfg.Dir)
			ui.AtExit(done)
			if crashed {
				crashLog = filepath.Join(cfg.Dir, crashlog.Name)
			}
		}
	}

	// Precedence: -lang flag, then [ui] language in settings.toml, then the
	// system. A bad settings file is reported by the IDE later; here it only
	// means no setting. Bench runs ignore the user's settings.
	settingLang := ""
	if !bench {
		if s, _, err := settings.LoadDefault(); err == nil {
			settingLang = s.UI.Language
		}
	}
	tag := i18n.Choose(*lang, settingLang)
	tr, err := i18n.New(tag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pagezero:", err)
		os.Exit(1)
	}

	// On macOS nothing but the IDE can end VICE when the IDE ends, so stop it
	// on every way out: a normal exit and the signals that end the process.
	go vice.ReapOrphans() // VICEs left by an IDE that was killed hard (macOS, BSD)
	ui.AtExit(func() { _ = vice.Shutdown(); x16emu.Shutdown(); xmega65.Shutdown() })
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		sig := <-sigs
		code := 1
		if n, ok := sig.(syscall.Signal); ok {
			code = 128 + int(n)
		}
		ui.Exit(code)
	}()

	// Without an active display Gio cannot open a window and, on macOS,
	// dies with an invalid cgo handle panic. Wait for a display instead (a
	// signal still ends the process through the handler above).
	ui.WaitForDisplay(os.Stderr)

	opts := ui.Options{Tr: tr, Path: flag.Arg(0), Version: version, LangPinned: *lang != "", SmokeReport: *smokeReport, CrashLog: crashLog}
	if !bench {
		opts.Config = ide.DefaultUserConfig()
	}
	if bench {
		opts.Bench = &ui.Bench{
			Start:      start,
			ExitOnShow: *benchStartup,
			Idle:       *benchIdle,
			Keys:       *benchKeys,
			Project:    *benchProject,
			ReportPath: *benchReport,
		}
	}

	go func() {
		w := new(app.Window)
		if err := ui.Run(w, opts); err != nil {
			fmt.Fprintln(os.Stderr, "pagezero:", err)
			ui.Exit(1)
		}
		ui.Exit(0)
	}()
	app.Main()
}

// orNone names a library that is not in this build (built without cgo).
func orNone(v string) string {
	if v == "" {
		return "none"
	}
	return v
}
