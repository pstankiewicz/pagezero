package symidx

import "strings"

// ---- C ----

type ctok struct {
	text      string // an identifier, or one of ( ) = [
	line, col int
}

var cQualifiers = map[string]bool{
	"static": true, "extern": true, "const": true, "volatile": true, "inline": true,
	"register": true, "__fastcall__": true, "__near": true, "__far": true, "unsigned": true, "signed": true,
}

// scanC reads the top level of a C or header file: function definitions
// (declarations too in a header), global variables, struct/union/enum/typedef
// names and the #define and #include lines. Function bodies are skipped by
// counting braces. Comments, strings and character constants are skipped.
func scanC(s *scanner, src []byte, header bool) {
	var (
		stmt      []ctok
		depth     int
		paren     int
		line      int
		lineStart int
		bol       = true // only blanks since the line start
		typeKind  string // struct, union, enum or typedef of the statement
		afterBody bool   // a } closed a type or initializer: wait for the ;
		ext       int    // open extern "C" { blocks: transparent, no depth
		conds     []cCond
		overflow  int // #if groups nested deeper than maxCondDepth
	)
	reset := func() {
		stmt, typeKind, afterBody = stmt[:0], "", false
	}
	save := func() cState {
		return cState{append([]ctok(nil), stmt...), depth, paren, typeKind, afterBody, ext}
	}
	restore := func(st cState) {
		stmt = append(stmt[:0], st.stmt...)
		depth, paren, typeKind, afterBody, ext = st.depth, st.paren, st.typeKind, st.afterBody, st.ext
	}
	n := len(src)
	for i := 0; i < n; i++ {
		c := src[i]
		switch {
		case c == '\n':
			line++
			lineStart = i + 1
			bol = true
			continue
		case c == ' ' || c == '\t' || c == '\r':
			continue
		case c == '/' && i+1 < n && src[i+1] == '/':
			for {
				for i+1 < n && src[i+1] != '\n' {
					i++
				}
				// a backslash at the end of the line continues the comment
				k := i
				if k > 0 && src[k] == '\r' {
					k--
				}
				if i+1 < n && src[k] == '\\' {
					i++
					line++
					lineStart = i + 1
					continue
				}
				break
			}
			continue
		case c == '/' && i+1 < n && src[i+1] == '*':
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				if src[i] == '\n' {
					line++
					lineStart = i + 1
				}
				i++
			}
			i++
			continue // a comment is a blank: it keeps bol
		case c == '"' || c == '\'':
			i++
			for i < n && src[i] != c && src[i] != '\n' {
				if src[i] == '\\' {
					i++
					if i+1 < n && src[i] == '\r' && src[i+1] == '\n' {
						i++
					}
					if i < n && src[i] == '\n' {
						line++ // a line continuation inside the literal
						lineStart = i + 1
					}
				}
				i++
			}
			bol = false
			continue
		case c == '#' && bol:
			// A directive, up to the end of its line (with continuations).
			end := i
			for end < n && src[end] != '\n' {
				if src[end] == '\\' && end+1 < n && (src[end+1] == '\n' || src[end+1] == '\r') {
					end++
					if src[end] == '\r' && end+1 < n && src[end+1] == '\n' {
						end++
					}
					line++
					lineStart = end + 1
				}
				end++
			}
			switch cDirWord(src[i:end]) {
			case "if", "ifdef", "ifndef":
				if len(conds) >= maxCondDepth {
					overflow++
				} else {
					conds = append(conds, cCond{start: save()})
				}
			case "else", "elif":
				if k := len(conds) - 1; overflow == 0 && k >= 0 {
					if !conds[k].seenElse {
						conds[k].seenElse, conds[k].first = true, save()
					}
					restore(conds[k].start)
				}
			case "endif":
				if overflow > 0 {
					overflow--
				} else if k := len(conds) - 1; k >= 0 {
					if conds[k].seenElse {
						restore(conds[k].first)
					}
					conds = conds[:k]
				}
			}
			if depth == 0 {
				cDirective(s, string(src[i:min(end, i+MaxLine)]), line, i-lineStart)
			}
			i = end - 1
			continue
		}
		bol = false
		switch {
		case isIdentStart(c):
			j := i + 1
			for j < n && isIdentChar(src[j]) {
				j++
			}
			if depth == 0 && !afterBody && len(stmt) < 200 {
				stmt = append(stmt, ctok{string(src[i:j]), line, i - lineStart})
			}
			i = j - 1
		case c == '(':
			paren++
			if depth == 0 && !afterBody && len(stmt) < 200 {
				stmt = append(stmt, ctok{"(", line, i - lineStart})
			}
		case c == ')':
			paren = max(paren-1, 0)
			if depth == 0 && !afterBody && len(stmt) < 200 {
				stmt = append(stmt, ctok{")", line, i - lineStart})
			}
		case (c == '=' || c == '[') && depth == 0 && paren == 0 && !afterBody && len(stmt) < 200:
			stmt = append(stmt, ctok{string(c), line, i - lineStart})
		case c == '{':
			if depth == 0 && paren == 0 && !afterBody && len(stmt) == 1 && stmt[0].text == "extern" {
				// extern "C" { ... }: the declarations inside are top level
				ext++
				reset()
				continue
			}
			if depth == 0 && paren == 0 && !afterBody {
				typeKind = cBody(s, stmt, typeKind)
				afterBody = true
			}
			depth++
		case c == '}':
			if depth == 0 && ext > 0 {
				ext--
				reset()
				continue
			}
			depth = max(depth-1, 0)
			if depth == 0 && typeKind == "" {
				// a function body ended: the next statement is new
				reset()
			} else if depth == 0 && typeKind == "typedef" {
				// typedef struct { ... } name;
				stmt, afterBody = stmt[:0], false
			}
		case c == ';' && depth == 0 && paren == 0:
			if !afterBody || typeKind == "typedef" {
				cStatement(s, stmt, typeKind, header)
			}
			reset()
		}
		if s.in.Truncated && len(s.in.Syms) >= MaxSymbols {
			return
		}
	}
}

