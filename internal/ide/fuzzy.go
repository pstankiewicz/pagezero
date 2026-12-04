package ide

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Fuzzy matches pattern as a subsequence of text, ignoring case, and scores
// the match: higher is better. It makes one greedy pass over text, so the
// cost is linear in len(text) and a hostile pattern cannot make it slower.
// Matches at the start of a word, after a separator or a case change, and
// runs of consecutive letters score more, and so do matches in the last path
// element. The empty pattern matches everything with score 0.
//
// pos holds the byte offsets in text of the matched letters, for drawing.
func Fuzzy(pattern, text string) (score int, pos []int, ok bool) {
	if pattern == "" {
		return 0, nil, true
	}
	pat := []rune(strings.ToLower(pattern))
	base := strings.LastIndexAny(text, "/\\") + 1
	pi := 0
	prevMatch := -2 // index (in runes) of the previous matched letter
	var prev rune
	i := 0
	for off, r := range text {
		if pi < len(pat) && unicode.ToLower(r) == pat[pi] {
			s := 1
			switch {
			case i == 0 || off == base:
				s += 8
			case isSep(prev):
				s += 6
			case unicode.IsLower(prev) && unicode.IsUpper(r):
				s += 5
			}
			if prevMatch == i-1 {
				s += 5
			}
			if off >= base {
				s += 2
			}
			score += s
			pos = append(pos, off)
			prevMatch = i
			pi++
		}
		prev = r
		i++
	}
	if pi < len(pat) {
		return 0, nil, false
	}
	// Shorter text is a tighter match.
	score -= min(utf8.RuneCountInString(text)/8, 10)
	return score, pos, true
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
