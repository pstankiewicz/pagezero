package symidx

import "strings"

// scanBasic lists the line numbers of a BASIC file. The detail is the text
// of the line after the number, which for a REM line is the comment.
func scanBasic(s *scanner, src []byte) {
	lines(src, func(n int, row string) {
		i := skipSpace(row, 0)
		j := i
		for j < len(row) && row[j] >= '0' && row[j] <= '9' {
			j++
		}
		if j == i || j-i > 5 {
			return
		}
		num := strings.TrimLeft(row[i:j], "0")
		if num == "" {
			num = "0"
		}
		rest := strings.TrimSpace(row[j:])
		s.add(num, KindLine, n, i, rest)
	})
}

// scanSBasic lists the labels ("name:"), subs, procs and functions ("sub
// name", "proc name", "function name$") of a structured
// BASIC file and its include lines.
func scanSBasic(s *scanner, src []byte) {
	lines(src, func(n int, row string) {
		i := skipSpace(row, 0)
		e := ident(row, i)
		if e == i {
			return
		}
		word := strings.ToLower(row[i:e])
		switch {
		case e < len(row) && row[e] == ':':
			s.add(row[i:e], KindLabel, n, i, "")
		case word == "sub" || word == "proc" || word == "function":
			k := skipSpace(row, e)
			if f := ident(row, k); f > k {
				if word == "function" && f < len(row) && row[f] == '$' {
					f++
				}
				s.add(row[k:f], KindFunc, n, k, word)
			}
		case word == "include":
			if name, ok := quoted(row[e:]); ok {
				s.include(name)
			}
		}
	})
}
