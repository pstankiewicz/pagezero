package scripts

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func mustCompile(t *testing.T, src string) *Script {
	t.Helper()
	sc, err := Compile(src, "scripts/t.lua", Project)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return sc
}

// runCmd compiles src, which registers command "c", and runs it on doc.
func runCmd(t *testing.T, src string, doc *Doc, root string) Result {
	t.Helper()
	sc := mustCompile(t, src)
	return Run(context.Background(), sc, "c", Env{Doc: doc, Root: root})
}

// runTop runs src as the body of command "c" with no document.
func runTop(t *testing.T, body string) Result {
	t.Helper()
	return runCmd(t, "pz.command('c', 'C', function()\n"+body+"\nend)", nil, "")
}

func TestLoadRegistersCommands(t *testing.T) {
	sc := mustCompile(t, `
pz.command("upper", "Upper case", function() end)
pz.command("lower", "  Lower case  ", function() end)
`)
	r := Load(context.Background(), sc, Env{})
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	if len(r.Commands) != 2 || r.Commands[0] != (Command{"upper", "Upper case"}) || r.Commands[1].Title != "Lower case" {
		t.Errorf("commands = %+v", r.Commands)
	}
}

func TestCommandValidation(t *testing.T) {
	for _, src := range []string{
		`pz.command("", "x", function() end)`,
		`pz.command("a b", "x", function() end)`,
		`pz.command("a", "   ", function() end)`,
		`pz.command("a", "x", "not a function")`,
		`pz.command("a", "x", function() end) pz.command("a", "y", function() end)`,
		`for i = 1, 40 do pz.command("c" .. i, "x", function() end) end`,
	} {
		r := Load(context.Background(), mustCompile(t, src), Env{})
		if r.Err == nil {
			t.Errorf("%s: no error", src)
		}
	}
}

func TestEditorAPI(t *testing.T) {
	doc := &Doc{Text: "hello world\nline two\n", Anchor: 6, Head: 11, File: "src/main.asm"}
	r := runCmd(t, `pz.command("c", "C", function()
	local s, a, b = pz.selection()
	assert(s == "world" and a == 7 and b == 11, s .. a .. b)
	assert(pz.file() == "src/main.asm")
	local l, c = pz.caret()
	assert(l == 1 and c == 12, l .. ":" .. c)
	pz.replace_selection(s:upper())
	pz.status("done")
end)`, doc, "")
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	if !r.TextChanged || r.Text != "hello WORLD\nline two\n" {
		t.Errorf("text = %q", r.Text)
	}
	if !r.SelChanged || r.Anchor != 6 || r.Head != 11 {
		t.Errorf("selection = %d..%d", r.Anchor, r.Head)
	}
	if !r.HasStatus || r.Status != "done" {
		t.Errorf("status = %q", r.Status)
	}

	r = runCmd(t, `pz.command("c", "C", function() pz.insert("X") pz.insert("Y") end)`, &Doc{Text: "ab", Anchor: 1, Head: 1}, "")
	if r.Text != "aXYb" || r.Anchor != 3 || r.Head != 3 {
		t.Errorf("insert: %q %d %d", r.Text, r.Anchor, r.Head)
	}

	r = runCmd(t, `pz.command("c", "C", function() pz.set_text(pz.text():gsub("a", "bb")) end)`, &Doc{Text: "aaa", Anchor: 3, Head: 3}, "")
	if r.Text != "bbbbbb" {
		t.Errorf("set_text: %q", r.Text)
	}

	// Reading changes nothing.
	r = runCmd(t, `pz.command("c", "C", function() local _ = pz.text() end)`, &Doc{Text: "x"}, "")
	if r.TextChanged || r.SelChanged {
		t.Errorf("a read changed the document: %+v", r)
	}

	// A failed run changes nothing either.
	r = runCmd(t, `pz.command("c", "C", function() pz.set_text("gone") error("boom") end)`, &Doc{Text: "x"}, "")
	if r.Err == nil || r.TextChanged {
		t.Errorf("failed run: %+v", r)
	}
}

func TestEditorAPIRuneBoundary(t *testing.T) {
	// The selection given back is moved to the start of a character.
	r := runCmd(t, `pz.command("c", "C", function() pz.set_text("zażółć") end)`, &Doc{Text: "0123", Anchor: 3, Head: 3}, "")
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	if r.Head != 2 {
		t.Errorf("head = %d, want 2 (the start of ż)", r.Head)
	}
}

