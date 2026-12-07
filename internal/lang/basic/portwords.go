package basic

import "strings"

// Porting help: a word of BASIC 3.5 or 7.0 in a program that is BASIC V2 is
// a variable to the C64, so the program stops with ?SYNTAX ERROR. The lint
// names the dialect(s) that have the word and, for the words that have a
// V2 way of doing the job, says what it is (a hint id; the texts are the
// messages bas_port_h_<id>).

// portHints maps a word to the hint id of its V2 equivalent and the English
// text of the hint.
var portHints = map[string]string{
	"scnclr":    "cls",
	"color":     "color",
	"graphic":   "graphic",
	"do":        "loop",
	"loop":      "loop",
	"until":     "loop",
	"while":     "loop",
	"exit":      "loop",
	"else":      "else",
	"vol":       "vol",
	"sound":     "sound",
	"joy":       "joy",
	"pot":       "pot",
	"sleep":     "sleep",
	"instr":     "instr",
	"directory": "dir",
	"catalog":   "dir",
	"dload":     "load",
	"dsave":     "save",
	"dopen":     "open",
	"dclose":    "close",
	"fast":      "fast",
	"slow":      "fast",
}

// portHintText is the English text of each hint id.
var portHintText = map[string]string{
	"cls":     "PRINT CHR$(147) clears the screen",
	"color":   "POKE 53280,c sets the border and POKE 53281,c the background (colours 0 to 15)",
	"graphic": "the C64 has no GRAPHIC: the bitmap is switched on with POKE 53265 and the screen address in 53272",
	"loop":    "build the loop from a line number, IF ... THEN and GOTO",
	"else":    "a second IF with the opposite condition does the job of ELSE",
	"vol":     "POKE 54296,n sets the SID volume (0 to 15)",
	"sound":   "POKE the SID registers from 54272 (see the SID help)",
	"joy":     "PEEK(56320) and PEEK(56321) read the joysticks (a bit is 0 when pressed)",
	"pot":     "PEEK(54297) and PEEK(54298) read the paddles",
	"sleep":   "a FOR ... NEXT delay loop, or compare with the clock TI",
	"instr":   "a FOR loop that compares MID$ finds a text inside another",
	"dir":     "LOAD \"$\",8 and LIST show the directory",
	"load":    "LOAD \"name\",8",
	"save":    "SAVE \"name\",8",
	"open":    "OPEN 1,8,2,\"name,S,W\"",
	"close":   "CLOSE 1",
	"fast":    "the C64 has one speed",
}

// portFunctions are the words that are used like a function: NAME(...). A
// plain letter run before ( is an array of BASIC V2, so the other words are
// found at the start of a statement only.
var portFunctions = map[string]bool{
	"rgr": true, "rclr": true, "rlum": true, "joy": true, "rdot": true, "dec": true,
	"hex$": true, "err$": true, "instr": true, "pot": true, "bump": true, "pen": true,
	"rsppos": true, "rsprite": true, "rspcolor": true, "xor": true, "rwindow": true, "pointer": true,
}

// machinesOf names the machines whose BASIC has the word.
func machinesOf(word string) string {
	in35 := false
	in7 := false
	if _, ok := BASIC35.Lookup(word); ok {
		in35 = true
	}
	if _, ok := BASIC7.Lookup(word); ok {
		in7 = true
	}
	switch {
	case in35 && in7:
		return "BASIC 3.5 and 7.0"
	case in35:
		return "BASIC 3.5"
	case in7:
		return "BASIC 7.0"
	}
	return ""
}

// portWords flags the words of BASIC 3.5 and 7.0 in a BASIC V2 line. The
// words that V2 has itself (PRINT, POKE) are not flagged, nor a plain
// variable that is spelled like a word (box=1, d$).
func portWords(line int, text []byte, start int, sc *lineScan) []Diagnostic {
	var out []Diagnostic
	n := len(text)
	ends := make(map[int]kwSpan, len(sc.kws))
	for _, k := range sc.kws {
		ends[k.s] = k
	}
	stmtStart := true
	for i := start; i < n; {
		c := text[i]
		switch {
		case sc.covered[i]:
			i++
			stmtStart = false
			continue
		case c == ' ' || c == '\t':
			i++
			continue
		case c == ':':
			stmtStart = true
			i++
			continue
		}
		if k, ok := ends[i]; ok {
			i = k.e
			stmtStart = k.tok == tokenThen // a statement may follow THEN
			continue
		}
		if c < 'a' || c > 'z' {
			stmtStart = false
			i++
			continue
		}
		atStmt := stmtStart
		stmtStart = false
		j := i
		for j < n && (text[j] >= 'a' && text[j] <= 'z' || text[j] >= '0' && text[j] <= '9') {
			j++
		}
		w, ok := matchPortWord(text[i:])
		if !ok || (i > start && isNameChar(text[i-1])) {
			i = j
			continue
		}
		e := i + len(w)
		k := skipSpaces(text, e)
		after := byte(0)
		if e < n {
			after = text[e]
		}
		letterAfter := after >= 'a' && after <= 'z' || after >= '0' && after <= '9'
		assigned := k < n && text[k] == '=' && !portFunctions[w]
		paren := k < n && text[k] == '('
		if letterAfter || assigned || (!atStmt && !portFunctions[w]) || (paren && !portFunctions[w] && !strings.HasSuffix(w, "(")) {
			i = j
			continue
		}
		machines := machinesOf(w)
		if hint, ok := portHints[w]; ok {
			d := newDiag(line, i, e, Warning, CodeDialectWord, "bas_port_hint", strings.ToUpper(w), machines, hint)
			d.Message = MessageText("bas_port_hint", strings.ToUpper(w), machines, portHintText[hint])
			out = append(out, d)
		} else {
			out = append(out, newDiag(line, i, e, Warning, CodeDialectWord, "bas_port_word", strings.ToUpper(w), machines))
		}
		i = e
	}
	return out
}

func isNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '$' || c == '%'
}

// matchPortWord finds the word of BASIC 3.5 or 7.0 (beyond those of V2) at
// the start of s, the longest first so that DOPEN is not DO.
func matchPortWord(s []byte) (string, bool) {
	best := ""
	for _, d := range []*Dialect{BASIC35, BASIC7} {
		if w, ok := d.matchWord(s, false); ok && w.Token > 0xcb && len(w.Text) > len(best) {
			best = w.Text
		}
	}
	return best, best != ""
}

// PortHintIDs lists the ids of the porting hints (the messages
// bas_port_h_<id>), for tests of the translations.
func PortHintIDs() []string {
	var out []string
	for id := range portHintText {
		out = append(out, id)
	}
	return out
}
