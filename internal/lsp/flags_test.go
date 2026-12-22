package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestURIRoundTrip(t *testing.T) {
	var paths []string
	if runtime.GOOS == "windows" {
		paths = []string{`C:\Users\me\my proj\main.c`, `D:\x#y\é.c`}
	} else {
		paths = []string{"/home/me/my proj/main.c", "/tmp/x#y/é😀.c", "/a/b%20c/d.c"}
	}
	for _, p := range paths {
		u := PathToURI(p)
		if !strings.HasPrefix(u, "file://") || strings.ContainsAny(u, " #é") {
			t.Errorf("PathToURI(%q) = %q", p, u)
		}
		back, err := URIToPath(u)
		if err != nil || back != p {
			t.Errorf("round trip of %q: %q, %v", p, back, err)
		}
	}
}

func TestURIShapes(t *testing.T) {
	if runtime.GOOS != "windows" {
		if got := PathToURI("/a/b c.c"); got != "file:///a/b%20c.c" {
			t.Errorf("got %q", got)
		}
		if p, err := URIToPath("file:///a/b%20c.c"); err != nil || p != "/a/b c.c" {
			t.Errorf("got %q, %v", p, err)
		}
		if p, err := URIToPath("file://localhost/x/y.c"); err != nil || p != "/x/y.c" {
			t.Errorf("got %q, %v", p, err)
		}
		if _, err := URIToPath("file://otherhost/x.c"); err == nil {
			t.Error("a remote host was accepted")
		}
	} else {
		if got := PathToURI(`C:\a\b c.c`); got != "file:///C:/a/b%20c.c" {
			t.Errorf("got %q", got)
		}
		if p, err := URIToPath("file:///c%3A/a/b.c"); err != nil || p != `c:\a\b.c` {
			t.Errorf("got %q, %v", p, err)
		}
	}
	for _, bad := range []string{"", "http://x/y", "file:", "file://x", "file:///a%zz", "file:///a%00b", "file:///" + strings.Repeat("a", 5000)} {
		if _, err := URIToPath(bad); err == nil {
			t.Errorf("accepted %.40q", bad)
		}
	}
}

func TestFlags(t *testing.T) {
	cc := Toolchain{Kind: CC65, CC65Home: filepath.FromSlash("/opt/cc65/share/cc65"), IncludeDirs: []string{"/p/inc", "/p/lib"},
		Defines: map[string]int64{"ZED": 2, "DEBUG": 1}}
	fl := cc.Flags()
	for _, want := range []string{"-I/p/inc", "-I/p/lib", "-DDEBUG=1", "-DZED=2", "-nostdinc", "-D__CC65__=0x320", "-D__C64__=1"} {
		if !slices.Contains(fl, want) {
			t.Errorf("cc65 flags lack %q: %v", want, fl)
		}
	}
	i := slices.Index(fl, "-isystem")
	if i < 0 || fl[i+1] != filepath.Join(cc.CC65Home, "include") {
		t.Errorf("no cc65 include folder: %v", fl)
	}
	if slices.Index(fl, "-DDEBUG=1") > slices.Index(fl, "-DZED=2") {
		t.Errorf("defines are not sorted: %v", fl)
	}
	if slices.Index(fl, "-I/p/inc") > i {
		t.Errorf("project folders must come before the compiler's: %v", fl)
	}
	if cc.Driver() != "clang" {
		t.Errorf("driver %q", cc.Driver())
	}

	llvm := Toolchain{Kind: LLVMMOS, Program: "/opt/llvm-mos/bin/mos-c64-clang"}
	if llvm.Driver() != llvm.Program {
		t.Errorf("driver %q", llvm.Driver())
	}

	// oscar64: its include folder is found next to the program.
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "include"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "include", "stdio.h"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	o := Toolchain{Kind: Oscar64, Program: filepath.Join(dir, "bin", "oscar64")}
	fl = o.Flags()
	i = slices.Index(fl, "-isystem")
	if i < 0 || fl[i+1] != filepath.Join(dir, "include") || !slices.Contains(fl, "-D__OSCAR64__=1") {
		t.Errorf("oscar64 flags: %v", fl)
	}
}

