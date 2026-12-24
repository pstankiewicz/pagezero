package search

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"pagezero/internal/editor/document"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/walkguard"
)

// Limits of find in files.
const (
	MaxFileSize    = 2 << 20            // larger files are skipped
	MaxFiles       = 20000              // files looked at
	MaxDepth       = walkguard.MaxDepth // folder depth below the root
	MaxFileMatches = 1000               // matches listed per file
	MaxTotalHits   = 5000               // matches listed in all
	maxLineText    = 240                // bytes of the line shown for a match
	binaryProbe    = 8000               // bytes looked at to tell a binary file
	maxFileSpans   = 20000              // matches counted per file
)

// EOL is the line ending style of a file.
type EOL uint8

const (
	LF EOL = iota
	CRLF
	CR
	Mixed // more than one style; such a file is searched but never rewritten
)

// Hit is one match in a file.
type Hit struct {
	Line  int // 1-based
	Col   int // 1-based byte column in the LF-normalised line
	Start int // offsets in the LF-normalised text
	End   int
	// Text is the line (cut when very long) and Lo, Hi the match in it.
	Text   string
	Lo, Hi int
	// Preview is Text with the match replaced, when a replacement was given.
	Preview string
}

// FileResult is the matches of one file.
type FileResult struct {
	Rel   string // slash path relative to the root
	Path  string // absolute path
	Hits  []Hit
	Total int // matches in the file, also those beyond MaxFileMatches
	// Capped says there are more matches than Total counts.
	Capped bool
	EOL    EOL
	// Doc is 1 + the index in FilesOptions.Open of the open document of the
	// file, 0 for none. With an open document that has unsaved text, the
	// hits are in that text.
	Doc int
}

// Stats says what a search looked at.
type Stats struct {
	Files          int  // files read
	Matches        int  // matches listed
	SkippedBinary  int  // binary files left out
	SkippedLarge   int  // files over MaxFileSize left out
	SkippedUnread  int  // files that could not be read
	Truncated      bool // a limit stopped the search
	Refused        bool // the root is a home folder or a disk root: not searched
	Done           bool
	Err            error
	MixedEOLInList int // listed files that mix line endings (not rewritten)
}

// FilesOptions are the arguments of Start.
type FilesOptions struct {
	Root string
	// Skip lists absolute folders that are not entered (the build output).
	Skip map[string]bool
	// Template, when set, adds a preview of the replacement to each hit.
	Template *Template
	// Globs limits which files are searched (see ParseGlobs); nil for all.
	Globs *Globs
	// Open lists the documents open in the editor. A file of one of them is
	// reported with its Doc, and searched in its Text when that is set.
	Open []OpenDoc
}

// OpenDoc is a document open in the editor, for FilesOptions.Open.
type OpenDoc struct {
	Path string // absolute
	// Text is the unsaved text of the document (LF line breaks), searched
	// instead of its file; nil when the document holds what the file does.
	Text []byte
}

// docIndex finds the open document of a file of the walk: by path, and for
// a document whose path is not below the root as written (a linked
// folder), by file identity. It is built and used by the search goroutine.
type docIndex struct {
	keys     map[string]int
	unplaced []int // documents found by identity only
	infos    []os.FileInfo
}

// pathKey is the key of a path: cleaned, and folded to lower case where the
// file system ignores case (the same rule as ide.PathKey).
func pathKey(p string) string {
	p = filepath.Clean(p)
	if project.FoldCase() {
		return strings.ToLower(p)
	}
	return p
}

func newDocIndex(root string, open []OpenDoc) *docIndex {
	x := &docIndex{keys: make(map[string]int, len(open))}
	rk := pathKey(root) + string(filepath.Separator)
	for i, d := range open {
		if d.Path == "" {
			continue
		}
		k := pathKey(d.Path)
		x.keys[k] = i
		if !strings.HasPrefix(k, rk) {
			if st, err := os.Stat(d.Path); err == nil {
				x.unplaced = append(x.unplaced, i)
				x.infos = append(x.infos, st)
			}
		}
	}
	return x
}

