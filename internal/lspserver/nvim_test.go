package lspserver

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// manualNeovimSnippet returns the Lua block that follows "**Neovim**" in
// section 3.6 of the manual.
func manualNeovimSnippet(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	var out []string
	state := 0
	for _, l := range lines {
		switch state {
		case 0:
			if strings.HasPrefix(l, "**Neovim**") {
				state = 1
			}
		case 1:
			if strings.HasPrefix(l, "    ") {
				state = 2
				out = append(out, l[4:])
			}
		case 2:
			if l == "" || strings.HasPrefix(l, "    ") {
				out = append(out, strings.TrimPrefix(l, "    "))
				continue
			}
			return strings.Join(out, "\n")
		}
	}
	t.Fatal("the Neovim snippet is not in the manual")
	return ""
}

// TestManualNeovimSnippet runs the snippet of the manual in headless Neovim
// against a temporary project and checks that a hover on $D020 answers, so
// the snippet cannot rot. It is skipped without nvim.
func TestManualNeovimSnippet(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the program")
	}
	nvim, err := exec.LookPath("nvim")
	if err != nil {
		t.Skip("nvim is not installed")
	}
	exe := filepath.Join(t.TempDir(), "pagezero")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, "pagezero/cmd/pagezero").CombinedOutput(); err != nil {
		t.Skipf("the program does not build here: %v\n%s", err, out)
	}
	root := writeFiles(t, map[string]string{"pagezero.toml": tomlOne, "main.asm": "* = $c000\nstart lda #1\n sta $d020\n jmp start\n"})
	snippet := strings.ReplaceAll(manualNeovimSnippet(t), "/path/to/pagezero", filepath.ToSlash(exe))
	if !strings.Contains(snippet, filepath.ToSlash(exe)) {
		t.Fatal("the snippet no longer names /path/to/pagezero")
	}
	outFile := filepath.Join(t.TempDir(), "hover.json")
	driver := "vim.cmd(\"filetype on\")\n" + snippet + `
vim.cmd("edit " .. vim.fn.fnameescape(` + luaString(filepath.ToSlash(filepath.Join(root, "main.asm"))) + `))
vim.wait(15000, function() return #vim.lsp.get_clients({ bufnr = 0 }) > 0 end, 50)
local params = { textDocument = { uri = vim.uri_from_bufnr(0) }, position = { line = 2, character = 6 } }
local res = vim.lsp.buf_request_sync(0, "textDocument/hover", params, 15000)
local f = assert(io.open(` + luaString(filepath.ToSlash(outFile)) + `, "w"))
f:write(vim.json.encode(res or {}))
f:close()
vim.cmd("qa!")
`
	script := filepath.Join(t.TempDir(), "driver.lua")
	if err := os.WriteFile(script, []byte(driver), 0o644); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	cmd := exec.Command(nvim, "--headless", "-u", "NONE", "-i", "NONE", "-l", script)
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+home, "XDG_DATA_HOME="+home, "XDG_STATE_HOME="+home, "XDG_CACHE_HOME="+home)
	done := make(chan error, 1)
	var combined []byte
	go func() {
		var e error
		combined, e = cmd.CombinedOutput()
		done <- e
	}()
	select {
	case e := <-done:
		if e != nil {
			t.Fatalf("nvim: %v\n%s", e, combined)
		}
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("nvim did not finish")
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("no hover result: %v\n%s", err, combined)
	}
	if !strings.Contains(string(got), "D020") {
		t.Errorf("hover result without the $D020 documentation: %s", got)
	}
}

func luaString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
