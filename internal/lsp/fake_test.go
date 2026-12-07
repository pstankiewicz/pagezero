package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"pagezero/internal/leakcheck"
)

// The tests start the test binary itself as a fake language server: when
// PZ_FAKE_LSP is set, TestMain runs fakeServer instead of the tests. The
// value is a comma separated list of behaviours:
//
//	crash      exit(3) on the first didOpen of the first run (needs PZ_FAKE_MARK)
//	garbage    send a malformed frame on the first didOpen of the first run
//	oversize   claim a 1 GB message on the first didOpen of the first run
//	hang       never answer completion requests
//	silent     never answer initialize
//	argv       append the command line to the file named in PZ_FAKE_ARGV, one run per line
//
// "First run" is decided by the file named in PZ_FAKE_MARK: it is created by
// the first run, so a restarted server behaves.
func TestMain(m *testing.M) {
	if mode := os.Getenv("PZ_FAKE_LSP"); mode != "" {
		fakeServer(strings.Split(mode, ","))
		os.Exit(0)
	}
	leakcheck.VerifyTestMain(m)
}

func fakeServer(modes []string) {
	has := func(m string) bool {
		for _, x := range modes {
			if x == m {
				return true
			}
		}
		return false
	}
	if has("argv") {
		if f, err := os.OpenFile(os.Getenv("PZ_FAKE_ARGV"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
			f.Close()
		}
	}
	first := false
	if mark := os.Getenv("PZ_FAKE_MARK"); mark != "" {
		if _, err := os.Stat(mark); err != nil {
			first = true
			_ = os.WriteFile(mark, []byte("x"), 0o600)
		}
	}
	in := NewReader(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	send := func(v any) {
		b, _ := json.Marshal(v)
		_ = WriteFrame(out, b)
		out.Flush()
	}
	docs := map[string]string{}
	publish := func(uri string) {
		text := docs[uri]
		x := NewLineIndex(text)
		var ds []any
		for off := 0; ; {
			i := strings.Index(text[off:], "BAD")
			if i < 0 {
				break
			}
			a := off + i
			ds = append(ds, map[string]any{
				"range":    Range{x.Position(a), x.Position(a + 3)},
				"severity": 1, "message": "bad word", "source": "fake", "code": "E1",
			})
			off = a + 3
		}
		send(map[string]any{"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics",
			"params": map[string]any{"uri": uri, "diagnostics": ds}})
	}
	for {
		body, err := ReadFrame(in)
		if err != nil {
			return
		}
		var m Message
		if json.Unmarshal(body, &m) != nil {
			return
		}
		switch m.Method {
		case "initialize":
			if has("silent") {
				continue
			}
			send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID), "result": map[string]any{"capabilities": map[string]any{}}})
		case "shutdown":
			send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID), "result": nil})
		case "exit":
			return
		case "textDocument/didOpen":
			var p struct {
				TextDocument struct{ URI, Text string } `json:"textDocument"`
			}
			_ = json.Unmarshal(m.Params, &p)
			if first && has("crash") {
				fmt.Fprintln(os.Stderr, "boom: fake crash")
				os.Exit(3)
			}
			if first && has("garbage") {
				os.Stdout.WriteString("Content-Length: abc\r\n\r\n")
				select {}
			}
			if first && has("oversize") {
				os.Stdout.WriteString("Content-Length: 1000000000\r\n\r\n")
				select {}
			}
			docs[p.TextDocument.URI] = p.TextDocument.Text
			publish(p.TextDocument.URI)
		case "textDocument/didChange":
			var p struct {
				TextDocument   struct{ URI string } `json:"textDocument"`
				ContentChanges []Change2            `json:"contentChanges"`
			}
			_ = json.Unmarshal(m.Params, &p)
			for _, c := range p.ContentChanges {
				docs[p.TextDocument.URI] = applyChange(docs[p.TextDocument.URI], Change{Range: c.Range, Text: c.Text})
			}
			publish(p.TextDocument.URI)
		case "textDocument/didClose":
			var p struct {
				TextDocument struct{ URI string } `json:"textDocument"`
			}
			_ = json.Unmarshal(m.Params, &p)
			delete(docs, p.TextDocument.URI)
		case "textDocument/completion":
			if has("hang") {
				continue
			}
			var p struct {
				TextDocument struct{ URI string } `json:"textDocument"`
				Position     Position             `json:"position"`
			}
			_ = json.Unmarshal(m.Params, &p)
			text := docs[p.TextDocument.URI]
			x := NewLineIndex(text)
			off := x.Offset(p.Position)
			start := off
			for start > 0 && (text[start-1] >= 'a' && text[start-1] <= 'z') {
				start--
			}
			rng := Range{x.Position(start), p.Position}
			send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID), "result": map[string]any{
				"isIncomplete": false,
				"items": []any{
					map[string]any{"label": " printf", "kind": 3, "sortText": "b", "detail": text,
						"textEdit": map[string]any{"range": rng, "newText": "printf"}},
					map[string]any{"label": "•puts", "kind": 3, "sortText": "a",
						"insertText": "puts(${1:str})$0", "insertTextFormat": 2},
				}}})
		case "textDocument/hover":
			var p struct {
				TextDocument struct{ URI string } `json:"textDocument"`
				Position     Position             `json:"position"`
			}
			_ = json.Unmarshal(m.Params, &p)
			text := docs[p.TextDocument.URI]
			off := NewLineIndex(text).Offset(p.Position)
			var result any
			if off < len(text) && text[off] == 'p' {
				result = map[string]any{"contents": map[string]any{"kind": "markdown", "value": "```c\nint printf(const char *)\n```\n\nPrints."}}
			}
			send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID), "result": result})
		default:
			if len(m.ID) > 0 && m.Method != "" {
				send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID), "error": map[string]any{"code": CodeMethodNotFound, "message": "no"}})
			}
		}
	}
}

// Change2 is a content change as it arrives on the wire.
type Change2 struct {
	Range Range  `json:"range"`
	Text  string `json:"text"`
}
