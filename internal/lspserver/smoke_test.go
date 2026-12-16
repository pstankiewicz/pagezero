package lspserver

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/lsp"
)

// TestSmokeBinary builds the program and talks to `pagezero lsp` over pipes,
// as an editor does.
func TestSmokeBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the program")
	}
	exe := filepath.Join(t.TempDir(), "pagezero")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	build := exec.Command("go", "build", "-o", exe, "pagezero/cmd/pagezero")
	if out, err := build.CombinedOutput(); err != nil {
		t.Skipf("the program does not build here: %v\n%s", err, out)
	}
	root := writeFiles(t, map[string]string{"pagezero.toml": tomlOne, "main.asm": "* = $c000\nstart lda #1\n sta $d020\n jmp start\n"})
	cmd := exec.Command(exe, "lsp", "--stdio")
	cmd.Env = append(os.Environ(), "PAGEZERO_CONFIG_DIR="+t.TempDir())
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(out)
	send := func(v any) {
		b, _ := json.Marshal(v)
		if err := lsp.WriteFrame(in, b); err != nil {
			t.Fatal(err)
		}
	}
	read := func(id int) json.RawMessage {
		for {
			ch := make(chan []byte, 1)
			go func() { b, _ := lsp.ReadFrame(r); ch <- b }()
			select {
			case b := <-ch:
				var m struct {
					ID     *int            `json:"id"`
					Result json.RawMessage `json:"result"`
				}
				if json.Unmarshal(b, &m) != nil {
					t.Fatalf("bad message %q", b)
				}
				if m.ID != nil && *m.ID == id {
					return m.Result
				}
			case <-time.After(30 * time.Second):
				t.Fatal("no answer")
			}
		}
	}
	send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"rootUri": pathToURI(root)}})
	if res := read(1); !strings.Contains(string(res), "hoverProvider") {
		t.Fatalf("initialize: %s", res)
	}
	send(map[string]any{"jsonrpc": "2.0", "method": "initialized", "params": map[string]any{}})
	u := pathToURI(filepath.Join(root, "main.asm"))
	send(map[string]any{"jsonrpc": "2.0", "method": "textDocument/didOpen", "params": map[string]any{"textDocument": map[string]any{
		"uri": u, "languageId": "asm", "version": 1, "text": "* = $c000\nstart lda #1\n sta $d020\n jmp start\n"}}})
	send(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "textDocument/hover", "params": at(u, 2, 7)})
	if res := read(2); !strings.Contains(string(res), "D020") {
		t.Errorf("hover: %s", res)
	}
	send(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "shutdown"})
	read(3)
	send(map[string]any{"jsonrpc": "2.0", "method": "exit"})
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("exit: %v", err)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Error("the program did not exit")
	}
}
