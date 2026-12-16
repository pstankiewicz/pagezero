package toolchain

import (
	"strings"
	"testing"
)

func TestSpindleScriptGolden(t *testing.T) {
	got, err := SpindleScript([]SpindlePart{
		{Path: "build/intro.prg"},
		{Path: "data/music.sid", Load: 0x1000, Offset: 0x7e, WithPrevious: true},
		{Path: "build/part2.prg"},
		{Path: "data/pic.kla", Load: 0x6000, Offset: 2, Length: 0x1f40},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "# Written by PageZero for Spindle (spin). Edit pagezero.toml, not this file.\n" +
		"\"build/intro.prg\"\n" +
		"\"data/music.sid\" 1000 7e\n" +
		"\n\"build/part2.prg\"\n" +
		"\n\"data/pic.kla\" 6000 2 1f40\n"
	if got != want {
		t.Errorf("script:\n%q\nwant\n%q", got, want)
	}
}

func TestSpindleScriptRefuses(t *testing.T) {
	long := strings.Repeat("a", 300)
	for name, parts := range map[string][]SpindlePart{
		"empty":  nil,
		"quote":  {{Path: `a"b.prg`}},
		"newl":   {{Path: "a\nb.prg"}},
		"long":   {{Path: long}},
		"load":   {{Path: "a.prg", Load: 0x10000}},
		"length": {{Path: "a.prg", Length: -1}},
	} {
		if _, err := SpindleScript(parts); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSpindleArgs(t *testing.T) {
	got := strings.Join(SpindleArgs(SpindleOptions{Script: "s", Output: "/o/d.d64", Tracks40: true, Squeeze: true,
		Entry: 0x810, Resident: 0xc, Buffer: 0xd, ZeroPage: 2, Title: "MY DEMO", DiskID: "01"}), "|")
	want := "-v|-o|/o/d.d64|-F|-q|-e|810|-r|c|-b|d|-z|2|-t|MY DEMO|-i|01|s"
	if got != want {
		t.Errorf("args %q want %q", got, want)
	}
	if got := strings.Join(SpindleArgs(SpindleOptions{Script: "s", Output: "o"}), "|"); got != "-v|-o|o|s" {
		t.Errorf("default args %q", got)
	}
}

func TestSpindleDiagnostics(t *testing.T) {
	out := "0800-0895 \"demo.prg\": 150 bytes\r\nspin: fopen: build/a.prg: No such file or directory\n" +
		"C:\\x\\spin.exe: Empty script!\nother: not ours\nspin: " + strings.Repeat("x", 500) + "\n"
	ds := SpindleDiagnostics(out, map[string]bool{"build/a.prg": true})
	if len(ds) != 3 {
		t.Fatalf("%d diagnostics: %+v", len(ds), ds)
	}
	if ds[0].File != "build/a.prg" || ds[0].Severity != Error || ds[0].Tool != "spindle" {
		t.Errorf("first %+v", ds[0])
	}
	if ds[1].Message != "Empty script!" || ds[1].File != "" {
		t.Errorf("second %+v", ds[1])
	}
	if len(ds[2].Message) != 300 {
		t.Errorf("not capped: %d", len(ds[2].Message))
	}
	many := strings.Repeat("spin: x\n", 100)
	if n := len(SpindleDiagnostics(many, nil)); n != 20 {
		t.Errorf("%d not capped", n)
	}
}
