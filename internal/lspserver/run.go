package lspserver

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"pagezero/internal/cli"
)

const usage = `usage: pagezero lsp [--stdio] [project-dir]
Serves PageZero's language features to an editor over the Language Server
Protocol on standard input and output (no network). The editor names the
project folder; project-dir is used when it names none.`

// Run is pagezero lsp: args are the arguments after the command name. It
// serves on in and out until the client exits or the input ends, and returns
// the exit code. out is the protocol stream; nothing else is written to it.
func Run(args []string, in io.Reader, out, stderr io.Writer, version string) int {
	dir := ""
	for _, a := range args {
		switch {
		case a == "-h" || a == "-help" || a == "--help":
			fmt.Fprintln(stderr, usage)
			return cli.ExitOK
		case a == "--stdio" || a == "-stdio":
			// The only transport; clients such as VS Code add the flag.
		case strings.HasPrefix(a, "--clientProcessId"):
			// The client ending closes the pipe, which ends the server.
		case strings.HasPrefix(a, "--socket") || strings.HasPrefix(a, "--port") || strings.HasPrefix(a, "--pipe") || strings.HasPrefix(a, "--node-ipc"):
			fmt.Fprintf(stderr, "pagezero lsp: %s is not supported: the server talks on standard input and output only\n", strings.SplitN(a, "=", 2)[0])
			return cli.ExitUsage
		case len(a) > 0 && a[0] == '-' && a != "-":
			fmt.Fprintf(stderr, "pagezero lsp: unknown flag %q\n", a)
			return cli.ExitUsage
		case dir != "":
			fmt.Fprintln(stderr, "pagezero lsp: more than one project folder given")
			return cli.ExitUsage
		default:
			dir = a
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	defer close(done)
	defer signal.Stop(sig)
	go func() {
		select {
		case <-sig:
			os.Exit(cli.ExitSignal) // blocked in a read of the input
		case <-done:
		}
	}()
	return New(Config{Version: version, Dir: dir, Stderr: stderr}, out).Serve(in)
}
