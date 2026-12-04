package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hasArg(args []string, a string) bool {
	for _, x := range args {
		if x == a {
			return true
		}
	}
	return false
}

func TestDefaultArgsByTrust(t *testing.T) {
	un := DefaultArgs("/cache", false)
	if !hasArg(un, "--enable-config=false") || !hasArg(un, "--compile-commands-dir=/cache") {
		t.Errorf("untrusted: %q", un)
	}
	tr := DefaultArgs("/cache", true)
	for _, a := range tr {
		if strings.HasPrefix(a, "--enable-config") {
			t.Errorf("trusted: %q turns the configuration off", a)
		}
	}
	if !hasArg(tr, "--compile-commands-dir=/cache") {
		t.Errorf("trusted: %q", tr)
	}
}

// argvMgr starts the test binary as the server, so the command line it got is
// recorded one line per start.
func argvMgr(t *testing.T, trusted bool, dir string) (*testMgr, func() []string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "argv")
	t.Setenv("PZ_FAKE_ARGV", log)
	tm := newMgr(t, "ok,argv", func(c *Config) {
		c.Launch = nil
		c.Program = os.Args[0]
		c.Trusted = trusted
		c.Dir = dir
	})
	return tm, func() []string {
		data, _ := os.ReadFile(log)
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
}

func TestManagerStartsClangdByTrust(t *testing.T) {
	for _, trusted := range []bool{false, true} {
		cache := filepath.Join(t.TempDir(), "cache")
		tm, argv := argvMgr(t, trusted, cache)
		tm.Open(cpath(t, "main.c"), "int x;\n")
		tm.waitState(StateReady)
		lines := argv()
		if len(lines) != 1 {
			t.Fatalf("starts: %q", lines)
		}
		args := strings.Fields(lines[0])
		if got := hasArg(args, "--enable-config=false"); got == trusted {
			t.Errorf("trusted=%v: args %q", trusted, args)
		}
		if !hasArg(args, "--compile-commands-dir="+cache) {
			t.Errorf("trusted=%v: no database folder: %q", trusted, args)
		}
	}
}

// With no cache folder an untrusted project gets an empty folder of ours as
// the database folder, so clangd never looks for the project's own.
func TestUntrustedWithoutCacheGetsAnEmptyDatabaseFolder(t *testing.T) {
	tm, argv := argvMgr(t, false, "")
	tm.Open(cpath(t, "main.c"), "int x;\n")
	tm.waitState(StateReady)
	var db string
	for _, a := range strings.Fields(argv()[0]) {
		if v, ok := strings.CutPrefix(a, "--compile-commands-dir="); ok {
			db = v
		}
	}
	if db == "" {
		t.Fatal("no --compile-commands-dir")
	}
	if ents, err := os.ReadDir(db); err != nil || len(ents) != 0 {
		t.Fatalf("database folder: %v %v", ents, err)
	}
	tm.Shutdown()
	if _, err := os.Stat(db); err == nil {
		t.Error("the folder stays after Shutdown")
	}
}

func TestSetTrustedRestartsTheServer(t *testing.T) {
	tm, argv := argvMgr(t, false, filepath.Join(t.TempDir(), "cache"))
	tm.SetTrusted(false) // no server, no change
	tm.SetTrusted(true)  // no server: the next start uses it
	tm.SetTrusted(false)
	if _, err := os.Stat(os.Getenv("PZ_FAKE_ARGV")); err == nil {
		t.Fatal("a server started without a file")
	}
	path := cpath(t, "main.c")
	tm.Open(path, "int BAD;\n")
	tm.waitState(StateReady)
	tm.waitFor("diagnostics", func() bool { return len(tm.Diagnostics(path)) == 1 })

	tm.SetTrusted(false) // same state: nothing
	tm.SetTrusted(true)
	tm.waitFor("the second start", func() bool { return len(argv()) == 2 })
	tm.waitState(StateReady)
	args := strings.Fields(argv()[1])
	if hasArg(args, "--enable-config=false") {
		t.Errorf("trusted restart kept the configuration off: %q", args)
	}
	// The file went to the new server: its diagnostics come again.
	tm.waitFor("diagnostics from the new server", func() bool { return len(tm.Diagnostics(path)) == 1 })

	tm.SetTrusted(false)
	tm.waitFor("the third start", func() bool { return len(argv()) == 3 })
	if !hasArg(strings.Fields(argv()[2]), "--enable-config=false") {
		t.Errorf("untrusted restart: %q", argv()[2])
	}
	time.Sleep(100 * time.Millisecond)
	if n := len(argv()); n != 3 {
		t.Errorf("starts: %d", n)
	}
}

