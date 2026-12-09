package prgimport

import (
	"fmt"
	"strings"

	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
	"pagezero/internal/templates"
)

// guessMachine picks the machine a program was made for from where it loads
// and which chips its code talks to. BASIC 3.5 and 7.0 programs load where
// only their machines put BASIC; the Plus/4 and the VIC-20 share $1001, so
// the chips decide there, and the C64 and the X16 share $0801.
func guessMachine(load uint16, isBasic bool, bl basicLines, data []byte, executed []uint16) string {
	switch load {
	case 0x1C01, 0x4001:
		return machine.C128ID
	case 0x1201, 0x0401:
		if isBasic {
			return machine.VIC20ID
		}
	case 0x1001:
		if isBasic {
			return guessEarly(bl, data, load)
		}
	}
	if isBasic && load == 0x0801 {
		an := newAnalysis(int(load), data, 0)
		return machineByChips(an, bl, data, executed)
	}
	return machine.C64.ID
}

// guessEarly decides between the Plus/4 and the VIC-20 for a BASIC program at
// $1001: tokens above $CB exist in BASIC 3.5 only; else the chips decide.
func guessEarly(bl basicLines, data []byte, load uint16) string {
	if bl.HighTokens {
		return machine.Plus4ID
	}
	an := newAnalysis(int(load), data, 0)
	return machineByChips(an, bl, data, nil)
}

// machineByChips walks the code after the BASIC lines and looks at the
// pages it refers to: $FF00 is the TED (Plus/4), $9000 and $9100 the VIC and
// the VIAs (VIC-20), $9F00 the VERA (X16), $D000 the VIC-II and SID (C64).
func machineByChips(an *analysis, bl basicLines, data []byte, executed []uint16) string {
	var starts []int
	for _, t := range bl.Sys {
		if off, ok := an.inRange(t); ok && off >= bl.End {
			starts = append(starts, off)
		}
	}
	for _, a := range executed {
		if off, ok := an.inRange(int(a)); ok {
			starts = append(starts, off)
		}
	}
	an.discover(starts, lLoc)
	r := an.refs
	ted, vic, vera, c64 := r[0xFF00], r[0x9000]+r[0x9100], r[0x9F00], r[0xD000]+r[0xD400]+r[0xD800]+r[0xDC00]
	switch {
	case an.load == 0x1001 && ted > 0 && ted >= vic:
		return machine.Plus4ID
	case an.load == 0x1001 && vic > 0:
		return machine.VIC20ID
	case an.load == 0x1001:
		return machine.Plus4ID
	case vera > 0 && c64 == 0:
		return machine.X16ID
	}
	return machine.C64.ID
}

// vic20Expansion is the RAM expansion whose BASIC starts at load; the
// smallest one when several do.
func vic20Expansion(load uint16) string {
	for _, e := range machine.Expansions(machine.VIC20ID) {
		if m, ok := machine.VIC20For(e); ok && m.BasicStart == load {
			return e
		}
	}
	return "none"
}

// projectFiles are the files every project has besides its source:
// pagezero.toml, .gitignore and README.md.
func projectFiles(p *Project, o Options) []File {
	var b strings.Builder
	fmt.Fprintf(&b, "name = %q\nmachine = %q\n", p.Name, p.Machine)
	if p.Machine == machine.VIC20ID {
		fmt.Fprintf(&b, "expansion = %q\n", p.Expansion)
	}
	b.WriteString("\n[[targets]]\nname = \"main\"\n")
	switch p.Kind {
	case KindBasic:
		fmt.Fprintf(&b, "language = \"basic\"\nsources = [%q]\n", MainBasic)
		if p.Dialect != "" {
			fmt.Fprintf(&b, "dialect = %q\n", p.Dialect)
		}
		if def := defaultBasicStart(p.Machine, p.Expansion); def != int(p.Load) {
			fmt.Fprintf(&b, "basic_start = %d\n", p.Load)
		}
	default:
		fmt.Fprintf(&b, "language = \"asm\"\nassembler = %q\nsources = [%q]\n", p.Assembler, MainAsm)
	}
	return []File{
		{Path: "pagezero.toml", Data: []byte(b.String())},
		{Path: ".gitignore", Data: []byte(templates.GitIgnore)},
		{Path: ReadmeFile, Data: []byte(readme(p, o))},
	}
}

// defaultBasicStart is where a BASIC program of the machine loads when the
// project does not say.
func defaultBasicStart(id, expansion string) int {
	if id == machine.VIC20ID {
		if m, ok := machine.VIC20For(expansion); ok {
			return int(m.BasicStart)
		}
	}
	if m, ok := machine.Target(id); ok {
		return int(m.BasicStart)
	}
	return 0x0801
}

// convertBasic turns a program of BASIC lines only into a .bas project.
func convertBasic(p *Project, o Options, prg []byte, bl basicLines) (*Project, error) {
	mach := o.Machine
	if mach == "" {
		switch p.Load {
		case 0x1C01, 0x4001:
			mach = machine.C128ID
		case 0x1201, 0x0401:
			mach = machine.VIC20ID
		case 0x1001:
			mach = machine.VIC20ID
			if bl.HighTokens {
				mach = machine.Plus4ID
			}
		default:
			mach = machine.C64.ID
		}
	}
	p.Machine, p.Kind, p.Main = mach, KindBasic, MainBasic
	if mach == machine.VIC20ID {
		p.Expansion = vic20Expansion(p.Load)
	}
	prof, _ := machine.Target(mach)

	ids := []string{prof.BasicDialect}
	for _, id := range []string{"v2", "simons", "tsb", "tsbneo"} {
		if id != prof.BasicDialect {
			ids = append(ids, id)
		}
	}
	type pick struct {
		d     *basic.Dialect
		text  []byte
		exact bool
		clean bool
	}
	var best *pick
	for _, id := range ids {
		d, ok := basic.DialectByID(id)
		if !ok {
			continue
		}
		text, err := basic.DetokenizeDialect(prg, d)
		if err != nil {
			continue
		}
		back, _, _ := basic.Tokenize(text, basic.Options{LoadAddress: p.Load, Dialect: d})
		c := pick{d: d, text: text, exact: string(back) == string(prg), clean: !strings.Contains(string(text), "($")}
		switch {
		case best == nil:
			best = &c
		case c.exact && c.clean && !(best.exact && best.clean):
			best = &c
		}
		if best.exact && best.clean {
			break
		}
	}
	if best == nil {
		return nil, fmt.Errorf("the BASIC lines of the program cannot be read")
	}
	p.Exact = best.exact
	switch best.d.ID {
	case "simons", "tsb", "tsbneo":
		p.Dialect = best.d.ID
	}
	if !best.exact {
		p.Warnings = append(p.Warnings, Warning{ID: "basic_not_exact", N: 1})
	}
	p.Stats.BasicLines = bl.Lines
	p.Files = append(p.Files, File{Path: MainBasic, Data: best.text})
	p.Files = append(p.Files, projectFiles(p, o)...)
	return p, nil
}
