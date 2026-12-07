package build

import (
	"testing"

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
