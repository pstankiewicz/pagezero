package hvsc

import (
	"bufio"
	"context"
	"crypto/md5" //nolint:gosec // Songlengths.md5 is keyed by MD5
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"pagezero/internal/sid"
)

// A check against a real copy of the High Voltage SID Collection. It needs
// the folder in PZ_HVSC_REAL (the folder with DOCUMENTS and MUSICIANS, or its
// parent), is skipped otherwise, and reads the collection only: nothing of it
// is copied or kept. Run it with
//
//	PZ_HVSC_REAL=/path/to/C64Music go test -run TestRealHVSC -v ./internal/hvsc
func TestRealHVSC(t *testing.T) {
	dir := os.Getenv("PZ_HVSC_REAL")
	if dir == "" {
		t.Skip("PZ_HVSC_REAL is not set")
	}
	root, err := ResolveRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	var m0 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)

	// Indexing, without and with the cache.
	cache := t.TempDir()
	t0 := time.Now()
	ix, cached, err := Load(context.Background(), root, Options{CacheDir: cache}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cold := time.Since(t0)
	var m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m1)
	t.Logf("index: %d tunes, truncated=%v, cached=%v, %v, heap +%d KiB", ix.Len(), ix.Truncated, cached, cold, (int64(m1.HeapAlloc)-int64(m0.HeapAlloc))/1024)
	if ix.Truncated {
		t.Error("the full collection hits the cap")
	}
	t0 = time.Now()
	ix2, cached2, err := Load(context.Background(), root, Options{CacheDir: cache}, nil)
	if err != nil || !cached2 || ix2.Len() != ix.Len() {
		t.Fatalf("cache: %v cached=%v len=%d", err, cached2, ix2.Len())
	}
	t.Logf("index from the cache: %v", time.Since(t0))
	if fi, err := os.Stat(CacheFile(cache, root)); err == nil {
		t.Logf("cache file: %d KiB", fi.Size()/1024)
	}

	// Search.
	for _, q := range []string{"hubbard", "commando", "lukasz", "galway ocean", "zzzzqq", "a", "", "Jeroen Tel cybernoid", "ęł"} {
		t0 = time.Now()
		found, more := ix.Search(q, 5000)
		t.Logf("search %-22q: %5d found, more=%v, %v", q, len(found), more, time.Since(t0))
	}
	if found, _ := ix.Search("commando", 50); len(found) == 0 {
		t.Error("no Commando in the collection")
	}

	// STIL.
	docs := filepath.Join(root, "DOCUMENTS")
	f, err := os.Open(filepath.Join(docs, "STIL.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t0 = time.Now()
	stil, err := ParseSTIL(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("STIL: %d entries, %v", stil.Len(), time.Since(t0))
	var dirs, files, subs, items, nonUTF8, bad int
	missing := 0
	for i := 0; i < ix.Len(); i++ {
		if e := stil.Lookup(ix.PathAt(i)); e != nil {
			files++
			for _, s := range e.Sections {
				if s.Subtune > 0 {
					subs++
				}
				for _, it := range s.Items {
					items++
					if !utf8.ValidString(it.Text) {
						nonUTF8++
					}
				}
			}
		}
	}
	// Every file path that STIL names must be a tune of the index.
	known := map[string]bool{}
	for i := 0; i < ix.Len(); i++ {
		known[stilKey(ix.PathAt(i))] = true
	}
	for k, e := range stil.entries {
		if strings.HasSuffix(e.Path, "/") {
			dirs++
		} else if !known[k] {
			missing++
			if missing <= 5 {
				t.Logf("STIL path not in the index: %q", e.Path)
			}
		}
		if len(e.Sections) == 0 {
			bad++
		}
	}
	t.Logf("STIL: %d tunes of the index have an entry, %d directory entries, %d subtune sections, %d items, %d not UTF-8, %d entries without fields, %d file paths not in the index", files, dirs, subs, items, nonUTF8, bad, missing)

	// What the field lines of the file are, to see that the parser knows them all.
	counts := map[string]int{}
	sf, _ := os.Open(filepath.Join(docs, "STIL.txt"))
	sc := bufio.NewScanner(sf)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), "\r")
		if l == "" || l[0] == '#' || l[0] == '/' || l[0] == ' ' && !strings.Contains(l[:min(len(l), 12)], ":") {
			continue
		}
		if i := strings.IndexByte(l, ':'); i > 0 && i < 12 {
			counts[strings.TrimSpace(l[:i])]++
		} else if strings.HasPrefix(l, "(#") {
			counts["(#n)"]++
		} else if l[0] != ' ' {
			counts["other: "+l[:min(len(l), 20)]]++
		}
	}
	sf.Close()
	for k, n := range counts {
		if n > 50 || strings.HasPrefix(k, "other") {
			t.Logf("STIL line kind %-20q %d", k, n)
		}
	}

	// Songlengths.md5.
	lf, err := os.Open(filepath.Join(docs, "Songlengths.md5"))
	if err != nil {
		t.Fatal(err)
	}
	t0 = time.Now()
	lens, err := ParseSonglengths(lf)
	lf.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Songlengths: %d tunes, %v", lens.Len(), time.Since(t0))

	// The key: the MD5 of the whole file, for every tune of the index.
	var hitWhole, hitClassic, miss, bad2, songsMismatch int
	t0 = time.Now()
	for i := 0; i < ix.Len(); i++ {
		p, err := ix.FilePath(i)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tune, perr := sid.Parse(b)
		if perr != nil {
			bad2++
			if bad2 <= 5 {
				t.Logf("does not parse: %s: %v", ix.PathAt(i), perr)
			}
		}
		whole, classic := Hashes(b, tune)
		d, ok := lens.Lookup(whole)
		switch {
		case ok:
			hitWhole++
			if tune != nil && len(d) != tune.Songs {
				songsMismatch++
				if songsMismatch <= 5 {
					t.Logf("songs %d, lengths %d: %s", tune.Songs, len(d), ix.PathAt(i))
				}
			}
		default:
			if _, ok := lens.Lookup(classic); ok {
				hitClassic++
			} else {
				miss++
				if miss <= 8 {
					t.Logf("no length: %s", ix.PathAt(i))
				}
			}
		}
	}
	t.Logf("Songlengths keys: whole-file hash %d, only classic hash %d, none %d, unparsable files %d, song count differs %d (%v for hashing the collection)", hitWhole, hitClassic, miss, bad2, songsMismatch, time.Since(t0))

	// The comment above each line names the file: the line must be that file's.
	lf, _ = os.Open(filepath.Join(docs, "Songlengths.md5"))
	sc = bufio.NewScanner(lf)
	var path string
	var checked, wrong int
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), "\r")
		if strings.HasPrefix(l, "; /") {
			path = l[2:]
			continue
		}
		if path == "" || len(l) < 33 || l[32] != '=' {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(path, "/"))))
		if err == nil {
			sum := md5.Sum(b) //nolint:gosec
			checked++
			if hex.EncodeToString(sum[:]) != strings.ToLower(l[:32]) {
				wrong++
				if wrong <= 5 {
					t.Logf("hash of %s differs from the line", path)
				}
			}
		}
		path = ""
	}
	lf.Close()
	t.Logf("Songlengths: %d lines checked against the file named above them, %d differ", checked, wrong)
	if checked == 0 || wrong*100 > checked {
		t.Errorf("the MD5 key is not the whole file: %d of %d differ", wrong, checked)
	}
}
