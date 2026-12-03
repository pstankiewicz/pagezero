// Command pagezero is the PageZero IDE for the Commodore 64.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/unit"

	"pagezero/internal/i18n"
	"pagezero/internal/ui"
)

func main() {
	start := time.Now()

	benchStartup := flag.Bool("bench-startup", false, "exit after the first frame and write a bench report (for the budget harness)")
	benchIdle := flag.Duration("bench-idle", 0, "stay idle this long after the first frame, then write a bench report and exit")
	benchReport := flag.String("bench-report", "", "path of the JSON bench report")
	lang := flag.String("lang", "", "UI language (BCP 47 tag, e.g. en or pl); default: from the system")
	flag.Parse()

	if (*benchStartup || *benchIdle > 0) && *benchReport == "" {
		fmt.Fprintln(os.Stderr, "pagezero: -bench-report is required with -bench-startup or -bench-idle")
		os.Exit(2)
	}

	tag := *lang
	if tag == "" {
		tag = i18n.Detect()
	}
	tr, err := i18n.New(tag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pagezero:", err)
		os.Exit(1)
	}

	opts := ui.Options{Tr: tr}
	if *benchStartup || *benchIdle > 0 {
		opts.Bench = &ui.Bench{
			Start:      start,
			ExitOnShow: *benchStartup,
			Idle:       *benchIdle,
			ReportPath: *benchReport,
		}
	}

	go func() {
		w := new(app.Window)
		w.Option(app.Title(tr.T("window_title")), app.Size(unit.Dp(1024), unit.Dp(720)))
		if err := ui.Run(w, opts); err != nil {
			fmt.Fprintln(os.Stderr, "pagezero:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}
