package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRealClangdWithOscar64AndLLVMMOS checks the oscar64 and llvm-mos flag
// sets against the real compilers' headers: no false errors on a program that
// uses them, a real error is found, and the completion offers the members of
// the compiler's own register struct. Opt-in like TestRealClangd
// (PAGEZERO_CLANGD_TESTS=1); the compilers come from PAGEZERO_OSCAR64 and
// PAGEZERO_LLVM_MOS (absolute paths) or PATH. Verified with oscar64 1.32.273
// and the llvm-mos SDK 23.4.0 against clangd 21.
func TestRealClangdWithOscar64AndLLVMMOS(t *testing.T) {
	if os.Getenv("PAGEZERO_CLANGD_TESTS") != "1" {
		t.Skip("set PAGEZERO_CLANGD_TESTS=1 to run against a real clangd")
	}
	prog, err := exec.LookPath("clangd")
	if err != nil {
		t.Skip("clangd not found")
	}
	find := func(env, name string) string {
		if p := os.Getenv(env); p != "" {
			return p
		}
		p, _ := exec.LookPath(name)
		return p
	}
	cases := []struct {
		kind, program, include, member string
	}{
		{Oscar64, find("PAGEZERO_OSCAR64", "oscar64"), "#include <c64/vic.h>\n", "vic.color_border"},
		{LLVMMOS, find("PAGEZERO_LLVM_MOS", "mos-c64-clang"), "#include <c64.h>\n", "VIC.bordercolor"},
	}
	for _, c := range cases {
		t.Run(c.kind, func(t *testing.T) {
			if c.program == "" {
				t.Skipf("%s not found", c.kind)
			}
			dir := t.TempDir()
			tm := &testMgr{t: t}
			tc := Toolchain{Kind: c.kind, Program: c.program}
			cfg := Config{
				Program: prog, Dir: filepath.Join(dir, "cache"), Root: dir,
				RequestTimeout: 30 * time.Second, Debounce: 20 * time.Millisecond,
				Toolchain: func(string) (Toolchain, bool) { return tc, true },
				Wake:      func() { tm.wakes.Add(1) },
			}
			if c.kind == LLVMMOS {
				cfg.Args = append(cfg.Args, "--query-driver="+c.program)
			}
			m := NewManager(cfg)
			tm.Manager = m
			defer m.Shutdown()
			path := filepath.Join(dir, "main.c")
			good := c.include + "\nstatic unsigned char n;\n\nint main(void)\n{\n\t" + c.member + " = n;\n\tfor (;;) {\n\t}\n\treturn 0;\n}\n"
			if err := os.WriteFile(path, []byte(good), 0o644); err != nil {
				t.Fatal(err)
			}
			m.Open(path, good)
			tm.waitFor("clangd ready", func() bool { return m.Status().State == StateReady })
			time.Sleep(3 * time.Second)
			for _, d := range m.Diagnostics(path) {
				t.Errorf("diagnostic %d:%d (severity %d): %s", d.Line, d.Col, d.Severity, d.Message)
			}

			bad := strings.Replace(good, "= n;", "= undefined_name;", 1)
			m.SetText(path, bad)
			tm.waitFor("an error", func() bool {
				for _, d := range m.Diagnostics(path) {
					if d.Severity == SevError && strings.Contains(d.Message, "undefined_name") {
						return true
					}
				}
				return false
			})

			// Completion after "<struct>." offers the register members.
			prefix := c.member[:strings.IndexByte(c.member, '.')+1]
			text := strings.Replace(good, c.member, prefix, 1)
			m.SetText(path, text)
			off := strings.Index(text, "\t"+prefix) + 1 + len(prefix)
			var items []Item
			var cerr error
			done := make(chan struct{})
			for try := 0; try < 20; try++ {
				if err := m.Complete(path, off, func(it []Item, e error) { items, cerr = it, e; close(done) }); err != nil {
					time.Sleep(200 * time.Millisecond)
					continue
				}
				<-done
				break
			}
			if cerr != nil {
				t.Fatal(cerr)
			}
			want := c.member[len(prefix):]
			found := false
			for _, it := range items {
				if strings.Contains(it.Label, want) {
					found = true
				}
			}
			if !found {
				t.Errorf("completion has no %q among %d items: %+v", want, len(items), items)
			}
		})
	}
}
