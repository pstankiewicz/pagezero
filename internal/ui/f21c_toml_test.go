package ui

import (
	"errors"
	"testing"

	"pagezero/internal/project"
)

const tomlLineSrc = "name = \"demo\"\r\n\r\n[[targets]]\r\nname = \"a\"\r\nsources = [\"x.asm\"]\r\n\r\n[[targets]]\r\nname = \"b\"\r\noutput = \"bad\"\r\n\r\n[targets.cart]\r\ntype = \"x\"\r\n\r\n[machine]\r\nname = \"\"\"\r\nmulti\r\noutput = 1\r\n\"\"\"\r\nfoo.bar = 3\r\n"

func TestTomlFieldLine(t *testing.T) {
	cases := []struct {
		field string
		want  int
	}{
		{"name", 1},
		{"targets[0].sources", 5},
		{"targets[0].sources[0]", 5},
		{"targets[1].output", 9},
		{"targets[1].cart.type", 12},
		{"targets[1].cart", 11},
		{"targets[1].missing", 7}, // the header of the table
		{"targets[2].output", 3},  // no such element: the nearest parent, the first [[targets]]
		{"machine.name", 15},
		{"machine.output", 14}, // inside a multi-line string: not a key, so the header
		{"machine.foo.bar", 19},
		{"nothing", 0},
	}
	for _, c := range cases {
		if got := tomlFieldLine(tomlLineSrc, c.field); got != c.want {
			t.Errorf("%s: line %d, want %d", c.field, got, c.want)
		}
	}
}

func TestTomlErrPosUsesField(t *testing.T) {
	err := &project.ValidationError{Issues: []project.Issue{{Field: "targets[1].output", Message: "x"}}}
	if line, _ := tomlErrPos(err, tomlLineSrc); line != 9 {
		t.Fatalf("line %d", line)
	}
	if line, _ := tomlErrPos(err, ""); line != 1 {
		t.Fatalf("no text: line %d", line)
	}
	if line, _ := tomlErrPos(errors.New("x"), tomlLineSrc); line != 1 {
		t.Fatalf("other error: line %d", line)
	}
}