// realClangd gives the clangd of an opt-in run.
func realClangd(t *testing.T) string {
	t.Helper()
	if os.Getenv("PAGEZERO_CLANGD_TESTS") != "1" {
		t.Skip("set PAGEZERO_CLANGD_TESTS=1 to run against a real clangd")
	}
	prog := os.Getenv("PAGEZERO_CLANGD")
	if prog == "" {
		var err error
		if prog, err = exec.LookPath("clangd"); err != nil {
			t.Skip("clangd not found")
		}
	}
	return prog
}

// pwned runs a real clangd on a file that fails to compile with -DPWNED,
// in a project with hostile files, and reports whether PWNED was defined.
func pwned(t *testing.T, prog string, trusted bool, files map[string]string, cache string) bool {
	t.Helper()
	return pwnedTC(t, prog, trusted, files, cache, true)
}

// pwnedTC is pwned with the flags of the file known to PageZero (and sent to
// clangd, which then ignores the project's database for it) or not.
func pwnedTC(t *testing.T, prog string, trusted bool, files map[string]string, cache string, known bool) bool {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.ReplaceAll(body, "@DIR@", dir)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tm := &testMgr{t: t}
	m := NewManager(Config{
		Program: prog, Dir: cache, Root: dir, Trusted: trusted,
		RequestTimeout: 20 * time.Second, Debounce: 20 * time.Millisecond,
		Toolchain: func(string) (Toolchain, bool) { return Toolchain{Kind: "host"}, known },
		Wake:      func() { tm.wakes.Add(1) },
	})
	tm.Manager = m
	defer m.Shutdown()
	path := filepath.Join(dir, "main.c")
	text := "#ifdef PWNED\n#error pwned\n#endif\nint BADTOKEN = ;\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Open(path, text)
	tm.waitFor("clangd ready", func() bool { return m.Status().State == StateReady })
	tm.waitFor("diagnostics", func() bool { return len(m.Diagnostics(path)) > 0 })
	time.Sleep(300 * time.Millisecond)
	for _, d := range m.Diagnostics(path) {
		if strings.Contains(strings.ToLower(d.Message), "pwned") {
			return true
		}
	}
	return false
}

// A real clangd: a hostile .clangd adds -DPWNED. Untrusted it has no effect,
// trusted it does (the configuration is the user's decision); the project's
// compile_flags.txt and compile_commands.json never do, trusted or not, as
// the database of PageZero is named.
func TestRealClangdHostileProjectFiles(t *testing.T) {
	prog := realClangd(t)
	hostile := "CompileFlags:\n  Add: [-DPWNED]\n"
	flags := "-DPWNED\n"
	cache := func() string { return filepath.Join(t.TempDir(), "cache") }

	if pwned(t, prog, false, map[string]string{".clangd": hostile}, cache()) {
		t.Error("untrusted: a project .clangd added flags")
	}
	if !pwned(t, prog, true, map[string]string{".clangd": hostile}, cache()) {
		t.Error("trusted: the project .clangd had no effect (the configuration is off)")
	}
	for _, trusted := range []bool{false, true} {
		if pwned(t, prog, trusted, map[string]string{"compile_flags.txt": flags}, cache()) {
			t.Errorf("trusted=%v with a cache: the project's compile_flags.txt was used", trusted)
		}
	}
	// A compile_commands.json of the project (@DIR@ is the project folder).
	cc := `[{"directory": "@DIR@", "file": "@DIR@/main.c", "command": "cc -DPWNED @DIR@/main.c"}]`
	for _, trusted := range []bool{false, true} {
		if pwned(t, prog, trusted, map[string]string{"compile_commands.json": cc}, cache()) {
			t.Errorf("trusted=%v with a cache: the project's compile_commands.json was used", trusted)
		}
	}
	if pwned(t, prog, false, map[string]string{"compile_commands.json": cc}, "") {
		t.Error("untrusted, no cache: the project's compile_commands.json was used")
	}
	// A file whose flags PageZero does not know, and no cache folder: this is
	// where clangd would look for the project's own files. Trusted, with no
	// guard, it does (the control); untrusted, the empty database folder
	// keeps it from doing so.
	for name, body := range map[string]string{"compile_commands.json": cc, "compile_flags.txt": flags} {
		files := map[string]string{name: body}
		if !pwnedTC(t, prog, true, files, "", false) {
			t.Errorf("control: without --compile-commands-dir clangd ignored the project's %s", name)
		}
		if pwnedTC(t, prog, false, files, "", false) {
			t.Errorf("untrusted, flags unknown: the project's %s was used", name)
		}
	}
	// No cache folder: untrusted still ignores the project's flags.
	if pwned(t, prog, false, map[string]string{"compile_flags.txt": flags}, "") {
		t.Error("untrusted, no cache: the project's compile_flags.txt was used")
	}
}
