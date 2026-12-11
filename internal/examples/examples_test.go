package examples_test

import (
	"bytes"
	"context"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/examples"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

func TestCatalogue(t *testing.T) {
	if err := examples.Err(); err != nil {
		t.Fatal(err)
	}
	all := examples.All()
	if len(all) < 10 {
		t.Fatalf("%d examples", len(all))
	}
	seen := map[string]bool{}
	for _, e := range all {
		if seen[e.ID] {
			t.Errorf("duplicate id %s", e.ID)
		}
		seen[e.ID] = true
		if e.TitleEN == "" || e.TitlePL == "" || e.DescEN == "" || e.DescPL == "" {
			t.Errorf("%s: missing a title or description", e.ID)
		}
		if e.Machine == "" || e.Language == "" || len(e.Topics) == 0 || e.Main == "" {
			t.Errorf("%s: incomplete entry", e.ID)
		}
		fl, err := examples.Files(e.ID)
		if err != nil {
			t.Errorf("%s: %v", e.ID, err)
			continue
		}
		have := map[string]bool{}
		for _, f := range fl {
			have[f.Path] = true
		}
		for _, need := range []string{"README.md", "pagezero.toml", e.Main} {
			if !have[need] {
				t.Errorf("%s: no %s", e.ID, need)
			}
		}
	}
}

func extract(t *testing.T, id string) *project.Project {
	t.Helper()
	dir := filepath.Join(t.TempDir(), id)
	if err := examples.Extract(id, dir); err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	if p.Machine != "" && p.Machine != "c64" && false {
		t.Logf("machine %s", p.Machine)
	}
	return p
}

// Every example whose tools are built in builds without a program; the C
// ones need cc65 on PATH.
func TestEveryExampleBuilds(t *testing.T) {
	for _, e := range examples.All() {
		t.Run(e.ID, func(t *testing.T) {
			if e.Needs != "" && e.Language != "c" {
				t.Skipf("needs %s", e.Needs)
			}
			s := settings.Default()
			if e.Language == "c" {
				for _, n := range []string{"cc65", "ca65", "ld65"} {
					if _, err := exec.LookPath(n); err != nil {
						t.Skipf("%s is not on PATH", n)
					}
				}
				s.Tools.CC65, _ = settings.Resolve("", "cc65")
				s.Tools.Ca65, _ = settings.Resolve("", "ca65")
				s.Tools.Ld65, _ = settings.Resolve("", "ld65")
			}
			p := extract(t, e.ID)
			res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
				Settings: s, Compilers: builtin.Compilers(), Trusted: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if !res.OK {
				t.Fatalf("build failed: %+v\n%s", res.Diagnostics, res.ToolOutput)
			}
			if st, err := os.Stat(res.Output); err != nil || st.Size() < 20 {
				t.Fatalf("output %q: %v", res.Output, err)
			}
		})
	}
}

func TestExtractIsSafe(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "x"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := examples.Extract("raster-bar", d); err != examples.ErrNotEmpty {
		t.Errorf("non empty folder: %v", err)
	}
	if err := examples.Extract("no-such", filepath.Join(d, "n")); err == nil {
		t.Error("unknown example extracted")
	}
	fl, _ := examples.Files("raster-bar")
	for _, f := range fl {
		if err := project.CheckRelPath(f.Path); err != nil || strings.Contains(f.Path, "..") {
			t.Errorf("unsafe path %q", f.Path)
		}
	}
}

func defaultSettings() settings.Settings { return settings.Default() }

// The examples are embedded deflated; the binary has a size budget, so the
// total is capped (about 38 KB at the time of writing).
func TestEmbeddedSizeStaysSmall(t *testing.T) {
	ents, err := os.ReadDir("data")
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".z") {
			st, err := e.Info()
			if err != nil {
				t.Fatal(err)
			}
			total += int(st.Size())
		}
	}
	t.Logf("embedded examples: %d bytes", total)
	if total > 150<<10 {
		t.Errorf("embedded examples take %d bytes", total)
	}
}

// Every screenshot in data/shots belongs to an example and is a small valid
// palettized PNG of a plausible emulator screen; the examples without one are
// the ones the window shows a placeholder for.
func TestShots(t *testing.T) {
	have, total := 0, 0
	for _, e := range examples.All() {
		b, ok := examples.Shot(e.ID)
		if !ok {
			continue
		}
		have++
		total += len(b)
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Errorf("%s: %v", e.ID, err)
			continue
		}
		if cfg.Width < 160 || cfg.Width > 1024 || cfg.Height < 100 || cfg.Height > 1024 {
			t.Errorf("%s: picture %dx%d", e.ID, cfg.Width, cfg.Height)
		}
		if _, ok := cfg.ColorModel.(color.Palette); !ok {
			t.Errorf("%s: not a palettized PNG", e.ID)
		}
		if len(b) > 8<<10 {
			t.Errorf("%s: %d bytes, over 8 KiB", e.ID, len(b))
		}
		if _, err := png.Decode(bytes.NewReader(b)); err != nil {
			t.Errorf("%s: %v", e.ID, err)
		}
	}
	if have < 15 {
		t.Errorf("only %d examples have a screenshot", have)
	}
	t.Logf("%d screenshots, %d bytes embedded", have, total)
	for _, id := range []string{"", "../x", "a/b", `a\b`, "no-such-example"} {
		if _, ok := examples.Shot(id); ok {
			t.Errorf("Shot(%q) found something", id)
		}
	}
	// Nothing in the folder without an example (a stale file).
	ents, err := os.ReadDir(filepath.Join("data", "shots"))
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range ents {
		id := strings.TrimSuffix(en.Name(), ".png")
		if _, ok := examples.Get(id); !ok {
			t.Errorf("shots/%s belongs to no example", en.Name())
		}
	}
}