func TestEditorAPINotWhileLoading(t *testing.T) {
	for _, fn := range []string{"text()", "set_text('x')", "selection()", "insert('x')", "replace_selection('x')", "caret()"} {
		r := Load(context.Background(), mustCompile(t, "pz."+fn), Env{Doc: &Doc{Text: "abc"}})
		if r.Err == nil || !strings.Contains(r.Err.Msg, "not available while the script loads") {
			t.Errorf("%s: %v", fn, r.Err)
		}
	}
	// Without a document a command gets an error, not a crash.
	r := runTop(t, "pz.text()")
	if r.Err == nil || !strings.Contains(r.Err.Msg, "no text document") {
		t.Errorf("no document: %v", r.Err)
	}
}

func TestPrintCollectsOutput(t *testing.T) {
	r := runCmd(t, "pz.command('c', 'C', function()\n  print('a', 1, nil)\n  print('two\\nlines')\nend)", nil, "")
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	want := []Line{{"scripts/t.lua", 2, "a 1 nil"}, {"scripts/t.lua", 3, "two"}, {"scripts/t.lua", 3, "lines"}}
	if len(r.Output) != len(want) {
		t.Fatalf("output = %+v", r.Output)
	}
	for i := range want {
		if r.Output[i] != want[i] {
			t.Errorf("line %d = %+v, want %+v", i, r.Output[i], want[i])
		}
	}
	r = runTop(t, "for i = 1, 10000 do print(string.rep('x', 5000)) end")
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	if !r.OutputCut || len(r.Output) > MaxOutputLines {
		t.Errorf("output not capped: %d lines, cut %v", len(r.Output), r.OutputCut)
	}
	for _, l := range r.Output {
		if len(l.Text) > MaxLineBytes {
			t.Fatalf("line of %d bytes", len(l.Text))
		}
	}
}

func TestErrorsHaveLines(t *testing.T) {
	sc, err := Compile("local x = 1\nx = = 2\n", "scripts/bad.lua", Project)
	if err == nil || err.Kind != ErrSyntax || err.Line != 2 {
		t.Errorf("syntax error = %+v", err)
	}
	_ = sc
	r := Load(context.Background(), mustCompile(t, "local a\n\nlocal b = nil + 1\n"), Env{})
	if r.Err == nil || r.Err.Kind != ErrRuntime || r.Err.Line != 3 || r.Err.Name != "scripts/t.lua" {
		t.Errorf("runtime error = %+v", r.Err)
	}
	r = runCmd(t, "pz.command('c', 'C', function()\n\n  error('my message')\nend)", nil, "")
	if r.Err == nil || r.Err.Line != 3 || r.Err.Msg != "my message" {
		t.Errorf("error() = %+v", r.Err)
	}
	r = runTop(t, "error({})")
	if r.Err == nil || r.Err.Msg == "" {
		t.Errorf("error({}) = %+v", r.Err)
	}
	r = Run(context.Background(), mustCompile(t, ""), "missing", Env{})
	if r.Err == nil || !strings.Contains(r.Err.Msg, "no command") {
		t.Errorf("missing command = %+v", r.Err)
	}
}

func TestCRLFScript(t *testing.T) {
	src := "-- a script with Windows line ends\r\nlocal s = [[a\r\nb]]\r\n\r\npz.command('c', 'C', function()\r\n  assert(s == 'a\\nb', 'long string kept a CR')\r\n  error('here')\r\nend)\r\n"
	r := runCmd(t, src, nil, "")
	if r.Err == nil || r.Err.Line != 7 || r.Err.Msg != "here" {
		t.Errorf("CRLF: %+v", r.Err)
	}
	// A lone CR is a line end too.
	r = runCmd(t, "local a = 1\rpz.command('c', 'C', function()\rerror('x')\rend)", nil, "")
	if r.Err == nil || r.Err.Line != 3 {
		t.Errorf("CR: %+v", r.Err)
	}
}

