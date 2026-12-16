// Package lspserver is PageZero's language server: pagezero lsp serves
// zpasm and the other assemblers (ACME, 64tass, KickAssembler, ca65, DASM),
// BASIC V2 and structured BASIC to other editors (VS Code, Neovim, Zed,
// Helix) over the Language Server Protocol on standard input and output.
// (Package lsp is the opposite: the client PageZero uses to talk to clangd.)
//
// The server has no language intelligence of its own. It asks the code the
// window uses: langedit (hover, completion, definition, references), symidx
// and ide.SymbolIndex (outline, project-wide definitions), ide.PlanRenameAt
// (rename), gutter (cycles, bytes, symbols and the live assembly), addrref
// and memdoc (documentation of addresses) and cli.Workspace (build problems).
// Framing is the one of package lsp.
//
// Limits and safety: stdio only, no network listener. A message is capped
// (lsp.MaxMessage), a document at MaxDocBytes, and everything read from the
// client is parsed defensively. Analysis is in-process (the built-in
// assembler); a build, which runs external programs, starts only when the
// project folder is trusted in PageZero's settings, the rule of the command
// line and of the MCP server. Paths of the client stay inside the project:
// files outside it get file-only features.
package lspserver
