package project

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeToml(t *testing.T, text string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func readToml(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, FileName))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const edTargets = "[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\n"

func TestSetMachineReplacesKeepingComments(t *testing.T) {
	src := "# my game\nname = \"g\"\nmachine = \"vic20\"   # the machine\nexpansion = 'none' # RAM\n\n# the target\n" + edTargets
	root := writeToml(t, src)
	// The expansion is replaced in place; the machine line is rewritten as it was.
	if err := SetMachine(root, "vic20", "8k"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(src, `"vic20"   # the machine`, `"vic20"   # the machine`, 1), `'none' # RAM`, `"8k" # RAM`, 1)
	if got := readToml(t, root); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	p, err := Load(root)
	if err != nil || p.Machine != "vic20" || p.Expansion != "8k" {
		t.Fatalf("%v %+v", err, p)
	}
	// vic20 -> c128: the expansion line goes, its comment stays.
	if err := SetMachine(root, "c128", ""); err != nil {
		t.Fatal(err)
	}
	got := readToml(t, root)
	if strings.Contains(got, "expansion") || !strings.Contains(got, "# RAM\n") || !strings.Contains(got, `machine = "c128"   # the machine`) {
		t.Fatalf("%s", got)
	}
}

func TestSetMachineCRLFAndInsert(t *testing.T) {
	src := "# header\r\nname = \"g\"\r\n\r\n# target\r\n[[targets]]\r\nname = \"main\"\r\nsources = [\"a.bas\"]\r\n"
	root := writeToml(t, src)
	if err := SetMachine(root, "vic20", "16k"); err != nil {
		t.Fatal(err)
	}
	want := "# header\r\nname = \"g\"\r\nmachine = \"vic20\"\r\nexpansion = \"16k\"\r\n\r\n# target\r\n[[targets]]\r\nname = \"main\"\r\nsources = [\"a.bas\"]\r\n"
	if got := readToml(t, root); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	// Back to C64: the keys stay explicit for machine, expansion goes.
	if err := SetMachine(root, "c64", ""); err != nil {
		t.Fatal(err)
	}
	want = strings.Replace(strings.Replace(want, "vic20", "c64", 1), "expansion = \"16k\"\r\n", "", 1)
	if got := readToml(t, root); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	// An unchanged request writes nothing.
	fi1, _ := os.Stat(filepath.Join(root, FileName))
	if err := SetMachine(root, "c64", ""); err != nil {
		t.Fatal(err)
	}
	fi2, _ := os.Stat(filepath.Join(root, FileName))
	if !fi1.ModTime().Equal(fi2.ModTime()) {
		t.Error("rewritten")
	}
}

func TestSetMachineExpansionMapping(t *testing.T) {
	root := writeToml(t, "name = \"g\"\nmachine = \"vic20\"\n"+edTargets)
	// "none" is the default: no key is added.
	if err := SetMachine(root, "vic20", "none"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readToml(t, root), "expansion") {
		t.Fatal("expansion added for none")
	}
	for _, e := range []string{"3k", "8k", "16k", "24k", "32k"} {
		if err := SetMachine(root, "vic20", e); err != nil {
			t.Fatal(err)
		}
		p, err := Load(root)
		if err != nil || p.Expansion != e {
			t.Fatalf("%s: %v %q", e, err, p.Expansion)
		}
	}
	for _, id := range []string{"c64", "plus4", "c128", "x16", "mega65"} {
		if err := SetMachine(root, id, ""); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if p, err := Load(root); err != nil || p.Machine != id || p.Expansion != "" {
			t.Fatalf("%s: %v %+v", id, err, p)
		}
	}
}

func TestSetMachineRefuses(t *testing.T) {
	for name, src := range map[string]string{
		"multi-line": "machine = \"\"\"c64\"\"\"\n" + edTargets,
		"duplicate":  "machine = \"c64\"\nmachine = \"c64\"\n" + edTargets,
		"dotted":     "machine.x = 1\n" + edTargets,
		"not string": "machine = 5\n" + edTargets,
	} {
		root := writeToml(t, src)
		err := SetMachine(root, "plus4", "")
		if err == nil {
			t.Errorf("%s: no error", name)
		}
		if got := readToml(t, root); got != src {
			t.Errorf("%s: file changed: %q", name, got)
		}
	}
	root := writeToml(t, "machine = \"c64\"\n"+edTargets)
	if err := SetMachine(root, "c64", ""); err != nil {
		t.Fatal(err)
	}
	if err := SetMachine(root, "amiga", ""); err == nil {
		t.Error("unknown machine accepted")
	}
	if err := SetMachine(root, "vic20", "99k"); err == nil {
		t.Error("unknown expansion accepted")
	}
	// A project that stops being valid on the other machine is not written.
	src := "[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\n\n[[music]]\nfile = \"a.sid\"\n"
	root = writeToml(t, src)
	if err := SetMachine(root, "plus4", ""); err == nil || errors.Is(err, ErrUnsafeEdit) {
		t.Fatalf("music on plus4: %v", err)
	}
	if got := readToml(t, root); got != src {
		t.Errorf("file changed: %q", got)
	}
}

func TestSetMachineKeepsFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission bits")
	}
	root := writeToml(t, "name = \"g\"\nmachine = \"c64\"\n"+edTargets)
	name := filepath.Join(root, FileName)
	if err := os.Chmod(name, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SetMachine(root, "vic20", ""); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v, want 0640", st.Mode().Perm())
	}
}
