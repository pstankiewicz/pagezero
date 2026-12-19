package langedit

import (
	"strconv"
	"strings"
	"time"

	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
)

// Hinter is a Provider that has inlay hints: a short text after a source
// line (the BASIC name of a long variable, the colour a POKE sets). It reads
// only the one line, except for structured BASIC, which uses the names of the
// last compile (see Hint).
type Hinter interface {
	// Hint returns the hint of a 0-based line, "" for none.
	Hint(t Text, line int) string
}

// maxHints is how many hints one line shows.
const maxHints = 4

// sbasicHintRefresh is how soon after an edit structured BASIC is compiled
// again for the names of its hints; between the edits the older names show.
const sbasicHintRefresh = 600 * time.Millisecond

// Hint implements Hinter.
func (p *basicProv) Hint(t Text, line int) string {
	if line < 0 || line >= t.Lines() {
		return ""
	}
	b := t.Line(line, nil)
	if len(b) > MaxLineChars || len(b) == 0 {
		return ""
	}
	if n := len(b); b[n-1] == '\r' {
		b = b[:n-1]
	}
	if p.sbas {
		return p.hintSBasic(t, line, b)
	}
	d := p.dialectOf(t)
	l := basic.CrunchDialect(b, d)
	var out []string
	seen := map[string]bool{}
	// A keyword hidden in a name (SCORE is SC OR E) is the pitfall of BASIC V2:
	// say how the C64 reads it. The lint also reports it as a warning.
	for _, dg := range basic.LintDialect(b, d) {
		if dg.Code != basic.CodeKeywordName || dg.Line != 0 || dg.Col < 0 || dg.End > len(b) || dg.Col >= dg.End {
			continue
		}
		var parts []string
		for _, pc := range l.Pieces {
			if pc.Start >= dg.Col && pc.End <= dg.End {
				parts = append(parts, strings.ToUpper(string(b[pc.Start:pc.End])))
			}
		}
		if len(parts) > 1 {
			out = append(out, p.env.TF("lang_hint_tokenized", map[string]any{"Name": string(b[dg.Col:dg.End]), "Parts": strings.Join(parts, " ")}))
			seen[strings.ToLower(string(b[dg.Col:dg.End]))] = true
		}
	}
	for i, pc := range l.Pieces {
		switch pc.Kind {
		case basic.PieceVariable:
			name := string(b[pc.Start:pc.End])
			short, ok := shortName(name)
			if !ok || seen[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			out = append(out, strings.ToLower(name)+" → "+short)
		case basic.PieceKeyword:
			if pc.Value != tokPoke {
				continue
			}
			if h := p.pokeHint(b, l.Pieces, i); h != "" {
				out = append(out, h)
			}
		}
		if len(out) >= maxHints {
			break
		}
	}
	return strings.Join(out, "   ")
}

// shortName is the name BASIC V2 tells a variable by: the first two
// characters and the type suffix. ok is false for a name that is short
// already.
func shortName(name string) (string, bool) {
	suffix := ""
	if n := len(name); n > 0 && (name[n-1] == '$' || name[n-1] == '%') {
		name, suffix = name[:n-1], name[n-1:]
	}
	if i := strings.IndexByte(name, '('); i >= 0 {
		name = name[:i]
	}
	if len(name) <= 2 {
		return "", false
	}
	return strings.ToUpper(name[:2]) + suffix, true
}

// pokeHint explains "POKE 53280,5": the colour it sets. i is the index of the
// POKE piece.
func (p *basicProv) pokeHint(b []byte, ps []basic.Piece, i int) string {
	if i+3 >= len(ps) || ps[i+1].Kind != basic.PieceNumber || ps[i+3].Kind != basic.PieceNumber {
		return ""
	}
	if string(b[ps[i+2].Start:ps[i+2].End]) != "," {
		return ""
	}
	addr, err := strconv.Atoi(string(b[ps[i+1].Start:ps[i+1].End]))
	if err != nil {
		return ""
	}
	v, err := strconv.Atoi(string(b[ps[i+3].Start:ps[i+3].End]))
	if err != nil || v < 0 || v > 255 {
		return ""
	}
	name := colourName(v & 15)
	if name == "" {
		return ""
	}
	data := map[string]any{"Name": name}
	switch addr {
	case 53280:
		return p.env.TF("lang_hint_border", data)
	case 53281:
		return p.env.TF("lang_hint_background", data)
	case 646:
		return p.env.TF("lang_hint_text", data)
	}
	return ""
}

// hintSBasic shows the BASIC names the compiler gave the long names of a
// structured line. It uses the result of the last compile and compiles again
// (at most every sbasicHintRefresh) when the text changed.
func (p *basicProv) hintSBasic(t Text, line int, b []byte) string {
	if t.Len() > MaxLiveChars/4 {
		return ""
	}
	if !p.have || p.ver != t.Version() && time.Since(p.hintAt) > sbasicHintRefresh {
		p.analyse(t)
		p.hintAt = time.Now()
	}
	if p.res == nil || len(p.res.Names) == 0 {
		return ""
	}
	var out []string
	seen := map[string]bool{}
	for _, tk := range sbasic.ScanLineDialect(string(b), p.dialectOf(t)) {
		if tk.Kind != sbasic.TokName {
			continue
		}
		stem := tk.Text
		suffix := ""
		if n := len(stem); n > 0 && (stem[n-1] == '$' || stem[n-1] == '%') {
			stem, suffix = stem[:n-1], stem[n-1:]
		}
		key := strings.ToLower(stem)
		if owner := sbasLocalOwner(p.res, line+1, tk.Text); owner != "" {
			key = owner + "." + key // a parameter or local has its own name
		}
		short, ok := p.res.Names[key]
		if !ok || short == key || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tk.Text+" → "+strings.ToUpper(short)+suffix)
		if len(out) >= maxHints {
			break
		}
	}
	return strings.Join(out, "   ")
}

// VarLister is a Provider that can list the simple variables a line uses (BASIC
// V2), for the values the debugger shows after the line.
type VarLister interface {
	// LineVars returns the names of the simple variables of a 0-based line as
	// BASIC V2 tells them apart: upper case, the first two characters and the
	// type suffix ("SCORE%" is "SC%"). Arrays are left out. Each name is
	// listed once, in the order of the line.
	LineVars(t Text, line int) []string
}

// LineVars implements VarLister.
func (p *basicProv) LineVars(t Text, line int) []string {
	if p.sbas || line < 0 || line >= t.Lines() {
		return nil
	}
	b := t.Line(line, nil)
	if len(b) > MaxLineChars || len(b) == 0 {
		return nil
	}
	if n := len(b); b[n-1] == '\r' {
		b = b[:n-1]
	}
	l := basic.CrunchDialect(b, p.dialectOf(t))
	var out []string
	seen := map[string]bool{}
	for _, pc := range l.Pieces {
		if pc.Kind != basic.PieceVariable || pc.End > len(b) || pc.Start >= pc.End {
			continue
		}
		if pc.End < len(b) && b[pc.End] == '(' {
			continue // an array
		}
		name := strings.ToUpper(string(b[pc.Start:pc.End]))
		if strings.HasSuffix(name, "(") {
			continue
		}
		suffix := ""
		if n := len(name); name[n-1] == '$' || name[n-1] == '%' {
			name, suffix = name[:n-1], name[n-1:]
		}
		if len(name) > 2 {
			name = name[:2]
		}
		name += suffix
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
		if len(out) >= 8 {
			break
		}
	}
	return out
}
