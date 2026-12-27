package build

import (
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/lang/mcassist"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

func machineKeys(diags []toolchain.Diagnostic) map[string][]string {
	m := map[string][]string{}
	for _, d := range diags {
		m[d.Key] = append(m[d.Key], d.File)
	}
	return m
}

// The assistant sees every file of an assembler target: names defined in
// another file are known, a CPU directive in one file counts for all, and a
// name defined nowhere is reported in the file that uses it.
func TestMachineDiagnosticsAcrossTheTarget(t *testing.T) {
	const toml = "[[targets]]\nassembler = \"acme\"\nsources = [\"src/main.asm\"]\n"
	cases := []struct {
		name    string
		main    string
		lib     string
		illegal int
		undef   []string // files with an undefined name
	}{
		{"cpu in the entry covers the include", "!cpu 6510\n* = $0801\n jsr lib\n rts\n!source \"lib.asm\"\n", "lib lax $10\n rts\n", 0, nil},
		{"no cpu directive anywhere", "* = $0801\n jsr lib\n rts\n!source \"lib.asm\"\n", "lib lax $10\n rts\n", 1, nil},
		{"name of the entry used by the include", "* = $0801\nentry jsr lib\n rts\n!source \"lib.asm\"\n", "lib jsr entry\n rts\n", 0, nil},
		{"name defined nowhere", "* = $0801\n jsr lib\n rts\n!source \"lib.asm\"\n", "lib jsr missing\n rts\n", 0, []string{"src/lib.asm"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := newProject(t, toml, map[string]string{"src/main.asm": c.main, "src/lib.asm": c.lib})
			diags := machineDiagnostics(p, &p.Targets[0], project.LangASM, nil)
			m := machineKeys(diags)
			if len(m["mc_illegal"]) != c.illegal {
				t.Errorf("illegal opcode findings %v, want %d (%+v)", m["mc_illegal"], c.illegal, diags)
			}
			if len(m["mc_undef_label"]) != len(c.undef) || len(c.undef) == 1 && m["mc_undef_label"][0] != c.undef[0] {
				t.Errorf("undefined findings %v, want %v (%+v)", m["mc_undef_label"], c.undef, diags)
			}
			for _, d := range diags {
				if d.Tool != "assist" || d.Line < 1 || d.Severity == toolchain.Error {
					t.Errorf("diagnostic %+v", d)
				}
			}
		})
	}
}

// An include that cannot be found makes the undefined-name check give up and
// the CPU directive count as possibly set.
func TestMachineDiagnosticsWithAMissingInclude(t *testing.T) {
	p := newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n", map[string]string{
		"main.asm": "* = $0801\n jsr lib\n lax $10\n rts\n!source \"gone.asm\"\n",
	})
	if m := machineKeys(machineDiagnostics(p, &p.Targets[0], project.LangASM, nil)); len(m["mc_undef_label"]) != 0 || len(m["mc_illegal"]) != 0 {
		t.Errorf("findings %v", m)
	}
}

// An include is looked up as the assembler does it when the build runs it in
// the folder of the entry source. Verified with the real tools: ACME and DASM
// find a nested include only relative to that folder, KickAssembler, 64tass
// and ca65 also relative to the including file.
func TestMachineScopeIncludeFolders(t *testing.T) {
	files := map[string]string{
		"src/main.asm":  "* = $0801\n jsr lib\n rts\n!source \"inc/a.asm\"\n",
		"src/inc/a.asm": "lib jsr deep\n rts\n!source \"b.asm\"\n",
		"src/inc/b.asm": "deep rts\n",
	}
	for _, c := range []struct {
		assembler string
		found     int // files the scope reaches
		whole     bool
	}{
		{"acme", 2, false}, // b.asm is not in src/: ACME fails on it too
		{"dasm", 2, false},
		{"kickass", 3, true},
		{"64tass", 3, true},
		{"ca65", 3, true},
		{"auto", 2, false}, // `!source` is ACME syntax
	} {
		t.Run(c.assembler, func(t *testing.T) {
			p := newProject(t, "[[targets]]\nassembler = \""+c.assembler+"\"\nsources = [\"src/main.asm\"]\n", files)
			got, _, _, whole, _ := (&MachineScope{}).scopeFiles(p, &p.Targets[0], DiskFiles{})
			if len(got) != c.found || whole != c.whole {
				t.Errorf("%d files (%v), whole %v; want %d, %v", len(got), got, whole, c.found, c.whole)
			}
		})
	}
}

func TestMachineScopeOptionsForAFileOutsideTheTargets(t *testing.T) {
	p := newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n", map[string]string{
		"main.asm": "* = $0801\n rts\n", "other.asm": " jsr x\n",
	})
	var m MachineScope
	if _, ok := m.AsmOptions(p, p.Root+"/other.asm", nil, DiskFiles{}); ok {
		t.Error("a file of no target got options")
	}
	opt, ok := m.AsmOptions(p, p.Root+"/main.asm", []byte("rts\n"), DiskFiles{})
	if !ok || !opt.Complete || opt.External == nil {
		t.Errorf("entry options %+v %v", opt, ok)
	}
}

