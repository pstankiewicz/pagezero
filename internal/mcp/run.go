package mcp

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"pagezero/internal/cli"
)

// Run is pagezero mcp: args are the arguments after the command name. It
// serves on in and out until the input ends or a signal comes, and returns
// the exit code. out is the protocol stream; nothing else is written to it.
func Run(args []string, in io.Reader, out, stderr io.Writer, version string) int {
	dir := ""
	for _, a := range args {
		switch {
		case a == "-h" || a == "-help" || a == "--help":
			fmt.Fprintln(stderr, "usage: pagezero mcp [project-dir]\nServes the project to an AI agent over MCP on standard input and output.")
			return cli.ExitOK
		case len(a) > 0 && a[0] == '-' && a != "-":
			fmt.Fprintf(stderr, "pagezero mcp: unknown flag %q\n", a)
			return cli.ExitUsage
		case dir != "":
			fmt.Fprintln(stderr, "pagezero mcp: more than one project folder given")
			return cli.ExitUsage
		default:
			dir = a
		}
	}
	root, err := Root(dir)
	if err != nil {
		fmt.Fprintln(stderr, "pagezero mcp: cannot tell the project folder:", err)
		return cli.ExitUsage
	}
	if _, err := os.Stat(root + string(os.PathSeparator) + "pagezero.toml"); err != nil {
		fmt.Fprintf(stderr, "pagezero mcp: there is no pagezero.toml in %q. Give the project folder.\n", root)
		return cli.ExitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	srv := NewServer(Config{Dir: root, Version: version, Stderr: stderr}, out)
	if err := srv.Serve(ctx, in); err != nil && ctx.Err() == nil {
		fmt.Fprintln(stderr, "pagezero mcp:", err)
		return cli.ExitFailed
	}
	return cli.ExitOK
}
