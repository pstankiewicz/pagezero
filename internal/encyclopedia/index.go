package encyclopedia

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"pagezero/internal/m6502"
)

// The search index is an inverted index built when the catalogue is loaded:
// every word of the titles, summaries, tags, text and code points to the
// entries that have it, with a weight that says where it was found. Words
// are lower case with the Polish diacritics folded (ł is l, ż is z), so
// "zrodlo" finds "źródło". Addresses are kept as "$d012" whatever way they
// were written ($D012, d012 in a query, 53266). Everything is a linear scan
// of the text; no regular expressions.

// Weights of the places a word is found.
const (
	wTitle    = 20
	wTag      = 12
	wMeta     = 10 // the entry's addresses and mnemonics
	wSummary  = 6
	wHeading  = 4
	wText     = 2
	wCode     = 1
	maxRange  = 256 // addresses of a range that are indexed one by one
	minPrefix = 2   // the last word of a query matches as a prefix from this length
)

type posting struct {
	entry int
	score int
}

// Index maps words to entries.
type Index struct {
	words map[string][]posting
	keys  []string // sorted, for prefix search
}

// Hit is a search result.
type Hit struct {
	Entry *Entry
	Score int
}

// foldRune lowers a rune and folds the Polish letters with diacritics to
// their base letters.
func foldRune(r rune) rune {
	switch r {
	case 'ą', 'Ą':
		return 'a'
	case 'ć', 'Ć':
		return 'c'
	case 'ę', 'Ę':
		return 'e'
	case 'ł', 'Ł':
		return 'l'
	case 'ń', 'Ń':
		return 'n'
	case 'ó', 'Ó':
		return 'o'
	case 'ś', 'Ś':
		return 's'
	case 'ź', 'Ź', 'ż', 'Ż':
		return 'z'
	}
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}
	return unicode.ToLower(r)
}

// Fold lowers a text and folds its Polish diacritics.
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(foldRune(r))
	}
	return b.String()
}

func isWordRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '$' || r >= utf8.RuneSelf && unicode.IsLetter(r)
}

// Words splits a text into folded words. A word may start with "$" (an
// address); "-" and "_" split words. Words of one letter are left out.
func Words(s string) []string {
	var out []string
	var b strings.Builder
	emit := func() {
		if b.Len() > 0 {
			if w := normWord(b.String()); w != "" {
				out = append(out, w)
			}
			b.Reset()
		}
	}
	for _, r := range s {
		r = foldRune(r)
		if r == '$' && b.Len() > 0 {
			emit()
		}
		if isWordRune(r) {
			b.WriteRune(r)
		} else {
			emit()
		}
	}
	emit()
	return out
}

