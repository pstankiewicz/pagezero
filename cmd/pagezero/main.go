// Command pagezero is the PageZero IDE for the Commodore 64.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gioui.org/app"

	"pagezero/internal/audio"
	"pagezero/internal/cli"
	"pagezero/internal/crashlog"
	"pagezero/internal/dapserver"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/lspserver"
	"pagezero/internal/mcp"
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
		if os.Args[1] == "mcp" {
			// Standard output is the protocol and nothing else: anything
			// that prints by accident goes to standard error.
			out := os.Stdout
			os.Stdout = os.Stderr
			os.Exit(mcp.Run(os.Args[2:], os.Stdin, out, os.Stderr, version))
		}
		if os.Args[1] == "dap" {
			out := os.Stdout
			os.Stdout = os.Stderr
			os.Exit(dapserver.Run(os.Args[2:], os.Stdin, out, os.Stderr, version))
		}
		if os.Args[1] == "lsp" {
			out := os.Stdout
			os.Stdout = os.Stderr
			os.Exit(lspserver.Run(os.Args[2:], os.Stdin, out, os.Stderr, version))
		}
		os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	start := time.Now()

	benchStartup := flag.Bool("bench-startup", false, "exit after the first frame and write a bench report (for the budget harness)")
	benchIdle := flag.Duration("bench-idle", 0, "stay idle this long after the first frame, then write a bench report and exit")
	benchKeys := flag.Int("bench-keys", 0, "after the first frame, type this many characters and time each until its frame is drawn")
	benchLayout := flag.Int("bench-layout", 0, "without a window, type this many characters in the middle of the file and time each until the editor's layout is done")
	benchProject := flag.Bool("bench-project", false, "with -bench-idle and a project folder: open every file of the project in a tab before measuring")
	benchReport := flag.String("bench-report", "", "path of the JSON bench report")
	showVersion := flag.Bool("version", false, "print the version and exit")
	showLibs := flag.Bool("version-libs", false, "print the versions of the bundled SID emulation and audio libraries and exit")
	smokeReport := flag.String("smoke-report", "", "write the window's state (tabs, project, open question) to this JSON file as it changes (for tools/smoke)")
	lang := flag.String("lang", "", "UI language (BCP 47 tag, e.g. en or pl); default: [ui] language in settings.toml, else the system")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: pagezero [flags] [file | project folder]")
		fmt.Fprintln(flag.CommandLine.Output(), "       pagezero <command> ...")
		fmt.Fprintln(flag.CommandLine.Output())
		flag.PrintDefaults()
		fmt.Fprintln(flag.CommandLine.Output())
		fmt.Fprintln(flag.CommandLine.Output(), cli.UsageText)
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("pagezero", version)
		return
	}
	if *showLibs {
		// Naming the libraries here also keeps them linked, which the budget
		// bench needs to measure; nothing of them runs at startup.
		fmt.Printf("reSIDfp %s, miniaudio %s\n", orNone(sid.Version()), orNone(audio.Version()))
		return
	}
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}

	bench := *benchStartup || *benchIdle > 0 || *benchKeys > 0
	if *benchProject && (*benchIdle <= 0 || flag.NArg() != 1) {
		fmt.Fprintln(os.Stderr, "pagezero: -bench-project needs -bench-idle and a project folder")
		os.Exit(2)
	}
	if (bench || *benchLayout > 0) && *benchReport == "" {
		fmt.Fprintln(os.Stderr, "pagezero: -bench-report is required with the -bench-* modes")
		os.Exit(2)
	}
	if *benchLayout > 0 {
		if flag.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "pagezero: -bench-layout needs a file")
			os.Exit(2)
		}
		if err := ui.BenchLayout(flag.Arg(0), *benchLayout, *benchReport); err != nil {
			fmt.Fprintln(os.Stderr, "pagezero:", err)
			os.Exit(1)
		}
		return
	}

	startCPUProfile()

	// A crash of the app started from the Finder or the Start menu has no
	// stderr to land on: keep its stack in crash.log in the PageZero folder.
	if !bench {
		if cfg := ide.DefaultUserConfig(); cfg != nil {
			ui.AtExit(crashlog.Install(cfg.Dir))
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

	opts := ui.Options{Tr: tr, Path: flag.Arg(0), Version: version, LangPinned: *lang != "", SmokeReport: *smokeReport}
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
