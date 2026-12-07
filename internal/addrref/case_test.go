package addrref

import "testing"

// Names follow the case rules of the language: ACME, 64tass, KickAssembler,
// DASM, C and Prog8 compare them exactly; BASIC and structured BASIC ignore
// case; ca65 ignores it after ".case -".
func TestCaseRules(t *testing.T) {
	// Assemblers: exact.
	check(t, "asm same case", LangAsm, "border = $d020\n  sta bor|der\n", want{addr: 0xD020, strong: true})
	check(t, "asm other case", LangAsm, "border = $d020\n  sta BOR|DER\n", want{addr: -1, why: WhyUndefined, strong: true})
	check(t, "asm label other case", LangAsm, "Loop: nop\n  jmp lo|op\n", want{addr: -1, why: WhyUndefined, strong: true})
	// The built-in names are spelled as the table has them.
	check(t, "builtin exact", LangAsm, "  sta EXT|COL\n", want{addr: 0xD020, via: ViaCodeName, strong: true})
	check(t, "builtin lower", LangAsm, "  sta ext|col\n", want{addr: -1, why: WhyUndefined, strong: true})
	check(t, "builtin mixed", LangAsm, "  sta Ext|col\n", want{addr: -1, why: WhyUndefined, strong: true})
	// ca65 with its case switched off.
	check(t, "ca65 .case -", LangAsm, ".case -\nborder = $d020\n  sta BOR|DER\n", want{addr: 0xD020, strong: true})
	check(t, "ca65 .case - after", LangAsm, "  sta BOR|DER\n.case -\nborder = $d020\n", want{addr: 0xD020, strong: true})
	check(t, "ca65 feature", LangAsm, ".feature ignore_case\n  sta ext|col\n", want{addr: 0xD020, via: ViaCodeName, strong: true})
	check(t, "ca65 .case +", LangAsm, ".case +\nborder = $d020\n  sta BOR|DER\n", want{addr: -1, why: WhyUndefined, strong: true})
	// Prog8: exact.
	check(t, "prog8 exact", LangProg8, "  c64.EXT|COL = 1\n", want{addr: 0xD020, strong: true})
	check(t, "prog8 lower", LangProg8, "  c64.ext|col = 1\n", want{addr: -1, why: WhyUndefined, strong: true})
	check(t, "prog8 const case", LangProg8, "const uword VIC = $d000\n  poke(vi|c+32, 1)\n", want{addr: -1, why: WhyUndefined, strong: true})
	// C: exact, and no built-in names.
	check(t, "c define case", LangC, "#define BORDER 0xD020\n  POKE(bor|der, 1);\n", want{addr: -1, why: WhyUndefined, strong: true})
	// BASIC: any case.
	check(t, "basic var", LangBasic, "10 vic=53248\n20 POKE V|IC+32,0\n", want{addr: 0xD020, strong: true})
	check(t, "basic keyword", LangBasic, "10 poke 5328|0,0\n", want{addr: 0xD020, strong: true})
	check(t, "sbasic const", LangSBasic, "const Border = $d020\npoke BOR|DER, 5\n", want{addr: 0xD020, strong: true})
	check(t, "sbasic const lower", LangSBasic, "const BORDER = $d020\npoke bor|der, 5\n", want{addr: 0xD020, strong: true})
}