// A name defined in one include and used in a later one is known, an include
// cycle ends, and a name defined nowhere is still reported.
func TestMachineDiagnosticsMainDefsUser(t *testing.T) {
	const toml = "[[targets]]\nassembler = \"acme\"\nsources = [\"src/main.asm\"]\n"
	p := newProject(t, toml, map[string]string{
		"src/main.asm":   "* = $0801\n jsr user\n rts\n!source \"defs.asm\"\n!source \"planet.asm\"\n",
		"src/defs.asm":   "p24 = $40\n!source \"main.asm\"\n", // cycle back to the entry
		"src/planet.asm": "user lda p24\n sta p24+1\n jsr nowhere\n rts\n",
	})
	diags := machineDiagnostics(p, &p.Targets[0], project.LangASM, nil)
	var undef []string
	for _, d := range diags {
		if d.Key == "mc_undef_label" {
			undef = append(undef, d.File+" "+d.Arg)
		}
	}
	if len(undef) != 1 || undef[0] != "src/planet.asm nowhere" {
		t.Errorf("undefined findings %v (%+v)", undef, diags)
	}
}

// A target with more files than the scope reads is not judged for names: the
// ones past the limit may define them.
func TestMachineDiagnosticsTooManyFiles(t *testing.T) {
	files := map[string]string{}
	var main strings.Builder
	main.WriteString("* = $0801\n jsr user\n rts\n")
	for i := 0; i <= maxScopeFiles; i++ {
		name := fmt.Sprintf("f%d.asm", i)
		fmt.Fprintf(&main, "!source %q\n", name)
		files["src/"+name] = fmt.Sprintf("n%d = %d\n", i, i)
	}
	files["src/f0.asm"] = "user lda late\n rts\n"
	files["src/f"+fmt.Sprint(maxScopeFiles)+".asm"] = "late = $50\n"
	files["src/main.asm"] = main.String()
	p := newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"src/main.asm\"]\n", files)
	if m := machineKeys(machineDiagnostics(p, &p.Targets[0], project.LangASM, nil)); len(m["mc_undef_label"]) != 0 {
		t.Errorf("undefined findings %v", m["mc_undef_label"])
	}
}

// R76-R5: an include list cut at MaxIncludes makes the scope not whole.
func TestMachineDiagnosticsIncludesCut(t *testing.T) {
	var main strings.Builder
	main.WriteString("* = $0801\n jsr user\n rts\n")
	for i := 0; i < mcassist.MaxIncludes; i++ {
		main.WriteString("!source \"a.asm\"\n")
	}
	main.WriteString("!source \"b.asm\"\n")
	files := map[string]string{"src/main.asm": main.String(), "src/a.asm": "user lda late\n rts\n", "src/b.asm": "late = $50\n"}
	p := newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"src/main.asm\"]\n", files)
	if m := machineKeys(machineDiagnostics(p, &p.Targets[0], project.LangASM, nil)); len(m["mc_undef_label"]) != 0 {
		t.Errorf("undefined findings %v", m["mc_undef_label"])
	}
	found := false
	for _, d := range machineDiagnostics(p, &p.Targets[0], project.LangASM, nil) {
		found = found || d.Key == "mc_scope_cut"
	}
	if !found {
		t.Error("no mc_scope_cut note")
	}
}

// A scope that is not whole says so once, with the reason (R6).
func TestMachineDiagnosticsScopeNote(t *testing.T) {
	notes := func(ds []toolchain.Diagnostic) (n []toolchain.Diagnostic) {
		for _, d := range ds {
			if strings.HasPrefix(d.Key, "mc_scope_") {
				n = append(n, d)
			}
		}
		return n
	}
	p := newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n", map[string]string{
		"main.asm": "* = $0801\n jsr lib\n rts\n!source \"gone.asm\"\n!source \"gone2.asm\"\n",
	})
	n := notes(machineDiagnostics(p, &p.Targets[0], project.LangASM, nil))
	if len(n) != 1 || n[0].Key != "mc_scope_include" || n[0].Arg != "gone.asm" || n[0].Severity != toolchain.Info || n[0].File != "main.asm" {
		t.Errorf("missing include: %+v", n)
	}
	var main strings.Builder
	files := map[string]string{}
	for i := 0; i <= maxScopeFiles; i++ {
		fmt.Fprintf(&main, "!source \"f%d.asm\"\n", i)
		files[fmt.Sprintf("f%d.asm", i)] = "x = 1\n"
	}
	files["main.asm"] = main.String()
	p = newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n", files)
	n = notes(machineDiagnostics(p, &p.Targets[0], project.LangASM, nil))
	if len(n) != 1 || n[0].Key != "mc_scope_limit" {
		t.Errorf("file limit: %+v", n)
	}
	p = newProject(t, "[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n", map[string]string{"main.asm": "* = $0801\n rts\n"})
	if n = notes(machineDiagnostics(p, &p.Targets[0], project.LangASM, nil)); len(n) != 0 {
		t.Errorf("whole scope: %+v", n)
	}
}
