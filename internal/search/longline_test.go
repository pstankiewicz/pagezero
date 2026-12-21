package search

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func allocated(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// Find next and previous on a 2 MiB single line must not allocate memory
// proportional to the line on every press.
func TestLongLineRegexFindIsCheap(t *testing.T) {
	data := []byte(strings.Repeat("a", 2<<20))
	for _, pat := range []string{"a", `\w`, "."} {
		m, err := Compile(pat, Options{Regex: true, Case: true})
		if err != nil {
			t.Fatal(err)
		}
		mid := len(data) / 2
		start := time.Now()
		var s, e int
		var ok bool
		n := allocated(func() { s, e, ok = m.Find(data, mid) })
		if !ok || s != mid || e != mid+1 {
			t.Fatalf("%q Find = %d %d %v", pat, s, e, ok)
		}
		if n > 4<<20 {
			t.Errorf("%q Find allocated %d bytes", pat, n)
		}
		n = allocated(func() { s, e, ok = m.FindLast(data, mid) })
		if !ok || s != mid-1 || e != mid {
			t.Fatalf("%q FindLast = %d %d %v", pat, s, e, ok)
		}
		if n > 8<<20 {
			t.Errorf("%q FindLast allocated %d bytes", pat, n)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%q took %v", pat, d)
		}
	}
}

func TestLongLineRegexFindKeepsMeaning(t *testing.T) {
	data := []byte(strings.Repeat("ab ", 100000) + "needle " + strings.Repeat("ab ", 100000))
	m, err := Compile(`\bneedle\b`, Options{Regex: true, Case: true})
	if err != nil {
		t.Fatal(err)
	}
	s, e, ok := m.Find(data, 300000-10)
	if !ok || string(data[s:e]) != "needle" {
		t.Fatalf("Find = %d %d %v", s, e, ok)
	}
	m, _ = Compile(`ne+dle|n`, Options{Regex: true, Case: true})
	s, e, ok = m.FindLast(data, len(data))
	if !ok || data[s] != 'n' {
		t.Fatalf("FindLast = %d %d %v", s, e, ok)
	}
	m, _ = Compile(`needle ab`, Options{Regex: true, Case: true})
	s, e, ok = m.FindLast(data, len(data))
	if !ok || string(data[s:e]) != "needle ab" {
		t.Fatalf("FindLast text = %q", data[s:e])
	}
}
