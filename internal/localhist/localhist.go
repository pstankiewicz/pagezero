// Package localhist keeps the older versions of the files PageZero saves or
// is about to change, in PageZero's own cache folder (never in a project).
// A version is a plain copy of the bytes, stored once per content under the
// SHA-256 of the bytes, with a small JSON index per file. All writes happen
// on one background goroutine; a reader never waits for the disk of the UI.
//
// A file is known by a key: a hash of the project root and the path relative
// to it, or of the absolute path for a file outside a project. Paths are
// compared with slashes and, for a Windows path, without regard to case, so
// the same key comes out on every OS for the same text.
package localhist

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Action says what made a version.
type Action string

// The actions a version can come from. An unknown action in an index is read
// as ActionSave.
const (
	ActionSave    Action = "save"
	ActionReplace Action = "replace"
	ActionRename  Action = "rename"
	ActionDiscard Action = "discard"
	ActionRestore Action = "restore"
	ActionOutside Action = "outside" // the file as another program wrote it
	// ActionRebuilt marks a version found again from its blob when the index
	// was lost: what made it is not known.
	ActionRebuilt Action = "rebuilt"
)

func (a Action) valid() bool {
	switch a {
	case ActionSave, ActionReplace, ActionRename, ActionDiscard, ActionRestore, ActionOutside, ActionRebuilt:
		return true
	}
	return false
}

// Limits of the store. A zero field takes its default.
type Limits struct {
	MaxVersions int // per file
	MaxDays     int // older versions are dropped
	MaxMB       int // all files together, oldest dropped first
}

// Defaults and hard bounds.
const (
	DefaultMaxVersions = 50
	DefaultMaxDays     = 30
	DefaultMaxMB       = 200
	// MaxFileBytes is the largest content that is kept.
	MaxFileBytes = 2 << 20
	// MaxQueueBytes bounds the content waiting for the writer; past it a
	// new version is refused (and Add says so).
	MaxQueueBytes = 64 << 20

	maxIndexBytes  = 1 << 20
	maxNameLen     = 1024
	pruneEvery     = 50
	indexName      = "index.json"
	blobExt        = ".v"
	indexVersion   = 1
	binarySniffLen = 8192
	// binaryShare: binary safety copies may use 1/binaryShare of the store.
	binaryShare = 5
)

// WithDefaults fills the zero fields.
func (l Limits) WithDefaults() Limits {
	if l.MaxVersions <= 0 {
		l.MaxVersions = DefaultMaxVersions
	}
	if l.MaxDays <= 0 {
		l.MaxDays = DefaultMaxDays
	}
	if l.MaxMB <= 0 {
		l.MaxMB = DefaultMaxMB
	}
	return l
}

// Version is one kept copy of a file.
type Version struct {
	Time   time.Time
	Hash   string // SHA-256 of the content, lower-case hex
	Size   int
	Action Action
	// Binary marks a safety copy of a file that is not text (a NUL in its
	// first bytes). Readers must not show it as text, diff it or restore it
	// into a text buffer.
	Binary bool
}

type diskVersion struct {
	T int64  `json:"t"`
	H string `json:"h"`
	N int    `json:"n"`
	A Action `json:"a"`
	B bool   `json:"b,omitempty"`
}

type diskIndex struct {
	V        int           `json:"v"`
	Name     string        `json:"name,omitempty"`
	Versions []diskVersion `json:"versions"` // oldest first
}

// foldCase is true on the OSes whose file systems ignore case (macOS and
// Windows), where Foo.asm and foo.asm are one file and so one history. A
// variable so that tests can try both.
var foldCase = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// Key is the key of a file. root is the project folder ("" for no project)
// and abs the file's absolute path. A file inside the project is keyed by
// root and relative path, any other by its absolute path. Where the file
// system ignores case the key ignores it too.
func Key(root, abs string) string { return keyFor(root, abs, foldCase) }

// legacyKey is the key that versions before 1.6 gave on a macOS volume: the
// case was folded for Windows paths only.
func legacyKey(root, abs string) string { return keyFor(root, abs, false) }