// maxCondDepth bounds the #if groups scanC follows.
const maxCondDepth = 32

// cState is what scanC restores at #else and #endif.
type cState struct {
	stmt      []ctok
	depth     int
	paren     int
	typeKind  string
	afterBody bool
	ext       int
}

// cCond is an open #if group: the state at its start (an #else branch starts
// from it) and the state at the end of its first branch (the code after
// #endif continues from it).
type cCond struct {
	start, first cState
	seenElse     bool
}

// cDirWord returns the directive name of a line that starts with '#'.
func cDirWord(d []byte) string {
	i := 1
	for i < len(d) && (d[i] == ' ' || d[i] == '\t') {
		i++
	}
	j := i
	for j < len(d) && d[j] >= 'a' && d[j] <= 'z' {
		j++
	}
	return string(d[i:j])
}

func cDirective(s *scanner, d string, line, col int) {
	d = strings.TrimSpace(d[1:])
	word := d
	if e := ident(d, 0); e > 0 {
		word = d[:e]
	}
	rest := strings.TrimSpace(d[len(word):])
	switch word {
	case "define":
		e := ident(rest, 0)
		if e == 0 {
			return
		}
		if e < len(rest) && rest[e] == '(' {
			s.add(rest[:e], KindMacro, line, col, rest[e:])
			return
		}
		s.add(rest[:e], KindConst, line, col, strings.TrimSpace(rest[e:]))
	case "include":
		if strings.HasPrefix(rest, `"`) {
			if name, ok := quoted(rest); ok {
				s.include(name)
			}
		}
	}
}

// cBody handles a "{" at the top level: the statement before it names a
// function, a struct, union or enum, or an initialized variable. It returns
// the kind of type body ("" for a function), which decides what the matching
// "}" means.
func cBody(s *scanner, stmt []ctok, typeKind string) string {
	first := ""
	for _, t := range stmt {
		if cQualifiers[t.text] {
			continue
		}
		first = t.text
		break
	}
	if len(stmt) > 0 && stmt[0].text == "typedef" {
		typeKind = "typedef"
		first = ""
		for _, t := range stmt[1:] {
			if t.text == "struct" || t.text == "union" || t.text == "enum" {
				first = t.text
				break
			}
		}
	}
	hasParen, hasEq := false, false
	for _, t := range stmt {
		hasParen = hasParen || t.text == "("
		if t.text == "=" && !hasParen {
			hasEq = true
		}
	}
	switch {
	case (first == "struct" || first == "union" || first == "enum") && !hasParen:
		for k, t := range stmt {
			if t.text == first && k+1 < len(stmt) && isIdentStart(stmt[k+1].text[0]) && stmt[k+1].text != "(" {
				s.add(stmt[k+1].text, KindType, stmt[k+1].line, stmt[k+1].col, first)
				break
			}
		}
		if typeKind == "" {
			typeKind = first
		}
		return typeKind
	case hasEq:
		cVar(s, stmt)
		return "init"
	case hasParen:
		for k, t := range stmt {
			if t.text == "(" && k > 0 && isIdentStart(stmt[k-1].text[0]) {
				s.add(stmt[k-1].text, KindFunc, stmt[k-1].line, stmt[k-1].col, "")
				break
			}
		}
	}
	return ""
}

// cStatement handles a statement ended by ";" at the top level.
func cStatement(s *scanner, stmt []ctok, typeKind string, header bool) {
	if len(stmt) == 0 || len(stmt) < 2 && typeKind != "typedef" {
		return
	}
	if typeKind == "typedef" || stmt[0].text == "typedef" {
		if last := stmt[len(stmt)-1]; isIdentStart(last.text[0]) && last.text != "struct" {
			s.add(last.text, KindType, last.line, last.col, "typedef")
		}
		return
	}
	hasParen := false
	for k, t := range stmt {
		if t.text == "=" || t.text == "[" {
			break
		}
		if t.text == "(" {
			hasParen = true
			if header && k > 0 && isIdentStart(stmt[k-1].text[0]) {
				s.add(stmt[k-1].text, KindFunc, stmt[k-1].line, stmt[k-1].col, "declaration")
			}
			return
		}
	}
	if !hasParen {
		cVar(s, stmt)
	}
}

