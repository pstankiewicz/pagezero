package zpasm

import (
	"strings"
	"unsafe"

	"pagezero/internal/m6502"
)

type stmtKind uint8

const (
	kEmpty     stmtKind = iota // nothing, or only a label
	kInstr                     // a 6502 instruction
	kDir                       // a directive
	kAssign                    // label = expression
	kPC                        // *= expression
	kMacroCall                 // +name args (ACME), #name args (64tass)
	kClose                     // ACME '}' (maybe "} else {")
	kBad                       // a syntax error already reported
)

// Stmt is one statement of a source file. There is one per source line (or
// part of a line in ACME), so the layout is packed.
type Stmt struct {
	File  *srcFile
	Label *Token // label defined by the statement, or nil
	// Op is the lower-case mnemonic or directive, for kAssign the operator
	// ("=", ":=", "+=", ...), for kMacroCall the macro name (as written).
	Op    string
	OpTok *Token
	Args  []Token
	// tp and tn are all the tokens of the statement, see tokens.
	tp *Token
	tn int32
	// Line and Col are those of the first token.
	Line int32
	Col  int32
	// Block structure, filled by matchBlocks: Next is the next statement of
	// the chain (else, elsif, end), End the statement closing the block,
	// Head the statement opening the chain.
	Next, End, Head int32
	Kind            stmtKind
	// Anon is the anonymous label defined: -n for "-"*n, +n for "+"*n, else 0.
	Anon int8
	// Open is set when the statement ends with an ACME '{'. Else is set on
	// an ACME "} else {" statement.
	Open bool
	Else bool
}

// tokens returns all the tokens of the statement (the label, the operation
// and the arguments).
func (st *Stmt) tokens() []Token {
	if st.tp == nil {
		return nil
	}
	return unsafe.Slice(st.tp, int(st.tn))
}

type srcFile struct {
	path  string // project-relative, slash separated
	dir   string
	text  string
	cmos  bool // read the 65C02's mnemonics (see Options.CPU)
	toks  []Token
	stmts []Stmt
	errs  []Diagnostic // lexer and block structure errors
	// emitting counts the statements that can produce an item, to size the
	// item list of the assembler.
	emitting int
}

func lowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

func (f *srcFile) errAt(line, col int32, msg string) {
	f.errs = append(f.errs, Diagnostic{File: f.path, Line: int(line), Col: int(col), Severity: SevError, Message: msg})
}

// parseFile lexes and splits a file into statements.
func parseFile(path, text string, d Dialect, cmos bool) *srcFile {
	f := &srcFile{path: path, text: text, cmos: cmos}
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		f.dir = path[:i]
	}
	var lerrs []lexErr
	f.toks, lerrs = lexCPU(text, d, cmos)
	for _, e := range lerrs {
		f.errAt(e.line, e.col, e.msg)
	}
	// one statement per line with tokens, plus a few for ACME's ':' and '}'
	nl := 0
	for i := range f.toks {
		if f.toks[i].Kind != tEOL && (i == 0 || f.toks[i-1].Kind == tEOL) {
			nl++
		}
	}
	f.stmts = make([]Stmt, 0, nl+nl/8+4)
	i := 0
	for i < len(f.toks) {
		j := i
		for j < len(f.toks) && f.toks[j].Kind != tEOL {
			j++
		}
		if j > i {
			f.splitLine(f.toks[i:j], d)
		}
		i = j + 1
	}
	matchBlocks(f, f.stmts, d)
	for i := range f.stmts {
		switch f.stmts[i].Kind {
		case kInstr, kDir, kMacroCall:
			f.emitting++
		}
	}
	return f
}

// splitLine turns the tokens of one line into statements.
func (f *srcFile) splitLine(line []Token, d Dialect) {
	if d == Tass64 {
		f.addStmt(line, true, d)
		return
	}
	// ACME: ':' separates statements, '{' ends one, '}' is one.
	start := 0
	first := true
	flush := func(end int, open bool) {
		if end > start || open {
			f.addStmtOpen(line[start:end], first, open, d)
		}
		first = false
	}
	for i := 0; i < len(line); i++ {
		t := &line[i]
		if t.Kind != tOp {
			continue
		}
		switch t.Text {
		case ":":
			flush(i, false)
			start = i + 1
		case "{":
			flush(i, true)
			start = i + 1
		case "}":
			flush(i, false)
			st := Stmt{File: f, Line: t.Line, Col: int32(t.Col), Kind: kClose, Op: "}"}
			// "} else {"
			if i+1 < len(line) && line[i+1].Kind == tIdent && lowerASCII(line[i+1].Text) == "else" {
				if i+2 < len(line) && line[i+2].is("{") {
					st.Else, st.Open = true, true
					i += 2
				} else {
					f.errAt(line[i+1].Line, int32(line[i+1].Col), "'else' must be followed by '{'")
					i++
				}
			}
			f.stmts = append(f.stmts, st)
			first = false
			start = i + 1
		}
	}
	if start < len(line) {
		f.addStmt(line[start:], first, d)
	}
}

