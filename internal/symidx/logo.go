package symidx

import "pagezero/internal/lang/logo"

// scanLogo lists the procedures (functions) and the global variables
// (MAKE outside a procedure) a Logo file defines.
func scanLogo(s *scanner, src []byte) {
	for _, d := range logo.Definitions(src) {
		k := KindVar
		if d.Kind == "proc" {
			k = KindFunc
		}
		s.add(d.Name, k, d.Line, d.Col, d.Detail)
	}
}
