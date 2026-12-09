package rascal

// Message keys of the problems Check reports; the window translates them
// (see Diag.Key). Arg is the {{.Value}} of the message.
const (
	KeyUnterminatedString  = "rascal_unterminated_string"
	KeyUnterminatedComment = "rascal_unterminated_comment"
	KeyEndWithoutBegin     = "rascal_end_without_begin"
	KeyMissingEnd          = "rascal_missing_end"
	KeyMissingSemicolon    = "rascal_missing_semicolon"
	KeyUnknownDirective    = "rascal_unknown_directive"
)

// Diag is one finding of Check. Line and Col are 1-based.
type Diag struct {
	Line, Col int
	Warning   bool
	Key       string
	Arg       string
	Message   string // English text
}

// Check is the light syntax check: strings and block comments that are never
// closed, begin/case/record without end and end without a block, a missing
// ";" before a statement or procedure that starts a line, and an unknown
// @directive. It is conservative on purpose: it reports only what TRSE
// itself would stop at, and when the file has conditional compilation
// (@else) it does not count blocks, as a branch may open what the other
// closes. It does not read other files.
func Check(src []byte) []Diag {
	toks, errs := Scan(src)
	var out []Diag
	for _, e := range errs {
		if e.Kind == ErrString {
			out = append(out, Diag{Line: e.Line + 1, Col: e.Col + 1, Key: KeyUnterminatedString, Message: "string is never closed"})
		} else {
			out = append(out, Diag{Line: e.Line + 1, Col: e.Col + 1, Key: KeyUnterminatedComment, Message: "comment is never closed"})
		}
	}
	if len(errs) > 0 {
		return out // the rest of the text is read as a string or comment
	}
	conditional, uses := false, false
	defined := map[string]bool{}
	for i, t := range toks {
		if t.Kind != TDirective {
			continue
		}
		switch d := lower(t.Text[1:]); d {
		case "else":
			conditional = true
		case "use", "include":
			uses = true
		case "define", "macro":
			if i+1 < len(toks) && toks[i+1].Kind == TIdent {
				defined[lower(toks[i+1].Text)] = true
			}
		}
	}
	// unknown directives
	for i, t := range toks {
		if t.Kind != TDirective {
			continue
		}
		d := lower(t.Text[1:])
		if !t.First || directives[d] || nextIsOp(toks, i) || defined[d] || uses {
			continue
		}
		out = append(out, Diag{Line: t.Line + 1, Col: t.Col + 1, Warning: true, Key: KeyUnknownDirective, Arg: t.Text, Message: "unknown directive " + t.Text})
	}
	if !conditional && wholeProgram(toks) {
		out = append(out, checkBlocks(toks)...)
	}
	out = append(out, checkSemicolons(toks)...)
	return out
}

// checkBlocks matches begin, case and record with end.
func checkBlocks(toks []Tok) []Diag {
	type open struct {
		word     string
		t        Tok
		optional bool // a case whose "else begin ... end" already closed it
	}
	var out []Diag
	var stack []open
	for i, t := range toks {
		if t.Kind != TIdent || t.Arg {
			continue
		}
		if i > 0 && toks[i-1].Kind == TOp && toks[i-1].Text == "::" {
			continue
		}
		switch w := lower(t.Text); w {
		case "begin":
			if n := len(stack); n > 0 && stack[n-1].word == "case" && i > 0 && lower(toks[i-1].Text) == "else" {
				stack[n-1].optional = true // "else begin ... end" ends the case too
				// keep it below the begin: the end of the begin comes first
			}
			stack = append(stack, open{word: w, t: t})
		case "case", "record", "class":
			stack = append(stack, open{word: w, t: t})
		case "end":
			closed := false
			for len(stack) > 0 {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if !top.optional || top.word == "begin" {
					closed = true
					break
				}
				// an optional case: the end belongs to the block below it
				// unless that block does not exist or is not a begin
			}
			if closed {
				continue
			}
			// "end." closes the unit or program, which has no begin
			if i+1 < len(toks) && toks[i+1].Kind == TOp && toks[i+1].Text == "." {
				continue
			}
			if len(out) == 0 || true {
				out = append(out, Diag{Line: t.Line + 1, Col: t.Col + 1, Key: KeyEndWithoutBegin, Message: "end without begin"})
			}
		}
	}
	for _, o := range stack {
		if o.optional {
			continue
		}
		out = append(out, Diag{Line: o.t.Line + 1, Col: o.t.Col + 1, Key: KeyMissingEnd, Arg: lower(o.t.Text), Message: lower(o.t.Text) + " without end"})
	}
	return out
}

// checkSemicolons finds a statement that ends a line without ";" while the
// next line starts a statement or a procedure: the previous token is a name,
// number, string, ")" or "]" and the next one is begin, procedure, function,
// for, while, repeat, if, case, return, break or continue.
func checkSemicolons(toks []Tok) []Diag {
	var out []Diag
	for i := 1; i < len(toks); i++ {
		cur, prev := toks[i], toks[i-1]
		if cur.Kind != TIdent || cur.Arg || prev.Arg || !cur.First || prev.Line == cur.Line {
			continue
		}
		switch lower(cur.Text) {
		case "begin", "procedure", "function", "for", "while", "repeat", "if", "case", "return", "break", "continue":
		default:
			continue
		}
		ok := false
		switch prev.Kind {
		case TNumber, TString, TChar:
			ok = true
		case TIdent:
			ok = !keywords[lower(prev.Text)] || lower(prev.Text) == "true" || lower(prev.Text) == "false"
		case TOp:
			ok = prev.Text == ")" || prev.Text == "]"
		}
		if !ok || lineStartsWithDirective(toks, i-1) {
			continue
		}
		out = append(out, Diag{Line: prev.EndLine + 1, Col: prev.EndCol + 1, Key: KeyMissingSemicolon, Message: "';' expected"})
	}
	return out
}

// nextIsOp reports whether the token after i is an operator on the same
// line: "@name := x" and "@name(...)" use a name or call a macro, they are
// not a directive line.
func nextIsOp(toks []Tok, i int) bool {
	return i+1 >= len(toks) || toks[i+1].Line != toks[i].Line || toks[i+1].Kind == TOp
}
