// SPDX-License-Identifier: Unlicense OR MIT

package text

import (
	"strconv"
	"testing"

	"gioui.org/op/clip"
)

func TestLayoutLRU(t *testing.T) {
	c := new(layoutCache)
	put := func(i int) {
		c.Put(layoutKey{str: strconv.Itoa(i)}, document{})
	}
	get := func(i int) bool {
		_, ok := c.Get(layoutKey{str: strconv.Itoa(i)})
		return ok
	}
	testLRU(t, put, get)
}

func TestPathLRU(t *testing.T) {
	c := new(pathCache)
	shaped := []Glyph{{ID: 1}}
	put := func(i int) {
		c.Put(uint64(i), shaped, clip.PathSpec{})
	}
	get := func(i int) bool {
		_, ok := c.Get(uint64(i), shaped)
		return ok
	}
	testLRU(t, put, get)
}

func testLRU(t *testing.T, put func(i int), get func(i int) bool) {
	for i := range maxSize {
		put(i)
	}
	for i := range maxSize {
		if !get(i) {
			t.Fatalf("key %d was evicted", i)
		}
	}
	put(maxSize)
	for i := 1; i < maxSize+1; i++ {
		if !get(i) {
			t.Fatalf("key %d was evicted", i)
		}
	}
	if i := 0; get(i) {
		t.Fatalf("key %d was not evicted", i)
	}
}

// PageZero: the path cache is bounded by estimated bytes as well as entries.
func TestPathLRUByteCap(t *testing.T) {
	c := new(pathCache)
	c.glyphBytes, c.maxBytes = pathGlyphBytes, pathCacheBytes
	run := make([]Glyph, 40) // 40 glyphs ~ 32 KB estimated
	for i := range run {
		run[i].ID = GlyphID(i + 1)
	}
	for i := 0; i < 400; i++ {
		run[0].ID = GlyphID(1000 + i)
		c.Put(uint64(i), run, clip.PathSpec{})
	}
	if c.cache.bytes > pathCacheBytes {
		t.Fatalf("cache holds %d estimated bytes, cap %d", c.cache.bytes, pathCacheBytes)
	}
	if n := len(c.cache.m); n >= 400 || n < 50 {
		t.Fatalf("cache holds %d entries, want the byte cap to keep about 100", n)
	}
	run[0].ID = GlyphID(1000 + 399)
	if _, ok := c.Get(399, run); !ok {
		t.Fatal("newest entry was evicted")
	}
	// Replacing a key keeps the count right.
	before := c.cache.bytes
	c.Put(399, run, clip.PathSpec{})
	if c.cache.bytes != before {
		t.Fatalf("replacing changed bytes from %d to %d", before, c.cache.bytes)
	}
}