func (f *srcFile) addStmt(seg []Token, first bool, d Dialect) {
	f.addStmtOpen(seg, first, false, d)
}

func (f *srcFile) addStmtOpen(seg []Token, first, open bool, d Dialect) {
	st := Stmt{File: f, Open: open}
	if len(seg) > 0 {
		st.tp, st.tn = &seg[0], int32(len(seg))
	}
	if len(seg) > 0 {
		st.Line, st.Col = seg[0].Line, int32(seg[0].Col)
	}
	i := 0
	if first && len(seg) > 0 && seg[0].bol() {
		t := &seg[0]
		switch {
		case t.Kind == tIdent && !(d == ACME && t.Text[0] == '!') && !(d == Tass64 && t.Text[0] == '.' && isDirectiveName(t.Text)) &&
			(!isMnemonicCPU(t.Text, f.cmos) || mnemonicAsName(seg, d)):
			st.Label = t
			i = 1
			if d == Tass64 && i < len(seg) && seg[i].is(":") && seg[i].Flags&fSpace == 0 {
				i++
			}
		case (t.is("-") || t.is("+")) && !(t.is("+") && d == ACME && len(seg) > 1 && seg[1].Kind == tIdent && seg[1].Flags&fSpace == 0):
			n := 1
			for n < len(seg) && seg[n].Kind == tOp && seg[n].Text == t.Text && seg[n].Flags&fSpace == 0 {
				n++
			}
			st.Anon = int8(n)
			if t.is("-") {
				st.Anon = -st.Anon
			}
			st.Label = t
			i = n
		}
	}
	rest := seg[i:]
	if len(rest) == 0 {
		st.Kind = kEmpty
		f.stmts = append(f.stmts, st)
		return
	}
	r0 := &rest[0]
	st.OpTok = r0
	switch {
	case r0.is("*=") || r0.is("*") && len(rest) > 1 && rest[1].is("="):
		st.Kind = kPC
		st.Op = "*="
		if r0.is("*=") {
			st.Args = rest[1:]
		} else {
			st.Args = rest[2:]
		}
	case r0.Kind == tOp && st.Label != nil && st.Anon == 0 && isAssignOp(r0.Text, d):
		st.Kind = kAssign
		st.Op = r0.Text
		st.Args = rest[1:]
	case r0.Kind == tIdent && (d == ACME && r0.Text[0] == '!' || d == Tass64 && r0.Text[0] == '.'):
		st.Kind = kDir
		st.Op = lowerASCII(r0.Text)
		st.Args = rest[1:]
		if d == Tass64 && !isDirectiveName(st.Op) {
			st.Kind = kMacroCall
			st.Op = r0.Text[1:]
		}
	case r0.Kind == tIdent && isMnemonicCPU(r0.Text, f.cmos):
		st.Kind = kInstr
		st.Op = lowerASCII(r0.Text)
		st.Args = rest[1:]
	case d == ACME && r0.is("+") && len(rest) > 1 && rest[1].Kind == tIdent && rest[1].Flags&fSpace == 0:
		st.Kind = kMacroCall
		st.Op = rest[1].Text
		st.Args = rest[2:]
		st.OpTok = &rest[1]
	case d == Tass64 && r0.is("#") && len(rest) > 1 && rest[1].Kind == tIdent && rest[1].Flags&fSpace == 0:
		st.Kind = kMacroCall
		st.Op = rest[1].Text
		st.Args = rest[2:]
		st.OpTok = &rest[1]
	default:
		st.Kind = kBad
		if r0.Kind == tIdent && !f.cmos && m6502.IsCMOSMnemonicFold([]byte(r0.Text)) {
			f.errAt(r0.Line, int32(r0.Col), r0.Text+" needs the 65C02: set the CPU first (!cpu 65c02 or .cpu \"65c02\")")
		} else {
			f.errAt(r0.Line, int32(r0.Col), "syntax error: unexpected "+tokenText(r0))
		}
	}
	f.stmts = append(f.stmts, st)
}

// mnemonicAsName reports whether the mnemonic that starts seg in column 0 is
// a symbol name after all: it is assigned to ("top = $10"), or it stands alone
// and cannot be an instruction because it has no operand-less form ("top:").
func mnemonicAsName(seg []Token, d Dialect) bool {
	if len(seg) > 1 && seg[1].Kind == tOp && isAssignOp(seg[1].Text, d) {
		return true
	}
	if len(seg) > 2 {
		// "top: lda #1" (tass), "top !byte 1", "top lda #1": a label, then a
		// statement. "lda top+1" is an instruction with a symbol operand.
		n := &seg[1]
		if d == Tass64 && n.is(":") && n.Flags&fSpace == 0 {
			return true
		}
		if n.Kind != tIdent {
			return false
		}
		if len(n.Text) > 1 && (d == ACME && n.Text[0] == '!' || d == Tass64 && n.Text[0] == '.' && isDirectiveName(n.Text)) {
			return true
		}
		o := &seg[2]
		return isMnemonicCPU(n.Text, false) && (o.Kind != tOp || o.is("#") || o.is("("))
	}
	// tass allows a colon after a label
	if len(seg) == 2 && !(d == Tass64 && seg[1].is(":")) {
		return false
	}
	m := mnTable[lowerASCII(seg[0].Text)]
	return m != nil && m.modes[m6502.Implied] < 0 && m.modes[m6502.Accumulator] < 0
}

