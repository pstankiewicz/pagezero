package dapserver

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"pagezero/internal/cli"
	"pagezero/internal/mcp"
)

// Run is pagezero dap: args are the arguments after the command name. It
// serves on in and out until the input ends or a signal comes, and returns
// the exit code. out is the protocol stream; nothing else is written to it.
func Run(args []string, in io.Reader, out, stderr io.Writer, version string) int {
	dir := ""
	for _, a := range args {
		switch {
		case a == "-h" || a == "-help" || a == "--help":
			fmt.Fprintln(out, cli.ServerUsage("dap"))
			return cli.ExitOK
		case len(a) > 0 && a[0] == '-' && a != "-":
			fmt.Fprintln(stderr, cli.ServerFlagError("dap", a))
			fmt.Fprintln(stderr, cli.ServerUsage("dap"))
			return cli.ExitUsage
		case dir != "":
			fmt.Fprintln(stderr, cli.ServerFoldersError("dap", dir, a))
			return cli.ExitUsage
		default:
			dir = a
		}
	}
	root, err := mcp.Root(dir)
	if err != nil {
		fmt.Fprintln(stderr, "pagezero dap: "+cli.TF("cli_err_no_root", map[string]any{"Err": err.Error()}))
		return cli.ExitUsage
	}
	if msg := mcp.CheckRoot(dir, root); msg != "" {
		fmt.Fprintln(stderr, "pagezero dap:", msg)
		return cli.ExitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	srv := NewServer(Config{Dir: root, Version: version, Stderr: stderr}, out)
	if err := srv.Serve(ctx, in); err != nil && ctx.Err() == nil {
		fmt.Fprintln(stderr, "pagezero dap:", err)
		return cli.ExitFailed
	}
	return cli.ExitOK
}
