package hvsc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"pagezero/internal/fsutil"
)

// Limits of the index. A full HVSC has about 60 thousand tunes in about 3
// thousand folders.
const (
	// DefaultMaxFiles is the most tunes an index holds unless the caller
	// asks for another number; the walk stops there and Truncated is set.
	DefaultMaxFiles = 300_000
	// HardMaxFiles is the largest number a caller may ask for.
	HardMaxFiles = 1_000_000
	// DefaultMaxDepth is how deep the walk goes below the root.
	DefaultMaxDepth = 24
	maxDirs         = 200_000
	headerLen       = 0x7C
	maxTextLen      = 64 // bytes per text of the header (the header has 32)
	maxArena        = 1 << 29
)

// Options of Build and Load.
type Options struct {
	// MaxFiles caps the tunes held; 0 means DefaultMaxFiles.
	MaxFiles int
	// MaxDepth caps the depth of the walk; 0 means DefaultMaxDepth.
	MaxDepth int
	// CacheDir is where Load keeps the index of a root between runs; empty
	// means no cache.
	CacheDir string
}

func (o Options) files() int {
	switch {
	case o.MaxFiles <= 0:
		return DefaultMaxFiles
	case o.MaxFiles > HardMaxFiles:
		return HardMaxFiles
	}
	return o.MaxFiles
}

func (o Options) depth() int {
	if o.MaxDepth <= 0 {
		return DefaultMaxDepth
	}
	return min(o.MaxDepth, 64)
}

// Entry is one tune of the index. Path is relative to the root, with slashes.
type Entry struct {
	Path     string
	Title    string
	Author   string
	Released string
	Songs    int
}

// dirStamp is a folder and the time it was last changed, for the cache.
type dirStamp struct {
	rel   string // relative to the root, "" for the root
	mtime int64  // UnixNano
}

// Index is the list of the tunes of a collection. It is read only after it
// is built, so any number of goroutines may search it.
type Index struct {
	// Root is the folder the paths are relative to.
	Root string
	// Truncated says the walk stopped at the cap of files.
	Truncated bool
	// Skipped counts the files that were not tunes (a header that is not
	// PSID or RSID) and the folders and files the walk could not read.
	Skipped int

	arena []byte   // records: path NUL title NUL author NUL released NUL
	off   []uint32 // start of each record, and the end of the last
	songs []uint16
	dirs  []dirStamp
}

// Len is the number of tunes.
func (ix *Index) Len() int {
	if ix == nil {
		return 0
	}
	return len(ix.songs)
}

// At returns tune i.
func (ix *Index) At(i int) Entry {
	rec := ix.arena[ix.off[i]:ix.off[i+1]]
	parts := bytes.SplitN(rec, []byte{0}, 5)
	e := Entry{Songs: int(ix.songs[i])}
	if len(parts) >= 4 {
		e.Path, e.Title, e.Author, e.Released = string(parts[0]), string(parts[1]), string(parts[2]), string(parts[3])
	}
	return e
}

// PathAt returns the relative path of tune i.
func (ix *Index) PathAt(i int) string {
	rec := ix.arena[ix.off[i]:ix.off[i+1]]
	if n := bytes.IndexByte(rec, 0); n >= 0 {
		rec = rec[:n]
	}
	return string(rec)
}

// FilePath returns the path in the file system of tune i. The path of the
// index never leaves the root, and this checks it again.
func (ix *Index) FilePath(i int) (string, error) {
	return JoinRoot(ix.Root, ix.PathAt(i))
}

// Errors for a user interface to translate.
var (
	// ErrNoFolder: no folder is set.
	ErrNoFolder = errors.New("hvsc: no folder")
	// ErrNotFolder: the path is not a folder.
	ErrNotFolder = errors.New("hvsc: not a folder")
	// ErrBadPath: a path of the index would leave the collection.
	ErrBadPath = errors.New("hvsc: not a path inside the collection")
)

