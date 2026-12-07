package preview

// The test binary stands in for the external tools, because only cc65 is
// installed where this was written. The fakes write what the tools are
// documented to write, taken from the synthetic fixtures in testdata (see
// testdata/README.md). They prove the wiring (command lines, files, caps,
// line mapping), not the tools' real behaviour.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debuginfo/elftest"
	"pagezero/internal/toolchain"
)

const fakeEnv = "PAGEZERO_PREVIEW_FAKE"

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) != "" {
		name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
		os.Exit(runFake(name, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// imageBase is where the fake programs load.
const imageBase = 0x0801

// cImage is the program of the fake C compilers: main at $080d (39 bytes,
// lines 10 to 12) and bump at $0834 (20 bytes), laid out as the fixtures say.
func cImage() []byte {
	mem := make([]byte, 0x0850-imageBase)
	put := func(addr int, b ...byte) { copy(mem[addr-imageBase:], b) }
	for i := range mem {
		mem[i] = 0xEA // NOP
	}
	// main, line 10: $080d..$0816
	put(0x080d, 0xA2, 0x00, 0xA9, 0x01, 0x8D, 0x20, 0xD0, 0xE8, 0xE8)
	// line 11: $0816..$0825
	put(0x0816, 0xE8, 0xD0, 0xFD, 0x20, 0x34, 0x08)
	// line 12: $0825..$0834
	put(0x0833, 0x60)
	// bump, line 5: $0834..$083e, line 6: $083e..$0848
	put(0x0834, 0xE6, 0x02, 0xA5, 0x02, 0xC9, 0x10, 0x90, 0xF8)
	put(0x0847, 0x60)
	return append([]byte{imageBase & 0xFF, imageBase >> 8}, mem...)
}

// p8Image is the program of the fake Prog8 compiler, as the listing says.
func p8Image() []byte {
	mem := make([]byte, 0x0850-imageBase)
	put := func(addr int, b ...byte) { copy(mem[addr-imageBase:], b) }
	put(0x081b, 0xA9, 0x26, 0xA0, 0x08, 0x20, 0x29, 0x08, 0xEE, 0x20, 0xD0, 0x60)
	put(0x0826, 'H', 'I', 0)
	put(0x0829, 0x60)
	return append([]byte{imageBase & 0xFF, imageBase >> 8}, mem...)
}

func fixture(name string) []byte {
	p := os.Getenv("FAKE_FIXTURES")
	b, err := os.ReadFile(filepath.Join(p, name))
	if err != nil {
		os.Stderr.WriteString("fake: " + err.Error() + "\n")
		os.Exit(3)
	}
	return b
}

func writeOut(path string, data []byte) {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, data, 0o644)
}

func argAfter(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// prg is the program a fake writes: FAKE_PRG overrides it.
func prg(def []byte) []byte {
	switch v := os.Getenv("FAKE_PRG"); v {
	case "":
		return def
	case "short":
		return []byte{1, 8}
	case "huge":
		return make([]byte, MaxPRG+100)
	default:
		return []byte(v)
	}
}

// common handles the environment switches every fake honours; it returns
// true when the fake is done.
func common(tool string) (code int, done bool) {
	if os.Getenv("FAKE_SLEEP") != "" {
		time.Sleep(30 * time.Second)
		return 0, true
	}
	if n := os.Getenv("FAKE_NOISE"); n != "" {
		line := strings.Repeat("n", 99) + "\n"
		for i := 0; i < 40000; i++ { // 4 MB
			os.Stderr.WriteString(line)
		}
	}
	if os.Getenv("FAKE_FAIL") != "" {
		switch tool {
		case "oscar64":
			os.Stderr.WriteString("main.c(3, 5) : error 3002: Undefined identifier 'foo'\n")
		case "java":
			os.Stdout.WriteString("\n!!! Error compiling BASIC program: Error in line 20: Syntax error: 20 print\r\n")
			return 10, true
		case "mos-c64-clang":
			os.Stderr.WriteString("main.c:3:5: error: use of undeclared identifier 'foo'\n")
		default:
			os.Stderr.WriteString("main.c(3): Error: Undefined symbol: 'foo'\n")
		}
		return 1, true
	}
	return 0, false
}

func runFake(tool string, args []string) int {
	if code, done := common(tool); done {
		return code
	}
	switch tool {
	case "cc65":
		if f := os.Getenv("FAKE_ARGS_LOG"); f != "" {
			writeOut(f, []byte(strings.Join(args, "\n")+"\n"))
		}
		if os.Getenv("FAKE_WARN") != "" {
			os.Stderr.WriteString("main.c(1): Warning: something\n")
		}
		writeOut(argAfter(args, "-o"), []byte("; fake cc65 output\n_main:\n\trts\n"))
	case "ca65":
		writeOut(argAfter(args, "-o"), []byte("obj"))
	case "ld65":
		writeOut(argAfter(args, "-o"), prg(cImage()))
		writeOut(argAfter(args, "--dbgfile"), fixture("cc65/main.dbg"))
		writeOut(argAfter(args, "-Ln"), []byte("al 00080D ._main\nal 000834 ._bump\n"))
		writeOut(argAfter(args, "-m"), []byte("map\n"))
	case "mos-c64-clang":
		out := argAfter(args, "-o")
		for _, a := range args {
			if a == "-S" {
				writeOut(out, []byte("\t.text\nmain:\n\trts\n"))
				return 0
			}
		}
		writeOut(out, prg(cImage()))
		root := filepath.Dir(filepath.Dir(out))
		writeOut(out+".elf", elftest.File(filepath.ToSlash(root), os.Getenv("FAKE_NODWARF") == ""))
	case "oscar64":
		var out string
		for _, a := range args {
			if v, ok := strings.CutPrefix(a, "-o="); ok {
				out = v
			}
		}
		if out != "" && !filepath.IsAbs(out) {
			wd, _ := os.Getwd()
			out = filepath.Join(wd, out)
		}
		b := strings.TrimSuffix(out, filepath.Ext(out))
		writeOut(b+".prg", prg(cImage()))
		writeOut(b+".asm", []byte("; Compiled with oscar64\n"))
		writeOut(b+".map", []byte("map\n"))
		writeOut(b+".lbl", []byte("al 080d .main\nal 0834 .bump\n"))
		dbj := fixture("oscar64/main.dbj")
		if g := os.Getenv("FAKE_DBJ"); g != "" {
			dbj = []byte(g)
		}
		writeOut(b+".dbj", dbj)
	case "prog8c":
		dir := argAfter(args, "-out")
		src := args[len(args)-1]
		asm := strings.ReplaceAll(string(fixture("prog8/main.asm")), "@SRC@", filepath.ToSlash(filepath.Dir(src)))
		if e := os.Getenv("FAKE_EXPECT_SIBLING"); e != "" {
			if _, err := os.Stat(filepath.Join(filepath.Dir(src), e)); err != nil {
				os.Stderr.WriteString("ERROR " + src + ":1:1: missing module " + e + "\n")
				return 1
			}
		}
		mod := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		writeOut(filepath.Join(dir, mod+".asm"), []byte(asm))
		writeOut(filepath.Join(dir, mod+".prg"), prg(p8Image()))
	case "java":
		return runFakeJava(args)
	case "64tass":
		for _, a := range args {
			if v, ok := strings.CutPrefix(a, "--list="); ok {
				writeOut(v, fixture("prog8/main.lines.lst"))
			}
			if v, ok := strings.CutPrefix(a, "--labels="); ok {
				writeOut(v, []byte("al C:081b .p8b_main.p8s_start\nal C:0829 .p8b_txt.p8s_print\n"))
			}
		}
	default:
		return 2
	}
	return 0
}

// fakeTools links the test binary under the names of the tools and returns
// the programs that name the links. It sets the environment the fakes read.
func fakeTools(t *testing.T) (toolchain.Programs, toolchain.Prog8Tools) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake tools are symbolic links")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	link := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.Symlink(exe, p); err != nil {
			t.Skipf("cannot link: %v", err)
		}
		return p
	}
	fx, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "1")
	t.Setenv("FAKE_FIXTURES", fx)
	p := toolchain.Programs{
		CC65: link("cc65"), Ca65: link("ca65"), Ld65: link("ld65"), CC65Home: t.TempDir(),
		Oscar64: link("oscar64"), LLVMMOS: link("mos-c64-clang"),
	}
	return p, toolchain.Prog8Tools{Prog8c: link("prog8c"), Tass64: link("64tass")}
}

