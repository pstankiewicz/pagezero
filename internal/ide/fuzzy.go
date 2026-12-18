package ide

import (
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Limits of Fuzzy: a longer pattern never matches, and only the first
// maxText letters of a text are considered. They make the cost per text
// at most maxPattern*maxText steps, so a hostile input cannot make it slow.
const (
	maxPattern = 32
	maxText    = 512
)

// Fuzzy matches pattern against text, ignoring case, and scores the match:
// higher is better.
//
// The letters of the pattern must appear in order. The first one must start a
// word (the start of the text or of its last path element, the letter after a
// separator, a lower to upper case change), and each later one must start a
// word, follow the previous matched letter directly, or lie in the same word
// as it. A pattern that is a plain substring of the text always matches. So
// "spl" and "splt" find "Split Right" but "spl" does not find "Previous
// Problem", where it would have to take letters from the middle of words.
// Among the alignments allowed the best is chosen: word starts and runs of
// consecutive letters score more, gaps cost a little, and so do matches in the
// last path element. Case and the Polish diacritics are ignored. The empty pattern matches everything with score 0.
//
// The cost is at most len(pattern)*len(text) steps with both capped (see
// maxPattern and maxText). pos holds the byte offsets in text of the matched
// letters, for drawing.
func Fuzzy(pattern, text string) (score int, pos []int, ok bool) {
	if pattern == "" {
		return 0, nil, true
	}
	sc := scratchPool.Get().(*fuzzyScratch)
	defer scratchPool.Put(sc)
	return sc.match(pattern, text)
}

var scratchPool = sync.Pool{New: func() any { return new(fuzzyScratch) }}

const negInf = -1 << 28

type fuzzyScratch struct {
	pat   []rune
	txt   []rune
	off   []int // byte offset of each text letter
	start []bool
	base  []bool  // the letter is in the last path element
	word  []int32 // number of the word the letter is in
	// For each pattern letter and text letter: m is the best score with the
	// letter matched there; s the best with it matched there or before, minus
	// the gaps; w the same limited to the word of the text letter.
	m, s, w []int32
}

const (
	consecBonus = 6
	gapCost     = 1
)

func (f *fuzzyScratch) bonus(j, baseOff int) int32 {
	b := int32(1)
	if f.start[j] {
		b += 8
		if j == 0 || f.off[j] == baseOff {
			b += 2
		}
	}
	if f.base[j] {
		b += 2
	}
	return b
}

func (f *fuzzyScratch) match(pattern, text string) (int, []int, bool) {
	f.pat = f.pat[:0]
	for _, r := range pattern {
		f.pat = append(f.pat, fold(r))
		if len(f.pat) > maxPattern {
			return 0, nil, false
		}
	}
	f.txt, f.off, f.start, f.base, f.word = f.txt[:0], f.off[:0], f.start[:0], f.base[:0], f.word[:0]
	baseOff := strings.LastIndexAny(text, "/\\") + 1
	var prev rune
	wid := int32(-1)
	for off, r := range text {
		if len(f.txt) >= maxText {
			break
		}
		first := len(f.txt) == 0 || off == baseOff
		st := first || isSep(prev) || unicode.IsLower(prev) && unicode.IsUpper(r)
		if st {
			wid++
		}
		f.start = append(f.start, st)
		f.word = append(f.word, wid)
		f.base = append(f.base, off >= baseOff)
		f.txt = append(f.txt, fold(r))
		f.off = append(f.off, off)
		prev = r
	}
	m, n := len(f.pat), len(f.txt)
	if m > n {
		return 0, nil, false
	}
	// Quick reject: the letters must occur in order at all.
	for pi, ti := 0, 0; pi < m; ti++ {
		if ti == n {
			return 0, nil, false
		}
		if f.txt[ti] == f.pat[pi] {
			pi++
		}
	}
	if cap(f.m) < m*n {
		f.m, f.s, f.w = make([]int32, m*n), make([]int32, m*n), make([]int32, m*n)
	}
	M, S, W := f.m[:m*n], f.s[:m*n], f.w[:m*n]
	for i := 0; i < m; i++ {
		for j := 0; j < n; j++ {
			v := int32(negInf)
			if f.txt[j] == f.pat[i] {
				b := f.bonus(j, baseOff)
				switch {
				case i == 0:
					if f.start[j] {
						v = b
					}
				case j > 0:
					if p := M[(i-1)*n+j-1]; p > negInf {
						v = p + b + consecBonus
					}
					from := W[(i-1)*n+j-1] // the same word
					if f.start[j] {
						from = S[(i-1)*n+j-1] // anywhere before
					}
					if from > negInf && from+b > v {
						v = from + b
					}
				}
			}
			M[i*n+j] = v
			sv, wv := v, v
			if j > 0 {
				if p := S[i*n+j-1]; p > negInf && p-gapCost > sv {
					sv = p - gapCost
				}
				if p := W[i*n+j-1]; f.word[j] == f.word[j-1] && p > negInf && p-gapCost > wv {
					wv = p - gapCost
				}
			}
			S[i*n+j], W[i*n+j] = sv, wv
		}
	}
	best, bestJ := int32(negInf), -1
	for j := 0; j < n; j++ {
		if v := M[(m-1)*n+j]; v > best {
			best, bestJ = v, j
		}
	}
	// A plain substring always matches: take the best place for it.
	subJ, sub := -1, int32(negInf)
	for j := 0; j+m <= n; j++ {
		eq := true
		for k := 0; k < m; k++ {
			if f.txt[j+k] != f.pat[k] {
				eq = false
				break
			}
		}
		if !eq {
			continue
		}
		v := int32(0)
		for k := 0; k < m; k++ {
			v += f.bonus(j+k, baseOff)
			if k > 0 {
				v += consecBonus
			}
		}
		if v > sub {
			subJ, sub = j, v
		}
	}
	var pos []int
	switch {
	case subJ >= 0 && sub >= best:
		best = sub
		for k := 0; k < m; k++ {
			pos = append(pos, f.off[subJ+k])
		}
	case bestJ >= 0:
		pos = make([]int, m)
		j := bestJ
		for i := m - 1; i >= 0; i-- {
			pos[i] = f.off[j]
			if i == 0 {
				break
			}
			cur := M[i*n+j]
			b := f.bonus(j, baseOff)
			if p := M[(i-1)*n+j-1]; p > negInf && p+b+consecBonus == cur {
				j--
				continue
			}
			// Came after a gap: find where the previous letter was matched.
			want := cur - b
			for k := j - 1; k >= 0; k-- {
				if !f.start[j] && f.word[k] != f.word[j] {
					break
				}
				if v := M[(i-1)*n+k]; v > negInf && v-int32(j-1-k)*gapCost == want {
					j = k
					break
				}
			}
		}
	default:
		return 0, nil, false
	}
	score := int(best)
	// Shorter text is a tighter match.
	score -= min(utf8.RuneCountInString(text)/8, 10)
	return score, pos, true
}

// fold lower-cases a letter and drops the Polish diacritics, so "przelacz"
// finds "przełącz" and the other way round.
func fold(r rune) rune {
	r = unicode.ToLower(r)
	switch r {
	case 'ą':
		return 'a'
	case 'ć':
		return 'c'
	case 'ę':
		return 'e'
	case 'ł':
		return 'l'
	case 'ń':
		return 'n'
	case 'ó':
		return 'o'
	case 'ś':
		return 's'
	case 'ź', 'ż':
		return 'z'
	}
	return r
}

func isSep(r rune) bool {
	switch r {
	case '/', '\\', '.', '_', '-', ' ', ':':
		return true
	}
	return false
}

// Ranked is one result of RankFuzzy.
type Ranked struct {
	Index int // index in the input
	Score int
	Pos   []int
}

// RankFuzzy returns the best limit of the strings that match pattern, best
// first (ties keep the input order). With an empty pattern it returns the
// first limit strings.
func RankFuzzy(pattern string, texts []string, limit int) []Ranked {
	var out []Ranked
	for i, t := range texts {
		s, pos, ok := Fuzzy(pattern, t)
		if !ok {
			continue
		}
		if pattern == "" {
			out = append(out, Ranked{Index: i})
			if len(out) >= limit {
				return out
			}
			continue
		}
		out = append(out, Ranked{Index: i, Score: s, Pos: pos})
		// Keep memory bounded on a huge input: trim now and then.
		if len(out) >= 4*limit+64 {
			out = trimRanked(out, limit)
		}
	}
	return trimRanked(out, limit)
}

func trimRanked(r []Ranked, limit int) []Ranked {
	sort.Slice(r, func(i, j int) bool {
		if r[i].Score != r[j].Score {
			return r[i].Score > r[j].Score
		}
		return r[i].Index < r[j].Index
	})
	if len(r) > limit {
		r = r[:limit]
	}
	return r
}

// Match qualities returned by MatchQuality, best first.
const (
	QualityScattered  = iota // some letters sit in the middle of a word, apart
	QualityWordStarts        // every run of letters starts a word (an acronym)
	QualityContiguous        // the pattern is a plain substring in a word
	QualityWordPrefix        // the pattern is a plain substring that starts a word
)

// MatchQuality tells how good a match of pattern in text is, for ranking
// above the score: a plain substring (best at a word start), runs of letters
// that each start a word, or letters scattered inside words. pos are the
// offsets Fuzzy returned for the same pair. The cost is linear in the text.
func MatchQuality(pattern, text string, pos []int) int {
	pat := make([]rune, 0, 16)
	for _, r := range pattern {
		if len(pat) >= maxPattern {
			return QualityScattered
		}
		pat = append(pat, fold(r))
	}
	var txt []rune
	var start []bool
	var prev rune
	for _, r := range text {
		if len(txt) >= maxText {
			break
		}
		start = append(start, len(txt) == 0 || isSep(prev) || unicode.IsLower(prev) && unicode.IsUpper(r))
		txt = append(txt, fold(r))
		prev = r
	}
	q := QualityScattered
	for j := 0; j+len(pat) <= len(txt) && len(pat) > 0; j++ {
		eq := true
		for k, c := range pat {
			if txt[j+k] != c {
				eq = false
				break
			}
		}
		if eq {
			if start[j] {
				return QualityWordPrefix
			}
			q = QualityContiguous
		}
	}
	if q != QualityScattered {
		return q
	}
	multi := strings.ContainsAny(pattern, " \t")
	if !multi {
		// An acronym: one letter per word start, in order.
		k := 0
		for j := 0; j < len(txt) && k < len(pat); j++ {
			if start[j] && txt[j] == pat[k] {
				k++
			}
		}
		if k == len(pat) {
			return QualityWordStarts
		}
		return QualityScattered
	}
	// With a space in the pattern ("ed fi") each token may be several
	// letters from a word start. Matched separators are not letters.
	startAt := make(map[int]bool, len(start))
	off := 0
	i := 0
	for _, r := range text {
		if i >= len(start) {
			break
		}
		if start[i] {
			startAt[off] = true
		}
		off += utf8.RuneLen(r)
		i++
	}
	for n, p := range pos {
		r, _ := utf8.DecodeRuneInString(text[p:])
		if isSep(r) {
			continue
		}
		if n > 0 && p == pos[n-1]+runeLenAt(text, pos[n-1]) {
			continue
		}
		if !startAt[p] {
			return QualityScattered
		}
	}
	return QualityWordStarts
}

func runeLenAt(s string, off int) int {
	_, n := utf8.DecodeRuneInString(s[off:])
	return n
}