func TestCommandForAndFiles(t *testing.T) {
	tc := Toolchain{Kind: CC65, IncludeDirs: []string{"/p/inc"}}
	file := filepath.Join(t.TempDir(), "src", "m.c")
	c := tc.CommandFor(file)
	if c.File != file || c.Directory != filepath.Dir(file) || c.Arguments[0] != "clang" || c.Arguments[len(c.Arguments)-1] != file {
		t.Fatalf("%+v", c)
	}
	if h := tc.CommandFor("/p/x.H"); !slices.Contains(h.Arguments, "c-header") {
		t.Fatalf("header without -x c-header: %v", h.Arguments)
	}

	cache := filepath.Join(t.TempDir(), "cache")
	if err := WriteCompileCommands(cache, []Command{c}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(cache, "compile_commands.json"))
	if err != nil {
		t.Fatal(err)
	}
	var back []Command
	if err := json.Unmarshal(data, &back); err != nil || len(back) != 1 || back[0].File != file {
		t.Fatalf("%v %s", err, data)
	}

	proj := t.TempDir()
	wrote, err := WriteCompileFlags(proj, []string{"-I/x", "-DA=1"})
	if err != nil || !wrote {
		t.Fatalf("wrote %v, %v", wrote, err)
	}
	if got, _ := os.ReadFile(filepath.Join(proj, "compile_flags.txt")); string(got) != "-I/x\n-DA=1\n" {
		t.Fatalf("%q", got)
	}
	// An existing file is never overwritten.
	if wrote, err := WriteCompileFlags(proj, []string{"-DB"}); err != nil || wrote {
		t.Fatalf("wrote %v, %v", wrote, err)
	}
	if got, _ := os.ReadFile(filepath.Join(proj, "compile_flags.txt")); string(got) != "-I/x\n-DA=1\n" {
		t.Fatalf("overwritten: %q", got)
	}
}

// Ported from test_compile_flags of the C64 Studio plugin (MIT).
func TestParityCompileFlags(t *testing.T) {
	home := filepath.FromSlash("/opt/cc65")
	ver, ok := CC65VersionNumber("cc65 V2.18 - N/A")
	if !ok || ver != 0x320 {
		t.Fatalf("version %#x, %v", ver, ok)
	}
	fl := Toolchain{Kind: CC65, CC65Home: home, CC65Version: ver}.Flags()
	i := slices.Index(fl, "-isystem")
	if i < 0 || fl[i+1] != filepath.Join(home, "include") || !slices.Contains(fl, "-nostdinc") {
		t.Errorf("headers: %v", fl)
	}
	for _, want := range []string{"-D__CC65__=0x320", "-D__C64__=1", "-D__fastcall__=", "-D__asm__(...)=", "-ferror-limit=0"} {
		if !slices.Contains(fl, want) {
			t.Errorf("flags lack %q: %v", want, fl)
		}
	}
	if !slices.Contains(Toolchain{Kind: CC65, CC65Version: 0x300}.Flags(), "-D__CC65__=0x300") {
		t.Error("the version is not used")
	}
	for _, c := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"cc65 V2.19 - Git 7979f8a41", 0x330, true},
		{"nothing", 0, false},
		{"", 0, false},
		{"V V. V1. V.2 V3.x", 0, false},
		{"xV9999.9999", 0, false},
		{"Version V2.5", 0x250, true},
	} {
		if got, ok := CC65VersionNumber(c.in); got != c.want || ok != c.ok {
			t.Errorf("CC65VersionNumber(%q) = %#x, %v", c.in, got, ok)
		}
	}
}

func TestProjectCacheDirPerProject(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())
	a, err := ProjectCacheDir(filepath.Join("x", "one"))
	if err != nil {
		t.Skip(err)
	}
	b, _ := ProjectCacheDir(filepath.Join("x", "two"))
	a2, _ := ProjectCacheDir(filepath.Join("x", "one", ".") + string(filepath.Separator))
	if a == b || a != a2 || filepath.Dir(a) != filepath.Dir(b) {
		t.Errorf("a=%s b=%s a2=%s", a, b, a2)
	}
	if err := WriteCompileCommands(a, []Command{{File: "a.c"}}); err != nil {
		t.Fatal(err)
	}
	if err := WriteCompileCommands(b, []Command{{File: "b.c"}}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(a, "compile_commands.json"))
	if !strings.Contains(string(data), "a.c") || strings.Contains(string(data), "b.c") {
		t.Errorf("shared database: %s", data)
	}
	if p, _ := ProjectCacheDir(""); !strings.Contains(filepath.Base(p), "pid-") {
		t.Errorf("no project: %s", p)
	}
}

func TestPruneDirs(t *testing.T) {
	base := t.TempDir()
	old := time.Now().Add(-40 * 24 * time.Hour)
	mk := func(name string, when time.Time) string {
		p := filepath.Join(base, name)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, when, when)
		return p
	}
	stale, keep := mk("p-0001", old), mk("p-0002", old)
	pid := mk("pid-7", old)
	fresh := mk("p-0003", time.Now())
	other := mk("unrelated", old)
	legacy := filepath.Join(base, "compile_commands.json")
	os.WriteFile(legacy, []byte("[]"), 0o600)
	pruneDirs(base, keep, 30*24*time.Hour)
	for _, p := range []string{stale, pid, legacy} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s not removed", p)
		}
	}
	for _, p := range []string{keep, fresh, other} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s removed", p)
		}
	}
}