// JoinRoot joins a root folder and a relative path with slashes and refuses a
// path that is absolute, has a drive letter, a backslash or a ".." element
// (it would leave the root).
func JoinRoot(root, rel string) (string, error) {
	if !validRel(rel) {
		return "", fmt.Errorf("%w: %q", ErrBadPath, rel)
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

func validRel(rel string) bool {
	if rel == "" || len(rel) > 4096 || rel[0] == '/' || strings.ContainsAny(rel, "\\\x00:") {
		return false
	}
	for _, el := range strings.Split(rel, "/") {
		if el == "" || el == "." || el == ".." {
			return false
		}
	}
	return true
}

// ResolveRoot checks that dir is a folder and finds the root of the
// collection in it: the folder itself when it has the DOCUMENTS or MUSICIANS
// folder, else its subfolder C64Music when that has one (the layout of the
// archive, which unpacks to C64Music), else the folder.
func ResolveRoot(dir string) (string, error) {
	if dir == "" {
		return "", ErrNoFolder
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%w: %s", ErrNotFolder, abs)
	}
	isRoot := func(p string) bool {
		for _, n := range []string{"DOCUMENTS", "MUSICIANS"} {
			if st, err := os.Stat(filepath.Join(p, n)); err == nil && st.IsDir() {
				return true
			}
		}
		return false
	}
	if !isRoot(abs) {
		if sub := filepath.Join(abs, "C64Music"); isRoot(sub) {
			return sub, nil
		}
	}
	return abs, nil
}

// ---- building ----

// Build walks the tree under root and indexes the .sid and .mus files: the
// header of each gives the title, the author and the released text. It checks
// ctx between files (a cancelled walk returns ctx.Err()) and reports the
// number of tunes found to progress now and then (progress may be nil). It
// follows no symbolic links, and stops at the caps of the options.
func Build(ctx context.Context, root string, o Options, progress func(files int)) (*Index, error) {
	ix := &Index{Root: root}
	ix.off = append(ix.off, 0)
	maxFiles, maxDepth := o.files(), o.depth()
	st, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%w: %s", ErrNotFolder, root)
	}
	ix.dirs = append(ix.dirs, dirStamp{"", st.ModTime().UnixNano()})
	type frame struct {
		rel   string
		depth int
	}
	stack := []frame{{"", 0}}
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(f.rel)))
		if err != nil {
			ix.Skipped++
			continue
		}
		// Subfolders are walked after the files of this one, in name order:
		// push them in reverse.
		var subs []frame
		var cands []candidate
		for _, de := range entries {
			name := de.Name()
			rel := name
			if f.rel != "" {
				rel = f.rel + "/" + name
			}
			switch {
			case de.IsDir():
				if f.depth+1 > maxDepth || len(ix.dirs) >= maxDirs || !validRel(rel) {
					ix.Skipped++
					continue
				}
				if info, err := de.Info(); err == nil {
					ix.dirs = append(ix.dirs, dirStamp{rel, info.ModTime().UnixNano()})
				}
				subs = append(subs, frame{rel, f.depth + 1})
			case de.Type().IsRegular():
				ext := strings.ToLower(path.Ext(name))
				if ext != ".sid" && ext != ".mus" || !validRel(rel) {
					continue
				}
				if len(ix.songs)+len(cands) >= maxFiles || len(ix.arena) > maxArena {
					ix.Truncated = true
					continue
				}
				cands = append(cands, candidate{rel: rel, mus: ext == ".mus"})
			}
		}
		before := len(ix.songs)
		if err := ix.addFiles(ctx, root, cands); err != nil {
			return nil, err
		}
		if progress != nil && len(ix.songs)/500 != before/500 {
			progress(len(ix.songs))
		}
		for i := len(subs) - 1; i >= 0; i-- {
			stack = append(stack, subs[i])
		}
	}
	if progress != nil {
		progress(len(ix.songs))
	}
	return ix, nil
}

// candidate is a file of a folder to be indexed.
type candidate struct {
	rel string
	mus bool
}

// header is what is read from a candidate.
type header struct {
	title, author, released string
	songs                   int
	ok                      bool
}

const (
	// headerWorkers reads the headers of the files of a folder at once: the
	// cost of a full collection is the opening of tens of thousands of
	// small files, which a few readers in parallel do much faster than one.
	headerWorkers = 8
	// parallelMin is the number of files in a folder from which they are read in
	// parallel.
	parallelMin = 16
)

// readHeader reads the header of a candidate.
func readHeader(root string, c candidate, buf []byte) header {
	if c.mus {
		return header{title: strings.TrimSuffix(path.Base(c.rel), path.Ext(c.rel)), songs: 1, ok: true}
	}
	f, err := fsutil.OpenRegular(filepath.Join(root, filepath.FromSlash(c.rel)))
	if err != nil {
		return header{}
	}
	n, _ := io.ReadFull(f, buf)
	f.Close()
	var h header
	h.title, h.author, h.released, h.songs, h.ok = parseHeader(buf[:n])
	return h
}

