package main

import (
	"fmt"
	"io"

	"pagezero/internal/cli"
	"pagezero/internal/dapserver"
	"pagezero/internal/lspserver"
	"pagezero/internal/mcp"
)

// isServer reports whether the command is a protocol server (mcp, lsp, dap):
// it talks on standard input and output until the input ends.
func isServer(name string) bool {
	return name == "mcp" || name == "lsp" || name == "dap"
}

// wantsHelp reports whether the arguments ask for the help text.
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "-help" || a == "--help" {
			return true
		}
	}
	return false
}

// runCommand runs the command-line mode: args[0] names a command (see
// cli.IsCommand). Help for any command is answered here, before a server
// reads a single byte of in. stdout is the protocol stream of a server.
func runCommand(args []string, in io.Reader, stdout, stderr io.Writer, version string) int {
	name := args[0]
	if isServer(name) && wantsHelp(args[1:]) {
		fmt.Fprintln(stdout, cli.ServerUsage(name))
		return cli.ExitOK
	}
	switch name {
	case "mcp":
		return mcp.Run(args[1:], in, stdout, stderr, version)
	case "dap":
		return dapserver.Run(args[1:], in, stdout, stderr, version)
	case "lsp":
		return lspserver.Run(args[1:], in, stdout, stderr, version)
	}
	return cli.Run(args, stdout, stderr)
}
