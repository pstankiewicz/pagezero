package helpref

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The examples of the reference are run through the real tools. Opt in with
// PAGEZERO_REAL_TOOLS=1. acme, 64tass and ca65 are taken from PATH; the others
// from PAGEZERO_DASM, PAGEZERO_JAVA with PAGEZERO_KICK (KickAss.jar) and
// PAGEZERO_PROG8 (prog8c jar), and PAGEZERO_OSCAR (the oscar64 binary, whose
// include folder is next to its bin folder). A tool that is not found skips
// its part.

func realTools(t *testing.T) {
	t.Helper()
	if os.Getenv("PAGEZERO_REAL_TOOLS") != "1" {
		t.Skip("set PAGEZERO_REAL_TOOLS=1 to run the examples through the real tools")
	}
}

func run(t *testing.T, dir, name string, args ...string) (string, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func havePath(name string) string {
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return p
}

func envPath(key string) string {
	p := os.Getenv(key)
	if p == "" {
		return ""
	}
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// needsFiles reports an example that reads files that do not exist.
func needsFiles(ex string) bool {
	for _, w := range []string{"source", "binary", "include \"", "incbin", ".import source", "import binary", "\"macros", "sprites.bin"} {
		if strings.Contains(ex, w) {
			return true
		}
	}
	return false
}

func hasOrg(ex string) bool { return strings.Contains(ex, "* =") || strings.Contains(ex, "*=") }

type asmTool struct {
	dialect string
	file    string
	prelude string
	cmd     func(dir string) (string, []string)
}

func asmTools() []asmTool {
	java, kick, dasm := envPath("PAGEZERO_JAVA"), envPath("PAGEZERO_KICK"), envPath("PAGEZERO_DASM")
	tools := []asmTool{
		{ACME, "a.asm", "!cpu 6510\n* = $c000\n", func(string) (string, []string) {
			return havePath("acme"), []string{"-o", "out.bin", "a.asm"}
		}},
		{Tass, "a.asm", "* = $c000\n", func(string) (string, []string) {
			return havePath("64tass"), []string{"-i", "-o", "out.bin", "a.asm"}
		}},
		{CA65, "a.s", ".setcpu \"6502X\"\n.feature labels_without_colons\n.code\n", func(string) (string, []string) {
			return havePath("ca65"), []string{"-o", "out.o", "a.s"}
		}},
		{Kick, "a.asm", "*=$c000\n", func(string) (string, []string) {
			return java, []string{"-jar", kick, "a.asm", "-o", "out.prg", "-odir", "."}
		}},
		{DASM, "a.asm", "        processor 6502\n        org $c000\n", func(string) (string, []string) {
			return dasm, []string{"a.asm", "-oout.bin", "-f3"}
		}},
	}
	if kick == "" {
		tools[3].cmd = func(string) (string, []string) { return "", nil }
	}
	return tools
}

func TestRealToolsAssemblers(t *testing.T) {
	realTools(t)
	for _, tl := range asmTools() {
		exe, _ := tl.cmd("")
		if exe == "" {
			t.Logf("%s: tool not found, skipped", tl.dialect)
			continue
		}
		check := func(name, ex string, pre bool) {
			if needsFiles(ex) {
				return
			}
			src := ex
			if pre {
				// an opcode example brings its own start address: the
				// prelude only switches the CPU mode on
				src = strings.ReplaceAll(tl.prelude, OriginLines(tl.dialect), "") + ex
			} else if !hasOrg(ex) && tl.dialect != CA65 && !strings.Contains(ex, "processor") && !strings.Contains(ex, "org ") {
				src = tl.prelude + ex
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, tl.file), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			exe, args := tl.cmd(dir)
			if out, ok := run(t, dir, exe, args...); !ok {
				t.Errorf("%s %s:\n%s\n---\n%s", tl.dialect, name, src, out)
			}
		}
		for _, e := range load(opSrc).entries {
			if IsCMOSPage(e.keys[0]) {
				continue // written for the 65C02; the real assemblers run without its CPU option here
			}
			check("opcode "+e.keys[0], opcodeExample(e, tl.dialect), true)
		}
		for _, e := range load(tl.dialect).entries {
			ex := exampleOf(e, tl.dialect)
			if tl.dialect == CA65 {
				// ca65 pages are written in ca65 and need no prelude.
				check("directive "+e.keys[0], ex, false)
				continue
			}
			check("directive "+e.keys[0], ex, false)
		}
	}
}

func TestRealToolsOscar64(t *testing.T) {
	realTools(t)
	oscar := envPath("PAGEZERO_OSCAR")
	if oscar == "" {
		t.Skip("PAGEZERO_OSCAR not set")
	}
	for _, e := range load(Oscar).entries {
		ex := exampleOf(e, Oscar)
		if needsFiles(ex) {
			continue
		}
		src := ex
		if !strings.Contains(src, "main(") {
			src += "\nint main(void)\n{\n    return 0;\n}\n"
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.c"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		// The example of #pragma compile names a file of the project.
		if err := os.WriteFile(filepath.Join(dir, "util.c"), []byte("int util_unused;\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, ok := run(t, dir, oscar, "-n", "a.c"); !ok {
			t.Errorf("oscar64 %s:\n%s\n---\n%s", e.keys[0], src, out)
		}
	}
}

func TestRealToolsProg8(t *testing.T) {
	realTools(t)
	java, jar := envPath("PAGEZERO_JAVA"), envPath("PAGEZERO_PROG8")
	if java == "" || jar == "" {
		t.Skip("PAGEZERO_JAVA and PAGEZERO_PROG8 not set")
	}
	for _, e := range load(Prog8).entries {
		ex := exampleOf(e, Prog8)
		src := ex
		if !strings.Contains(src, "start()") {
			src += "\nmain {\n    sub start() {\n    }\n}\n"
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.p8"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, ok := run(t, dir, java, "-jar", jar, "-target", "c64", "-out", dir, "a.p8"); !ok {
			t.Errorf("prog8 %s:\n%s\n---\n%s", e.keys[0], src, out)
		}
	}
}
