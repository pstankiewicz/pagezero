// Package lsp is a small Language Server Protocol client, used to talk to
// clangd for C completion and diagnostics.
//
// It uses only the standard library. The transport is JSON-RPC over a pipe
// with Content-Length framing (frame.go); every message read is validated
// (message.go) and every limit is a hard cap. A server that crashes, hangs or
// sends garbage never takes the IDE down: the Client reports the failure and
// the Manager (manager.go) restarts the server with a growing delay.
//
// Positions in the protocol are UTF-16 based; position.go converts between
// them and byte offsets in linear time and treats LF, CRLF and CR as line
// breaks.
package lsp