// find returns the index of the open document of file p (entry de), or -1.
func (x *docIndex) find(p string, de fs.DirEntry) int {
	if i, ok := x.keys[pathKey(p)]; ok {
		return i
	}
	if len(x.unplaced) == 0 {
		return -1
	}
	st, err := de.Info()
	if err != nil {
		return -1
	}
	for j, i := range x.unplaced {
		if os.SameFile(st, x.infos[j]) {
			return i
		}
	}
	return -1
}

// Run is a search in progress. It runs in its own goroutine and can be read
// at any time.
type Run struct {
	mu     sync.Mutex
	files  []FileResult
	stats  Stats
	cancel context.CancelFunc
	seq    int
}

// Start searches the files below opts.Root for the matcher. It returns at once;
// wake is called (from another goroutine) when results were added and when the
// search is done. Folders are walked breadth-first without following symbolic
// links, so no path leaves the root.
func Start(m *Matcher, opts FilesOptions, wake func()) *Run {
	ctx, cancel := context.WithCancel(context.Background())
	r := &Run{cancel: cancel}
	go func() {
		defer func() {
			_ = recover() // a bug here must not take the IDE down
			r.mu.Lock()
			r.stats.Done = true
			r.mu.Unlock()
			cancel()
			if wake != nil {
				wake()
			}
		}()
		r.walk(ctx, m, opts, wake)
	}()
	return r
}

// Cancel stops the search. Results found so far stay readable.
func (r *Run) Cancel() { r.cancel() }

// Snapshot returns the results so far (the slice must not be changed) and a
// number that changes when they do.
func (r *Run) Snapshot() (files []FileResult, st Stats, seq int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.files, r.stats, r.seq
}

func (r *Run) walk(ctx context.Context, m *Matcher, opts FilesOptions, wake func()) {
	type item struct {
		dir   string
		depth int
	}
	root := filepath.Clean(opts.Root)
	if walkguard.Refused(root) {
		r.mu.Lock()
		r.stats.Refused = true
		r.mu.Unlock()
		return
	}
	queue := []item{{root, 0}}
	seen := 0
	docs := newDocIndex(root, opts.Open)
	for dirs := 0; len(queue) > 0; dirs++ {
		if ctx.Err() != nil {
			return
		}
		if dirs >= walkguard.MaxDirs {
			r.mu.Lock()
			r.stats.Truncated = true
			r.mu.Unlock()
			return
		}
		it := queue[0]
		queue = queue[1:]
		des, err := os.ReadDir(it.dir)
		if err != nil {
			continue
		}
		for _, de := range des {
			if ctx.Err() != nil {
				return
			}
			name := de.Name()
			p := filepath.Join(it.dir, name)
			switch {
			case de.Type()&fs.ModeSymlink != 0:
				continue // a link may lead out of the root
			case de.IsDir():
				if walkguard.SkipTree[name] || opts.Skip[p] || it.depth+1 > MaxDepth || walkguard.Skip(root, p) {
					continue
				}
				if rel, err := filepath.Rel(root, p); err == nil && opts.Globs.SkipDir(filepath.ToSlash(rel)) {
					continue
				}
				queue = append(queue, item{p, it.depth + 1})
			case !de.Type().IsRegular():
				continue
			case fsutil.IsLeftoverName(name):
				continue // a hidden temp or backup of the safe writer
			default:
				if !opts.Globs.Empty() {
					if rel, err := filepath.Rel(root, p); err != nil || !opts.Globs.MatchFile(filepath.ToSlash(rel)) {
						continue
					}
				}
				seen++
				if seen > MaxFiles {
					r.mu.Lock()
					r.stats.Truncated = true
					r.mu.Unlock()
					return
				}
				if !r.file(ctx, m, opts, root, p, docs.find(p, de)) {
					return
				}
				if wake != nil && seen%64 == 0 {
					wake()
				}
			}
		}
	}
}

