package symidx

import "pagezero/internal/lang/forth"

// scanForth lists the words a durexForth file defines (: and code words as
// functions, variables, constants, values and the like as variables) and the
// files it includes.
func scanForth(s *scanner, src []byte) {
	defs, incs := forth.Definitions(src)
	for _, d := range defs {
		k := KindVar
		if d.Kind == "word" {
			k = KindFunc
		}
		s.add(d.Name, k, d.Line, d.Col, d.Detail)
	}
	for _, in := range incs {
		s.include(in)
	}
}
