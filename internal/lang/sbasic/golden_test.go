package sbasic

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// dirFS reads include files below a directory.
type dirFS string

func (d dirFS) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(filepath.Join(string(d), filepath.FromSlash(path)))
}

// mapText renders the source map and the names of a result.
func mapText(r Result, ds []Diagnostic) string {
	var sb strings.Builder
	for _, l := range r.Lines {
		sb.WriteString(itoa(l.Number))
		sb.WriteString(" <-")
		for _, p := range l.Parts {
			sb.WriteString(" " + p.File + ":" + itoa(p.Line) + "[" + itoa(p.Start) + "," + itoa(p.End) + ")")
		}
		sb.WriteByte('\n')
	}
	var names []string
	for k, v := range r.Names {
		names = append(names, k+" = "+v)
	}
	sort.Strings(names)
	for _, n := range names {
		sb.WriteString("name " + n + "\n")
	}
	var labels []string
	for k, v := range r.Labels {
		labels = append(labels, k+" = "+itoa(v))
	}
	sort.Strings(labels)
	for _, n := range labels {
		sb.WriteString("label " + n + "\n")
	}
	for _, d := range ds {
		sb.WriteString(d.String() + "\n")
	}
	return sb.String()
}

func TestGolden(t *testing.T) {
	inputs, err := filepath.Glob("testdata/*.sbas")
	if err != nil || len(inputs) == 0 {
		t.Fatal("no golden inputs", err)
	}
	for _, in := range inputs {
		name := strings.TrimSuffix(filepath.Base(in), ".sbas")
		if strings.HasPrefix(name, "inc_") {
			continue // include targets
		}
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(in)
			if err != nil {
				t.Fatal(err)
			}
			res, ds := Compile(src, Options{Path: "testdata/" + name + ".sbas", FS: dirFS(".")})
			check := func(ext, got string) {
				path := strings.TrimSuffix(in, ".sbas") + ext
				if *update {
					if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if string(want) != got {
					t.Errorf("%s differs:\n--- got\n%s--- want\n%s", path, got, want)
				}
			}
			check(".bas", res.Text)
			check(".map", mapText(res, ds))
		})
	}
}

// TestPetcat checks the golden programs with the real petcat: it must
// tokenize them, and the DATA addresses POKEd for restore and asm must
// point at the line that really sits there.
func TestPetcat(t *testing.T) {
	petcat, err := exec.LookPath("petcat")
	if err != nil {
		t.Skip("petcat not installed")
	}
	inputs, _ := filepath.Glob("testdata/*.sbas")
	for _, in := range inputs {
		name := strings.TrimSuffix(filepath.Base(in), ".sbas")
		if strings.HasPrefix(name, "inc_") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			src, _ := os.ReadFile(in)
			res, ds := Compile(src, Options{Path: "testdata/" + name + ".sbas", FS: dirFS(".")})
			if HasErrors(ds) {
				t.Skip("golden file with errors")
			}
			dir := t.TempDir()
			bas := filepath.Join(dir, "p.bas")
			prg := filepath.Join(dir, "p.prg")
			if err := os.WriteFile(bas, []byte(res.Text), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(petcat, "-w2", "-l", "0801", "-o", prg, "--", bas).CombinedOutput(); err != nil {
				t.Fatalf("petcat: %v\n%s", err, out)
			}
			data, err := os.ReadFile(prg)
			if err != nil {
				t.Fatal(err)
			}
			// walk the BASIC line chain: address of each line number
			addr := map[int]int{}
			pos := 2
			for pos+4 <= len(data) {
				link := int(data[pos]) | int(data[pos+1])<<8
				if link == 0 {
					break
				}
				addr[int(data[pos+2])|int(data[pos+3])<<8] = 0x0801 + pos - 2
				if link-0x0801+2 <= pos {
					t.Fatal("bad link chain")
				}
				pos = link - 0x0801 + 2
			}
			if len(addr) != len(res.Lines) {
				t.Fatalf("petcat made %d lines, compiler %d", len(addr), len(res.Lines))
			}
			checked := 0
			// every "poke 65,L:poke 66,H" must name a line start minus one
			for _, l := range res.Lines {
				rest := l.Text
				for {
					i := strings.Index(rest, "poke 65,")
					if i < 0 {
						break
					}
					rest = rest[i+len("poke 65,"):]
					lo, after, _ := strings.Cut(rest, ":")
					if !strings.HasPrefix(after, "poke 66,") {
						continue // the restore of a saved pointer uses variables
					}
					hi := after[len("poke 66,"):]
					hi = strings.TrimRight(strings.SplitN(strings.SplitN(hi, ":", 2)[0], ",", 2)[0], " ")
					lov, e1 := strconv.Atoi(lo)
					hiv, e2 := strconv.Atoi(hi)
					if e1 != nil || e2 != nil {
						continue
					}
					checked++
					target := lov | hiv<<8 + 1
					found := false
					for _, a := range addr {
						found = found || a == target
					}
					if !found {
						t.Errorf("line %d: poke 65/66 point at %d-1, no line starts there", l.Number, target)
					}
				}
			}
			if name == "data" && checked != 3 {
				t.Errorf("checked %d address pairs, want 3", checked)
			}
		})
	}
}
