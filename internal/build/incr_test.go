package build

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// The incremental build tests run with the built-in assembler (zpasm in ACME
// syntax), so they need no external tool. A fake packer counts how often the
// target was really built: packing is the last step of a build and a skipped
// target does not run it.

const incrToml = `
[[targets]]
name = "main"
assembler = "zpasm-acme"
sources = ["src/main.asm"]
pack = "exomizer"

[[targets]]
name = "other"
assembler = "zpasm-acme"
sources = ["src/other.asm"]
output = "build/other.prg"
`

const incrMain = "* = $0801\n  lda #1\n  !source \"../inc/part.asm\"\n  !binary \"../data/blob.bin\"\n"

func incrFiles() map[string]string {
	return map[string]string{
		"src/main.asm":   incrMain,
		"src/other.asm":  "* = $0801\n  lda #2\n  rts\n",
		"inc/part.asm":   "  sta $d020\n  !source \"deep.asm\"\n",
		"inc/deep.asm":   "  rts\n",
		"data/blob.bin":  "ABCD",
		"notes/todo.txt": "nothing to see",
	}
}

type incrEnv struct {
	t     *testing.T
	p     *project.Project
	set   settings.Settings
	count string
}

func newIncrEnv(t *testing.T, toml string) *incrEnv {
	t.Helper()
	e := &incrEnv{t: t, set: packSettings(t), count: filepath.Join(t.TempDir(), "count")}
	t.Setenv("FAKE_PACK_COUNT", e.count)
	e.p = newProject(t, toml, incrFiles())
	return e
}

