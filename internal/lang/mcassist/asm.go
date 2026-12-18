package mcassist

// Asm checks a 6502 assembler source. It returns the findings sorted by line
// and column. The checks are linear in the size of the source; a source over
// MaxBytes gets none. The checks that need to know the whole program
// (undefined labels, undocumented opcodes) run only when opt.Complete says
// the text is one.
func Asm(src []byte, opt AsmOptions) []Finding {
	if len(src) > MaxBytes || len(src) == 0 {
		return nil
	}
	u := newUnit(src, opt)
	u.checkBranches()
	u.checkImmediate()
	u.checkMissingHash()
	u.checkZeroPage()
	if !opt.NotC64 {
		u.checkWrites()
	}
	u.checkSubroutines()
	u.checkUnreachable()
	u.checkLabels()
	if !opt.NotC64 {
		u.checkHandlers()
	}
	u.checkSMC()
	if !opt.NotC64 {
		u.checkSegments()
	}
	u.checkIllegal()
	u.checkOrigin()
	return finish(u.out)
}
