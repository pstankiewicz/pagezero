package symidx

import "testing"

func TestScanRascal(t *testing.T) {
	src := `program Game;
@use "tables/luminosities"
@include "helpers.ras"
const
	LIMIT = 10;
var
	x, y : byte;
	name : string = "a";
procedure Draw(c : byte);
var
	local : integer;
begin
	x := 1;
end;
function Calc(a : byte) : byte;
begin
	var_not_a_decl := 1;
end;
begin
	Draw(1);
end.
`
	in := Scan("game.ras", []byte(src))
	check(t, in, []want{
		{"Game", KindBlock, 0},
		{"LIMIT", KindConst, 4},
		{"x", KindVar, 6}, {"y", KindVar, 6}, {"name", KindVar, 7},
		{"Draw", KindFunc, 8}, {"local", KindVar, 10}, {"Calc", KindFunc, 14},
	})
	if len(in.Includes) != 2 || in.Includes[0] != "tables/luminosities" || in.Includes[1] != "helpers.ras" {
		t.Fatalf("includes %v", in.Includes)
	}
	for _, s := range in.Syms {
		if s.Name == "var_not_a_decl" {
			t.Fatalf("a statement was listed: %+v", s)
		}
	}
	if got, ok := ResolveInclude("src/main.ras", "tables/luminosities", func(rel string) (string, bool) {
		return rel, rel == "src/tables/luminosities.tru"
	}); !ok || got != "src/tables/luminosities.tru" {
		t.Fatalf("resolve: %q %v", got, ok)
	}
	if !FoldsCase(LangRascal) || LangOf("U.TRU") != LangRascal {
		t.Fatal("language of .tru")
	}
}
