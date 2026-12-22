package localhist

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s := Open(filepath.Join(t.TempDir(), "history"))
	return s
}

func TestAddAndRead(t *testing.T) {
	s := newStore(t)
	k := Key("/p", "/p/main.asm")
	if !s.Add(k, "main.asm", []byte("lda #1\n"), ActionSave) {
		t.Fatal("not queued")
	}
	s.Add(k, "main.asm", []byte("lda #2\n"), ActionReplace)
	s.Wait()
	vs := s.Versions(k)
	if len(vs) != 2 || vs[0].Action != ActionReplace || vs[1].Action != ActionSave {
		t.Fatalf("versions %+v", vs)
	}
	got, err := s.Content(k, vs[1])
	if err != nil || string(got) != "lda #1\n" {
		t.Fatalf("content %q %v", got, err)
	}
}

func TestSkipUnchanged(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.asm")
	for i := 0; i < 3; i++ {
		s.Add(k, "b", []byte("same"), ActionSave)
	}
	s.Wait()
	if n := len(s.Versions(k)); n != 1 {
		t.Fatalf("%d versions for unchanged content", n)
	}
	s.Add(k, "b", []byte("other"), ActionSave)
	s.Add(k, "b", []byte("same"), ActionSave) // differs from the newest again
	s.Wait()
	if n := len(s.Versions(k)); n != 3 {
		t.Fatalf("%d versions, want 3", n)
	}
}

func TestSkipBinaryAndLarge(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.prg")
	if s.Add(k, "b", []byte{1, 2, 0, 3}, ActionSave) {
		t.Fatal("binary kept")
	}
	if s.Add(k, "b", bytes.Repeat([]byte("a"), MaxFileBytes+1), ActionSave) {
		t.Fatal("large file kept")
	}
	if !s.Add(k, "b", bytes.Repeat([]byte("a"), MaxFileBytes), ActionSave) {
		t.Fatal("file at the limit refused")
	}
	if s.Add("bad", "b", []byte("x"), ActionSave) || s.Add("../../etc", "b", []byte("x"), ActionSave) {
		t.Fatal("bad key accepted")
	}
	s.Wait()
}

func TestCapVersions(t *testing.T) {
	s := newStore(t)
	s.SetLimits(Limits{MaxVersions: 3})
	k := Key("", "/a/b.asm")
	for i := 0; i < 8; i++ {
		s.Add(k, "b", []byte{byte('a' + i)}, ActionSave)
	}
	s.Wait()
	vs := s.Versions(k)
	if len(vs) != 3 {
		t.Fatalf("%d versions", len(vs))
	}
	if c, _ := s.Content(k, vs[0]); string(c) != "h" {
		t.Fatalf("newest %q", c)
	}
	ents, _ := os.ReadDir(filepath.Join(s.dir, k))
	if len(ents) != 4 { // three blobs and the index
		t.Fatalf("%d files left", len(ents))
	}
}

func TestPruneAge(t *testing.T) {
	s := newStore(t)
	s.SetLimits(Limits{MaxDays: 10})
	now := time.Now()
	s.Now = func() time.Time { return now.Add(-20 * 24 * time.Hour) }
	k := Key("", "/a/old.asm")
	s.Add(k, "old", []byte("old"), ActionSave)
	s.Wait()
	s.Now = func() time.Time { return now }
	k2 := Key("", "/a/new.asm")
	s.Add(k2, "new", []byte("new"), ActionSave)
	s.Wait()
	// The prune of the first write ran before the old one existed; force one.
	s.mu.Lock()
	s.pruneAllLocked(now)
	s.mu.Unlock()
	if len(s.Versions(k)) != 0 {
		t.Fatal("old version kept")
	}
	if _, err := os.Stat(filepath.Join(s.dir, k)); err == nil {
		t.Fatal("empty folder kept")
	}
	if len(s.Versions(k2)) != 1 {
		t.Fatal("new version lost")
	}
}

