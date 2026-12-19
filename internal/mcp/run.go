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
			fmt.Fprintln(out, cli.ServerUsage("mcp"))
			return cli.ExitOK
		case len(a) > 0 && a[0] == '-' && a != "-":
			fmt.Fprintln(stderr, cli.ServerFlagError("mcp", a))
			fmt.Fprintln(stderr, cli.ServerUsage("mcp"))
			return cli.ExitUsage
		case dir != "":
			fmt.Fprintln(stderr, cli.ServerFoldersError("mcp", dir, a))
			return cli.ExitUsage
		default:
			dir = a
		}
	}
	root, err := Root(dir)
	if err != nil {
		fmt.Fprintln(stderr, "pagezero mcp: "+cli.TF("cli_err_no_root", map[string]any{"Err": err.Error()}))
		return cli.ExitUsage
	}
	if msg := CheckRoot(dir, root); msg != "" {
		fmt.Fprintln(stderr, "pagezero mcp:", msg)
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

// CheckRoot says what is wrong with the project folder root (the absolute
// form of dir, the folder as the user gave it), or returns "" when it holds a
// pagezero.toml.
func CheckRoot(dir, root string) string {
	shown := dir
	if shown == "" {
		shown = root
	}
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return cli.NoFolderText(shown)
	}
	if _, err := os.Stat(root + string(os.PathSeparator) + "pagezero.toml"); err != nil {
		return cli.TF("cli_err_no_toml", map[string]any{"Root": fmt.Sprintf("%q", root), "File": "pagezero.toml"})
	}
	return ""
}
