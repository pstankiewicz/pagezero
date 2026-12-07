package sbasic

import (
	"strings"
	"sync"

	"pagezero/internal/lang/basic"
)

// A dialect (Simons' BASIC, TSB) adds keywords to BASIC V2. In structured
// BASIC they are found by the scanner like the V2 keywords, including the
// ones of two words ("on error", "end proc"). The words that are also words
// of structured BASIC (loop, until, exit, else, call, do, and the two word
// "end loop") belong to structured BASIC then: they are lowered to IF and
// GOTO as always.
type dialectInfo struct {
	single map[string]bool     // one word keywords, with their "(" or "!" ending
	multi  map[string][]string // first word -> the words that have more ("on" -> "on error", "on key")
	two    map[string]bool     // keywords of two letters: they cannot be variable names
}

var (
	infoMu    sync.Mutex
	infoCache = map[*basic.Dialect]*dialectInfo{}
)

// infoFor returns the keyword sets of a dialect; nil for BASIC V2.
func infoFor(d *basic.Dialect) *dialectInfo {
	if d.IsV2() {
		return nil
	}
	infoMu.Lock()
	defer infoMu.Unlock()
	if in, ok := infoCache[d]; ok {
		return in
	}
	in := &dialectInfo{single: map[string]bool{}, multi: map[string][]string{}, two: map[string]bool{}}
	for _, w := range d.Words() {
		if len(w.Text) == 2 {
			in.two[w.Text] = true // the dialect's tokenizer would take it out of a variable name
		}
		if !DialectWordUsable(w.Text) {
			continue
		}
		if i := strings.IndexByte(w.Text, ' '); i > 0 {
			in.multi[w.Text[:i]] = append(in.multi[w.Text[:i]], w.Text)
			continue
		}
		in.single[w.Text] = true
	}
	infoCache[d] = in
	return in
}

// DialectWordUsable reports whether a keyword of a dialect can be used in
// structured BASIC: not when one of its words is a word of structured BASIC.
func DialectWordUsable(text string) bool {
	for _, p := range strings.Split(text, " ") {
		if reserved[strings.TrimRight(p, "(!")] {
			return false
		}
	}
	return true
}

// multiWord finds a two (or more) word keyword of the dialect that starts
// with the word low ending at j in src. It returns the keyword and the
// column after it.
func (in *dialectInfo) multiWord(src string, low string, j int) (string, int) {
	for _, full := range in.multi[low] {
		rest := full[len(low)+1:]
		k := j
		for k < len(src) && (src[k] == ' ' || src[k] == '\t') {
			k++
		}
		if k == j || len(src)-k < len(rest) {
			continue
		}
		if strings.EqualFold(src[k:k+len(rest)], rest) && (k+len(rest) >= len(src) || !isIdent(src[k+len(rest)])) {
			return full, k + len(rest)
		}
	}
	return "", 0
}