// file searches one file, through open document doc (-1 for none); false
// stops the search (a limit was reached).
func (r *Run) file(ctx context.Context, m *Matcher, opts FilesOptions, root, p string, doc int) bool {
	var data []byte
	status := readOK
	switch {
	case doc >= 0 && opts.Open[doc].Text != nil:
		if data = opts.Open[doc].Text; len(data) > MaxFileSize {
			status = readLarge
		}
	default:
		data, status = readText(p)
	}
	r.mu.Lock()
	switch status {
	case readBinary:
		r.stats.SkippedBinary++
	case readLarge:
		r.stats.SkippedLarge++
	case readFailed:
		r.stats.SkippedUnread++
	default:
		r.stats.Files++
	}
	r.mu.Unlock()
	if status != readOK {
		return true
	}
	text, eol := Normalize(data)
	spans, more := m.FindAll(text, maxFileSpans)
	if len(spans) == 0 {
		return true
	}
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return true
	}
	fr := FileResult{Rel: filepath.ToSlash(rel), Path: p, Total: len(spans), Capped: more, EOL: eol, Doc: doc + 1}
	line, lineAt := 1, 0 // the line of lineAt: newlines before it
	for i, sp := range spans {
		if i >= MaxFileMatches {
			break
		}
		line += bytes.Count(text[lineAt:sp.Start], []byte{'\n'})
		lineAt = sp.Start
		fr.Hits = append(fr.Hits, makeHit(text, sp, line, opts.Template))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if left := MaxTotalHits - r.stats.Matches; len(fr.Hits) > left {
		fr.Hits = fr.Hits[:left]
		r.stats.Truncated = true
	}
	// Keep the list sorted by path (the walk is breadth-first). Snapshots
	// share the slice, so it is copied.
	key := strings.ToLower(fr.Rel)
	i := sort.Search(len(r.files), func(i int) bool { return strings.ToLower(r.files[i].Rel) > key })
	files := make([]FileResult, 0, len(r.files)+1)
	files = append(append(append(files, r.files[:i]...), fr), r.files[i:]...)
	r.files = files
	r.stats.Matches += len(fr.Hits)
	if eol == Mixed {
		r.stats.MixedEOLInList++
	}
	r.seq++
	if r.stats.Matches >= MaxTotalHits {
		r.stats.Truncated = true
		return false
	}
	return ctx.Err() == nil
}

// makeHit describes the match sp, which is on the given line, for the list.
func makeHit(text []byte, sp Span, line int, t *Template) Hit {
	ls := bytes.LastIndexByte(text[:sp.Start], '\n') + 1
	le := len(text)
	if i := bytes.IndexByte(text[sp.Start:], '\n'); i >= 0 {
		le = sp.Start + i
	}
	h := Hit{Line: line, Col: sp.Start - ls + 1, Start: sp.Start, End: sp.End}
	// A long line is cut around the match.
	from, to := ls, le
	if to-from > maxLineText {
		from = max(ls, sp.Start-maxLineText/3)
		to = min(le, from+maxLineText)
		for from < sp.Start && !utf8.RuneStart(text[from]) {
			from++
		}
		for to < le && !utf8.RuneStart(text[to]) {
			to--
		}
	}
	mEnd := min(sp.End, le)
	h.Text = string(text[from:to])
	h.Lo = min(sp.Start-from, len(h.Text))
	h.Hi = min(max(mEnd-from, h.Lo), len(h.Text))
	if t != nil {
		if repl, ok := t.ReplaceAt(text, sp.Start, sp.End); ok {
			if i := bytes.IndexByte(repl, '\n'); i >= 0 {
				repl = append(repl[:i:i], "…"...)
			}
			h.Preview = string(text[from:sp.Start]) + string(repl) + string(text[mEnd:to])
		}
	}
	return h
}

// ---- reading files ----

type readStatus int

const (
	readOK readStatus = iota
	readBinary
	readLarge
	readFailed
)