// cVar names the variable of a declaration: the last identifier before "=" or
// "[", or the last one. A declaration needs a type before the name.
func cVar(s *scanner, stmt []ctok) {
	idents := 0
	var name ctok
	for _, t := range stmt {
		if t.text == "=" || t.text == "[" {
			break
		}
		if isIdentStart(t.text[0]) && !cQualifiers[t.text] {
			idents++
			name = t
		}
	}
	if idents >= 2 && stmt[0].text != "struct" || idents >= 3 {
		s.add(name.text, KindVar, name.line, name.col, "")
	}
}

// ---- Prog8 ----

var prog8Types = map[string]bool{
	"ubyte": true, "byte": true, "uword": true, "word": true, "long": true,
	"float": true, "str": true, "bool": true,
}

// scanProg8 lists blocks, subs, constants, variables and structs of a Prog8
// file and its %import lines. Inline assembly between "%asm {{" and "}}" is
// not read.
func scanProg8(s *scanner, src []byte) {
	depth := 0
	block := ""
	inAsm := false
	lines(src, func(n int, row string) {
		t := prog8Clean(row)
		if inAsm {
			if strings.Contains(t, "}}") {
				inAsm = false
			}
			return
		}
		col := skipSpace(t, 0)
		tt := t[col:]
		if strings.HasPrefix(tt, "%asm") && strings.Contains(tt, "{{") && !strings.Contains(tt, "}}") {
			inAsm = true
			return
		}
		prog8Line(s, tt, n, col, depth, &block)
		for k := 0; k < len(t); k++ {
			switch t[k] {
			case '{':
				depth++
			case '}':
				depth = max(depth-1, 0)
				if depth == 0 {
					block = ""
				}
			}
		}
	})
}

// prog8Clean blanks strings and cuts the ";" comment of a line, so the
// scanner sees neither braces nor keywords in them.
func prog8Clean(row string) string {
	b := []byte(row)
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case ';':
			return string(b[:i])
		case '"', '\'':
			q := b[i]
			j := i + 1
			for j < len(b) && b[j] != q {
				if b[j] == '\\' {
					j++
				}
				j++
			}
			for k := i + 1; k < j && k < len(b); k++ {
				b[k] = ' '
			}
			i = j
		}
	}
	return string(b)
}

func prog8Line(s *scanner, t string, n, col, depth int, block *string) {
	if t == "" {
		return
	}
	if strings.HasPrefix(t, "%import") {
		if name := strings.TrimSpace(t[len("%import"):]); name != "" {
			s.include(strings.Fields(name)[0])
		}
		return
	}
	e := ident(t, 0)
	word := t[:e]
	skip := func(i int) int { return skipSpace(t, i) }
	switch {
	case depth == 0 && e > 0 && strings.HasSuffix(strings.TrimSpace(t), "{") && !prog8Keyword(word):
		*block = word
		s.add(word, KindBlock, n, col, "")
	case word == "inline" || word == "sub" || word == "asmsub" || word == "romsub" || word == "extsub":
		i := e
		if word == "inline" {
			i = skip(e)
			e2 := ident(t, i)
			word, i = t[i:e2], e2
		}
		if word == "romsub" || word == "extsub" {
			// romsub $ff80 = name(...)
			if k := strings.IndexByte(t[i:], '='); k >= 0 {
				i = skip(i + k + 1)
			}
		} else {
			i = skip(i)
		}
		if f := ident(t, i); f > i {
			s.add(t[i:f], KindFunc, n, col+i, *block)
		}
	case word == "const":
		i := skip(e)
		i = skip(ident(t, i)) // the type
		for i < len(t) && t[i] == '@' {
			i = skip(ident(t, i+1))
		}
		if f := ident(t, i); f > i {
			detail := ""
			if k := strings.IndexByte(t[f:], '='); k >= 0 {
				detail = "= " + strings.TrimSpace(t[f+k+1:])
			}
			s.add(t[i:f], KindConst, n, col+i, detail)
		}
	case word == "struct":
		i := skip(e)
		if f := ident(t, i); f > i {
			s.add(t[i:f], KindType, n, col+i, "struct")
		}
	case prog8Types[word] && depth >= 1:
		i := skip(e)
		if i < len(t) && t[i] == '[' {
			if k := strings.IndexByte(t[i:], ']'); k >= 0 {
				i = skip(i + k + 1)
			}
		}
		for i < len(t) && t[i] == '@' {
			i = skip(ident(t, i+1))
		}
		if f := ident(t, i); f > i {
			s.add(t[i:f], KindVar, n, col+i, *block)
		}
	}
}

func prog8Keyword(w string) bool {
	switch w {
	case "if", "else", "for", "while", "repeat", "do", "when", "sub", "asmsub", "romsub",
		"until", "inline", "defer", "struct":
		return true
	}
	return false
}
