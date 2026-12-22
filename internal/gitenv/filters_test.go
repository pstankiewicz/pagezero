package gitenv

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestParseFilterNames(t *testing.T) {
	data := "filter.lfs.clean\ngit-lfs clean -- %f\x00filter.lfs.smudge\ngit-lfs smudge\x00" +
		"filter.a.b.process\nx\x00FILTER.Up.clean\ny\x00filter.novalue.clean\x00filter.bare\nz\x00filter..clean\nq\x00core.x\x00"
	got := ParseFilterNames([]byte(data))
	want := []string{"lfs", "a.b", "Up", "novalue"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if len(ParseFilterNames(nil)) != 0 {
		t.Error("nil input")
	}
}

func TestFilterArgs(t *testing.T) {
	args, err := filterArgs([]string{"evil"})
	if err != nil || len(args) != 8 {
		t.Fatalf("%v %v", args, err)
	}
	for _, kv := range []string{"filter.evil.clean=", "filter.evil.smudge=", "filter.evil.process=", "filter.evil.required=false"} {
		if !slices.Contains(args, kv) {
			t.Errorf("%s missing in %q", kv, args)
		}
	}
	for _, bad := range []string{"a=b", "a\nb", "a\x00"} {
		if _, err := filterArgs([]string{bad}); !errors.Is(err, ErrUnsafeFilter) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	var many []string
	for i := range MaxFilters {
		many = append(many, fmt.Sprint("f", i))
	}
	if _, err := filterArgs(many); err != nil {
		t.Errorf("exactly the cap: %v", err)
	}
	if _, err := filterArgs(append(many, "x")); !errors.Is(err, ErrTooManyFilters) || !strings.Contains(err.Error(), "65") {
		t.Errorf("over the cap: %v", err)
	}
}