func keyFor(root, abs string, fold bool) string {
	a := normPath(abs, fold)
	if root != "" {
		r := normPath(root, fold)
		if r != "" && strings.HasPrefix(a, strings.TrimSuffix(r, "/")+"/") {
			rel := a[len(strings.TrimSuffix(r, "/"))+1:]
			sum := sha256.Sum256([]byte("project\x00" + r + "\x00" + rel))
			return hex.EncodeToString(sum[:16])
		}
	}
	sum := sha256.Sum256([]byte("file\x00" + a))
	return hex.EncodeToString(sum[:16])
}

// normPath makes a path comparable: slashes, cleaned, and lower-case when it
// is a Windows path (a drive letter or a UNC name) or fold is set.
func normPath(p string, fold bool) string {
	p = strings.ReplaceAll(p, `\`, "/")
	win := len(p) >= 2 && p[1] == ':' && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z') || strings.HasPrefix(p, "//")
	if p == "" {
		return ""
	}
	p = path.Clean(p)
	if win || fold {
		p = strings.ToLower(p)
	}
	return p
}

func validKey(k string) bool {
	if len(k) != 32 {
		return false
	}
	for i := 0; i < len(k); i++ {
		if !isHex(k[i]) {
			return false
		}
	}
	return true
}

func isHex(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' }

func validHash(h string) bool {
	if len(h) != 64 {
		return false
	}
	for i := 0; i < len(h); i++ {
		if !isHex(h[i]) {
			return false
		}
	}
	return true
}

// looksBinary is the one test for "not text": a NUL in the first bytes. The
// save path and the rebuild from blobs both use it.
func looksBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), binarySniffLen)], 0) >= 0
}

// Skip says why content is not kept: "" when it is. A binary file (a NUL in
// the first bytes) and a file over MaxFileBytes are not.
func Skip(data []byte) string {
	if len(data) > MaxFileBytes {
		return "size"
	}
	if looksBinary(data) {
		return "binary"
	}
	return ""
}

type job struct {
	key, name string
	data      []byte
	action    Action
	now       time.Time
	binary    bool // a safety copy of a binary file (AddBinary)
}

// Store is the history folder.
type Store struct {
	dir string

	mu     sync.Mutex // the files of the folder
	limits Limits
	total  int64 // bytes of all blobs, valid when counted
	counts bool
	since  int // jobs since the last full prune
	// damaged is set when an index was found damaged and rebuilt; warned
	// keeps it from being set again.
	damaged, warned bool

	qmu     sync.Mutex // the queue
	queue   []job
	qbytes  int
	running bool
	idle    *sync.Cond

	// hook, when set, runs in the writer before each job (tests).
	hook func()
	// Now is the clock of the prune (tests).
	Now func() time.Time
}

// Open returns the store of a folder; the folder is made when the first
// version is written. A store of "" keeps nothing.
func Open(dir string) *Store {
	s := &Store{dir: dir, limits: Limits{}.WithDefaults(), Now: time.Now}
	s.idle = sync.NewCond(&s.qmu)
	return s
}

// Dir is the folder of the store.
func (s *Store) Dir() string { return s.dir }

// SetLimits changes the limits; they apply to the next write.
func (s *Store) SetLimits(l Limits) {
	s.mu.Lock()
	s.limits = l.WithDefaults()
	s.mu.Unlock()
}

// Add queues a version of a file (content before a change). It never waits
// for the disk. It reports whether the content was queued: false for a
// binary or too large content, an empty store or a full queue. The writer
// skips content equal to the newest version. data must not be changed by
// the caller afterwards.
func (s *Store) Add(key, name string, data []byte, a Action) bool {
	if s == nil || s.dir == "" || !validKey(key) || Skip(data) != "" {
		return false
	}
	return s.add(key, name, data, a, false, false)
}

// AddSafe is Add for a copy made right before a write replaces the file: it
// takes text and content that is not text (kept as Binary, see AddBinary).
// When the write queue is full the copy is written at once, so a copy that
// was promised is never dropped. It reports false only for content that
// cannot be kept (too large, or an unusable key).
func (s *Store) AddSafe(key, name string, data []byte, a Action) bool {
	if s == nil || s.dir == "" || !validKey(key) || len(data) > MaxFileBytes {
		return false
	}
	binary := looksBinary(data)
	if !binary && Skip(data) != "" {
		return false
	}
	return s.add(key, name, data, a, binary, true)
}

// AddBinary is Add for a safety copy of a file that is not text, made right
// before a write replaces it. It keeps content with a NUL, under the same size
// cap; the version is marked Binary. The caller says the content is not text.
func (s *Store) AddBinary(key, name string, data []byte, a Action) bool {
	if s == nil || s.dir == "" || !validKey(key) || len(data) > MaxFileBytes {
		return false
	}
	return s.add(key, name, data, a, true, false)
}

// add queues a job. With force a full queue does not refuse it: the job is
// written in the caller's goroutine (its size is capped by the callers).
func (s *Store) add(key, name string, data []byte, a Action, binary, force bool) bool {
	if !a.valid() {
		a = ActionSave
	}
	if len(name) > maxNameLen {
		name = name[:maxNameLen]
	}
	s.qmu.Lock()
	if s.qbytes+len(data) > MaxQueueBytes {
		s.qmu.Unlock()
		if !force {
			return false
		}
		s.write(job{key: key, name: name, data: data, action: a, now: s.Now(), binary: binary})
		return true
	}
	defer s.qmu.Unlock()
	s.queue = append(s.queue, job{key: key, name: name, data: data, action: a, now: s.Now(), binary: binary})
	s.qbytes += len(data)
	if !s.running {
		s.running = true
		go s.run()
	}
	return true
}

// Wait returns when the queue is empty and the writer has finished.
func (s *Store) Wait() {
	s.qmu.Lock()
	for s.running {
		s.idle.Wait()
	}
	s.qmu.Unlock()
}

func (s *Store) run() {
	for {
		s.qmu.Lock()
		if len(s.queue) == 0 {
			s.running = false
			s.idle.Broadcast()
			s.qmu.Unlock()
			return
		}
		j := s.queue[0]
		s.queue[0] = job{}
		s.queue = s.queue[1:]
		s.qbytes -= len(j.data)
		s.qmu.Unlock()
		if s.hook != nil {
			s.hook()
		}
		s.write(j)
	}
}

func (s *Store) keyDir(key string) string { return filepath.Join(s.dir, key) }

// write stores one job. Errors are dropped: the history is a convenience and
// must never get in the way of a save.
func (s *Store) write(j job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.counts {
		s.pruneAllLocked(j.now)
	}
	dir := s.keyDir(j.key)
	idx := s.loadIndexLocked(dir)
	if n := len(idx.Versions); n > 0 && idx.Versions[n-1].N == len(j.data) {
		if sum := sha256.Sum256(j.data); hex.EncodeToString(sum[:]) == idx.Versions[n-1].H {
			return // unchanged since the newest version
		}
	}
	sum := sha256.Sum256(j.data)
	h := hex.EncodeToString(sum[:])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	blob := filepath.Join(dir, h+blobExt)
	added := int64(0)
	if _, err := os.Stat(blob); err != nil {
		if err := writeAtomic(blob, j.data); err != nil {
			return
		}
		added = int64(len(j.data))
	}
	idx.Name = j.name
	idx.Versions = append(idx.Versions, diskVersion{T: j.now.Unix(), H: h, N: len(j.data), A: j.action, B: j.binary})
	for len(idx.Versions) > s.limits.MaxVersions {
		idx.Versions = idx.Versions[1:]
	}
	removed := dropUnreferenced(dir, idx)
	if err := writeIndex(dir, idx); err != nil {
		return
	}
	s.total += added - removed
	s.since++
	if s.since >= pruneEvery || j.binary || s.total > int64(s.limits.MaxMB)<<20 {
		s.pruneAllLocked(j.now)
	}
}

// dropUnreferenced deletes the blobs of dir that no version names and
// returns their size.
func dropUnreferenced(dir string, idx *diskIndex) int64 {
	ref := map[string]bool{}
	for _, v := range idx.Versions {
		ref[v.H+blobExt] = true
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var n int64
	for _, e := range ents {
		nm := e.Name()
		if e.IsDir() || ref[nm] || nm == indexName {
			continue
		}
		if strings.HasSuffix(nm, blobExt) || strings.HasSuffix(nm, ".tmp") {
			if fi, err := e.Info(); err == nil {
				n += fi.Size()
			}
			os.Remove(filepath.Join(dir, nm))
		}
	}
	return n
}

// loadIndexLocked reads the index of dir; a missing index is rebuilt
// silently from the blobs, a damaged one with a report. Entries with a bad hash, size or time are dropped, and so are
// those whose blob is gone.
func (s *Store) loadIndexLocked(dir string) *diskIndex {
	idx := &diskIndex{V: indexVersion}
	data, err := readIndexFile(filepath.Join(dir, indexName))
	if err != nil {
		// Nothing was damaged: the index is missing, or could not be read
		// right now (too many open files, a busy disk). A good index must
		// not be set aside for that, so it is left where it is.
		return s.rebuildFromBlobsLocked(dir, false)
	}
	if len(data) > maxIndexBytes {
		return s.rebuildIndexLocked(dir)
	}
	var in diskIndex
	if json.Unmarshal(data, &in) != nil || in.V != indexVersion {
		return s.rebuildIndexLocked(dir)
	}
	if len(in.Name) > maxNameLen {
		in.Name = in.Name[:maxNameLen]
	}
	idx.Name = in.Name
	last := int64(-1 << 62)
	for _, v := range in.Versions {
		if !validHash(v.H) || v.N < 0 || v.N > MaxFileBytes || v.T <= 0 || v.T > 1<<40 {
			// A malformed entry is damage, not a version that was pruned:
			// its blob may still be on disk.
			return s.rebuildIndexLocked(dir)
		}
		if !v.A.valid() {
			v.A = ActionSave
		}
		if fi, err := os.Stat(filepath.Join(dir, v.H+blobExt)); err != nil || fi.Size() != int64(v.N) {
			continue
		}
		if v.T < last { // keep the order oldest first
			v.T = last
		}
		last = v.T
		idx.Versions = append(idx.Versions, v)
		if len(idx.Versions) >= 10*DefaultMaxVersions {
			break
		}
	}
	return idx
}

// readIndexFile reads an index file. A missing file is an error at once; any
// other error (EMFILE under load, a sharing violation on Windows) is tried
// three times first.
func readIndexFile(p string) ([]byte, error) {
	var err error
	for i := 0; i < 3; i++ {
		var f *os.File
		if f, err = os.Open(p); err == nil {
			var data []byte
			data, err = io.ReadAll(io.LimitReader(f, maxIndexBytes+1))
			f.Close()
			if err == nil {
				return data, nil
			}
		}
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil, err
}

// rebuildIndexLocked is the answer to an index that exists but cannot be
// used (damaged, too big, written by another version). The blobs of the
// folder are still good, and dropping the ones the empty index does not name
// would delete the whole history of the file, so the damaged index is kept
// aside as index.json.bad and a new one is made from the blobs: one version
// per blob whose content matches its name, oldest first by file time. The
// first time it happens the user is told (TakeDamaged).
func (s *Store) rebuildIndexLocked(dir string) *diskIndex {
	return s.rebuildFromBlobsLocked(dir, true)
}

// rebuildFromBlobsLocked makes the index from the blobs of dir. With damaged
// set, the old index is kept aside and the user is told; without it (the
// index is simply missing) the rebuild is silent.
func (s *Store) rebuildFromBlobsLocked(dir string, damaged bool) *diskIndex {
	idx := &diskIndex{V: indexVersion}
	if damaged {
		if !s.warned {
			s.warned, s.damaged = true, true
		}
		bad := filepath.Join(dir, indexName)
		_ = os.Rename(bad, bad+".bad")
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return idx
	}
	for _, e := range ents {
		nm := e.Name()
		if e.IsDir() || !strings.HasSuffix(nm, blobExt) {
			continue
		}
		h := strings.TrimSuffix(nm, blobExt)
		fi, err := e.Info()
		if !validHash(h) || err != nil || !fi.Mode().IsRegular() || fi.Size() > MaxFileBytes {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, nm))
		if err != nil {
			continue
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != h {
			continue
		}
		t := fi.ModTime().Unix()
		if t <= 0 || t > 1<<40 {
			t = 1
		}
		idx.Versions = append(idx.Versions, diskVersion{T: t, H: h, N: len(data), A: ActionRebuilt, B: looksBinary(data)})
	}
	sort.Slice(idx.Versions, func(i, j int) bool {
		a, b := idx.Versions[i], idx.Versions[j]
		if a.T != b.T {
			return a.T < b.T
		}
		return a.H < b.H
	})
	if len(idx.Versions) > 10*DefaultMaxVersions {
		idx.Versions = idx.Versions[len(idx.Versions)-10*DefaultMaxVersions:]
	}
	if len(idx.Versions) > 0 {
		_ = writeIndex(dir, idx)
	}
	return idx
}

// TakeDamaged reports, once per store, that a damaged index was found and
// rebuilt from the saved versions.
func (s *Store) TakeDamaged() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.damaged
	s.damaged = false
	return d
}

func writeIndex(dir string, idx *diskIndex) error {
	if len(idx.Versions) == 0 {
		os.Remove(filepath.Join(dir, indexName))
		return nil
	}
	data, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, indexName), data)
}

// writeAtomic writes a temporary file next to path and renames it over.
func writeAtomic(p string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), ".w-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, p); err != nil {
		return err
	}
	ok = true
	return nil
}

type entry struct {
	dir  string
	idx  *diskIndex
	ver  int // index in idx.Versions
	t    int64
	size int
}

// pruneAllLocked applies the age and size limits to the whole folder, clears
// leftovers and recounts the total.
func (s *Store) pruneAllLocked(now time.Time) {
	s.counts, s.since = true, 0
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		s.total = 0
		return
	}
	cut := now.Add(-time.Duration(s.limits.MaxDays) * 24 * time.Hour).Unix()
	type dirIdx struct {
		dir string
		idx *diskIndex
	}
	var all []*dirIdx
	for _, e := range ents {
		if !e.IsDir() || !validKey(e.Name()) {
			continue
		}
		dir := filepath.Join(s.dir, e.Name())
		idx := s.loadIndexLocked(dir)
		keep := idx.Versions[:0]
		for _, v := range idx.Versions {
			if v.T >= cut {
				keep = append(keep, v)
			}
		}
		idx.Versions = keep
		for len(idx.Versions) > s.limits.MaxVersions {
			idx.Versions = idx.Versions[1:]
		}
		all = append(all, &dirIdx{dir, idx})
	}
	// Size: every blob counts once per file.
	size := func() int64 {
		var n int64
		for _, d := range all {
			seen := map[string]bool{}
			for _, v := range d.idx.Versions {
				if !seen[v.H] {
					seen[v.H] = true
					n += int64(v.N)
				}
			}
		}
		return n
	}
	limit := int64(s.limits.MaxMB) << 20
	// Binary safety copies have their own share, so they cannot push the text
	// history out: the oldest binary copies go first.
	binSize := func() int64 {
		var n int64
		for _, d := range all {
			seen := map[string]bool{}
			for _, v := range d.idx.Versions {
				if v.B && !seen[v.H] {
					seen[v.H] = true
					n += int64(v.N)
				}
			}
		}
		return n
	}
	// The newest binary copy of each file always stays: a restore needs it,
	// and the add that triggers this prune promised it. The share and the
	// limit are soft for those copies.
	protected := func(d *dirIdx, i int) bool {
		if !d.idx.Versions[i].B {
			return false
		}
		for _, v := range d.idx.Versions[i+1:] {
			if v.B {
				return false
			}
		}
		return true
	}
	share := limit / binaryShare
	for binSize() > share {
		var oldest *dirIdx
		oi := -1
		for _, d := range all {
			for i, v := range d.idx.Versions {
				if v.B && !protected(d, i) && (oldest == nil || v.T < oldest.idx.Versions[oi].T) {
					oldest, oi = d, i
				}
			}
		}
		if oldest == nil {
			break
		}
		oldest.idx.Versions = append(oldest.idx.Versions[:oi:oi], oldest.idx.Versions[oi+1:]...)
	}
	for total := size(); total > limit; total = size() {
		var oldest *dirIdx
		oi := -1
		for _, d := range all {
			for i, v := range d.idx.Versions {
				if protected(d, i) {
					continue
				}
				if oldest == nil || v.T < oldest.idx.Versions[oi].T {
					oldest, oi = d, i
				}
				break // later versions of this file are newer
			}
		}
		if oldest == nil {
			break
		}
		oldest.idx.Versions = append(oldest.idx.Versions[:oi:oi], oldest.idx.Versions[oi+1:]...)
	}
	s.total = 0
	for _, d := range all {
		dropUnreferenced(d.dir, d.idx)
		if len(d.idx.Versions) == 0 {
			os.RemoveAll(d.dir)
			continue
		}
		_ = writeIndex(d.dir, d.idx)
	}
	s.total = size()
}

// Versions lists the kept versions of a file, newest first, and the name the
// file had when the newest was kept.
func (s *Store) Versions(key string) []Version {
	if s == nil || s.dir == "" || !validKey(key) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.loadIndexLocked(s.keyDir(key))
	out := make([]Version, 0, len(idx.Versions))
	for i := len(idx.Versions) - 1; i >= 0; i-- {
		v := idx.Versions[i]
		out = append(out, Version{Time: time.Unix(v.T, 0), Hash: v.H, Size: v.N, Action: v.A, Binary: v.B})
	}
	return out
}

// ErrDamaged is returned when a stored copy does not match its checksum.
var ErrDamaged = errors.New("localhist: the stored copy is damaged")

// Content reads a version of a file and checks it against its checksum.
func (s *Store) Content(key string, v Version) ([]byte, error) {
	if s == nil || s.dir == "" || !validKey(key) || !validHash(v.Hash) {
		return nil, os.ErrNotExist
	}
	s.mu.Lock()
	f, err := os.Open(filepath.Join(s.keyDir(key), v.Hash+blobExt))
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileBytes {
		return nil, ErrDamaged
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != v.Hash {
		return nil, ErrDamaged
	}
	return data, nil
}

// Size is the number of bytes the whole history takes (each content once per
// file) and the number of files it has versions of. It reads the folder.
func (s *Store) Size() (bytes int64, files int) {
	if s == nil || s.dir == "" {
		return 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, 0
	}
	for _, e := range ents {
		if !e.IsDir() || !validKey(e.Name()) {
			continue
		}
		idx := s.loadIndexLocked(filepath.Join(s.dir, e.Name()))
		if len(idx.Versions) == 0 {
			continue
		}
		files++
		seen := map[string]bool{}
		for _, v := range idx.Versions {
			if !seen[v.H] {
				seen[v.H] = true
				bytes += int64(v.N)
			}
		}
	}
	return bytes, files
}

// Clear deletes the whole history: the key folders and what is in them. It
// waits for the writer first, so nothing is written after it.
func (s *Store) Clear() error {
	if s == nil || s.dir == "" {
		return nil
	}
	s.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var first error
	for _, e := range ents {
		if e.IsDir() && validKey(e.Name()) {
			if err := os.RemoveAll(filepath.Join(s.dir, e.Name())); err != nil && first == nil {
				first = err
			}
		}
	}
	s.total, s.counts = 0, false
	return first
}

// ErrMoveTaken is returned by Move when the new key has a history already.
var ErrMoveTaken = errors.New("localhist: the new key has a history already")

// Move gives the versions of oldKey to newKey (a file was renamed or moved)
// and keeps name as the name of the file. It first lets the queued writes
// end. The versions of an unknown oldKey are not an error (nothing moves).
// When it fails, the old history stays where it was.
func (s *Store) Move(oldKey, newKey, name string) error {
	if s == nil || s.dir == "" || !validKey(oldKey) || !validKey(newKey) {
		return os.ErrInvalid
	}
	if oldKey == newKey {
		// A rename that changes only the case: the history stays, the name
		// shown with it follows.
		s.Wait()
		s.mu.Lock()
		defer s.mu.Unlock()
		dir := s.keyDir(newKey)
		if _, err := os.Stat(dir); err != nil {
			return nil
		}
		if len(name) > maxNameLen {
			name = name[:maxNameLen]
		}
		if idx := s.loadIndexLocked(dir); len(idx.Versions) > 0 && idx.Name != name {
			idx.Name = name
			_ = writeIndex(dir, idx)
		}
		return nil
	}
	s.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	from, to := s.keyDir(oldKey), s.keyDir(newKey)
	if _, err := os.Stat(from); err != nil {
		return nil
	}
	if _, err := os.Stat(to); err == nil {
		return ErrMoveTaken
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	if len(name) > maxNameLen {
		name = name[:maxNameLen]
	}
	idx := s.loadIndexLocked(to)
	if len(idx.Versions) > 0 {
		idx.Name = name
		_ = writeIndex(to, idx)
	}
	return nil
}

// Adopt is the one-time migration of a file whose key changed when the key
// began to ignore case (macOS). When a history exists under the key the file
// had before, it is merged into the history under the current key and the old
// folder goes away. Both can exist: the same file was opened once as Foo.asm
// and once as foo.asm. The versions of both are kept, oldest first, the same
// content at the same second once, and name is kept as the name of the file.
// Nothing happens when the two keys are equal or no old history exists.
// It is safe to call from several goroutines: the first stat is only a quick
// exit, and everything that changes the disk runs under the store lock, which
// looks at the old folder again (the loser of a race finds it gone).
func (s *Store) Adopt(root, abs, name string) {
	if s == nil || s.dir == "" {
		return
	}
	newKey, oldKey := Key(root, abs), legacyKey(root, abs)
	if newKey == oldKey {
		return
	}
	if _, err := os.Stat(s.keyDir(oldKey)); err != nil {
		return // the common case: nothing was kept under the old key
	}
	s.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	from, to := s.keyDir(oldKey), s.keyDir(newKey)
	if _, err := os.Stat(from); err != nil {
		return
	}
	if len(name) > maxNameLen {
		name = name[:maxNameLen]
	}
	if _, err := os.Stat(to); err != nil {
		if os.Rename(from, to) == nil {
			if idx := s.loadIndexLocked(to); len(idx.Versions) > 0 {
				idx.Name = name
				_ = writeIndex(to, idx)
			}
		}
		return
	}
	a, b := s.loadIndexLocked(to), s.loadIndexLocked(from)
	for _, v := range b.Versions {
		blob := v.H + blobExt
		if _, err := os.Stat(filepath.Join(to, blob)); err != nil {
			if os.Rename(filepath.Join(from, blob), filepath.Join(to, blob)) != nil {
				return // the old history stays whole
			}
		}
	}
	all := append(append([]diskVersion{}, a.Versions...), b.Versions...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].T < all[j].T })
	merged := all[:0:0]
	for _, v := range all {
		dup := false
		for k := len(merged) - 1; k >= 0 && merged[k].T == v.T; k-- {
			if merged[k].H == v.H {
				dup = true
			}
		}
		if !dup {
			merged = append(merged, v)
		}
	}
	for len(merged) > s.limits.MaxVersions {
		merged = merged[1:]
	}
	a.Name, a.Versions = name, merged
	dropUnreferenced(to, a)
	if writeIndex(to, a) != nil {
		return
	}
	_ = os.RemoveAll(from)
	s.total, s.counts = 0, false
}