func TestPruneSizeOldestFirst(t *testing.T) {
	s := newStore(t)
	s.SetLimits(Limits{MaxMB: 1})
	base := time.Now().Add(-time.Hour)
	var keys []string
	for i := 0; i < 4; i++ {
		i := i
		s.Now = func() time.Time { return base.Add(time.Duration(i) * time.Minute) }
		k := Key("", "/a/f"+string(rune('a'+i)))
		keys = append(keys, k)
		s.Add(k, "f", bytes.Repeat([]byte{byte('a' + i)}, 400<<10), ActionSave)
		s.Wait()
	}
	n, files := s.Size()
	if n > 1<<20 {
		t.Fatalf("size %d over the cap", n)
	}
	if files != 2 {
		t.Fatalf("%d files kept", files)
	}
	if len(s.Versions(keys[0])) != 0 || len(s.Versions(keys[1])) != 0 || len(s.Versions(keys[3])) != 1 {
		t.Fatal("not the oldest dropped")
	}
}

func TestCorruptIndex(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.asm")
	s.Add(k, "b", []byte("one"), ActionSave)
	s.Wait()
	idx := filepath.Join(s.dir, k, indexName)
	for _, bad := range []string{"", "{", "null", `{"v":9}`, `{"v":1,"versions":[{"t":1,"h":"zz","n":3},{"t":-5,"h":"` + strings.Repeat("a", 64) + `","n":3}]}`, strings.Repeat("x", maxIndexBytes+10)} {
		if err := os.WriteFile(idx, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		// The blob is intact: the index is rebuilt from it.
		if vs := s.Versions(k); len(vs) != 1 {
			t.Fatalf("index %.20q gave %d versions", bad, len(vs))
		}
		s.Add(k, "b", []byte("two"), ActionSave)
		s.Wait()
		vs := s.Versions(k)
		if len(vs) != 2 {
			t.Fatalf("after %.20q: %d versions", bad, len(vs))
		}
		got := map[string]bool{}
		for _, v := range vs {
			c, err := s.Content(k, v)
			if err != nil {
				t.Fatal(err)
			}
			got[string(c)] = true
		}
		if !got["one"] || !got["two"] {
			t.Fatalf("contents %v", got)
		}
		s.Clear()
		s.Add(k, "b", []byte("one"), ActionSave)
		s.Wait()
	}
}

// A damaged index.json must not make the next save delete the older blobs:
// three versions stay three (plus the new one), the damaged file is kept
// aside, and the damage is reported once.
func TestDamagedIndexKeepsOlderVersions(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.asm")
	for _, txt := range []string{"one", "two", "three"} {
		s.Add(k, "b", []byte(txt), ActionSave)
		s.Wait()
	}
	idx := filepath.Join(s.dir, k, indexName)
	if err := os.WriteFile(idx, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Add(k, "b", []byte("four"), ActionSave)
	s.Wait()
	if n := len(s.Versions(k)); n != 4 {
		t.Fatalf("%d versions, want 4", n)
	}
	if b, err := os.ReadFile(idx + ".bad"); err != nil || string(b) != "{" {
		t.Errorf("damaged index not kept aside: %q %v", b, err)
	}
	if !s.TakeDamaged() || s.TakeDamaged() {
		t.Error("damage must be reported exactly once")
	}
}

// A missing index.json with blobs left must not make the next save delete
// the older versions; nothing was damaged, so nothing is reported.
func TestMissingIndexKeepsOlderVersions(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.asm")
	for _, txt := range []string{"one", "two", "three"} {
		s.Add(k, "b", []byte(txt), ActionSave)
		s.Wait()
	}
	if err := os.Remove(filepath.Join(s.dir, k, indexName)); err != nil {
		t.Fatal(err)
	}
	s.Add(k, "b", []byte("four"), ActionSave)
	s.Wait()
	if n := len(s.Versions(k)); n != 4 {
		t.Fatalf("%d versions, want 4", n)
	}
	if s.TakeDamaged() {
		t.Error("a missing index is not damage")
	}
}

func TestDamagedBlob(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.asm")
	s.Add(k, "b", []byte("one"), ActionSave)
	s.Wait()
	v := s.Versions(k)[0]
	p := filepath.Join(s.dir, k, v.Hash+blobExt)
	os.WriteFile(p, []byte("two"), 0o600) // same size, other bytes
	if _, err := s.Content(k, v); err != ErrDamaged {
		t.Fatalf("err %v", err)
	}
	os.Remove(p)
	if len(s.Versions(k)) != 0 {
		t.Fatal("version without a blob listed")
	}
	if _, err := s.Content(k, v); err == nil {
		t.Fatal("missing blob read")
	}
}

func TestKeyWindowsAndProject(t *testing.T) {
	a := Key(`C:\Work\Game`, `C:\Work\Game\src\main.asm`)
	b := Key(`c:/work/game/`, `c:/work/game/src/main.asm`)
	if a != b {
		t.Fatal("slashes and case of a Windows path change the key")
	}
	if a == Key(`C:\Work\Game`, `C:\Work\Game\src\other.asm`) {
		t.Fatal("two files share a key")
	}
	// Moving the project folder gives another key; a file outside the project
	// is keyed by its path.
	if a == Key(`D:\Work\Game`, `D:\Work\Game\src\main.asm`) {
		t.Fatal("two projects share a key")
	}
	if Key(`C:\Work\Game`, `C:\Other\x.asm`) != Key("", `C:\Other\x.asm`) {
		t.Fatal("a file outside the project is not keyed by its path")
	}
	if Key("/p", "/p2/x") != Key("", "/p2/x") {
		t.Fatal("a sibling folder counts as inside")
	}
	if !validKey(a) {
		t.Fatal("key is not valid")
	}
	withFold(t, false)
	if runtime.GOOS != "windows" && Key("", "/A/b") == Key("", "/a/b") {
		t.Fatal("a Unix path is case sensitive")
	}
}

func TestCRLFContentKept(t *testing.T) {
	s := newStore(t)
	k := Key(`C:\p`, `C:\p\a.asm`)
	in := []byte("lda #1\r\nsta $d020\r\n")
	s.Add(k, "a.asm", in, ActionSave)
	s.Wait()
	got, err := s.Content(k, s.Versions(k)[0])
	if err != nil || !bytes.Equal(got, in) {
		t.Fatalf("%q %v", got, err)
	}
}

func TestAddDoesNotWait(t *testing.T) {
	s := newStore(t)
	release := make(chan struct{})
	s.hook = func() { <-release }
	k := Key("", "/a/b.asm")
	done := make(chan struct{})
	go func() {
		for i := 0; i < 5; i++ {
			s.Add(k, "b", []byte{byte(i + 1)}, ActionSave)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Add waits for the writer")
	}
	close(release)
	s.Wait()
	if n := len(s.Versions(k)); n != 5 {
		t.Fatalf("%d versions", n)
	}
}

func TestQueueBound(t *testing.T) {
	s := newStore(t)
	release := make(chan struct{})
	s.hook = func() { <-release }
	k := Key("", "/a/b.asm")
	big := bytes.Repeat([]byte("x"), MaxFileBytes)
	queued := 0
	for i := 0; i < 40; i++ {
		b := append([]byte(nil), big...)
		b[0] = byte(i + 1)
		if s.Add(k, "b", b, ActionSave) {
			queued++
		}
	}
	if queued >= 40 || queued < 10 {
		t.Fatalf("queued %d", queued)
	}
	close(release)
	s.Wait()
}

func TestClearAndSize(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.asm")
	s.Add(k, "b", []byte("12345"), ActionSave)
	s.Wait()
	if n, f := s.Size(); n != 5 || f != 1 {
		t.Fatalf("%d %d", n, f)
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if n, f := s.Size(); n != 0 || f != 0 || len(s.Versions(k)) != 0 {
		t.Fatalf("%d %d", n, f)
	}
	if err := Open("").Clear(); err != nil {
		t.Fatal(err)
	}
}

func TestNilAndEmptyStore(t *testing.T) {
	var s *Store
	if s.Add("x", "n", []byte("a"), ActionSave) || s.Versions("x") != nil {
		t.Fatal("nil store works")
	}
	if Open("").Add(Key("", "/a"), "n", []byte("a"), ActionSave) {
		t.Fatal("empty store keeps")
	}
}

// Repeated saves of changing content keep the folder and the queue bounded.
func TestRepeatedSavesBounded(t *testing.T) {
	s := newStore(t)
	s.SetLimits(Limits{MaxVersions: 5})
	k := Key("", "/a/b.asm")
	for i := 0; i < 120; i++ {
		s.Add(k, "b", []byte(strings.Repeat("x", 100)+string(rune('0'+i%10))+string(rune(i))), ActionSave)
		if i%50 == 0 {
			s.Wait()
		}
	}
	s.Wait()
	ents, _ := os.ReadDir(filepath.Join(s.dir, k))
	if len(ents) > 6 {
		t.Fatalf("%d files in the folder", len(ents))
	}
	s.qmu.Lock()
	q, qb := len(s.queue), s.qbytes
	s.qmu.Unlock()
	if q != 0 || qb != 0 {
		t.Fatalf("queue %d %d", q, qb)
	}
}

func TestAddBinarySafetyCopy(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.asm")
	bin := []byte{0x41, 0x42, 0, 0x0D, 0x0A, 0xFF}
	if s.Add(k, "b", bin, ActionReplace) {
		t.Fatal("Add kept binary")
	}
	if s.AddBinary(k, "b", bytes.Repeat([]byte{0}, MaxFileBytes+1), ActionReplace) {
		t.Fatal("AddBinary kept content over the cap")
	}
	if s.AddBinary("bad", "b", bin, ActionReplace) {
		t.Fatal("bad key accepted")
	}
	s.Add(k, "b", []byte("text"), ActionSave)
	if !s.AddBinary(k, "b", bin, ActionReplace) {
		t.Fatal("binary safety copy refused")
	}
	s.Wait()
	vs := s.Versions(k)
	if len(vs) != 2 || !vs[0].Binary || vs[1].Binary {
		t.Fatalf("versions %+v", vs)
	}
	got, err := s.Content(k, vs[0])
	if err != nil || !bytes.Equal(got, bin) {
		t.Fatalf("content %v %v", got, err)
	}
	// The mark survives a reopen of the folder.
	s2 := Open(s.Dir())
	if vs2 := s2.Versions(k); len(vs2) != 2 || !vs2[0].Binary {
		t.Fatalf("after reopen %+v", vs2)
	}
}

// Binary safety copies have a bounded share: they evict their own older
// copies (the newest of a file always stays) and leave the text history alone.
func TestBinaryShareKeepsTextHistory(t *testing.T) {
	s := newStore(t)
	s.SetLimits(Limits{MaxMB: 1}) // binary share: about 200 KB
	text := Key("", "/a/text.asm")
	s.Add(text, "text.asm", bytes.Repeat([]byte("lda #1\n"), 10000), ActionSave) // 70 KB
	base := time.Now()
	for i := 0; i < 6; i++ {
		now := base.Add(time.Duration(i) * time.Second)
		s.Now = func() time.Time { return now }
		blob := bytes.Repeat([]byte{byte(i + 1)}, 100<<10)
		blob[0] = 0
		if !s.AddBinary(Key("", "/a/b.bin"), "b", blob, ActionSave) {
			t.Fatal("not queued")
		}
		s.Wait()
	}
	if n := len(s.Versions(text)); n != 1 {
		t.Fatalf("text versions %d, want 1", n)
	}
	kept := len(s.Versions(Key("", "/a/b.bin")))
	if kept < 1 || kept > 2 {
		t.Fatalf("%d binary copies kept, want 1 or 2", kept)
	}
	if v := s.Versions(Key("", "/a/b.bin")); len(v) == 0 || v[0].Size != 100<<10 || v[0].Hash == "" {
		t.Fatalf("newest binary copy lost: %+v", v)
	}
}

// With a full write queue a safety copy is written at once, not dropped.
func TestAddSafeFullQueueWritesNow(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/x.bin")
	s.qmu.Lock()
	s.qbytes = MaxQueueBytes
	s.qmu.Unlock()
	if s.Add(Key("", "/a/y.asm"), "y", []byte("x"), ActionSave) {
		t.Fatal("Add queued past the cap")
	}
	if !s.AddSafe(k, "x.bin", []byte{0, 1, 2}, ActionReplace) {
		t.Fatal("AddSafe refused")
	}
	vs := s.Versions(k)
	if len(vs) != 1 || !vs[0].Binary {
		t.Fatalf("versions %+v", vs)
	}
}

// A binary safety copy larger than the binary share survives the prune its
// own add triggers; an older binary copy goes instead.
func TestAddSafeCopyLargerThanShareSurvives(t *testing.T) {
	s := newStore(t)
	s.SetLimits(Limits{MaxMB: 5}) // binary share: 1 MB
	big := func(b byte) []byte {
		d := bytes.Repeat([]byte{b}, 1536<<10) // 1.5 MB
		d[0] = 0
		return d
	}
	k, old := Key("", "/a/a.bin"), Key("", "/a/old.bin")
	base := time.Now()
	s.Now = func() time.Time { return base }
	if !s.AddSafe(old, "old.bin", big(1), ActionReplace) {
		t.Fatal("AddSafe refused")
	}
	s.Wait()
	s.Now = func() time.Time { return base.Add(time.Second) }
	if !s.AddSafe(k, "a.bin", big(2), ActionReplace) {
		t.Fatal("AddSafe refused")
	}
	s.Wait()
	if v := s.Versions(k); len(v) != 1 || !v[0].Binary {
		t.Fatalf("the copy just added is gone: %+v", v)
	}
	// The only copy of another file stays too: the limit is soft for the
	// newest binary copy of each file.
	if v := s.Versions(old); len(v) != 1 {
		t.Fatalf("the only copy of another file was dropped: %+v", v)
	}
}

// A copy larger than the whole limit (MaxMB 1, copy 1.5 MB) survives its own
// add: the global size loop does not drop the one just added.
func TestAddSafeCopyLargerThanWholeLimitSurvives(t *testing.T) {
	s := newStore(t)
	s.SetLimits(Limits{MaxMB: 1})
	d := bytes.Repeat([]byte{7}, 1536<<10)
	d[0] = 0
	k := Key("", "/a/a.bin")
	if !s.AddSafe(k, "a.bin", d, ActionReplace) {
		t.Fatal("AddSafe refused")
	}
	s.Wait()
	if v := s.Versions(k); len(v) != 1 || !v[0].Binary {
		t.Fatalf("the copy just added is gone: %+v", v)
	}
}

// Two files, a small limit: the bigger, newer copy of B does not remove the
// only copy of A, but an older binary copy of A goes before its newest.
func TestPruneKeepsNewestBinaryCopyOfEachFile(t *testing.T) {
	s := newStore(t)
	s.SetLimits(Limits{MaxMB: 5}) // binary share: 1 MB
	mk := func(n int, b byte) []byte {
		d := bytes.Repeat([]byte{b}, n)
		d[0] = 0
		return d
	}
	a, b := Key("", "/a/a.bin"), Key("", "/a/b.bin")
	base := time.Now()
	at := func(sec int) { s.Now = func() time.Time { return base.Add(time.Duration(sec) * time.Second) } }
	at(0)
	s.AddSafe(a, "a.bin", mk(300<<10, 1), ActionReplace)
	s.Wait()
	at(1)
	s.AddSafe(a, "a.bin", mk(300<<10, 2), ActionReplace)
	s.Wait()
	at(2)
	s.AddSafe(b, "b.bin", mk(1536<<10, 3), ActionReplace) // bigger than the share
	s.Wait()
	if v := s.Versions(b); len(v) != 1 {
		t.Fatalf("B lost its copy: %+v", v)
	}
	va := s.Versions(a)
	if len(va) != 1 || !va[0].Binary {
		t.Fatalf("A must keep exactly its newest copy: %+v", va)
	}
	c, err := s.Content(a, va[0])
	if err != nil || c[1] != 2 {
		t.Fatalf("A kept the wrong copy: %v", err)
	}
}

func withFold(t *testing.T, on bool) {
	t.Helper()
	old := foldCase
	foldCase = on
	t.Cleanup(func() { foldCase = old })
}

func TestKeyFoldsCaseOnCaseInsensitiveVolumes(t *testing.T) {
	withFold(t, true)
	if Key("/p", "/p/Foo.asm") != Key("/p", "/p/foo.asm") {
		t.Error("Foo.asm and foo.asm have two keys")
	}
	if Key("/P", "/P/a.asm") != Key("/p", "/p/a.asm") {
		t.Error("the case of the project folder changes the key")
	}
	if Key("", "/A/b.asm") != Key("", "/a/B.asm") {
		t.Error("a file outside a project keeps the case")
	}
	withFold(t, false)
	if Key("/p", "/p/Foo.asm") == Key("/p", "/p/foo.asm") {
		t.Error("a case-sensitive volume must keep two files")
	}
}

func TestAdoptMergesTwoOldHistories(t *testing.T) {
	withFold(t, true)
	s := newStore(t)
	t0 := time.Now().Add(-time.Hour)
	at := func(d time.Duration) { s.Now = func() time.Time { return t0.Add(d) } }
	upper, lower := legacyKey("/p", "/p/Foo.asm"), legacyKey("/p", "/p/foo.asm")
	if upper == lower {
		t.Fatal("the legacy keys must differ")
	}
	at(0)
	s.Add(upper, "Foo.asm", []byte("one"), ActionSave)
	s.Wait()
	at(time.Minute)
	s.Add(lower, "foo.asm", []byte("two"), ActionSave)
	s.Wait()
	at(2 * time.Minute)
	s.Add(upper, "Foo.asm", []byte("three"), ActionSave)
	s.Wait()
	s.Adopt("/p", "/p/Foo.asm", "Foo.asm")
	s.Adopt("/p", "/p/foo.asm", "Foo.asm") // nothing to do: the key is the folded one
	s.Adopt("/p", "/p/Foo.asm", "Foo.asm") // a second call does nothing
	k := Key("/p", "/p/Foo.asm")
	vs := s.Versions(k)
	if len(vs) != 3 {
		t.Fatalf("merged versions %+v", vs)
	}
	for i, want := range []string{"three", "two", "one"} {
		got, err := s.Content(k, vs[i])
		if err != nil || string(got) != want {
			t.Errorf("version %d: %q %v, want %q", i, got, err, want)
		}
	}
	// The all-lower-case legacy key is the folded key itself.
	if k != lower {
		t.Error("the folded key should equal the lower-case legacy key")
	}
	if _, err := os.Stat(filepath.Join(s.dir, upper)); err == nil {
		t.Error("the old folder is kept")
	}
	// New writes land in the one history.
	s.Add(k, "Foo.asm", []byte("four"), ActionSave)
	s.Wait()
	if n := len(s.Versions(k)); n != 4 {
		t.Errorf("after a write: %d versions", n)
	}
}

func TestAdoptMovesASingleOldHistory(t *testing.T) {
	withFold(t, true)
	s := newStore(t)
	old := legacyKey("", "/A/B.asm")
	s.Add(old, "/A/B.asm", []byte("x"), ActionSave)
	s.Wait()
	s.Adopt("", "/A/B.asm", "/A/B.asm")
	if len(s.Versions(Key("", "/A/B.asm"))) != 1 || len(s.Versions(old)) != 0 {
		t.Fatal("the history did not move to the folded key")
	}
}

func TestMoveCaseOnlyRenameKeepsHistoryAndRenamesIt(t *testing.T) {
	withFold(t, true)
	s := newStore(t)
	k := Key("/p", "/p/foo.asm")
	s.Add(k, "foo.asm", []byte("x"), ActionSave)
	s.Wait()
	if err := s.Move(k, Key("/p", "/p/Foo.asm"), "Foo.asm"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	idx := s.loadIndexLocked(s.keyDir(k))
	s.mu.Unlock()
	if idx.Name != "Foo.asm" || len(idx.Versions) != 1 {
		t.Fatalf("name %q, %d versions", idx.Name, len(idx.Versions))
	}
}

// The Git worker and the UI can adopt the same file at once. Run with -race:
// the merge happens once, whoever wins, and no version is lost or doubled.
func TestAdoptTwoGoroutinesAtOnce(t *testing.T) {
	withFold(t, true)
	for round := 0; round < 20; round++ {
		s := newStore(t)
		t0 := time.Now().Add(-time.Hour)
		upper, cur := legacyKey("/p", "/p/Foo.asm"), Key("/p", "/p/Foo.asm")
		s.Now = func() time.Time { return t0 }
		s.Add(upper, "Foo.asm", []byte("one"), ActionSave)
		s.Wait()
		s.Now = func() time.Time { return t0.Add(time.Minute) }
		s.Add(cur, "foo.asm", []byte("two"), ActionSave)
		s.Wait()
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.Adopt("/p", "/p/Foo.asm", "Foo.asm")
			}()
		}
		wg.Wait()
		k := Key("/p", "/p/Foo.asm")
		if vs := s.Versions(k); len(vs) != 2 {
			t.Fatalf("round %d: %d versions, want 2", round, len(vs))
		}
		if len(s.Versions(upper)) != 0 {
			t.Fatalf("round %d: the old history is left", round)
		}
	}
}

// A version rebuilt from its blob keeps the Binary flag and says it was
// rebuilt.
func TestRebuildKeepsBinaryFlagAndMarksRebuilt(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.bin")
	s.AddSafe(k, "b", []byte{0, 1, 2, 3}, ActionOutside)
	s.AddSafe(k, "b", []byte("text\n"), ActionSave)
	s.Wait()
	if err := os.Remove(filepath.Join(s.dir, k, indexName)); err != nil {
		t.Fatal(err)
	}
	vs := s.Versions(k)
	if len(vs) != 2 {
		t.Fatalf("versions %+v", vs)
	}
	for _, v := range vs {
		if v.Action != ActionRebuilt || v.Binary != (v.Size == 4) {
			t.Fatalf("version %+v", v)
		}
	}
}

// An index that cannot be read right now (here: it is a directory) is not
// damage: it is not set aside, no warning is raised, the blobs are listed.
func TestUnreadableIndexIsNotReportedAsDamaged(t *testing.T) {
	s := newStore(t)
	k := Key("", "/a/b.asm")
	s.Add(k, "b", []byte("one"), ActionSave)
	s.Wait()
	idx := filepath.Join(s.dir, k, indexName)
	os.Remove(idx)
	if err := os.Mkdir(idx, 0o700); err != nil {
		t.Fatal(err)
	}
	if len(s.Versions(k)) != 1 || s.TakeDamaged() {
		t.Fatal("unreadable index treated as damage")
	}
	if _, err := os.Stat(idx + ".bad"); err == nil {
		t.Fatal("index set aside")
	}
}
