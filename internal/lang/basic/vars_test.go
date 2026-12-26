package basic

import (
	"strings"
	"testing"
)

func varKeys(src string, d *Dialect) string {
	var parts []string
	for _, o := range ScanVars([]byte(src), d) {
		parts = append(parts, o.Key)
	}
	return strings.Join(parts, " ")
}

func TestScanVars(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"assign", "10 A=1", "A"},
		{"rem", "10 REM A B C\n20 B=1", "B"},
		{"rem after colon", "10 A=1:REM B", "A"},
		{"data", "10 DATA A,B,\"C\":D=1", "D"},
		{"string", "10 PRINT \"A B\";C", "C"},
		{"unspaced for", "10 FORI=1TO10:NEXTI", "I I"},
		{"total holds to", "10 TOTAL=1", "TA"},
		{"line numbers and targets", "10 GOTO 20\n20 IF A THEN 10", "A"},
		{"suffix and array", "10 A=1:A$=\"\":A%=2:A(1)=3", "A A$ A% A("},
		{"array space", "10 DIM B$ (5)", "B$("},
		{"two char identity", "10 SCARE=1:SC=2:SCX=3", "SC SC SC"},
		{"digit in name", "10 A1=1:A2=2", "A1 A2"},
		{"crlf", "10 A=1\r\n20 B=2\r\n", "A B"},
		{"fn", "10 DEF FNA(X)=X*2:Y=FNA(3)", "FN A X X Y FN A"},
		{"directive line skipped", "#dialect v2\n10 Q=1", "Q"},
		{"question mark", "10 ?A", "A"},
	}
	for _, tt := range tests {
		if got := varKeys(tt.src, nil); got != tt.want {
			t.Errorf("%s: got %q want %q", tt.name, got, tt.want)
		}
	}
}

func TestScanVarsRanges(t *testing.T) {
	src := "10 A$=\"x\"\r\n20 FORIX=1TO3\r\n"
	for _, o := range ScanVars([]byte(src), nil) {
		if got := src[o.Start:o.End]; got != o.Name {
			t.Errorf("range %q, name %q", got, o.Name)
		}
	}
	occ := ScanVars([]byte(src), nil)
	if len(occ) != 2 || occ[1].Line != 1 || occ[1].Name != "IX" || occ[0].Suffix != '$' {
		t.Fatalf("%+v", occ)
	}
}

func TestScanVarsDialect(t *testing.T) {
	// HIRES is a Simons' BASIC word, a variable in V2 terms.
	if got := varKeys("10 HIRES 1,2", Simons); got != "" {
		t.Errorf("simons: %q", got)
	}
	for _, d := range append(Dialects(), nil) {
		if !RenameDialect(d) {
			t.Errorf("RenameDialect(%v)", d)
		}
	}
}

func TestScanVarsX16(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"hex literal", "10 A=$FF:B=PEEK($D020)", "A B"},
		{"hex digits first", "10 A=$1F+$2E:B=1", "A B"},
		{"binary literal", "10 A=%1010+B", "A B"},
		{"hex then name", "10 A=$FFG", "A G"},
		{"hex suffix is a name", "10 A$FF=1", "A$ FF"},
		{"x16 keyword", "10 VPOKE 1,2,3:CLS:MOUSE 1:X=MX", "X"},
		{"x16 word glued", "10 MODE=1", "E"},
		{"two chars", "10 SCARE=1:SC=2", "SC SC"},
		{"hex fn", "10 PRINT HEX$(255);BIN$(5)", ""},
	}
	for _, tt := range tests {
		if got := varKeys(tt.src, X16); got != tt.want {
			t.Errorf("%s: got %q want %q", tt.name, got, tt.want)
		}
	}
	// The same text in V2 sees FF as a name.
	if got := varKeys("10 A=$FF", nil); got != "A FF" {
		t.Errorf("v2: %q", got)
	}
}

func TestScanVarsBASIC65(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"hex literal", "10 A=$FF:B=%11", "A B"},
		{"whole name", "10 SCARE=1:SC=2", "SCARE SC"},
		{"suffix", "10 NAME$=\"\":NAME=1:NAME(1)=2", "NAME$ NAME NAME("},
		{"keyword", "10 DOPEN#1,\"X\":A=1", "A"},
		{"glued", "10 FORI=1TO3:NEXTI", "I I"},
	}
	for _, tt := range tests {
		if got := varKeys(tt.src, BASIC65); got != tt.want {
			t.Errorf("%s: got %q want %q", tt.name, got, tt.want)
		}
	}
	for _, o := range ScanVars([]byte("10 A=&H1F:B=@X:C=D"), BASIC65) {
		if want := o.Name == "H1F" || o.Name == "X"; o.Doubt != want {
			t.Errorf("%s doubt %v", o.Name, o.Doubt)
		}
	}
	occ := ScanVars([]byte("10 A=$FFG"), X16)
	if len(occ) != 2 || !occ[1].Doubt || occ[1].Name != "G" {
		t.Errorf("%+v", occ)
	}
}

func TestReservedVarIn(t *testing.T) {
	if !ReservedVarIn(X16, "TI$") || !ReservedVarIn(X16, "ST") || ReservedVarIn(X16, "EL") {
		t.Error("x16")
	}
	if !ReservedVarIn(BASIC65, "EL") || !ReservedVarIn(BASIC65, "DT$") || !ReservedVarIn(BASIC65, "DS") {
		t.Error("basic65")
	}
	if ReservedVarIn(nil, "ER") || ReservedVarIn(nil, "DS$") || ReservedVarIn(V2, "DS") || !ReservedVarIn(nil, "TI") {
		t.Error("v2")
	}
	if !ReservedVarIn(BASIC7, "DS$") || !ReservedVarIn(BASIC35, "DS") || ReservedVarIn(TSB, "DS") {
		t.Error("basic 3.5/7")
	}
}

func TestKeywordIn(t *testing.T) {
	for _, n := range []string{"TOTAL", "SCARE", "ab", "xor", "GOTO"} {
		_, bad := KeywordIn(nil, n)
		if want := n != "ab" && n != "SCARE"; bad != want {
			t.Errorf("%s: %v", n, bad)
		}
	}
}