func TestShebangLine(t *testing.T) {
	r := runCmd(t, "#!/usr/bin/lua\npz.command('c', 'C', function() error('x') end)", nil, "")
	if r.Err == nil || r.Err.Line != 2 {
		t.Errorf("shebang: %+v", r.Err)
	}
}

func TestLibraries(t *testing.T) {
	r := runTop(t, `
assert(string.format("%5.2f|%d|%x|%s|%q", 3.14159, 42, 255, "hi", 'a"b') == ' 3.14|42|ff|hi|"a\\"b"')
assert(string.format("%g", 0.1) == "0.1")
assert(string.format("%-3d|", 7) == "7  |")
assert(string.format("%5s", "ab") == "   ab")
assert(("x"):rep(3) == "xxx")
assert(table.concat({1, 2, "c"}, ",") == "1,2,c")
assert(table.concat({1, 2, 3}, "-", 2) == "2-3")
assert(math.floor(2.5) == 2 and math.max(1, 5) == 5)
assert(select("#", 1, 2) == 2)
local t = {} for w in ("one two  three"):gmatch("%a+") do t[#t+1] = w end
assert(#t == 3 and t[3] == "three")
assert(("hello world"):find("o w") == 5)
assert(("hello"):find("l", 1, true) == 3)
local a, b, c = ("key = value"):match("^(%w+)%s*=%s*(%w+)()")
assert(a == "key" and b == "value" and c == 12)
assert(("abc"):gsub("%w", "%0%0") == "aabbcc")
assert(("hello world"):gsub("o", {o = "0"}) == "hell0 w0rld")
assert(("abc"):gsub("b", function(x) return x:upper() end) == "aBc")
assert(("  trim  "):match("^%s*(.-)%s*$") == "trim")
assert(("THE (quick) fox"):find("%((%a+)%)") == 5)
assert(("f(a(b)c)d"):match("%b()") == "(a(b)c)")
assert(("THE (quick) fox"):gsub("%f[%a]%a+", "W") == "W (W) W")
assert(("abab"):match("(ab)%1") == "ab")
assert(("x"):gsub("", "-") == "-x-")
local n = 0 for _ in ("aaa"):gmatch("a*") do n = n + 1 end
assert(n == 2, n)
assert(("hello"):sub(2, 3) == "el" and ("abc"):upper() == "ABC" and ("abc"):byte(1) == 97)
assert(loadstring("return 1 + 1")() == 2)
local parts = {"return ", "3"}
local i = 0
assert(load(function() i = i + 1 return parts[i] end)() == 3)
assert(pcall(error, "x") == false)
`)
	if r.Err != nil {
		t.Fatal(r.Err)
	}
}

func TestPatternErrors(t *testing.T) {
	for _, pat := range []string{"%", "[a", "(", "%b", "%f", "%1", "(()"} {
		r := runTop(t, "string.find('abc', "+quote(pat)+")")
		if r.Err == nil {
			t.Errorf("pattern %q: no error", pat)
		}
	}
	r := runTop(t, "string.find('x', string.rep('(', 40) .. 'x' .. string.rep(')', 40))")
	if r.Err == nil || !strings.Contains(r.Err.Msg, "too many captures") {
		t.Errorf("captures: %+v", r.Err)
	}
	r = runTop(t, "string.find(string.rep('a', 300), string.rep('a?', 300))")
	if r.Err == nil || !strings.Contains(r.Err.Msg, "pattern too complex") {
		t.Errorf("depth: %+v", r.Err)
	}
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "\\'") + "'" }

// The sandbox: what a script must not reach.
func TestSandboxGlobalsGone(t *testing.T) {
	for _, name := range []string{
		"os", "io", "debug", "package", "require", "module", "dofile", "loadfile",
		"getfenv", "setfenv", "newproxy", "collectgarbage", "_printregs", "coroutine", "channel",
	} {
		r := runTop(t, "assert("+name+" == nil, '"+name+" is reachable')")
		if r.Err != nil {
			t.Errorf("%s: %v", name, r.Err)
		}
	}
	r := runTop(t, "assert(string.dump == nil)")
	if r.Err != nil {
		t.Error(r.Err)
	}
}

