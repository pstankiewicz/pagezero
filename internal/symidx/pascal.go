package symidx

import "pagezero/internal/lang/pascal"

// scanPascal lists the program, procedures, functions, types, constants and
// variables of a Pascal file.
func scanPascal(s *scanner, src []byte) {
	for _, d := range pascal.Definitions(src) {
		kind := KindFunc
		switch d.Kind {
		case "var":
			kind = KindVar
		case "const":
			kind = KindConst
		case "type":
			kind = KindType
		}
		s.add(d.Name, kind, d.Line, d.Col, d.Detail)
	}
}