// normWord makes the indexed form of a word: an address "$xxxx" with four
// hex digits (a "$" with no hex digits after it is dropped), the word itself
// otherwise. Words of one character are dropped.
func normWord(w string) string {
	if strings.HasPrefix(w, "$") {
		h := w[1:]
		if h == "" || len(h) > 4 || !isHex(h) {
			if h == "" {
				return ""
			}
			return normWord(h)
		}
		return "$" + strings.Repeat("0", 4-len(h)) + h
	}
	if len(w) < 2 {
		return ""
	}
	return w
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func addrWord(a int) string {
	const hx = "0123456789abcdef"
	return string([]byte{'$', hx[a>>12&15], hx[a>>8&15], hx[a>>4&15], hx[a&15]})
}

// buildIndex indexes the entries.
func buildIndex(es []*Entry) *Index {
	ix := &Index{words: map[string][]posting{}}
	for i, e := range es {
		scores := map[string]int{}
		add := func(text string, w int) {
			for _, word := range Words(text) {
				scores[word] += w
			}
		}
		add(e.ID, wTitle)
		add(e.Title.EN, wTitle)
		add(e.Title.PL, wTitle)
		for _, t := range e.Tags {
			add(t, wTag)
		}
		for _, r := range e.Addresses {
			n := int(r.Hi) - int(r.Lo)
			if n >= maxRange {
				scores[addrWord(int(r.Lo))] += wMeta
				scores[addrWord(int(r.Hi))] += wMeta
				continue
			}
			for a := int(r.Lo); a <= int(r.Hi); a++ {
				scores[addrWord(a)] += wMeta
			}
		}
		for _, m := range e.Mnemonics {
			scores[m] += wMeta
		}
		add(e.Summary.EN, wSummary)
		add(e.Summary.PL, wSummary)
		for _, sec := range Sections {
			for _, txt := range []string{e.Text[sec].EN, e.Text[sec].PL} {
				for _, line := range strings.Split(txt, "\n") {
					t := strings.TrimSpace(line)
					switch {
					case strings.HasPrefix(t, "@"):
					case strings.HasPrefix(t, "###"):
						add(stripLinks(t), wHeading)
					default:
						add(stripLinks(t), wText)
					}
				}
			}
		}
		for _, r := range e.Evolution {
			add(r.Label.EN, wText)
			add(r.Label.PL, wText)
		}
		for _, st := range e.Steps {
			src, _ := st.File(MainFile)
			indexCode(string(src), scores)
		}
		for w, sc := range scores {
			ix.words[w] = append(ix.words[w], posting{entry: i, score: sc})
		}
	}
	ix.keys = make([]string, 0, len(ix.words))
	for k := range ix.words {
		ix.keys = append(ix.keys, k)
	}
	sort.Strings(ix.keys)
	return ix
}

// stripLinks drops the brackets of [[id]] links (the ID is indexed as words).
func stripLinks(s string) string {
	if !strings.Contains(s, "[[") {
		return s
	}
	return strings.NewReplacer("[[", " ", "]]", " ").Replace(s)
}

// indexCode adds the mnemonics and the addresses of a source, and the words
// of its comments, with the weight of code. Mnemonics of the 6502 are only
// taken where they are instructions (the first word after a label).
func indexCode(src string, scores map[string]int) {
	for _, line := range strings.Split(src, "\n") {
		code, comment, _ := strings.Cut(line, ";")
		ws := Words(code)
		for j, w := range ws {
			switch {
			case strings.HasPrefix(w, "$"):
				scores[w] += wCode
			case j < 2 && m6502.IsMnemonic(w):
				scores[w] += wCode
			}
		}
		for _, w := range Words(comment) {
			scores[w] += wCode
		}
	}
}

// queryWord is the address form of a word of a query: a decimal or hex
// number in the forms people type for an address ("53266", "d012",
// "0xd012") is also searched as "$xxxx". Other words come back as they are.
func queryWord(w string) string {
	if strings.HasPrefix(w, "$") {
		return w
	}
	if len(w) >= 4 && len(w) <= 5 && isDigits(w) {
		if a, ok := ParseAddress(w); ok {
			return addrWord(a)
		}
	}
	if strings.HasPrefix(w, "0x") && len(w) > 2 && len(w) <= 6 && isHex(w[2:]) {
		a, _ := ParseAddress(w)
		return addrWord(a)
	}
	if len(w) == 4 && isHex(w) && !isDigits(w) && hasDigit(w) {
		return "$" + w // d012
	}
	return w
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

func hasDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			return true
		}
	}
	return false
}

// lookup returns the scores of the entries that have the word; with prefix
// the entries of every indexed word that starts with it (an exact match
// counts double).
func (ix *Index) lookup(w string, prefix bool) map[int]int {
	out := map[int]int{}
	for _, p := range ix.words[w] {
		out[p.entry] += 2 * p.score
	}
	if !prefix || len(w) < minPrefix {
		return out
	}
	i := sort.SearchStrings(ix.keys, w)
	for ; i < len(ix.keys) && strings.HasPrefix(ix.keys[i], w); i++ {
		if ix.keys[i] == w {
			continue
		}
		for _, p := range ix.words[ix.keys[i]] {
			out[p.entry] += p.score
		}
	}
	return out
}

// Search finds the entries that have every word of the query (the last one
// also as the start of a longer word, for searching while typing), best
// first. An empty query finds nothing.
func (c *Catalogue) Search(query string) []Hit {
	words := Words(query)
	if len(words) == 0 {
		return nil
	}
	var total map[int]int
	for i, w := range words {
		last := i == len(words)-1
		got := c.index.lookup(w, last)
		if a := queryWord(w); a != w {
			// 53266 or d012: the address too, and the number as written
			for e, sc := range c.index.lookup(a, last) {
				got[e] += sc
			}
		}
		if total == nil {
			total = got
			continue
		}
		for e := range total {
			if s, ok := got[e]; ok {
				total[e] += s
			} else {
				delete(total, e)
			}
		}
	}
	out := make([]Hit, 0, len(total))
	for e, s := range total {
		out = append(out, Hit{Entry: c.entries[e], Score: s})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Entry.Order < out[j].Entry.Order
	})
	return out
}
