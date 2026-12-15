package ide

import (
	"errors"
	"path/filepath"
	"strings"

	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
)

// Why a BASIC rename is refused, besides the errors of symrename.go.
var (
	ErrRenameDialect  = errors.New("rename: the BASIC dialect is not supported")
	ErrRenameReserved = errors.New("rename: a reserved variable")
	ErrRenameKeyword  = errors.New("rename: the name holds a BASIC keyword")
	ErrRenameMerges   = errors.New("rename: the new name would merge with the text next to it")
	// ErrRenameSigChars: in BASIC 65 it is not certain how many characters
	// of a name count, and two names differ only after the second.
	ErrRenameSigChars = errors.New("rename: not certain whether these BASIC names are the same variable")
	// ErrRenameUnsure: a name that may be a literal or a label.
	ErrRenameUnsure = errors.New("rename: a name that may not be a variable")
)

// maxBasicName is the longest name a rename accepts.
const maxBasicName = 20

type basicSpan struct {
	a, b int
	text string
}

// basicPlan is the BASIC part of a RenamePlan: the byte ranges to change in
// each file and the dialect they were read with.
type basicPlan struct {
	spans map[string][]basicSpan
	dia   *basic.Dialect
	key   string
}

// BasicRenameDialect is the dialect of the BASIC file rel (a #dialect line
// counts), and whether Rename Symbol can tell its variables apart.
func BasicRenameDialect(rel string, data []byte, m machine.Profile) (*basic.Dialect, bool) {
	d := basic.ResolveDialect(data, basic.DialectForMachine(rel, m))
	return d, basic.RenameDialect(d)
}

// PlanBasicRename plans the rename of the BASIC variable at byte offset off of
// the file from (one of srcs). It changes every use of the variable's
// identity (first two characters, type suffix, array or not) in the files of
// the same dialect. An empty new only finds the uses. It changes nothing.
func PlanBasicRename(x *SymbolIndex, srcs []RefSource, from string, m machine.Profile, off int, new string) (*RenamePlan, error) {
	root := x.Root()
	type file struct {
		rel  string
		data []byte
		dia  *basic.Dialect
		occ  []basic.VarOcc
	}
	var files []file
	var dia *basic.Dialect
	var cur *basic.VarOcc
	curFile := -1
	for _, src := range srcs {
		b := src.Data
		if b == nil {
			if !safeRel(src.Rel) {
				continue
			}
			var ok bool
			if b, ok = readLimited(filepath.Join(root, filepath.FromSlash(src.Rel))); !ok {
				continue
			}
		}
		isFrom := foldKey(src.Rel) == foldKey(from)
		d, ok := BasicRenameDialect(src.Rel, b, m)
		if isFrom {
			if !ok {
				return nil, ErrRenameDialect
			}
			dia = d
		} else if !ok {
			continue
		}
		files = append(files, file{rel: src.Rel, data: b, dia: d, occ: basic.ScanVars(b, d)})
		if isFrom {
			curFile = len(files) - 1
		}
	}
	if curFile < 0 {
		return nil, ErrRenameUnknown
	}
	for i := range files[curFile].occ {
		o := &files[curFile].occ[i]
		if o.Start <= off && off <= o.End {
			cur = o
			break
		}
	}
	if cur == nil {
		return nil, ErrRenameUnknown
	}
	key, old := cur.Key, cur.Name
	if cur.Doubt {
		return nil, ErrRenameUnsure
	}
	if basic.ReservedVarIn(dia, cur.Short) {
		return nil, ErrRenameReserved
	}
	suffix, array, fn := cur.Suffix, cur.Array, cur.Fn
	var newKey, newShort string
	if new != "" {
		if err := checkBasicName(dia, new); err != nil {
			return nil, err
		}
		if strings.EqualFold(old, new) {
			return nil, ErrRenameSame
		}
		newKey = basic.VarKeyIn(dia, new, suffix, array, fn)
		newShort = basic.VarKey(new, suffix, array, fn)
		if basic.ReservedVarIn(dia, newShort) {
			return nil, ErrRenameReserved
		}
	}
	p := &RenamePlan{Old: old, New: new, Lang: "basic", basic: &basicPlan{spans: map[string][]basicSpan{}, dia: dia, key: key}}
	seen := map[string]bool{strings.ToUpper(old): true}
	for _, f := range files {
		if f.dia != dia {
			continue
		}
		var spans []basicSpan
		for _, o := range f.occ {
			if o.Doubt && (o.Short == cur.Short || o.Short == newShort) {
				return nil, ErrRenameUnsure
			}
			if dia == basic.BASIC65 {
				// BASIC 65: names that agree on two characters but not
				// whole may or may not be one variable.
				if (o.Short == cur.Short && o.Key != key) || (new != "" && o.Short == newShort && o.Key != newKey && o.Key != key) {
					return nil, ErrRenameSigChars
				}
			}
			if new != "" && o.Key == newKey && newKey != key {
				return nil, ErrRenameExists
			}
			if o.Key != key {
				continue
			}
			if u := strings.ToUpper(o.Name); !seen[u] {
				seen[u] = true
				p.Aliases = append(p.Aliases, o.Name)
			}
			spans = append(spans, basicSpan{o.Start, o.End, string(f.data[o.Start:o.End])})
			if len(p.Refs) >= MaxWordRefs {
				return nil, ErrRenameTooMany
			}
			p.Refs = append(p.Refs, WordRef{File: f.rel, Line: o.Line, Col: o.Col, Text: cutRefText(lineAt(f.data, o.Start))})
		}
		if len(spans) == 0 {
			continue
		}
		p.Files = append(p.Files, f.rel)
		p.basic.spans[f.rel] = spans
		if new != "" {
			if !basicRewriteHolds(f.data, f.occ, spans, new, key, newKey, dia) {
				return nil, ErrRenameMerges
			}
		}
	}
	if len(p.Refs) == 0 {
		return nil, ErrRenameUnknown
	}
	return p, nil
}

