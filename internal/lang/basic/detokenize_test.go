package basic

import (
	"bytes"
	"errors"
	"testing"
)

func TestDetokenize(t *testing.T) {
	cases := []struct {
		name string
		prg  []byte
		want string
	}{
		{"empty program", []byte{1, 8, 0, 0}, ""},
		{"no end marker", []byte{1, 8, 7, 8, 10, 0, 0x99, 0}, "   10 print\n"},
		{"line numbers are aligned", buildPRG([][]byte{{0x80}}), "   10 end\n"},
		{"keywords and strings", []byte{1, 8, 12, 8, 10, 0, 0x99, 0x20, 0x22, 0x48, 0x49, 0x22, 0, 0, 0}, "   10 print \"hi\"\n"},
		{"control codes", buildPRG([][]byte{{0x99, '"', 0x93, 0x1c, 0xff, 0xc1, '"'}}), "   10 print\"{clr}{red}~A\"\n"},
		{"unknown byte in quotes", buildPRG([][]byte{{'"', 0xa0, 0x60, '"'}}), "   10 \"{$a0}{$60}\"\n"},
		{"tokens in code only", buildPRG([][]byte{{0x8f, 0xcc, 0xcb}}), "   10 remgo\n"},
		{"token bytes in quotes", buildPRG([][]byte{{'"', 0x99, 0xcb, '"'}}), "   10 \"{lgrn}K\"\n"},
		{"unmapped bytes print nothing", buildPRG([][]byte{{0x80, 0xcc, 0xfe, 0x80}}), "   10 endend\n"},
		{"petcat quirk for $64", buildPRG([][]byte{{0x64, 0x99, 0x80}}), "   10 ($64)printend\n"},
	}
	for _, c := range cases {
		got, err := Detokenize(c.prg)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if string(got) != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestDetokenizeErrors(t *testing.T) {
	cases := []struct {
		name string
		prg  []byte
		want error
		text string
	}{
		{"nothing", nil, ErrTooShort, ""},
		{"load address only", []byte{1, 8}, ErrTooShort, ""},
		{"one byte of a link", []byte{1, 8, 7}, ErrTooShort, ""},
		{"cut in a header", []byte{1, 8, 7, 8, 10}, ErrTruncated, ""},
		{"cut in a line", []byte{1, 8, 7, 8, 10, 0, 0x99, 0x80}, ErrTruncated, "   10 printend\n"},
	}
	for _, c := range cases {
		got, err := Detokenize(c.prg)
		if !errors.Is(err, c.want) || string(got) != c.text {
			t.Errorf("%s: got %q, %v; want %q, %v", c.name, got, err, c.text, c.want)
		}
	}
}

// A link chain that points backwards or into itself must not matter: lines
// are found by their terminators.
func TestDetokenizeCyclicLinks(t *testing.T) {
	prg := []byte{1, 8, 1, 8, 10, 0, 0x80, 0, 1, 8, 20, 0, 0x80, 0, 0, 0}
	got, err := Detokenize(prg)
	if err != nil || string(got) != "   10 end\n   20 end\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestDetokenizeBounded(t *testing.T) {
	// 100000 empty lines: the output is capped, not the process.
	prg := []byte{1, 8}
	for i := 0; i < 100000; i++ {
		prg = append(prg, 1, 8, 0, 0, 0)
	}
	got, err := Detokenize(prg)
	if err == nil || len(got) == 0 {
		t.Errorf("expected a cap error, got %d bytes, %v", len(got), err)
	}
	if n := bytes.Count(got, []byte("\n")); n != maxListedLines {
		t.Errorf("listed %d lines, want %d", n, maxListedLines)
	}
}
