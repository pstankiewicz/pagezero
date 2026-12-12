package comal

// Block is a kind of block structure.
type Block uint8

// The blocks of COMAL.
const (
	BNone Block = iota
	BProc
	BFunc
	BIf
	BFor
	BWhile
	BRepeat
	BLoop
	BCase
	BTrap
)

// Opener is the word that starts a block, Closer the word that ends it.
func (b Block) Opener() string {
	return [...]string{"", "PROC", "FUNC", "IF", "FOR", "WHILE", "REPEAT", "LOOP", "CASE", "TRAP"}[b]
}

// Closer is the word that ends the block.
func (b Block) Closer() string {
	return [...]string{"", "ENDPROC", "ENDFUNC", "ENDIF", "ENDFOR", "ENDWHILE", "UNTIL", "ENDLOOP", "ENDCASE", "ENDTRAP"}[b]
}

// LineInfo is what a line says about the structure.
type LineInfo struct {
	Open  Block  // a block starts on this line
	Close Block  // a block ends on this line
	Mid   string // "elif", "else", "when", "otherwise" or "handler" when the line starts with it
	// First is the first word of the line (after the line number): its token.
	First Token
	Word  string // First in lower case
}

// Classify reads the structure of a line from its tokens. The one-line forms
// of IF, FOR and WHILE (a statement after THEN or DO) are no blocks, and a
// PROC or FUNC declared EXTERNAL has no body. Only the first word of the
// line is read, as the interpreter does for the structure of a program.
func Classify(text []byte, toks []Token) LineInfo {
	var li LineInfo
	i := 0
	for i < len(toks) && toks[i].Kind == KLineNo {
		i++
	}
	if i >= len(toks) || toks[i].Kind != KWord {
		return li
	}
	li.First = toks[i]
	li.Word = Lower(text, toks[i])
	rest := toks[i+1:]
	// endsWith finds the word w in rest and reports whether nothing but a
	// comment follows it.
	endsWith := func(w string) (found, last bool) {
		for j, t := range rest {
			if t.Kind == KWord && Lower(text, t) == w {
				last = true
				for _, u := range rest[j+1:] {
					if u.Kind != KComment {
						last = false
					}
				}
				return true, last
			}
		}
		return false, false
	}
	has := func(w string) bool {
		for _, t := range rest {
			if t.Kind == KWord && Lower(text, t) == w {
				return true
			}
		}
		return false
	}
	switch li.Word {
	case "proc", "func":
		if has("external") {
			return li
		}
		li.Open = BProc
		if li.Word == "func" {
			li.Open = BFunc
		}
	case "endproc":
		li.Close = BProc
	case "endfunc":
		li.Close = BFunc
	case "if":
		if found, last := endsWith("then"); !found || last {
			li.Open = BIf
		}
	case "endif":
		li.Close = BIf
	case "for":
		if found, last := endsWith("do"); !found || last {
			li.Open = BFor
		}
	case "endfor":
		li.Close = BFor
	case "while":
		if found, last := endsWith("do"); !found || last {
			li.Open = BWhile
		}
	case "endwhile":
		li.Close = BWhile
	case "repeat":
		li.Open = BRepeat
	case "until":
		li.Close = BRepeat
	case "loop":
		li.Open = BLoop
	case "endloop":
		li.Close = BLoop
	case "case":
		li.Open = BCase
	case "endcase":
		li.Close = BCase
	case "trap":
		if len(rest) == 0 || rest[0].Kind != KWord || Lower(text, rest[0]) != "esc" {
			li.Open = BTrap
		}
	case "endtrap":
		li.Close = BTrap
	case "elif", "else", "when", "otherwise", "handler":
		li.Mid = li.Word
	}
	return li
}
