package ui

import (
	"errors"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/extools"
	"pagezero/internal/ide"
	"pagezero/internal/toolchain"
)

// missingTool returns the ID of the tool (package extools) a status says is
// missing or unusable, "" when it says nothing of the kind: VICE not set,
// a BASIC extension image not set, an assembler or a compiler not found,
// Java, prog8c, MOSpeed or exomizer missing.
func missingTool(st ide.Status) string {
	switch st.Kind {
	case ide.KindNoVice, ide.KindNoDialect:
		if t, ok := extools.BySetting(st.SettingsKey); ok {
			return t.ID
		}
		return ""
	case ide.KindError:
		var cp *toolchain.CompilerProblem
		if errors.As(st.Err, &cp) {
			return compilerProblemTool(cp)
		}
		return ""
	case ide.KindBuildFailed:
		for _, d := range st.Diagnostics {
			if d.Key == "bld_pack_no_tool" && d.Arg != "" {
				return d.Arg // the ID of the packer is the ID of the tool
			}
			if id := missingKeyTool[d.Key]; id != "" {
				return id
			}
		}
	}
	return ""
}

// missingKeyTool maps the keys of build problems that mean "a tool is
// missing" to the tool.
var missingKeyTool = map[string]string{
	pzbuild.KeyProg8NoJava:    "java",
	pzbuild.KeyProg8BadJava:   "java",
	pzbuild.KeyProg8NoCompile: "prog8c",
	pzbuild.KeyProg8NoTass:    "tass64",
	pzbuild.KeyTrseNoProgram:  "trse",
	pzbuild.KeyMoSpeedNoJar:   "mospeed",
	pzbuild.KeyMoSpeedBadJar:  "mospeed",
	pzbuild.KeyMoSpeedNoJava:  "java",
	pzbuild.KeyMoSpeedBadJava: "java",
	"bld_pack_no_exomizer":    "exomizer",
	pzbuild.KeySpindleNoTool:  "spindle",
}

func compilerProblemTool(cp *toolchain.CompilerProblem) string {
	switch cp.Part {
	case toolchain.PartJava:
		return "java"
	case toolchain.PartJar:
		return "kickass"
	case toolchain.PartBinutils:
		return "ca65"
	case toolchain.PartHome:
		return "cc65"
	}
	switch cp.Kind {
	case toolchain.ACME:
		return "acme"
	case toolchain.Tass64:
		return "tass64"
	case toolchain.KickAss:
		return "kickass"
	case toolchain.CA65:
		return "ca65"
	case toolchain.DASM:
		return "dasm"
	case toolchain.CC65:
		return "cc65"
	case toolchain.Oscar64:
		return "oscar64"
	case toolchain.LLVMMOS:
		return "llvm_mos"
	}
	return ""
}

// xtNoteStatus remembers which tool the status message just set is about.
func (s *state) xtNoteStatus(st ide.Status) {
	s.xt.missing = missingTool(st)
	s.xt.missText = s.status
	s.xtRunFailed()
}
