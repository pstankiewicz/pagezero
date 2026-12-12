package project

import (
	"fmt"
	"strings"

	"pagezero/internal/machine"
)

// MachineProfile returns the profile of the project's machine with its RAM
// expansion; false when the machine is not one projects build for.
func (p *Project) MachineProfile() (machine.Profile, bool) {
	return machine.TargetFor(p.Machine, p.Expansion)
}

// IsC64 reports whether the project is for the C64 (the machine of a
// project that names none).
func (p *Project) IsC64() bool {
	return p.Machine == "" || p.Machine == machine.C64.ID
}

// checkExpansion checks the RAM expansion against the machine and fills in
// the default ("none") of a machine that has expansions.
func checkExpansion(p *Project, add addFunc) {
	list := machine.Expansions(p.Machine)
	if list == nil {
		if p.Expansion != "" {
			add("expansion", "prj_expansion_machine", fmt.Sprintf("%q", p.Machine), "machine %q has no RAM expansions", p.Machine)
		}
		return
	}
	if p.Expansion == "" {
		p.Expansion = list[0]
		return
	}
	for _, e := range list {
		if p.Expansion == e {
			return
		}
	}
	add("expansion", "prj_expansion", fmt.Sprintf("%q (%s)", p.Expansion, strings.Join(list, ", ")),
		"unknown RAM expansion %q (%s)", p.Expansion, strings.Join(list, ", "))
}

// c64Dialects are the BASIC dialects that need a C64 extension.
var c64Dialects = map[string]bool{"simons": true, "tsb": true, "tsbneo": true}

// checkC64Only reports what only a C64 project can have when the project
// is for another machine: tunes and extra SID chips, C and Prog8 (their
// libraries and link settings are the C64's), cartridges, BASIC extensions,
// MOSpeed, the packer, the ca65 link configuration and tile exports.
func checkC64Only(p *Project, add addFunc) {
	if p.IsC64() {
		return
	}
	if _, ok := p.MachineProfile(); !ok {
		return // the machine is already reported
	}
	name := p.Machine
	only := func(field, what string) {
		add(field, "prj_c64_only", fmt.Sprintf("%q", what), "%s is for C64 projects only, not for machine %q", what, name)
	}
	if len(p.Music) > 0 {
		only("music", "music")
	}
	if len(p.SIDChips) > 0 {
		only("sid_chips", "sid_chips")
	}
	if len(p.Tiles) > 0 {
		only("tiles", "tiles") // CharPad projects of VIC-II characters
	}
	for i := range p.Targets {
		t := &p.Targets[i]
		field := fmt.Sprintf("targets[%d]", i)
		x16 := p.Machine == "x16"
		switch t.Language {
		case LangC:
			// The Commander X16 builds C with cc65's cx16 target; the
			// other compilers are not checked against it.
			if !x16 {
				only(field+".language", string(t.Language))
			} else if t.Compiler != "" && t.Compiler != "auto" && t.Compiler != "cc65" {
				only(field+".compiler", t.Compiler)
			}
		case LangProg8, LangCart, LangForth, LangLogo, LangComal, LangPascal:
			only(field+".language", string(t.Language))
		}
		if c64Dialects[strings.ToLower(t.Dialect)] {
			only(field+".dialect", t.Dialect)
		}
		if t.Compiler == CompilerMoSpeed {
			only(field+".compiler", CompilerMoSpeed)
		}
		if t.Assembler == "ca65" && !x16 {
			only(field+".assembler", "ca65") // the X16 links with cx16-asm.cfg
		}
		if t.Pack != "" {
			only(field+".pack", "pack")
		}
	}
}
