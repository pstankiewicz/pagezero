package lspserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"pagezero/internal/lsp"
)

func TestLifecycle(t *testing.T) {
	r := newRig(t, rigOpts{noInit: true})
	if x := r.call("textDocument/hover", at("file:///x", 0, 0)); x.Error == nil || x.Error.Code != codeNotInitialized {
		t.Fatalf("before initialize: %+v", x.Error)
	}
	var res struct {
		Capabilities map[string]any `json:"capabilities"`
		ServerInfo   struct{ Name, Version string }
	}
	r.ok("initialize", map[string]any{"rootUri": pathToURI(r.root)}, &res)
	if res.ServerInfo.Name != "pagezero" || res.ServerInfo.Version != "test" {
		t.Errorf("serverInfo %+v", res.ServerInfo)
	}
	for _, k := range []string{"hoverProvider", "definitionProvider", "referencesProvider", "renameProvider", "documentSymbolProvider", "completionProvider", "textDocumentSync"} {
		if res.Capabilities[k] == nil {
			t.Errorf("no capability %s", k)
		}
	}
	if res.Capabilities["inlayHintProvider"] != nil {
		t.Error("inlay hints are on by default")
	}
	if res.Capabilities["positionEncoding"] != "utf-16" {
		t.Error("position encoding")
	}
	if x := r.call("nope/nope", nil); x.Error == nil || x.Error.Code != codeMethodNotFound {
		t.Errorf("unknown method: %+v", x.Error)
	}
	r.ok("shutdown", nil, nil)
	if x := r.call("textDocument/hover", at("file:///x", 0, 0)); x.Error == nil || x.Error.Code != codeInvalidRequest {
		t.Errorf("after shutdown: %+v", x.Error)
	}
	r.notify("exit", nil)
	if code := <-r.done; code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
}

func TestExitWithoutShutdownIsOne(t *testing.T) {
	r := newRig(t, rigOpts{})
	r.notify("exit", nil)
	if code := <-r.done; code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
}

func TestInputEndsTheServer(t *testing.T) {
	r := newRig(t, rigOpts{})
	r.in.Close()
	select {
	case <-r.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not end")
	}
}

func TestPartialReadsAndGarbageParams(t *testing.T) {
	r := newRig(t, rigOpts{noInit: true})
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}})
	var buf bytes.Buffer
	_ = lsp.WriteFrame(&buf, body)
	for _, b := range buf.Bytes() { // one byte per write
		if _, err := r.in.Write([]byte{b}); err != nil {
			t.Fatal(err)
		}
	}
	m := <-r.msgs
	if !strings.Contains(string(m), `"capabilities"`) {
		t.Fatalf("%s", m)
	}
	// Bad parameters are an error answer, not the end.
	r.notify("initialized", nil)
	if x := r.call("textDocument/hover", "not an object"); x.Error == nil || x.Error.Code != codeInvalidParams {
		t.Errorf("bad params: %+v", x.Error)
	}
	// A body that is not JSON is a parse error answer.
	_ = lsp.WriteFrame(r.in, []byte("{nope"))
	if m := <-r.msgs; !strings.Contains(string(m), "-32700") {
		t.Errorf("parse error: %s", m)
	}
}

func TestOversizeMessageEndsTheSession(t *testing.T) {
	r := newRig(t, rigOpts{})
	fmt.Fprintf(r.in, "Content-Length: %d\r\n\r\n", lsp.MaxMessage+1)
	if code := <-r.done; code != 1 {
		t.Errorf("exit code %d", code)
	}
}

func TestBrokenHeaderEndsTheSession(t *testing.T) {
	r := newRig(t, rigOpts{})
	io.WriteString(r.in, "Content-Length: abc\r\n\r\n")
	if code := <-r.done; code != 1 {
		t.Errorf("exit code %d", code)
	}
}

func TestInlayHintsOffByDefaultOnByOption(t *testing.T) {
	r := newRig(t, rigOpts{init: map[string]any{"inlayHints": true}, noInit: false})
	u := r.open("main.asm", "asm", "* = $c000\nstart lda #1\n sta $d020\n rts\n")
	var hints []inlayHint
	r.ok("textDocument/inlayHint", map[string]any{"textDocument": map[string]any{"uri": u}, "range": map[string]any{"start": pos(0, 0), "end": pos(4, 0)}}, &hints)
	if len(hints) < 3 {
		t.Fatalf("hints %+v", hints)
	}
	if !strings.Contains(hints[0].Label, "cyc") {
		t.Errorf("label %q", hints[0].Label)
	}
	// Off: nothing.
	r2 := newRig(t, rigOpts{})
	u2 := r2.open("main.asm", "asm", "start lda #1\n")
	var none []inlayHint
	r2.ok("textDocument/inlayHint", map[string]any{"textDocument": map[string]any{"uri": u2}, "range": map[string]any{"start": pos(0, 0), "end": pos(1, 0)}}, &none)
	if len(none) != 0 {
		t.Errorf("hints while off: %+v", none)
	}
}
