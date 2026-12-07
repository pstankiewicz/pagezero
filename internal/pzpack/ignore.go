package pzpack

import "strings"

// A small .gitignore reader. It follows the rules of gitignore(5) that matter
// for packing a project: comments, "!" negation, "/" anchoring, a trailing "/"
// for folders only, "*", "?", "[...]" and "**". It is hand written and
// bounded (pattern length, number of rules), so no input makes it slow.

const (
	maxIgnoreFile    = 1 << 20
	maxIgnoreRules   = 4000
	maxIgnorePattern = 512
)

type ignoreRule struct {
	segs     []string // pattern split at "/"; one element when not anchored
	negate   bool
	dirOnly  bool
	anchored bool
}

// ignoreFile holds the rules of one .gitignore; they apply below its folder.
type ignoreFile struct {
	rules []ignoreRule
}

// parseIgnore reads the text of a .gitignore (LF or CRLF).
func parseIgnore(text string) *ignoreFile {
	f := &ignoreFile{}
	for len(text) > 0 && len(f.rules) < maxIgnoreRules {
		var line string
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			line, text = text, ""
		}
		line = strings.TrimSuffix(line, "\r")
		if r, ok := parseIgnoreLine(line); ok {
			f.rules = append(f.rules, r)
		}
	}
	return f
}

func parseIgnoreLine(line string) (ignoreRule, bool) {
	var r ignoreRule
	// Trailing spaces are dropped unless escaped with a backslash.
	for len(line) > 0 && line[len(line)-1] == ' ' && !(len(line) > 1 && line[len(line)-2] == '\\') {
		line = line[:len(line)-1]
	}
	if line == "" || line[0] == '#' || len(line) > maxIgnorePattern {
		return r, false
	}
	if line[0] == '!' {
		r.negate = true
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = strings.TrimRight(line, "/")
	}
	if line == "" {
		return r, false
	}
	if strings.HasPrefix(line, "/") {
		r.anchored = true
		line = strings.TrimLeft(line, "/")
	} else if strings.Contains(line, "/") {
		r.anchored = true
	}
	if line == "" {
		return r, false
	}
	r.segs = strings.Split(line, "/")
	return r, true
}

// match reports the verdict of the file for the entry at rel (slash path
// relative to the folder of the file): ignored, and whether any rule matched.
func (f *ignoreFile) match(rel string, isDir bool, prev bool) bool {
	var segs []string
	for i := range f.rules {
		r := &f.rules[i]
		if r.dirOnly && !isDir {
			continue
		}
		var ok bool
		if r.anchored {
			if segs == nil {
				segs = strings.Split(rel, "/")
			}
			ok = matchSegs(r.segs, segs)
		} else {
			base := rel
			if j := strings.LastIndexByte(rel, '/'); j >= 0 {
				base = rel[j+1:]
			}
			ok = matchGlob(r.segs[0], base)
		}
		if ok {
			prev = !r.negate
		}
	}
	return prev
}

// matchSegs matches pattern segments (with "**") against path segments.
func matchSegs(pat, path []string) bool {
	// memo[i][j]: 0 unknown, 1 yes, 2 no
	memo := make([][]uint8, len(pat)+1)
	for i := range memo {
		memo[i] = make([]uint8, len(path)+1)
	}
	var rec func(i, j int) bool
	rec = func(i, j int) bool {
		if m := memo[i][j]; m != 0 {
			return m == 1
		}
		var res bool
		switch {
		case i == len(pat):
			res = j == len(path)
		case pat[i] == "**":
			if i == len(pat)-1 {
				res = j < len(path) // "a/**" matches what is inside a, not a
			} else {
				res = rec(i+1, j) || j < len(path) && rec(i, j+1)
			}
		case j == len(path):
			res = false
		default:
			res = matchGlob(pat[i], path[j]) && rec(i+1, j+1)
		}
		if res {
			memo[i][j] = 1
		} else {
			memo[i][j] = 2
		}
		return res
	}
	return rec(0, 0)
}

// matchGlob matches one path element against a pattern with "*", "?",
// "[...]" and backslash escapes. The "*" backtracking is the classic
// two-pointer scan, bounded by the pattern and name lengths.
func matchGlob(pattern, name string) bool {
	p, n := []rune(pattern), []rune(name)
	if len(p) > maxIgnorePattern || len(n) > 4096 {
		return false
	}
	pi, ni := 0, 0
	star, mark := -1, 0
	for ni < len(n) {
		if pi < len(p) {
			switch p[pi] {
			case '*':
				star, mark = pi, ni
				pi++
				continue
			case '?':
				pi++
				ni++
				continue
			case '[':
				if ok, adv, valid := matchClass(p[pi:], n[ni]); valid {
					if ok {
						pi += adv
						ni++
						continue
					}
					goto backtrack
				}
				if n[ni] == '[' { // an unterminated class is a plain bracket
					pi++
					ni++
					continue
				}
			case '\\':
				if pi+1 < len(p) {
					if p[pi+1] == n[ni] {
						pi += 2
						ni++
						continue
					}
					goto backtrack
				}
			default:
				if p[pi] == n[ni] {
					pi++
					ni++
					continue
				}
			}
		}
	backtrack:
		if star < 0 {
			return false
		}
		mark++
		pi, ni = star+1, mark
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// matchClass matches r against the class at the start of p ("[abc]",
// "[a-z]", "[!x]"). adv is the length of the class; valid is false when it
// has no closing bracket.
func matchClass(p []rune, r rune) (ok bool, adv int, valid bool) {
	i := 1
	neg := false
	if i < len(p) && (p[i] == '!' || p[i] == '^') {
		neg = true
		i++
	}
	first := true
	matched := false
	for i < len(p) {
		if p[i] == ']' && !first {
			return matched != neg, i + 1, true
		}
		first = false
		lo := p[i]
		if lo == '\\' && i+1 < len(p) {
			i++
			lo = p[i]
		}
		hi := lo
		if i+2 < len(p) && p[i+1] == '-' && p[i+2] != ']' {
			hi = p[i+2]
			i += 2
		}
		if r >= lo && r <= hi {
			matched = true
		}
		i++
	}
	return false, 0, false
}