// readText reads a regular file up to MaxFileSize. A file with a NUL byte near
// the start is binary.
func readText(p string) ([]byte, readStatus) {
	f, err := fsutil.OpenRegular(p)
	if err != nil {
		return nil, readFailed
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, readFailed
	}
	if st.Size() > MaxFileSize {
		return nil, readLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, readFailed
	}
	if len(data) > MaxFileSize {
		return nil, readLarge
	}
	if bytes.IndexByte(data[:min(len(data), binaryProbe)], 0) >= 0 {
		return nil, readBinary
	}
	return data, readOK
}

// Normalize converts CRLF and lone CR to LF and says which style the file
// used (Mixed for more than one). Text without CR is returned as it is.
func Normalize(data []byte) ([]byte, EOL) {
	if bytes.IndexByte(data, '\r') < 0 {
		return data, LF
	}
	out := make([]byte, 0, len(data))
	var nLF, nCRLF, nCR int
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c == '\r' && i+1 < len(data) && data[i+1] == '\n':
			nCRLF++
			i++
			out = append(out, '\n')
		case c == '\r':
			nCR++
			out = append(out, '\n')
		case c == '\n':
			nLF++
			out = append(out, '\n')
		default:
			out = append(out, c)
		}
	}
	kinds := 0
	for _, n := range []int{nLF, nCRLF, nCR} {
		if n > 0 {
			kinds++
		}
	}
	switch {
	case kinds > 1:
		return out, Mixed
	case nCRLF > 0:
		return out, CRLF
	case nCR > 0:
		return out, CR
	}
	return out, LF
}

// Denormalize writes LF text in the given style.
func Denormalize(text []byte, eol EOL) []byte {
	switch eol {
	case CRLF:
		return bytes.ReplaceAll(text, []byte{'\n'}, []byte("\r\n"))
	case CR:
		return bytes.ReplaceAll(text, []byte{'\n'}, []byte{'\r'})
	}
	return text
}

// ---- replace in files ----

// Outcome is what replacing did to one file.
type Outcome struct {
	Rel      string
	Replaced int   // matches replaced
	Skipped  error // why the file was left alone, if it was
}

// Errors of ReplaceInFiles for a file left alone.
var (
	ErrMixedEOL   = errors.New("mixed line endings")
	ErrNotText    = errors.New("not a text file or too large")
	ErrOutside    = errors.New("outside the project folder")
	ErrNotRegular = errors.New("not a regular file")
	ErrReadOnly   = errors.New("read-only file")
)

// ReplaceInFiles replaces every match of the template's matcher in the files
// named by rels (slash paths relative to root), writing each file back in its
// own line-ending style. The file is read again, so what is replaced is what is
// on disk now, not what an earlier search saw. A path that leaves the root, a
// link, a binary or large file, a read-only file and a file that mixes line
// endings are left alone and reported. ctx stops it between files.
func ReplaceInFiles(ctx context.Context, root string, t *Template, rels []string) []Outcome {
	out := make([]Outcome, 0, len(rels))
	for _, rel := range rels {
		if ctx.Err() != nil {
			break
		}
		n, err := replaceFile(root, t, rel)
		out = append(out, Outcome{Rel: rel, Replaced: n, Skipped: err})
	}
	return out
}

func replaceFile(root string, t *Template, rel string) (int, error) {
	return replaceFilePick(root, t, rel, nil, true)
}

// ErrStaleMatch says the match a single replacement was asked for is no longer
// in the file (it changed since the search).
var ErrStaleMatch = errors.New("the match is gone")

// ReplaceHit replaces the one match at [start,end) (offsets in the
// LF-normalised text, as Hit has them) in the file rel and returns the length
// of the text put in. The file is read again; when the template no longer
// matches exactly there the file is left alone and ErrStaleMatch is returned.
func ReplaceHit(root string, t *Template, rel string, start, end int) (int, error) {
	n := 0
	cnt, err := replaceFilePick(root, t, rel, func(rs []Replacement) []Replacement {
		for _, r := range rs {
			if r.Start == start && r.End == end {
				n = len(r.Text)
				return []Replacement{r}
			}
		}
		return nil
	}, true)
	if err == nil && cnt == 0 {
		return 0, ErrStaleMatch
	}
	return n, err
}

