package toolchain

import (
	"path/filepath"
	"testing"
)

// The outputs of the TRSE nightly of December 2026 (macOS arm64), as it
// printed them: the failure comes twice, "Parse time:" follows the message.
const trseRealSyntax = "Compiling 'src/syn.ras' for system: C64\n" +
	"Error during parsing\nFatal error on line: 6 \n" +
	"Did you forget a semicolon? (Token should not be ID in Parser) Parse time: 0.0s . \n" +
	"Error during parsing\nFatal error on line: 6 \n" +
	"Did you forget a semicolon? (Token should not be ID in Parser) Parse time: 0.0s . \n"

const trseRealUnknown = "Compiling 'src/unk.ras' for system: C64\n" +
	"Error during parsing\nFatal error on line: 6 \nCould not find variable 'foo'.\nParse time: 0.0s . \n" +
	"Error during parsing\nFatal error on line: 6 \nCould not find variable 'foo'.\nParse time: 0.0s . \n"

const trseRealUnit = "Compiling 'src/use.ras' for system: C64\n" +
	"Error during parsing\nFatal error on line: 3 \n" +
	"Error during compiling the Turbo Rascal Unit file : 'bu' on line 6\n" +
	"Could not find variable 'Bu_zzz'.\nParse time: 0.0s . \n"

func TestTrseParseReal(t *testing.T) {
	root := t.TempDir()
	m := NewMapper(root, root, true)
	for _, c := range []struct {
		out, main, file, msg string
		line                 int
	}{
		{trseRealSyntax, "src/syn.ras", "src/syn.ras", "Did you forget a semicolon? (Token should not be ID in Parser)", 6},
		{trseRealUnknown, "src/unk.ras", "src/unk.ras", "Could not find variable 'foo'.", 6},
		{trseRealUnit, "src/use.ras", "bu.tru", "Could not find variable 'Bu_zzz'.", 6},
	} {
		ds := TrseParse(c.out, m, c.main)
		if len(ds) != 1 || ds[0].File != c.file || ds[0].Line != c.line || ds[0].Message != c.msg || ds[0].Severity != Error {
			t.Errorf("%q: got %+v", c.msg, ds)
		}
	}
}

func TestPlanTrseSettings(t *testing.T) {
	root := t.TempDir()
	r := TrseRequest{Root: root, Source: filepath.Join(root, "src", "main.ras"), Output: filepath.Join(root, "build", "game.prg"),
		ProjectFile: filepath.Join(root, "build", "game.trse"), Settings: filepath.Join(root, "build", "trse.ini")}
	plan, _, err := PlanTrse(r, TrseTools{Trse: "/opt/trse/trse"})
	if err != nil {
		t.Fatal(err)
	}
	a := plan.Steps[0].Args
	if len(a) != 5 || a[4] != "settings=build/trse.ini" {
		t.Errorf("args %q", a)
	}
	r.Settings = filepath.Join(filepath.Dir(root), "trse.ini")
	if _, _, err := PlanTrse(r, TrseTools{Trse: "/opt/trse/trse"}); err == nil {
		t.Error("accepted settings outside the project")
	}
}