// lineAt is the source line that holds offset off.
func lineAt(data []byte, off int) []byte {
	a, b := off, off
	for a > 0 && data[a-1] != '\n' {
		a--
	}
	for b < len(data) && data[b] != '\n' && data[b] != '\r' {
		b++
	}
	return data[a:b]
}

// checkBasicName says name can be a BASIC variable name: a letter, then
// letters and digits, and no keyword inside (the ROM would split it there).
func checkBasicName(d *basic.Dialect, name string) error {
	if name == "" || len(name) > maxBasicName {
		return ErrRenameBadName
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !letter && !(c >= '0' && c <= '9' && i > 0) {
			return ErrRenameBadName
		}
	}
	if _, bad := basic.KeywordIn(d, name); bad {
		return ErrRenameKeyword
	}
	return nil
}

// basicRewriteHolds applies the rename to data in memory and reads it again:
// every name must keep its place, the renamed ones with the new identity.
// It catches a new name that runs into the text next to it and so is read as
// a keyword or another name.
func basicRewriteHolds(data []byte, occ []basic.VarOcc, spans []basicSpan, new, key, newKey string, d *basic.Dialect) bool {
	out := make([]byte, 0, len(data)+len(spans)*len(new))
	pos := 0
	for _, s := range spans {
		out = append(out, data[pos:s.a]...)
		out = append(out, new...)
		pos = s.b
	}
	out = append(out, data[pos:]...)
	again := basic.ScanVars(out, d)
	if len(again) != len(occ) {
		return false
	}
	for i, o := range occ {
		want := o.Key
		if want == key {
			want = newKey
		}
		if again[i].Key != want || again[i].Line != o.Line {
			return false
		}
	}
	return true
}

// check turns the planned uses of one file into byte ranges of data. It
// fails when the text of any of them changed since the search.
func (b *basicPlan) check(file string, data []byte) ([][2]int, bool) {
	sp := b.spans[file]
	out := make([][2]int, 0, len(sp))
	for _, s := range sp {
		if s.b > len(data) || string(data[s.a:s.b]) != s.text {
			return nil, false
		}
		out = append(out, [2]int{s.a, s.b})
	}
	return out, true
}