func (e *incrEnv) write(rel, body string) {
	e.t.Helper()
	path := filepath.Join(e.p.Root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// reload reads the project file again after it was rewritten.
func (e *incrEnv) reload() {
	e.t.Helper()
	p, err := project.Load(e.p.Root)
	if err != nil {
		e.t.Fatal(err)
	}
	e.p = p
}

func (e *incrEnv) runs() int {
	b, _ := os.ReadFile(e.count)
	return len(b)
}

func (e *incrEnv) build(target string, rebuild bool) *Result {
	e.t.Helper()
	res, err := Build(context.Background(), e.p, target, Options{Settings: e.set, Incremental: true, Rebuild: rebuild, Profile: project.ProfileRelease})
	if err != nil {
		e.t.Fatal(err)
	}
	if !res.OK {
		e.t.Fatalf("build %s failed: %+v", target, res.Diagnostics)
	}
	return res
}

// expect builds the main target and checks whether it was skipped and, by the
// number of packer runs, whether anything ran.
func (e *incrEnv) expect(what string, wantSkip bool) *Result {
	e.t.Helper()
	before := e.runs()
	res := e.build("main", false)
	ran := e.runs() - before
	if res.Skipped != wantSkip || (ran == 0) != wantSkip {
		e.t.Fatalf("%s: skipped=%v (want %v), packer runs=%d", what, res.Skipped, wantSkip, ran)
	}
	return res
}

func TestIncrementalSkipsAnUnchangedTarget(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	first := e.expect("first build", false)
	if first.PackTool != "exomizer" || first.PackedTo == 0 {
		t.Fatalf("first: %+v", first)
	}
	second := e.expect("second build", true)
	if second.Output != first.Output || second.Size != first.Size || second.LoadAddress != first.LoadAddress ||
		second.Tool != first.Tool || second.PackedFrom != first.PackedFrom || second.PackedTo != first.PackedTo {
		t.Fatalf("a skipped result differs:\nfirst  %+v\nsecond %+v", first, second)
	}
	if second.Debug == nil {
		t.Error("a skipped build must still give the debug information")
	}
	e.expect("third build", true)
}

func TestIncrementalRebuildsOnEveryKindOfInputChange(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	e.expect("first", false)
	e.expect("again", true)

	steps := []struct {
		what string
		do   func()
	}{
		{"entry source", func() { e.write("src/main.asm", incrMain+"  nop\n") }},
		{"include", func() { e.write("inc/part.asm", "  sta $d021\n  !source \"deep.asm\"\n") }},
		{"nested include", func() { e.write("inc/deep.asm", "  nop\n  rts\n") }},
		{"binary asset", func() { e.write("data/blob.bin", "ABCDE") }},
		{"packer option", func() {
			e.write("pagezero.toml", strings.Replace(incrToml, `pack = "exomizer"`, "pack = \"exomizer\"\npack_start = 2061", 1))
			e.reload()
		}},
		{"packer options list", func() {
			e.write("pagezero.toml", strings.Replace(incrToml, `pack = "exomizer"`, "pack = \"exomizer\"\npack_start = 2061\npack_options = [\"-q\"]", 1))
			e.reload()
		}},
		{"target setting (assembler)", func() {
			e.write("pagezero.toml", strings.Replace(strings.Replace(incrToml, `pack = "exomizer"`, "pack = \"exomizer\"\npack_start = 2061\npack_options = [\"-q\"]", 1),
				`assembler = "zpasm-acme"
sources = ["src/main.asm"]`, `assembler = "zpasm"
sources = ["src/main.asm"]`, 1))
			e.reload()
		}},
	}
	for _, s := range steps {
		s.do()
		e.expect(s.what+" changed", false)
		e.expect(s.what+" then unchanged", true)
	}
}

func TestIncrementalCompileFlagsAndProfile(t *testing.T) {
	e := newIncrEnv(t, incrToml+"\n[profiles.release]\ndefines = { FAST = 1 }\n")
	e.expect("first", false)
	e.expect("again", true)
	e.write("pagezero.toml", incrToml+"\n[profiles.release]\ndefines = { FAST = 2 }\n")
	e.reload()
	e.expect("a define changed", false)
	e.expect("a define, unchanged", true)

	// The debug profile is a different build with its own entry.
	before := e.runs()
	res, err := Build(context.Background(), e.p, "main", Options{Settings: e.set, Incremental: true, Profile: project.ProfileDebug})
	if err != nil || !res.OK || res.Skipped || e.runs() == before {
		t.Fatalf("debug build after a release build: %v %+v", err, res)
	}
	// Building debug did not spoil the release entry.
	e.expect("release after debug", true)
}

func TestIncrementalNothingElseTriggersARebuild(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	e.expect("first", false)
	e.build("other", false)
	for _, s := range []struct {
		what string
		do   func()
	}{
		{"a file nobody names", func() { e.write("notes/todo.txt", "changed") }},
		{"a new file", func() { e.write("notes/new.txt", "new") }},
		{"the other target's source", func() { e.write("src/other.asm", "* = $0801\n  lda #3\n  rts\n") }},
		{"the other target's settings", func() {
			e.write("pagezero.toml", strings.Replace(incrToml, `output = "build/other.prg"`, `output = "build/other2.prg"`, 1))
			e.reload()
		}},
		{"a broken file of another target", func() { e.write("src/other.asm", "this is not assembly {{{") }},
		{"the project name", func() {
			e.write("pagezero.toml", "name = \"renamed\"\n"+strings.Replace(incrToml, `output = "build/other.prg"`, `output = "build/other2.prg"`, 1))
			e.reload()
		}},
		{"a tool nobody uses (settings)", func() { e.set.Tools.Dasm = filepath.Join(t.TempDir(), "dasm-elsewhere") }},
	} {
		s.do()
		e.expect(s.what, true)
	}
	// The other target did rebuild when its own input changed.
	e.write("src/other.asm", "* = $0801\n  lda #9\n  rts\n")
	if res := e.build("other", false); res.Skipped {
		t.Fatal("the other target must rebuild after its source changed")
	}
	e.expect("main after the other one rebuilt", true)
}

func TestIncrementalMissingIncludeAppearing(t *testing.T) {
	files := incrFiles()
	files["src/main.asm"] = "* = $0801\n  lda #1\n  rts\n; !source \"later.asm\"\n"
	e := &incrEnv{t: t, set: packSettings(t), count: filepath.Join(t.TempDir(), "count")}
	t.Setenv("FAKE_PACK_COUNT", e.count)
	e.p = newProject(t, incrToml, files)
	e.expect("first", false)
	e.expect("again", true)
	e.write("src/later.asm", "  nop\n")
	e.expect("a file with a name the source mentions appeared", false)
	e.expect("then unchanged", true)
}

func TestIncrementalOutputAndSideFilesAreChecked(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	res := e.expect("first", false)
	e.expect("again", true)

	// Output deleted.
	if err := os.Remove(res.Output); err != nil {
		t.Fatal(err)
	}
	e.expect("output deleted", false)
	e.expect("then unchanged", true)

	// Output edited by hand.
	if err := os.WriteFile(res.Output, []byte{1, 8, 0x60, 0x60}, 0o644); err != nil {
		t.Fatal(err)
	}
	e.expect("output modified", false)
	e.expect("then unchanged", true)

	// A side file (labels, listing) deleted.
	var side string
	for _, f := range artifactPaths(res.Artifacts) {
		if f != res.Output {
			if _, err := os.Stat(f); err == nil {
				side = f
				break
			}
		}
	}
	if side == "" {
		t.Fatal("the build left no side file to test with")
	}
	if err := os.Remove(side); err != nil {
		t.Fatal(err)
	}
	e.expect("side file deleted", false)
	e.expect("then unchanged", true)
}

func TestIncrementalRebuildForcesAndRefreshes(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	e.expect("first", false)
	before := e.runs()
	res := e.build("main", true)
	if res.Skipped || e.runs() != before+1 {
		t.Fatalf("Rebuild must run the tools: skipped=%v runs %d->%d", res.Skipped, before, e.runs())
	}
	e.expect("after a forced rebuild", true)
}

func TestIncrementalOffByDefault(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	for i := 0; i < 2; i++ {
		res, err := Build(context.Background(), e.p, "main", Options{Settings: e.set})
		if err != nil || !res.OK || res.Skipped {
			t.Fatalf("%v %+v", err, res)
		}
	}
	if e.runs() != 2 {
		t.Fatalf("runs: %d", e.runs())
	}
	if _, err := os.Stat(filepath.Join(e.p.Root, CacheDir)); err == nil {
		t.Fatal("a plain build must not create the cache folder")
	}
}

func TestIncrementalToolChangeRebuilds(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	exe, _ := os.Executable()
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Skip(err)
	}
	copyExe := filepath.Join(t.TempDir(), filepath.Base(exe))
	if err := os.WriteFile(copyExe, data, 0o755); err != nil {
		t.Skip(err)
	}
	e.set.Tools.Exomizer = copyExe
	e.expect("first", false)
	e.expect("again", true)
	// The packer changes (a new modification time; the bytes stay, so it
	// still runs where a changed executable would be refused): a different
	// tool version.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(copyExe, later, later); err != nil {
		t.Skip(err)
	}
	e.expect("packer program changed", false)
	e.expect("then unchanged", true)
}

