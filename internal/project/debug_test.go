package project

import (
	"strings"
	"testing"
)

func TestDebugDriveCode(t *testing.T) {
	root := t.TempDir()
	p, err := Parse([]byte(sidTarget+"\n[debug]\ndrive_code = [\"src/drive.asm\", \"src/fastload/drv.s\"]\n"), root)
	if err != nil {
		t.Fatal(err)
	}
	if !p.IsDriveCode("src/drive.asm") || !p.IsDriveCode(`src\fastload\drv.s`) || p.IsDriveCode("src/main.asm") {
		t.Fatalf("%+v", p.Debug)
	}
	if FoldCase() != p.IsDriveCode("SRC/Drive.asm") {
		t.Error("case folding does not follow the file system")
	}
	// No section: no drive code.
	p, err = Parse([]byte(sidTarget), root)
	if err != nil || p.IsDriveCode("src/drive.asm") {
		t.Fatalf("%v", err)
	}
	for _, bad := range []string{`"../x.asm"`, `"/abs.asm"`, `"C:/x.asm"`, `"a\\b.asm"`, `""`} {
		_, err := Parse([]byte(sidTarget+"\n[debug]\ndrive_code = ["+bad+"]\n"), root)
		if err == nil || !strings.Contains(err.Error(), "debug.drive_code[0]") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	// A program cannot be named there.
	if _, err := Parse([]byte(sidTarget+"\n[debug]\nprogram = \"x\"\n"), root); err == nil {
		t.Error("unknown key in [debug] accepted")
	}
	many := strings.Repeat(`"a.asm",`, MaxDriveCode+1)
	if _, err := Parse([]byte(sidTarget+"\n[debug]\ndrive_code = ["+many+"]\n"), root); err == nil {
		t.Error("too many files accepted")
	}
}