func isAssignOp(op string, d Dialect) bool {
	switch op {
	case "=":
		return true
	case ":=", "+=", "-=", "*=", "/=", "|=", "&=", "^=", "%=":
		return d == Tass64
	}
	return false
}

func tokenText(t *Token) string {
	switch t.Kind {
	case tEOL:
		return "end of line"
	case tStr:
		return "string"
	case tNum, tFloat:
		return "number " + t.Text
	}
	return "'" + t.Text + "'"
}

// ---- block matching ----

type blockRole uint8

const (
	roleNone blockRole = iota
	roleOpen
	roleMid   // else, elsif: ends one branch and starts the next
	roleClose // end of a block
)

// tass directive tables.
var tassOpeners = map[string]string{
	".if": "if", ".ifne": "if", ".ifeq": "if", ".ifpl": "if", ".ifmi": "if",
	".for": "for", ".rept": "for", ".while": "while", ".macro": "macro", ".proc": "proc",
	".block": "block", ".logical": "logical", ".switch": "switch",
}

var tassClosers = map[string]string{
	".endif": "if", ".fi": "if", ".next": "for", ".endfor": "for", ".endrept": "for",
	".endwhile": "while", ".wend": "while", ".endm": "macro", ".endmacro": "macro", ".pend": "proc", ".endp": "proc",
	".bend": "block", ".endblock": "block", ".here": "logical", ".endlogical": "logical", ".endswitch": "switch",
}

var tassMids = map[string]bool{".else": true, ".elsif": true, ".elseif": true}

func roleOf(st *Stmt, d Dialect) (blockRole, string) {
	if d == ACME {
		switch {
		case st.Kind == kClose && st.Else:
			return roleMid, ""
		case st.Kind == kClose:
			return roleClose, ""
		case st.Open:
			return roleOpen, ""
		}
		return roleNone, ""
	}
	if st.Kind != kDir {
		return roleNone, ""
	}
	if k, ok := tassOpeners[st.Op]; ok {
		return roleOpen, k
	}
	if k, ok := tassClosers[st.Op]; ok {
		return roleClose, k
	}
	if tassMids[st.Op] {
		return roleMid, "if"
	}
	return roleNone, ""
}

// matchBlocks links the statements of blocks to each other and reports
// unbalanced ones in f.errs.
func matchBlocks(f *srcFile, stmts []Stmt, d Dialect) {
	type open struct {
		idx  int32
		kind string
	}
	var stack []open
	for i := range stmts {
		st := &stmts[i]
		st.Next, st.End, st.Head = -1, -1, -1
	}
	for i := range stmts {
		st := &stmts[i]
		role, kind := roleOf(st, d)
		switch role {
		case roleOpen:
			st.Head = int32(i)
			stack = append(stack, open{int32(i), kind})
		case roleMid:
			if len(stack) == 0 || kind != "" && stack[len(stack)-1].kind != kind {
				f.errAt(st.Line, st.Col, "unexpected "+stmtName(st)+" without a matching block")
				continue
			}
			top := stack[len(stack)-1]
			stmts[top.idx].Next = int32(i)
			st.Head = stmts[top.idx].Head
			stack[len(stack)-1].idx = int32(i)
		case roleClose:
			if len(stack) == 0 || kind != "" && stack[len(stack)-1].kind != kind {
				f.errAt(st.Line, st.Col, "unexpected "+stmtName(st)+" without a matching block")
				continue
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			stmts[top.idx].Next = int32(i)
			// walk the chain back to the head to set End
			h := stmts[top.idx].Head
			stmts[h].End = int32(i)
			stmts[top.idx].End = int32(i)
			st.Head = h
			st.End = int32(i)
		}
	}
	for _, o := range stack {
		st := &stmts[o.idx]
		f.errAt(st.Line, st.Col, "missing end of the block opened by "+stmtName(st))
		// make execution safe
		h := st.Head
		if h >= 0 {
			stmts[h].End = int32(len(stmts) - 1)
		}
		st.Next, st.End = int32(len(stmts)-1), int32(len(stmts)-1)
	}
	// every chain element gets the End of its head
	for i := range stmts {
		st := &stmts[i]
		if st.Head >= 0 && st.Head != int32(i) {
			st.End = stmts[st.Head].End
		}
	}
}

func stmtName(st *Stmt) string {
	switch {
	case st.Kind == kClose && st.Else:
		return "'} else {'"
	case st.Kind == kClose:
		return "'}'"
	case st.Op != "":
		return "'" + st.Op + "'"
	}
	return "'{'"
}

func isDirectiveName(op string) bool {
	op = lowerASCII(op)
	_, ok := tassDirectives[op]
	return ok
}
