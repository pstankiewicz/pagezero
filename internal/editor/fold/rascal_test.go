package fold

import (
	"reflect"
	"testing"
)

func TestRascalRegions(t *testing.T) {
	text := `program P;
var
	i : byte;
procedure A();
begin
	if i = 1 then begin
		i := 2;
	end else begin
		i := 3;
	end;
	case i of
		1: i := 0;
	end;
end;

procedure Fwd();
procedure B() begin
	i := 1; // end
end;

begin
	A();
end.`
	want := []Region{{3, 12}, {5, 6}, {7, 8}, {10, 11}, {16, 17}, {20, 21}}
	got := Regions(src(text), RulesFor("rascal"))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if !Foldable(src(text), RulesFor("rascal"), 3) || Foldable(src(text), RulesFor("rascal"), 2) {
		t.Error("Foldable")
	}
	if r, ok := RegionAt(src(text), RulesFor("rascal"), 5); !ok || r != (Region{5, 6}) {
		t.Errorf("RegionAt: %v %v", r, ok)
	}
}
