package symidx

import "pagezero/internal/lang/comal"

// scanComal lists the procedures and functions of a COMAL file.
func scanComal(s *scanner, src []byte) {
	for _, d := range comal.Definitions(src) {
		s.add(d.Name, KindFunc, d.Line, d.Col, d.Detail)
	}
}