// mospeedImage is the program of the fake MOSpeed, as testdata/mospeed/main.dbg
// says: stub at $0818, BASIC lines 10, 20 and 30, the end, then "runtime".
func mospeedImage() []byte {
	mem := make([]byte, 0x0840-imageBase)
	put := func(addr int, b ...byte) { copy(mem[addr-imageBase:], b) }
	put(0x0818, 0x20, 0x2C, 0x08)
	put(0x081b, 0xA9, 0x01, 0x8D, 0x20, 0xD0)
	put(0x0820, 0xA9, 0x41, 0x20, 0xD2, 0xFF)
	put(0x0825, 0x4C, 0x1B, 0x08, 0x20, 0x30, 0x08, 0x60)
	put(0x082c, 0xA9, 0x00, 0x60)
	return append([]byte{imageBase & 0xFF, imageBase >> 8}, mem...)
}

// runFakeJava stands in for "java -cp jar MoSpeedCL ...": it writes the
// -target file in the working directory and, with -generatesrc=true, the
// ".dbg" next to it. FAKE_ARGS_LOG logs the arguments, FAKE_NODBG leaves the
// listing out.
func runFakeJava(args []string) int {
	if f := os.Getenv("FAKE_ARGS_LOG"); f != "" {
		writeOut(f, []byte(strings.Join(args, "\n")+"\n"))
	}
	var target string
	gen := false
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "-target="); ok {
			target = v
		}
		if a == "-generatesrc=true" {
			gen = true
		}
	}
	if target == "" {
		return 6
	}
	writeOut(target, prg(mospeedImage()))
	if gen && os.Getenv("FAKE_NODBG") == "" {
		writeOut(target+".dbg", fixture("mospeed/main.dbg"))
		writeOut(target+".nl", []byte("PROGRAMSTART:\n"))
	}
	os.Stdout.WriteString("*** MOSpeed - a Commodore BASIC V2 cross compiler\n")
	return 0
}

// fakeMoSpeedTools links the test binary as "java" and returns the tools.
func fakeMoSpeedTools(t *testing.T) toolchain.MoSpeedTools {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake tools are symbolic links")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	java := filepath.Join(dir, "java")
	if err := os.Symlink(exe, java); err != nil {
		t.Skipf("cannot link: %v", err)
	}
	fx, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "1")
	t.Setenv("FAKE_FIXTURES", fx)
	return toolchain.MoSpeedTools{Jar: filepath.Join(dir, "basicv2.jar"), Java: java}
}