func TestSandboxEscapes(t *testing.T) {
	for _, body := range []string{
		`os.execute("echo hi")`,
		`io.popen("ls")`,
		`io.open("/etc/passwd")`,
		`require("os")`,
		`dofile("/etc/passwd")`,
		`loadfile("/etc/passwd")`,
		`string.dump(print)`,
		`getmetatable("").__index.dump(print)`,
		`_G["o" .. "s"].execute("x")`,
		`local mt = getmetatable(_G) or {} return mt.__index.os.execute("x")`,
		`return loadstring("return os")().execute("x")`,
		`return load(function() return nil end)().os`,
		`return loadstring("\27LuaQ")()`,
		`return rawget(_G, "io").open("x")`,
		`return getmetatable("").__index.os.execute("x")`,
		`return package.loaded.os`,
		`return debug.getregistry()`,
	} {
		r := runTop(t, body)
		if r.Err == nil {
			t.Errorf("%s: no error", body)
		}
	}
	// load cannot be tricked into reading bytecode.
	r := runTop(t, `local f, err = loadstring("\27LuaQ") assert(f == nil and err:find("binary"), err)`)
	if r.Err != nil {
		t.Error(r.Err)
	}
}

func TestInfiniteLoopIsStopped(t *testing.T) {
	sc := mustCompile(t, "pz.command('c', 'C', function()\n  while true do end\nend)")
	start := time.Now()
	r := Run(context.Background(), sc, "c", Env{Limits: Limits{Time: 200 * time.Millisecond, Memory: 512 << 20}})
	if time.Since(start) > 3*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	if r.Err == nil || r.Err.Kind != ErrTime || r.Err.Line != 2 {
		t.Errorf("err = %+v", r.Err)
	}
	// pcall does not catch the stop for good.
	sc = mustCompile(t, "pz.command('c', 'C', function()\n while true do pcall(function() while true do end end) end\nend)")
	r = Run(context.Background(), sc, "c", Env{Limits: Limits{Time: 200 * time.Millisecond}})
	if r.Err == nil || r.Err.Kind != ErrTime {
		t.Errorf("pcall loop: %+v", r.Err)
	}
	// Neither does a pattern that backtracks for ever.
	sc = mustCompile(t, "pz.command('c', 'C', function()\n string.find(string.rep('a', 100000), '.-.-.-.-b')\nend)")
	start = time.Now()
	r = Run(context.Background(), sc, "c", Env{Limits: Limits{Time: 200 * time.Millisecond}})
	if r.Err == nil || r.Err.Kind != ErrTime || time.Since(start) > 3*time.Second {
		t.Errorf("pattern: %+v after %v", r.Err, time.Since(start))
	}
	// Nor xpcall with a handler that loops.
	r = runCmdLimits(t, "pz.command('c', 'C', function() xpcall(function() error('x') end, function() while true do end end) while true do end end)", Limits{Time: 200 * time.Millisecond})
	if r.Err == nil || r.Err.Kind != ErrTime {
		t.Errorf("xpcall: %+v", r.Err)
	}
}

func runCmdLimits(t *testing.T, src string, l Limits) Result {
	t.Helper()
	return Run(context.Background(), mustCompile(t, src), "c", Env{Limits: l})
}

func TestTopLevelLoopIsStopped(t *testing.T) {
	r := Load(context.Background(), mustCompile(t, "while true do end"), Env{Limits: Limits{Time: 100 * time.Millisecond}})
	if r.Err == nil || r.Err.Kind != ErrTime {
		t.Errorf("err = %+v", r.Err)
	}
}

func TestParentContextStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	r := Run(ctx, mustCompile(t, "pz.command('c', 'C', function() while true do end end)"), "c", Env{})
	if r.Err == nil {
		t.Error("no error")
	}
}

func TestDeepRecursion(t *testing.T) {
	for _, body := range []string{
		"local function f() return 1 + f() end f()",
		"local t = setmetatable({}, {__index = function(t, k) return t[k] end}) return t.x",
		"local function f() return tostring(setmetatable({}, {__tostring = f})) end f()",
		"local function f(s) return (s:gsub('.', f)) end f('ab')",
		"local function f() table.sort({3, 2, 1}, function(a, b) f() return a < b end) end f()",
	} {
		r := runTop(t, body)
		if r.Err == nil {
			t.Errorf("%s: no error", body)
		}
	}
	// pcall catches the overflow at every level; the run ends all the same.
	if r := runTop(t, "local function f() return pcall(f) end f()"); r.Err != nil {
		t.Error(r.Err)
	}
}