// addFiles reads the headers of the candidates of one folder (in parallel when
// there are many) and appends the records of those that are tunes, in order.
func (ix *Index) addFiles(ctx context.Context, root string, cands []candidate) error {
	if len(cands) == 0 {
		return nil
	}
	hs := make([]header, len(cands))
	if len(cands) < parallelMin {
		var buf [headerLen]byte
		for i, c := range cands {
			if err := ctx.Err(); err != nil {
				return err
			}
			hs[i] = readHeader(root, c, buf[:])
		}
	} else {
		var next atomic.Int64
		var wg sync.WaitGroup
		for w := 0; w < headerWorkers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var buf [headerLen]byte
				for ctx.Err() == nil {
					i := int(next.Add(1)) - 1
					if i >= len(cands) {
						return
					}
					hs[i] = readHeader(root, cands[i], buf[:])
				}
			}()
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	for i, c := range cands {
		if !hs[i].ok {
			ix.Skipped++
			continue
		}
		ix.addRecord(c.rel, hs[i].title, hs[i].author, hs[i].released, hs[i].songs)
	}
	return nil
}

// addRecord appends the record of a tune.
func (ix *Index) addRecord(rel, title, author, released string, songs int) {
	ix.arena = append(ix.arena, rel...)
	ix.arena = append(ix.arena, 0)
	ix.arena = append(ix.arena, title...)
	ix.arena = append(ix.arena, 0)
	ix.arena = append(ix.arena, author...)
	ix.arena = append(ix.arena, 0)
	ix.arena = append(ix.arena, released...)
	ix.arena = append(ix.arena, 0)
	ix.off = append(ix.off, uint32(len(ix.arena)))
	ix.songs = append(ix.songs, uint16(songs))
}

// parseHeader reads the fixed part of a PSID or RSID header: the number of
// songs and the three 32-byte texts.
func parseHeader(h []byte) (title, author, released string, songs int, ok bool) {
	if len(h) < 0x76 || !(string(h[:4]) == "PSID" || string(h[:4]) == "RSID") {
		return "", "", "", 0, false
	}
	songs = int(h[0x0E])<<8 | int(h[0x0F])
	if songs < 1 || songs > 256 {
		songs = 1
	}
	return text(h[0x16:0x36]), text(h[0x36:0x56]), text(h[0x56:0x76]), songs, true
}

// text turns a NUL-padded Latin-1 field into UTF-8 without control
// characters.
func text(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	if len(b) > maxTextLen {
		b = b[:maxTextLen]
	}
	var sb strings.Builder
	for _, c := range b {
		if c < 0x20 || c == 0x7F || c >= 0x80 && c < 0xA0 {
			continue
		}
		sb.WriteRune(rune(c))
	}
	return strings.TrimSpace(sb.String())
}

// ---- searching ----

// Limits of a search.
const (
	maxTerms   = 8
	maxTermLen = 64
)

// Search returns the tunes that contain every word of the query (separated
// by spaces) in their path, title, author or released text, ignoring case and
// diacritics, in index order. It stops after max matches (0 means 5000) and
// reports whether there were more. An empty query matches everything. The work
// is one pass over the records and is linear in the size of the index.
func (ix *Index) Search(query string, max int) (found []int, more bool) {
	if ix == nil {
		return nil, false
	}
	if max <= 0 {
		max = 5000
	}
	var terms [][]byte
	for _, w := range strings.Fields(Fold(query)) {
		if len(terms) == maxTerms {
			break
		}
		if len(w) > maxTermLen {
			w = w[:maxTermLen]
		}
		terms = append(terms, []byte(w))
	}
	var scratch []byte
	for i := range ix.songs {
		if len(terms) > 0 {
			scratch = AppendFoldBytes(scratch[:0], ix.arena[ix.off[i]:ix.off[i+1]])
			ok := true
			for _, t := range terms {
				if !bytes.Contains(scratch, t) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		if len(found) >= max {
			return found, true
		}
		found = append(found, i)
	}
	return found, false
}

// Dirs returns the folders of the collection that have tunes in the index,
// for tests and for listing; sorted.
func (ix *Index) Dirs() []string {
	var out []string
	for _, d := range ix.dirs {
		if d.rel != "" {
			out = append(out, d.rel)
		}
	}
	sort.Strings(out)
	return out
}