func TestIncrementalCacheFolderIsSelfIgnoringAndRobust(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	e.expect("first", false)
	dir := filepath.Join(e.p.Root, CacheDir)
	ig, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil || strings.TrimSpace(string(ig)) != "*" {
		t.Fatalf(".gitignore: %q %v", ig, err)
	}
	cache := filepath.Join(dir, cacheFile)
	for name, body := range map[string]string{
		"garbage":       "{{{ not json",
		"empty":         "",
		"wrong version": `{"Version":99,"Entries":{}}`,
		"null entries":  `{"Version":1,"Entries":null}`,
	} {
		if err := os.WriteFile(cache, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		e.expect(name+" cache", false)
		e.expect(name+" cache, then", true)
	}
	// A forged entry for another key is not used.
	if err := os.WriteFile(cache, []byte(`{"Version":1,"Entries":{"main|release":{"Key":"x","OutputHash":"y"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	e.expect("forged entry", false)
	// ClearCache forgets everything.
	e.expect("before clearing", true)
	if err := ClearCache(e.p); err != nil {
		t.Fatal(err)
	}
	e.expect("after clearing", false)
}

func TestIncrementalNeverUsesALinkedCacheFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	e := newIncrEnv(t, incrToml)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(e.p.Root, CacheDir)); err != nil {
		t.Skip(err)
	}
	e.expect("first", false)
	e.expect("second", false) // never cached through the link
	if ents, _ := os.ReadDir(outside); len(ents) != 0 {
		t.Fatalf("something was written through the link: %v", ents)
	}
}

func TestIncrementalFailedBuildIsNotCached(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	e.write("src/main.asm", "* = $0801\n  lda #1\n  bogus_opcode\n")
	for i := 0; i < 2; i++ {
		res, err := Build(context.Background(), e.p, "main", Options{Settings: e.set, Incremental: true})
		if err != nil || res.OK || res.Skipped {
			t.Fatalf("%v %+v", err, res)
		}
	}
	e.write("src/main.asm", incrMain)
	e.expect("fixed", false)
	e.expect("fixed again", true)
}

func TestIncrementalDiskRebuildsOnlyWhatChanged(t *testing.T) {
	toml := incrToml + `
[[targets]]
name = "disk"
output = "build/game.d64"
programs = [{ target = "main", name = "game" }, { target = "other", name = "extra" }]
`
	e := newIncrEnv(t, toml)
	diskBuild := func() *Result {
		res, err := Build(context.Background(), e.p, "disk", Options{Settings: e.set, Incremental: true, Profile: project.ProfileRelease})
		if err != nil || !res.OK {
			t.Fatalf("disk: %v %+v", err, res)
		}
		return res
	}
	diskBuild()
	runs := e.runs()
	first, _ := os.ReadFile(filepath.Join(e.p.Root, "build", "game.d64"))
	diskBuild()
	if e.runs() != runs {
		t.Fatal("the program of an unchanged disk was built again")
	}
	if again, _ := os.ReadFile(filepath.Join(e.p.Root, "build", "game.d64")); string(again) != string(first) {
		t.Fatal("the disk image changed without a change in its programs")
	}
	// A change in one program rebuilds that program and the image, not the
	// other program (the packed one does not run its packer again).
	e.write("src/other.asm", "* = $0801\n  lda #7\n  nop\n  rts\n")
	diskBuild()
	if e.runs() != runs {
		t.Fatalf("the unchanged packed program was built again, runs %d -> %d", runs, e.runs())
	}
	if now, _ := os.ReadFile(filepath.Join(e.p.Root, "build", "game.d64")); string(now) == string(first) {
		t.Fatal("the disk image does not contain the rebuilt program")
	}
	// A change that reaches the packed program through an include builds it.
	e.write("inc/deep.asm", "  nop\n  nop\n  rts\n")
	diskBuild()
	if e.runs() != runs+1 {
		t.Fatalf("expected the packed program to build once, runs %d -> %d", runs, e.runs())
	}
}