func TestHugeStrings(t *testing.T) {
	for _, body := range []string{
		"string.rep('x', 1e12)",
		"string.rep('xy', 2^40)",
		"string.rep(string.rep('x', 1e6), 1e6)",
		"string.format('%999999999d', 1)",
		"string.format('%.999f', 1)",
		"local s = string.rep('x', 1e6) local t = {} for i = 1, 100 do t[i] = s end string.gsub(string.rep('x', 100), 'x', table.concat(t))",
		"local t = {} for i = 1, 20 do t[i] = string.rep('x', 1e6) end table.concat(t, string.rep(',', 1e6))",
		"local s = string.rep('x', 1e6) string.rep(s, 100)",
	} {
		r := runTop(t, body)
		if r.Err == nil {
			t.Errorf("%s: no error", body)
		}
	}
	// A script that keeps doubling a string is stopped by the memory or the
	// time limit, not by the machine.
	r := runCmdLimits(t, "pz.command('c', 'C', function() local s = 'x' local t = {} while true do s = s .. s t[#t+1] = s end end)", Limits{Time: 3 * time.Second, Memory: 64 << 20})
	if r.Err == nil || (r.Err.Kind != ErrMemory && r.Err.Kind != ErrTime) {
		t.Errorf("doubling: %+v", r.Err)
	}
	// So is a table that grows for ever. The garbage of the cases above is
	// collected first: the watch measures growth from the heap it finds, and
	// under the race detector that garbage makes the real growth to the limit
	// so slow that the time limit comes first.
	runtime.GC()
	r = runCmdLimits(t, "pz.command('c', 'C', function() local t = {} local i = 0 while true do i = i + 1 t[i] = {i} end end)", Limits{Time: 30 * time.Second, Memory: 64 << 20})
	if r.Err == nil || r.Err.Kind != ErrMemory {
		t.Errorf("table: %+v", r.Err)
	}
	runtime.GC()
}

func TestValueStackLimit(t *testing.T) {
	for _, body := range []string{
		"local t = {} for i = 1, 1e6 do t[i] = i end return unpack(t)",
		"return string.byte(string.rep('x', 1e6), 1, -1)",
		"local t = {} for i = 1, 1e6 do t[i] = 'x' end return string.char(unpack(t))",
	} {
		r := runTop(t, body)
		if r.Err == nil {
			t.Errorf("%s: no error", body)
		}
	}
}

func TestDeepSourceNesting(t *testing.T) {
	// Deeply nested source must give an error or compile, not crash.
	for _, src := range []string{
		"return " + strings.Repeat("(", 100000) + "1" + strings.Repeat(")", 100000),
		"return " + strings.Repeat("{", 100000) + strings.Repeat("}", 100000),
		"return " + strings.Repeat("- ", 100000) + "1",
		strings.Repeat("do ", 50000) + strings.Repeat("end ", 50000),
	} {
		sc, err := Compile(src, "scripts/deep.lua", Project)
		if err == nil {
			Load(context.Background(), sc, Env{})
		}
	}
	r := runTop(t, "local f = loadstring('return ' .. string.rep('(', 1e6) .. '1' .. string.rep(')', 1e6)) assert(f == nil)")
	if r.Err != nil {
		t.Error(r.Err)
	}
}

func TestReadFileStaysInRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(root, "src", "sub"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "src", "main.asm"), []byte("start: rts\r\nloop: jmp loop\r\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(root, ".hidden"), []byte("x"), 0o644))
	must(t, os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644))
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link.txt")); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linkdir")); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}

	r := runCmd(t, `pz.command("c", "C", function()
	assert(pz.read_file("src/main.asm"):find("start:"))
	local names = pz.list_files("")
	assert(names[1] == "link.txt" or names[1] == "linkdir/" or names[1] == "src/", names[1])
	for _, n in ipairs(names) do assert(n ~= ".hidden") end
	assert(pz.list_files("src")[1] == "main.asm")
	local syms = pz.symbols("src/main.asm")
	assert(#syms == 2 and syms[1].name == "start" and syms[2].line == 2, #syms)
end)`, nil, root)
	if r.Err != nil {
		t.Fatal(r.Err)
	}

	for _, p := range []string{
		"../" + filepath.Base(outside) + "/secret.txt",
		"src/../../x",
		"..",
		"/etc/passwd",
		`C:\Windows\win.ini`,
		`C:/Windows/win.ini`,
		`\\server\share\x`,
		`//server/share/x`,
		`src\main.asm`,
		`src\..\..\x`,
		"src/./main.asm",
		"con",
		"src/nul.txt",
		"link.txt",
		"linkdir/secret.txt",
		filepath.Join(outside, "secret.txt"),
		"src/main.asm\x00.txt",
	} {
		r := runCmd(t, "pz.command('c', 'C', function() local d, err = pz.read_file("+luaQuote(p)+") assert(d == nil and err) end)", nil, root)
		if r.Err != nil {
			t.Errorf("read_file(%q): %v", p, r.Err)
		}
		r = runCmd(t, "pz.command('c', 'C', function() local d, err = pz.list_files("+luaQuote(p)+") assert(d == nil and err) end)", nil, root)
		if r.Err != nil {
			t.Errorf("list_files(%q): %v", p, r.Err)
		}
	}
	// Without a project nothing can be read.
	r = runCmd(t, "pz.command('c', 'C', function() local d, err = pz.read_file('src/main.asm') assert(d == nil and err:find('no project')) end)", nil, "")
	if r.Err != nil {
		t.Error(r.Err)
	}
}

func TestReadFileRefusesNonRegular(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no FIFOs")
	}
	root := t.TempDir()
	if err := mkfifo(filepath.Join(root, "fifo")); err != nil {
		t.Skip(err)
	}
	r := runCmd(t, "pz.command('c', 'C', function() local d, err = pz.read_file('fifo') assert(d == nil and err) end)", nil, root)
	if r.Err != nil {
		t.Error(r.Err)
	}
}

func luaQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20:
			b.WriteString("\\" + itoa3(int(c)))
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func itoa3(n int) string {
	return string([]byte{byte('0' + n/100), byte('0' + n/10%10), byte('0' + n%10)})
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFindAndRead(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "b.lua"), []byte("pz.command('b', 'B', function() end)"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "a.LUA"), []byte("x = = 1"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte(""), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, ".hidden.lua"), []byte(""), 0o644))
	must(t, os.Mkdir(filepath.Join(dir, "dir.lua"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "big.lua"), make([]byte, MaxSource+1), 0o644))
	files, err := Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	if strings.Join(names, ",") != "a.LUA,b.lua,big.lua" {
		t.Errorf("found %v", names)
	}
	if _, err := Read(files[0], "scripts/a.LUA", Project); err == nil || err.Kind != ErrSyntax || err.Line != 1 {
		t.Errorf("a.LUA: %+v", err)
	}
	if sc, err := Read(files[1], "scripts/b.lua", Project); err != nil || sc.proto == nil {
		t.Errorf("b.lua: %+v", err)
	}
	if _, err := Read(files[2], "scripts/big.lua", Project); err == nil || err.Kind != ErrRead {
		t.Errorf("big.lua: %+v", err)
	}
	if files, err := Find(filepath.Join(dir, "missing")); err != nil || files != nil {
		t.Errorf("missing folder: %v %v", files, err)
	}
}

func TestRunWithoutProto(t *testing.T) {
	r := Run(context.Background(), &Script{Name: "x.lua"}, "c", Env{})
	if r.Err == nil {
		t.Error("no error")
	}
	r = Run(context.Background(), nil, "c", Env{})
	if r.Err == nil {
		t.Error("nil script: no error")
	}
}

func TestScriptsAreIsolated(t *testing.T) {
	// A run cannot leave anything for the next one: every run has a fresh
	// state, and the string library changed by one is whole in the next.
	sc := mustCompile(t, "pz.command('c', 'C', function() assert(not leftover) leftover = true string.rep = nil getmetatable('').__index.upper = nil end)")
	for i := 0; i < 3; i++ {
		if r := Run(context.Background(), sc, "c", Env{}); r.Err != nil {
			t.Fatal(r.Err)
		}
	}
	if r := runTop(t, "assert(('a'):upper() == 'A' and string.rep('a', 2) == 'aa')"); r.Err != nil {
		t.Error(r.Err)
	}
}
