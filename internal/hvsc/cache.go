package hvsc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
)

// The cache keeps the index of one root between runs, in the user's cache
// folder. It is valid while the modification time of every folder of the
// collection is what it was when the index was made: a tune added or removed
// changes its folder's time. The file is read as untrusted data: every length
// is checked against what is left, and any problem makes it unusable (the
// index is built again), never an error.

const (
	cacheMagic = "PZHVSC1\n"
	// maxCacheSize bounds the cache file read.
	maxCacheSize = maxArena + 64<<20
)

// ErrNoCache is returned by readCache when there is no usable cache file.
var ErrNoCache = errors.New("hvsc: no usable index cache")

// CacheFile returns the name of the cache file of a root in dir.
func CacheFile(dir, root string) string {
	h := fnv.New64a()
	h.Write([]byte(Fold(filepath.ToSlash(root))))
	return filepath.Join(dir, fmt.Sprintf("hvsc-%016x.idx", h.Sum64()))
}

// Load returns the index of the collection under root: from the cache when it
// is valid, else built (and then written to the cache). cached says which. A
// failure to write the cache is ignored.
func Load(ctx context.Context, root string, o Options, progress func(files int)) (ix *Index, cached bool, err error) {
	if o.CacheDir != "" {
		if ix, err := readCache(CacheFile(o.CacheDir, root), root, o); err == nil {
			return ix, true, nil
		}
	}
	ix, err = Build(ctx, root, o, progress)
	if err != nil {
		return nil, false, err
	}
	if o.CacheDir != "" {
		_ = writeCache(CacheFile(o.CacheDir, root), ix)
	}
	return ix, false, nil
}

func writeCache(file string, ix *Index) error {
	var b bytes.Buffer
	b.WriteString(cacheMagic)
	putStr := func(s string) {
		var n [4]byte
		binary.LittleEndian.PutUint32(n[:], uint32(len(s)))
		b.Write(n[:])
		b.WriteString(s)
	}
	put32 := func(v uint32) {
		var n [4]byte
		binary.LittleEndian.PutUint32(n[:], v)
		b.Write(n[:])
	}
	putStr(ix.Root)
	if ix.Truncated {
		b.WriteByte(1)
	} else {
		b.WriteByte(0)
	}
	put32(uint32(ix.Skipped))
	put32(uint32(len(ix.dirs)))
	for _, d := range ix.dirs {
		putStr(d.rel)
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(d.mtime))
		b.Write(n[:])
	}
	put32(uint32(len(ix.songs)))
	put32(uint32(len(ix.arena)))
	b.Write(ix.arena)
	for _, s := range ix.songs {
		b.WriteByte(byte(s))
		b.WriteByte(byte(s >> 8))
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".hvsc-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(b.Bytes()); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, file); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// reader reads the cache with bounds checks; the first problem sticks.
type reader struct {
	b   []byte
	err error
}

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.b) {
		r.err = ErrNoCache
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) u32() uint32 {
	b := r.take(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func (r *reader) str(limit int) string {
	n := r.u32()
	if int64(n) > int64(limit) {
		r.err = ErrNoCache
		return ""
	}
	return string(r.take(int(n)))
}

func readCache(file, root string, o Options) (*Index, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, ErrNoCache
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCacheSize+1))
	if err != nil || len(data) > maxCacheSize {
		return nil, ErrNoCache
	}
	r := &reader{b: data}
	if string(r.take(len(cacheMagic))) != cacheMagic {
		return nil, ErrNoCache
	}
	ix := &Index{}
	ix.Root = r.str(4096)
	if ix.Root != root {
		return nil, ErrNoCache
	}
	if t := r.take(1); t != nil {
		ix.Truncated = t[0] == 1
	}
	ix.Skipped = int(r.u32())
	nd := int(r.u32())
	if r.err != nil || nd < 1 || nd > maxDirs {
		return nil, ErrNoCache
	}
	for i := 0; i < nd; i++ {
		rel := r.str(4096)
		t := r.take(8)
		if r.err != nil || t == nil || (rel != "" && !validRel(rel)) {
			return nil, ErrNoCache
		}
		ix.dirs = append(ix.dirs, dirStamp{rel, int64(binary.LittleEndian.Uint64(t))})
	}
	nf := int(r.u32())
	na := int(r.u32())
	if r.err != nil || nf < 0 || nf > o.files() || na < 0 || na > maxArena || len(r.b) != na+2*nf {
		return nil, ErrNoCache
	}
	ix.arena = append([]byte(nil), r.take(na)...)
	sb := r.take(2 * nf)
	if r.err != nil {
		return nil, ErrNoCache
	}
	for i := 0; i < nf; i++ {
		ix.songs = append(ix.songs, uint16(sb[2*i])|uint16(sb[2*i+1])<<8)
	}
	// The records: four NUL-ended texts each, the first a valid path.
	ix.off = append(make([]uint32, 0, nf+1), 0)
	pos := 0
	for i := 0; i < nf; i++ {
		for k := 0; k < 4; k++ {
			n := bytes.IndexByte(ix.arena[pos:], 0)
			if n < 0 {
				return nil, ErrNoCache
			}
			if k == 0 && !validRel(string(ix.arena[pos:pos+n])) {
				return nil, ErrNoCache
			}
			pos += n + 1
		}
		ix.off = append(ix.off, uint32(pos))
	}
	if pos != na {
		return nil, ErrNoCache
	}
	// Valid only if no folder changed.
	for _, d := range ix.dirs {
		st, err := os.Stat(filepath.Join(root, filepath.FromSlash(d.rel)))
		if err != nil || !st.IsDir() || st.ModTime().UnixNano() != d.mtime {
			return nil, ErrNoCache
		}
	}
	return ix, nil
}