// replaceFilePick is replaceFile where pick (when not nil) chooses which of
// the replacements are made.
//
// skipReadOnly leaves a file without write permission alone and returns
// ErrReadOnly: the user marked it read-only on purpose. Every caller passes
// true (Replace All, the per-file replace and the single match).
func replaceFilePick(root string, t *Template, rel string, pick func([]Replacement) []Replacement, skipReadOnly bool) (int, error) {
	if err := project.CheckRelPath(rel); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrOutside, err)
	}
	p := filepath.Join(root, filepath.FromSlash(rel))
	if !project.Inside(root, p) {
		return 0, ErrOutside
	}
	st, err := os.Lstat(p)
	if err != nil {
		return 0, err
	}
	if !st.Mode().IsRegular() { // a link, even one that stays inside, is not rewritten
		return 0, ErrNotRegular
	}
	data, status := readText(p)
	if status != readOK {
		return 0, ErrNotText
	}
	text, eol := Normalize(data)
	if eol == Mixed {
		return 0, ErrMixedEOL
	}
	rs, _ := t.ReplaceAll(text)
	if pick != nil {
		rs = pick(rs)
	}
	if len(rs) == 0 {
		return 0, nil
	}
	if skipReadOnly && st.Mode().Perm()&0o222 == 0 {
		return 0, ErrReadOnly
	}
	if err := writeAtomic(p, Denormalize(Apply(text, rs), eol), st.Mode().Perm()); err != nil {
		return 0, err
	}
	return len(rs), nil
}

// writeAtomic writes data to p through document.WriteAtomic, so a hard link,
// the owner and a symlink are kept and a failure never leaves half a file.
func writeAtomic(p string, data []byte, perm os.FileMode) error {
	return document.WriteAtomic(p, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// ---- undo of a bulk rewrite ----

// ErrChangedSince says a file was not restored because it is no longer the
// text the bulk rewrite wrote.
var ErrChangedSince = errors.New("the file changed since")

// Sum is the checksum RestoreFile compares with.
func Sum(data []byte) [32]byte { return sha256.Sum256(data) }

// ReadRaw reads the bytes of a regular file of the project (not a link, not
// larger than MaxFileSize), exactly as they are on disk.
func ReadRaw(root, rel string) ([]byte, error) {
	p, err := safeFile(root, rel)
	if err != nil {
		return nil, err
	}
	f, err := fsutil.OpenRegular(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileSize {
		return nil, ErrNotText
	}
	return data, nil
}

// safeFile returns the absolute path of rel when it is a regular file inside
// root.
func safeFile(root, rel string) (string, error) {
	if err := project.CheckRelPath(rel); err != nil {
		return "", fmt.Errorf("%w: %v", ErrOutside, err)
	}
	p := filepath.Join(root, filepath.FromSlash(rel))
	if !project.Inside(root, p) {
		return "", ErrOutside
	}
	st, err := os.Lstat(p)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", ErrNotRegular
	}
	return p, nil
}

// RestoreFile writes before back to the file rel when the file still holds
// the text with the checksum wrote (what the bulk rewrite left). Otherwise it
// returns ErrChangedSince and leaves the file alone.
func RestoreFile(root, rel string, before []byte, wrote [32]byte) error {
	p, err := safeFile(root, rel)
	if err != nil {
		return err
	}
	cur, err := ReadRaw(root, rel)
	if err != nil {
		return err
	}
	if Sum(cur) != wrote {
		return ErrChangedSince
	}
	st, err := os.Stat(p)
	if err != nil {
		return err
	}
	return writeAtomic(p, before, st.Mode().Perm())
}
