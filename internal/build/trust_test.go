package build

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"pagezero/internal/toolchain"
)

// markerTool writes an executable that leaves a file when it runs.
func markerTool(t *testing.T) (path, marker string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script tools")
	}
	dir := t.TempDir()
	marker = filepath.Join(dir, "ran")
	path = filepath.Join(dir, "tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\ntouch '"+marker+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, marker
}

const kickSrc = "BasicUpstart2(start)\nstart: inc $d020\n  jmp start\n"

// Ported from test_kickassembler_needs_a_trusted_folder: KickAssembler runs
// the Java plugins a source names, so it builds only in a trusted folder,
// whether the project names it or the source gives it away.
func TestParityKickAssemblerNeedsATrustedFolder(t *testing.T) {
	for _, c := range []struct {
		name    string
		toml    string
		trusted bool
	}{
		{"named, trusted", "[[targets]]\nassembler = \"kickass\"\nsources = [\"a.asm\"]\n", true},
		{"named, untrusted", "[[targets]]\nassembler = \"kickass\"\nsources = [\"a.asm\"]\n", false},
		{"detected, trusted", "[[targets]]\nsources = [\"a.asm\"]\n", true},
		{"detected, untrusted", "[[targets]]\nsources = [\"a.asm\"]\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			java, marker := markerTool(t)
			jar := filepath.Join(t.TempDir(), "KickAss.jar")
			if err := os.WriteFile(jar, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			p := newProject(t, c.toml, map[string]string{"a.asm": kickSrc})
			_, err := Build(context.Background(), p, "main", Options{
				Trusted:  c.trusted,
				Programs: &toolchain.Programs{Java: java, KickAssJar: jar},
			})
			_, statErr := os.Stat(marker)
			ran := statErr == nil
			if c.trusted {
				if errors.Is(err, ErrNeedsTrust) || !ran {
					t.Fatalf("trusted: err = %v, ran = %v", err, ran)
				}
				return
			}
			if !errors.Is(err, ErrNeedsTrust) || ran {
				t.Fatalf("untrusted: err = %v, ran = %v", err, ran)
			}
		})
	}
}

// Ported from test_acme_builds_in_an_untrusted_folder: the other assemblers
// do not run the project's code, so they are not gated.
func TestParityACMEBuildsInAnUntrustedFolder(t *testing.T) {
	tool, marker := markerTool(t)
	for _, name := range []string{"acme", "64tass"} {
		p := newProject(t, "[[targets]]\nassembler = \""+name+"\"\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": goodSrc})
		pr := toolchain.Programs{Acme: tool, Tass64: tool}
		_, err := Build(context.Background(), p, "main", Options{Programs: &pr})
		if errors.Is(err, ErrNeedsTrust) {
			t.Fatalf("%s: gated: %v", name, err)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("%s did not run", name)
		}
		os.Remove(marker)
	}
	// The built-in assembler too.
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": goodSrc})
	res, err := Build(context.Background(), p, "main", Options{Programs: &toolchain.Programs{}})
	if err != nil || !res.OK {
		t.Fatalf("zpasm: %v", err)
	}
}
