package rascal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func render(ds []Diag) string {
	var parts []string
	for _, d := range ds {
		w := "E"
		if d.Warning {
			w = "W"
		}
		parts = append(parts, fmt.Sprintf("%s%d:%d:%s", w, d.Line, d.Col, d.Key))
	}
	return strings.Join(parts, " ")
}

func TestCheck(t *testing.T) {
	valid := `program Hello;
@use "unit/cart"
var
	i, j : byte = 0;
	/* block
	   comment */
	text : string = "multi
line";
procedure Foo(a : byte);
begin
	if a = 1 then begin
		i := 2;
	end else begin
		i := 3;
	end;
	case i of
		1: j := 1;
		2: begin j := 2; end;
	else j := 0;
	end;
end;

begin
	Foo(1);
	asm("
		lda #1
	");
end.
`
	cases := []struct{ name, src, want string }{
		{"valid", valid, ""},
		{"crlf", strings.ReplaceAll(valid, "\n", "\r\n"), ""},
		{"unterminated string", "program X;\nvar s : string = \"abc;\nbegin\nend.\n", "E2:18:rascal_unterminated_string"},
		{"unterminated comment", "program X;\n/* nope\nbegin end.\n", "E2:1:rascal_unterminated_comment"},
		{"missing end", "program X;\nbegin\n\tif 1 then begin\n\tend;\n", "E2:1:rascal_missing_end"},
		{"extra end", "program X;\nbegin\nend;\nend;\nend.\n", "E4:1:rascal_end_without_begin"},
		{"missing semicolon", "program X;\nprocedure Foo()\nbegin\nend;\nbegin\nend.\n", "E2:16:rascal_missing_semicolon"},
		{"missing semicolon statement", "program X;\nvar i:byte;\nbegin\n\ti := 1\n\tfor i:=0 to 3 do i:=2;\nend.\n", "E4:8:rascal_missing_semicolon"},
		{"unknown directive", "program X;\n@defnie A 1\nbegin\nend.\n", "W2:1:rascal_unknown_directive"},
		{"defined name is fine", "program X;\n@define N 3\nvar a : byte = @N;\nbegin\nend.\n", ""},
		{"conditional skips blocks", "program X;\n@ifdef A\nbegin\n@else\nbegin\n@endif\nend.\n", ""},
		{"asm block and backslash string", "program X;\nvar k : string = \"\\\";\nbegin\n\tasm\n\t\tlda #1 ; it's \" odd\n\tend;\nend.\n", ""},
		{"unit prefix", "program X;\nbegin\n\tUnit::end2 := 1;\nend.\n", ""},
	}
	for _, c := range cases {
		if got := render(Check([]byte(c.src))); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

// TestCorpus runs the check over a folder of TRSE examples (not part of the
// repository): TRSE_CORPUS=/path go test -run Corpus ./internal/lang/rascal
func TestCorpus(t *testing.T) {
	root := os.Getenv("TRSE_CORPUS")
	if root == "" {
		t.Skip("TRSE_CORPUS not set")
	}
	files, bad := 0, 0
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		ext := strings.ToLower(filepath.Ext(p))
		if err != nil || info.IsDir() || ext != ".ras" && ext != ".tru" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		files++
		if ds := Check(data); len(ds) > 0 {
			bad++
			if bad <= 40 {
				t.Logf("%s: %s", p, render(ds))
			}
		}
		return nil
	})
	t.Logf("%d files, %d with findings", files, bad)
}
