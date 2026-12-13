package project

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetDriveCodeAddsATableAndKeepsTheRest(t *testing.T) {
	src := "# my game\nname = \"g\"\n" + edTargets
	root := writeToml(t, src)
	if err := SetDriveCode(root, `src\drive.asm`, true); err != nil {
		t.Fatal(err)
	}
	got := readToml(t, root)
	if !strings.HasPrefix(got, src) || !strings.HasSuffix(got, "[debug]\ndrive_code = [\"src/drive.asm\"]\n") {
		t.Fatalf("got:\n%s", got)
	}
	p, err := Load(root)
	if err != nil || !p.IsDriveCode("src/drive.asm") {
		t.Fatalf("%v %+v", err, p.Debug)
	}
	// A second file goes to the same line; the comment after it stays.
	got = strings.Replace(got, "]\n", "] # drive\n", -1)
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetDriveCode(root, "src/other.asm", true); err != nil {
		t.Fatal(err)
	}
	if got = readToml(t, root); !strings.Contains(got, `drive_code = ["src/drive.asm", "src/other.asm"] # drive`+"\n") {
		t.Fatalf("got:\n%s", got)
	}
	// Removing both leaves an empty list.
	for _, f := range []string{"src/drive.asm", "src/other.asm"} {
		if err := SetDriveCode(root, f, false); err != nil {
			t.Fatal(err)
		}
	}
	if got = readToml(t, root); !strings.Contains(got, "drive_code = [] # drive\n") {
		t.Fatalf("got:\n%s", got)
	}
	if p, err = Load(root); err != nil || len(p.Debug.DriveCode) != 0 {
		t.Fatalf("%v %+v", err, p.Debug)
	}
}

func TestSetDriveCodeInsertsIntoAnExistingTableWithCRLF(t *testing.T) {
	src := "name = \"g\"\r\n\r\n[debug]\r\n# nothing yet\r\n\r\n[[targets]]\r\nname = \"main\"\r\nsources = [\"a.bas\"]\r\n"
	root := writeToml(t, src)
	if err := SetDriveCode(root, "d.asm", true); err != nil {
		t.Fatal(err)
	}
	want := "name = \"g\"\r\n\r\n[debug]\r\ndrive_code = [\"d.asm\"]\r\n# nothing yet\r\n\r\n[[targets]]\r\nname = \"main\"\r\nsources = [\"a.bas\"]\r\n"
	if got := readToml(t, root); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestSetDriveCodeRefusesWhatItCannotEditSafely(t *testing.T) {
	src := "name = \"g\"\n\n[debug]\ndrive_code = [\n  \"a.asm\",\n]\n" + edTargets
	root := writeToml(t, src)
	if err := SetDriveCode(root, "b.asm", true); !errors.Is(err, ErrUnsafeEdit) {
		t.Fatalf("err %v", err)
	}
	if readToml(t, root) != src {
		t.Fatal("the file changed")
	}
	if err := SetDriveCode(root, "../x.asm", true); err == nil {
		t.Fatal("a path outside the project was accepted")
	}
}
