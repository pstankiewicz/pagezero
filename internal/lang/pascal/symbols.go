package pascal

// Tok is a token of a whole source with its place; comments are not
// included. Word is the lower case text of a name or reserved word, the text
// of an operator, "" for other kinds. Text is the token as written (cut at
// 80 bytes).
type Tok struct {
	Kind      Kind
	Word      string
	Text      string
	Line, Col int // 0-based; Col is a byte offset
	End       int // byte offset of the end in the line
	Open      bool
}

// MaxTokens bounds one flat scan; a file with more is cut.
const MaxTokens = 400_000

// Flatten reads a source into tokens without comments. It also reports the
// place of the comment that is never closed (openLine -1 for none).
func Flatten(src []byte) (toks []Tok, openLine, openCol int) {
	openLine = -1
	Scan(src, func(ln int, text []byte, ts []Token, in uint8) {
		for k, t := range ts {
			if t.Kind == KComment {
				switch {
				case !t.Open:
					openLine = -1
				case in == StateCode || k > 0:
					openLine, openCol = ln, t.Start
				}
				continue
			}
			if len(toks) >= MaxTokens {
				continue
			}
			tk := Tok{Kind: t.Kind, Line: ln, Col: t.Start, End: t.End, Open: t.Open}
			tk.Text = string(text[t.Start:min(t.End, t.Start+80)])
			switch t.Kind {
			case KWord:
				tk.Word = Lower(text, t)
				if tk.Word == "" {
					tk.Word = "?" // a very long name: never a reserved word
				}
			case KOp:
				tk.Word = tk.Text
			}
			toks = append(toks, tk)
		}
	})
	return toks, openLine, openCol
}

// Def is something a file defines.
type Def struct {
	Name      string // as written
	Kind      string // "program", "proc", "func", "type", "var" or "const"
	Line, Col int    // 0-based; Col is a byte offset
	Detail    string // the parameter list "(a, b)" or the type of a variable
}

// MaxDefs bounds the definitions of one file.
const MaxDefs = 5000

// Definitions lists the program name, the procedures and functions at any
// level, and the types, constants and variables of the outer level. Names
// inside a procedure (its parameters and locals) are not listed.
func Definitions(src []byte) []Def {
	toks, _, _ := Flatten(src)
	return definitions(toks)
}

func definitions(toks []Tok) []Def {
	var defs []Def
	add := func(d Def) {
		if len(defs) < MaxDefs {
			defs = append(defs, d)
		}
	}
	section := ""    // "type", "var" or "const" at the outer level
	var stack []byte // 'p' body of a procedure, 'r' record, 'b' other
	pending := 0     // procedure headers still without their body
	bodies := 0      // procedure bodies open
	local := func() bool { return pending > 0 || bodies > 0 }
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.Kind != KWord && t.Kind != KOp {
			continue
		}
		switch t.Word {
		case "program":
			if i+1 < len(toks) && toks[i+1].Kind == KWord {
				add(Def{Name: toks[i+1].Text, Kind: "program", Line: toks[i+1].Line, Col: toks[i+1].Col})
			}
		case "procedure", "function":
			if i+1 >= len(toks) || toks[i+1].Kind != KWord {
				continue
			}
			kind := "proc"
			if t.Word == "function" {
				kind = "func"
			}
			d := Def{Name: toks[i+1].Text, Kind: kind, Line: toks[i+1].Line, Col: toks[i+1].Col}
			j := i + 2
			if j < len(toks) && toks[j].Word == "(" && toks[j].Kind == KOp {
				depth := 0
				for ; j < len(toks); j++ {
					if toks[j].Kind == KOp && toks[j].Word == "(" {
						depth++
					} else if toks[j].Kind == KOp && toks[j].Word == ")" {
						depth--
						if depth == 0 {
							break
						}
					} else if endsHeader(toks[j]) {
						break // a header never holds these words; keeps the scan linear
					}
				}
				if j < len(toks) && toks[j].Kind == KOp {
					d.Detail = signature(toks[i+2 : j+1])
				}
			}
			add(d)
			// the header ends at the next ";" outside parentheses; "forward"
			// or "extern" after it means there is no body
			for ; j < len(toks) && !(toks[j].Kind == KOp && toks[j].Word == ";") && !endsHeader(toks[j]); j++ {
			}
			if j+1 < len(toks) && (toks[j+1].Word == "forward" || toks[j+1].Word == "extern" || toks[j+1].Word == "external") {
				continue
			}
			pending++
			section = ""
		case "type", "var", "const":
			if !local() && len(stack) == 0 {
				section = t.Word
			}
		case "label":
			section = ""
		case "begin":
			if pending > 0 {
				pending--
				bodies++
				stack = append(stack, 'p')
			} else {
				stack = append(stack, 'b')
			}
			section = ""
		case "case":
			if n := len(stack); n > 0 && stack[n-1] == 'r' {
				continue // a variant part shares the end of its record
			}
			stack = append(stack, 'b')
		case "record":
			stack = append(stack, 'r')
		case "end":
			if n := len(stack); n > 0 {
				if stack[n-1] == 'p' {
					bodies--
				}
				stack = stack[:n-1]
			}
		}
		if section != "" && !local() && len(stack) == 0 && t.Kind == KWord && t.Word != section && !isSectionWord(t.Word) && startsEntry(toks, i) {
			j := i
			var names []Tok
			for ; j < len(toks) && toks[j].Kind == KWord; j++ {
				names = append(names, toks[j])
				if j+1 < len(toks) && toks[j+1].Kind == KOp && toks[j+1].Word == "," && section == "var" {
					j++
					continue
				}
				break
			}
			for _, n := range names {
				add(Def{Name: n.Text, Kind: section, Line: n.Line, Col: n.Col})
			}
			i = j
		}
	}
	return defs
}

// endsHeader says the token is a word that cannot be part of a procedure
// header: the header scans stop there instead of running to the end of the
// file.
func endsHeader(t Tok) bool {
	if t.Kind != KWord {
		return false
	}
	switch t.Word {
	case "procedure", "function", "begin", "end":
		return true
	}
	return false
}

func isSectionWord(w string) bool {
	switch w {
	case "type", "var", "const", "label", "procedure", "function", "begin", "program":
		return true
	}
	return false
}

// startsEntry says the name at i begins a declaration of a section: it
// follows the section word or a ";", and an "=" or ":" or "," follows it.
func startsEntry(toks []Tok, i int) bool {
	if i > 0 {
		p := toks[i-1]
		if !(p.Kind == KWord && isSectionWord(p.Word) || p.Kind == KOp && p.Word == ";") {
			// a name list: "a, b: integer" continues after a comma
			if !(p.Kind == KOp && p.Word == ",") {
				return false
			}
		}
	}
	if i+1 >= len(toks) {
		return false
	}
	n := toks[i+1]
	return n.Kind == KOp && (n.Word == "=" || n.Word == ":" || n.Word == ",")
}

// signature joins the tokens of a parameter list as "(a, b: integer)"; a
// longer one than 80 bytes is not kept.
func signature(ts []Tok) string {
	var b []byte
	for i, t := range ts {
		b = append(b, t.Text...)
		if len(b) > 80 {
			return ""
		}
		if i+1 < len(ts) {
			n := ts[i+1]
			if t.Kind == KOp && (t.Word == "," || t.Word == ";" || t.Word == ":") || t.Kind == KWord && n.Kind == KWord || t.Kind == KOp && t.Word == ")" && n.Kind == KWord {
				b = append(b, ' ')
			}
		}
	}
	return string(b)
}
