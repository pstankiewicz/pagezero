package toolchain

import (
	"runtime"
	"strings"
	"testing"
)

// Output captured from prog8c 12.3.5 (colour codes kept, folder rewritten to
// /proj); the errors come from stderr, the INFO and WARN lines from stdout.
func TestProg8ParseRealOutput(t *testing.T) {
	uri := "file:///proj/src/main.p8"
	if runtime.GOOS == "windows" {
		uri = "file:///C:/proj/src/main.p8"
	}
	const (
		red, green, yellow, reset = "\x1b[91m", "\x1b[92m", "\x1b[93m", "\x1b[0m"
	)
	out := "\nProg8 compiler v12.3.5 by Irmen de Jong (irmen@razorvine.net)\n" +
		"This software is licensed under the GNU GPL 3.0, see https://www.gnu.org/licenses/gpl.html\n\n" +
		"Compiling program main.p8\nCompiler target: c64\n" +
		yellow + "WARN  " + reset + uri + ":6:9: name 'x' shadows the definition at src/main.p8 line 4\n" +
		green + "INFO  " + reset + uri + ":4:5: removing unused variable 'x'\n" +
		red + "ERROR " + reset + uri + ":8:13: cannot assign word to byte, maybe use msb() or lsb()\n" +
		red + "ERROR " + reset + uri + ":11:14: undefined symbol: nowhere\n" +
		red + "There are 2 errors, 1 warnings, and 1 infos.\n" + reset
	want := []string{
		"src/main.p8:6:9: warning: name 'x' shadows the definition at src/main.p8 line 4 [prog8c]",
		"src/main.p8:4:5: info: removing unused variable 'x' [prog8c]",
		"src/main.p8:8:13: error: cannot assign word to byte, maybe use msb() or lsb() [prog8c]",
		"src/main.p8:11:14: error: undefined symbol: nowhere [prog8c]",
	}
	for _, nl := range []string{"\n", "\r\n"} {
		ds := Prog8Parse("prog8c", strings.ReplaceAll(out, "\n", nl), p8Mapper())
		if len(ds) != len(want) {
			t.Fatalf("%d diagnostics: %+v", len(ds), ds)
		}
		for i, d := range ds {
			if d.String() != want[i] {
				t.Errorf("%d: %q, want %q", i, d.String(), want[i])
			}
		}
	}
}
