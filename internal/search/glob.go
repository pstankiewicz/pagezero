package search

import (
	"errors"
	"strings"
	"unicode/utf8"

	"pagezero/internal/project"
)

// File name filters of find in files.
//
// A filter is a list of patterns separated by commas or semicolons, for
// example `*.asm, *.inc, !build/**, !**/old`. A pattern that starts with ! is
// an exclusion. In a pattern, `*` is any run of characters except a slash, `**`
// any run including slashes, and `?` one character; a backslash is a path
// separator, as on Windows, not an escape. A pattern without a slash is
// matched against the file or folder name at any depth (`*.asm` finds every
// assembler file); a pattern with a slash is matched against the whole path
// below the project folder, written with slashes. A file is searched when it
// matches an inclusion (or there is none) and matches no exclusion; a folder
// that matches an exclusion, or the part before `/**` of one, is not entered.
// Names are compared ignoring case where the file system does.
//
// The matcher is written by hand: it keeps the set of positions in the name that
// the pattern read so far can reach, so it takes time proportional to the
// length of the pattern times the length of the name, and cannot backtrack.

// Limits of a filter.
const (
	MaxGlobSpec = 500 // bytes of the whole text
	maxGlobs    = 20  // patterns
	maxGlobPath = 4096
)

// ErrBadGlob is returned for a filter that is too long or has too many patterns.
var ErrBadGlob = errors.New("search: bad file filter")

type glob struct {
	pat     string // slashes only, no leading !
	exclude bool
	base    bool // no slash: matches names at any depth
	// dir is the pattern without a trailing /**: a folder matching it is
	// skipped as a whole (exclusions only).
	dir string
}

// Globs is a parsed file name filter. The zero value (or nil) matches every
// file.
type Globs struct {
	list    []glob
	include bool // there is at least one inclusion
	fold    bool
}

// ParseGlobs reads a filter. An empty text gives a filter that accepts all.
func ParseGlobs(spec string) (*Globs, error) {
	if len(spec) > MaxGlobSpec {
		return nil, ErrBadGlob
	}
	g := &Globs{fold: project.FoldCase()}
	for _, part := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		ge := glob{}
		if p[0] == '!' {
			ge.exclude = true
			p = strings.TrimSpace(p[1:])
		}
		p = strings.ReplaceAll(p, `\`, "/")
		p = strings.TrimPrefix(p, "./")
		p = strings.TrimPrefix(p, "/")
		if strings.HasSuffix(p, "/") {
			p += "**" // "build/" is the folder and all below it
		}
		if p == "" {
			continue
		}
		if len(g.list) >= maxGlobs {
			return nil, ErrBadGlob
		}
		ge.base = !strings.Contains(p, "/")
		ge.pat = p
		if ge.exclude {
			ge.dir = strings.TrimSuffix(p, "/**")
		} else {
			g.include = true
		}
		g.list = append(g.list, ge)
	}
	return g, nil
}

// Empty reports whether the filter accepts everything.
func (g *Globs) Empty() bool { return g == nil || len(g.list) == 0 }

// MatchFile reports whether the file at the slash path rel is to be searched.
func (g *Globs) MatchFile(rel string) bool {
	if g.Empty() {
		return true
	}
	if len(rel) > maxGlobPath {
		return false
	}
	included := !g.include
	for _, e := range g.list {
		if g.matches(e, e.pat, rel) {
			if e.exclude {
				return false
			}
			included = true
		}
	}
	return included
}

// SkipDir reports whether the folder at the slash path rel is excluded as a
// whole, so nothing in it is searched.
func (g *Globs) SkipDir(rel string) bool {
	if g.Empty() || len(rel) > maxGlobPath {
		return false
	}
	for _, e := range g.list {
		if e.exclude && g.matches(e, e.dir, rel) {
			return true
		}
	}
	return false
}

// matches compares pattern pat of e with a path; patterns without a slash look
// at the last element only.
func (g *Globs) matches(e glob, pat, rel string) bool {
	if e.base {
		if i := strings.LastIndexByte(rel, '/'); i >= 0 {
			rel = rel[i+1:]
		}
	}
	return globMatch(pat, rel, g.fold)
}

// globMatch matches name against pat. It reads the name one character at a
// time and keeps the set of pattern positions reached, so it never goes back.
func globMatch(pat, name string, fold bool) bool {
	// Tokens of the pattern.
	type tok struct {
		kind byte // 'c' a character, '?' any but /, '*' a run without /, '#' a run with /
		r    rune
	}
	var toks []tok
	for i := 0; i < len(pat); {
		switch pat[i] {
		case '*':
			if i+1 < len(pat) && pat[i+1] == '*' {
				for i < len(pat) && pat[i] == '*' {
					i++
				}
				// "**/" also matches no folder at all: a/**/b matches a/b.
				if i < len(pat) && pat[i] == '/' && (len(toks) == 0 || toks[len(toks)-1].r == '/' && toks[len(toks)-1].kind == 'c') {
					i++
					toks = append(toks, tok{kind: 'o'}) // "**/": zero or more folders
					continue
				}
				toks = append(toks, tok{kind: '#'})
				continue
			}
			toks = append(toks, tok{kind: '*'})
			i++
		case '?':
			toks = append(toks, tok{kind: '?'})
			i++
		default:
			r, w := utf8.DecodeRuneInString(pat[i:])
			toks = append(toks, tok{kind: 'c', r: foldRune(r, fold)})
			i += w
		}
	}
	// cur[i]: the first i tokens have been read. in[i]: the token i is a
	// "**/" and the name is inside one of the folders it eats.
	n := len(toks)
	cur, next := make([]bool, n+1), make([]bool, n+1)
	in, nextIn := make([]bool, n+1), make([]bool, n+1)
	closure := func(set []bool) {
		for i := 0; i < n; i++ {
			if set[i] && (toks[i].kind == '*' || toks[i].kind == '#' || toks[i].kind == 'o') {
				set[i+1] = true // a run may be empty; "**/" may eat no folder
			}
		}
	}
	cur[0] = true
	closure(cur)
	for _, r := range name {
		r = foldRune(r, fold)
		clear(next)
		clear(nextIn)
		any := false
		for i := 0; i < n; i++ {
			t := toks[i]
			if cur[i] {
				switch t.kind {
				case 'c':
					if t.r == r {
						next[i+1], any = true, true
					}
				case '?':
					if r != '/' {
						next[i+1], any = true, true
					}
				case '*':
					if r != '/' {
						next[i], next[i+1], any = true, true, true
					}
				case '#':
					next[i], next[i+1], any = true, true, true
				case 'o':
					if r != '/' {
						nextIn[i], any = true, true
					}
				}
			}
			if in[i] {
				if r != '/' {
					nextIn[i], any = true, true
				} else {
					next[i], any = true, true // a folder is eaten
				}
			}
		}
		if !any {
			return false
		}
		closure(next)
		cur, next = next, cur
		in, nextIn = nextIn, in
	}
	return cur[n]
}

func foldRune(r rune, fold bool) rune {
	if !fold {
		return r
	}
	if r >= 'A' && r <= 'Z' {
		return r + 'a' - 'A'
	}
	if r < utf8.RuneSelf {
		return r
	}
	return []rune(strings.ToLower(string(r)))[0]
}
