package gfx

import (
	"bytes"
	"math/rand"
	"runtime"
	"testing"
)

// randomProject builds a project through Load with many duplicate characters
// and tiles, unused ones and, now and then, references beyond what exists.
func randomProject(t testing.TB, r *rand.Rand) *TileMap {
	t.Helper()
	d := TileMapData{Version: []byte{4, 5, 7}[r.Intn(3)], Mode: byte(r.Intn(2)), Colours: [5]byte{6, 2, 7, 0, 1}}
	if d.Version == 7 && r.Intn(3) == 0 {
		d.Mode = byte(TileECM)
	}
	d.Method = byte(r.Intn(3))
	d.TileSystem = d.Version <= 4 || r.Intn(4) != 0
	if !d.TileSystem && d.Method == ColourPerTile {
		d.Method = ColourPerChar
	}
	if d.Version <= 4 && d.Method == ColourPerChar && r.Intn(2) == 0 {
		d.Method = ColourGlobal
	}
	nc := 3 + r.Intn(60)
	pool := make([][8]byte, 6)
	for i := range pool {
		for k := range pool[i] {
			pool[i][k] = byte(r.Intn(256))
		}
	}
	for i := 0; i < nc; i++ {
		g := pool[r.Intn(len(pool))]
		d.Chars = append(d.Chars, g[:]...)
		a := byte(r.Intn(4)) << 4
		if d.Version >= 5 {
			a |= byte(r.Intn(4)) * 5 // colours 0, 5, 10, 15
		}
		d.CharAttr = append(d.CharAttr, a)
	}
	tw, th := 2, 2
	if r.Intn(3) == 0 {
		tw, th = 3, 2
	}
	if d.Version <= 4 {
		th = tw
	}
	nt := 0
	if d.TileSystem {
		d.TileW, d.TileH = tw, th
		nt = 2 + r.Intn(40)
		sub := 1 + r.Intn(nc)
		base := make([][]int, 4)
		for i := range base {
			for k := 0; k < tw*th; k++ {
				base[i] = append(base[i], r.Intn(sub))
			}
		}
		for i := 0; i < nt; i++ {
			c := base[r.Intn(len(base))]
			for k := 0; k < tw*th; k++ {
				v := c[k]
				if r.Intn(8) == 0 {
					v = r.Intn(sub)
				}
				if d.Mode == byte(TileECM) {
					v |= r.Intn(4) << 6
				}
				d.Tiles = append(d.Tiles, byte(v), byte(v>>8))
				if d.Version <= 4 {
					d.CellAttr = append(d.CellAttr, byte(r.Intn(3))*5)
				}
			}
			d.TileColour = append(d.TileColour, byte(r.Intn(3)*5))
			d.TileTag = append(d.TileTag, byte(r.Intn(2)))
			if r.Intn(3) == 0 {
				d.TileNames = append(d.TileNames, byte('a'+i%26), 0)
			} else {
				d.TileNames = append(d.TileNames, 0)
			}
		}
	}
	d.MapW, d.MapH = 3+r.Intn(12), 2+r.Intn(8)
	things := nc
	if d.TileSystem {
		things = nt
	}
	sub := 1 + r.Intn(things)
	for i := 0; i < d.MapW*d.MapH; i++ {
		v := r.Intn(sub)
		if r.Intn(40) == 0 {
			v = things + r.Intn(3) // a broken reference
		}
		if !d.TileSystem && d.Mode == byte(TileECM) {
			v |= r.Intn(4) << 6
		}
		d.Map = append(d.Map, byte(v), byte(v>>8))
	}
	m := NewTileMapEmpty()
	if err := m.Load(d); err != nil {
		t.Fatalf("load: %v", err)
	}
	return m
}

func allBytes(m *TileMap) [][]byte {
	var out [][]byte
	for p := Part(0); p < numParts; p++ {
		out = append(out, m.Bytes(p))
	}
	return out
}

func sameBytes(a, b [][]byte) bool {
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

func renderAll(m *TileMap) []uint8 {
	w, h := m.MapSize()
	pix, _, _ := m.RenderMap(0, 0, w, h)
	return pix
}

func TestOptimiseKeepsThePictureAndUndoRestoresBytes(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	removed := 0
	for n := 0; n < 400; n++ {
		m := randomProject(t, r)
		pic, before := renderAll(m), allBytes(m)
		nc, nt, size := m.Chars(), m.Tiles(), m.DataBytes()
		w, h := m.MapSize()
		plan := m.PlanOptimise()
		rep, err := m.Optimise()
		if err != nil {
			t.Fatalf("%d: %v", n, err)
		}
		if rep.CharsRemoved != plan.CharsRemoved || rep.TilesRemoved != plan.TilesRemoved || rep.BytesSaved != plan.BytesSaved {
			t.Fatalf("%d: plan differs from the result", n)
		}
		if m.Chars() != nc-rep.CharsRemoved || m.Tiles() != nt-rep.TilesRemoved || m.Chars() != rep.CharsLeft || m.Tiles() != rep.TilesLeft {
			t.Fatalf("%d: counts %d/%d after, report %+v", n, m.Chars(), m.Tiles(), rep)
		}
		if size-m.DataBytes() != rep.BytesSaved {
			t.Fatalf("%d: saved %d, report says %d", n, size-m.DataBytes(), rep.BytesSaved)
		}
		if mw, mh := m.MapSize(); mw != w || mh != h {
			t.Fatalf("%d: map size changed", n)
		}
		if !bytes.Equal(pic, renderAll(m)) {
			t.Fatalf("%d: the picture changed (mode %d method %d version %d)", n, m.Mode(), m.Method(), m.Version())
		}
		if rep.Nothing() {
			if m.UndoSteps() != 0 {
				t.Fatalf("%d: a step for nothing", n)
			}
			continue
		}
		removed++
		if m.UndoSteps() != 1 {
			t.Fatalf("%d: %d undo steps", n, m.UndoSteps())
		}
		after := allBytes(m)
		if again, _ := m.Optimise(); !again.Nothing() || m.UndoSteps() != 1 {
			t.Fatalf("%d: a second pass removes more", n)
		}
		if !m.Undo() || !sameBytes(before, allBytes(m)) {
			t.Fatalf("%d: undo does not restore the bytes", n)
		}
		if !bytes.Equal(pic, renderAll(m)) {
			t.Fatalf("%d: undo changed the picture", n)
		}
		if !m.Redo() || !sameBytes(after, allBytes(m)) {
			t.Fatalf("%d: redo does not repeat the step", n)
		}
	}
	if removed < 100 {
		t.Fatalf("only %d projects had something to remove", removed)
	}
}

// pair makes a project of two tiles of 1x1 over two characters with the same
// image and the given attributes; the map shows tile 0 and tile 1.
func pair(t *testing.T, mode TileMode, method, version int, a0, a1 byte) *TileMap {
	t.Helper()
	d := TileMapData{Version: byte(version), Method: byte(method), Mode: byte(mode), TileSystem: true, TileW: 1, TileH: 1,
		Colours: [5]byte{6, 2, 7, 0, 1}, MapW: 2, MapH: 1, Map: []byte{0, 0, 1, 0}, Tiles: []byte{0, 0, 1, 0},
		TileColour: []byte{3, 3}, TileTag: []byte{0, 0}}
	for i := 0; i < 2; i++ {
		d.Chars = append(d.Chars, 0x3C, 0x42, 0x81, 0, 0, 0, 0, 0x18)
	}
	d.CharAttr = []byte{a0, a1}
	if version <= 4 {
		d.CellAttr = []byte{1, 1}
	}
	m := NewTileMapEmpty()
	if err := m.Load(d); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestOptimiseDuplicatesRespectTheColourMethod(t *testing.T) {
	// The two characters have the same image but their own attribute; tile 1
	// shows character 1, so it is a copy of tile 0 only when the characters
	// are.
	cases := []struct {
		name         string
		mode         TileMode
		method, ver  int
		a0, a1       byte
		chars, tiles int // left
	}{
		{"global ignores colour", TileHires, ColourGlobal, 7, 1, 2, 1, 1},
		{"per tile ignores char colour", TileHires, ColourPerTile, 7, 1, 2, 1, 1},
		{"per char keeps different colours", TileHires, ColourPerChar, 7, 1, 2, 2, 2},
		{"per char merges the same colour", TileHires, ColourPerChar, 7, 2, 2, 1, 1},
		{"per char keeps hires and multicolour apart", TileMulti, ColourPerChar, 7, 3, 11, 2, 2},
		{"material is kept apart", TileHires, ColourGlobal, 7, 0x11, 0x21, 2, 2},
		{"per cell colour in versions 1-4", TileHires, ColourPerChar, 4, 1, 2, 1, 1},
	}
	for _, c := range cases {
		m := pair(t, c.mode, c.method, c.ver, c.a0, c.a1)
		pic := renderAll(m)
		rep, err := m.Optimise()
		if err != nil || m.Chars() != c.chars || m.Tiles() != c.tiles {
			t.Errorf("%s: %d chars %d tiles left (%+v, %v), want %d and %d", c.name, m.Chars(), m.Tiles(), rep, err, c.chars, c.tiles)
		}
		if !bytes.Equal(pic, renderAll(m)) {
			t.Errorf("%s: the picture changed", c.name)
		}
	}
	// Tiles of different colour stay apart under the colour per tile.
	m := pair(t, TileHires, ColourPerTile, 7, 0, 0)
	_ = m.SetTileColour(1, 5)
	if rep, _ := m.Optimise(); rep.TilesRemoved != 0 {
		t.Errorf("tiles of different colour merged: %+v", rep)
	}
	// Under the colour per cell a different cell colour keeps tiles apart.
	m = pair(t, TileHires, ColourPerChar, 4, 1, 1)
	_ = m.SetCellAttr(1, 0, 0, 7)
	if rep, _ := m.Optimise(); rep.TilesRemoved != 0 {
		t.Errorf("tiles of different cell colour merged: %+v", rep)
	}
}

func TestOptimiseWarnsOverTheCharacterLimit(t *testing.T) {
	run := func(n int, mode TileMode) OptimiseReport {
		m, err := NewTileMap(mode, 0, 0, n, 1)
		if err != nil {
			t.Fatal(err)
		}
		for m.Chars() < n {
			if _, err := m.AddChar(); err != nil {
				t.Fatal(err)
			}
		}
		for i := 0; i < n; i++ {
			_ = m.SetGlyph(i, [8]byte{byte(i), byte(i >> 8), 1})
			_ = m.SetMapCell(i, 0, i)
		}
		// The last character is a copy of the first.
		_ = m.SetGlyph(n-1, [8]byte{0, 0, 1})
		plan := m.PlanOptimise()
		got, err := m.Optimise()
		if err != nil || got.Over != plan.Over || got.CharsLeft != plan.CharsLeft {
			t.Fatalf("plan %+v, result %+v (%v)", plan, got, err)
		}
		return got
	}
	if r := run(257, TileHires); r.CharLimit != 256 || r.CharsLeft != 256 || r.Over {
		t.Errorf("256 left: %+v", r)
	}
	if r := run(258, TileHires); r.CharsLeft != 257 || !r.Over {
		t.Errorf("257 left: %+v", r)
	}
	// The extended colour mode shows 64 characters at most: the rest cannot
	// be addressed, so they are removed.
	if r := run(100, TileECM); r.CharLimit != 64 || r.CharsLeft > 64 || r.Over {
		t.Errorf("ecm: %+v", r)
	}
}

func TestUsageCountsMapAndTileCells(t *testing.T) {
	m, _ := NewTileMap(TileHires, 2, 1, 3, 1)
	for m.Chars() < 3 {
		_, _ = m.AddChar()
	}
	_, _ = m.AddTile()
	_, _ = m.AddTile()
	_ = m.SetTileCell(0, 0, 0, 1)
	_ = m.SetTileCell(0, 1, 0, 1)
	_ = m.SetTileCell(1, 0, 0, 2)
	_ = m.SetMapCell(0, 0, 0)
	_ = m.SetMapCell(1, 0, 0)
	_ = m.SetMapCell(2, 0, 1)
	chars, tiles := m.Usage()
	if len(tiles) != 3 || tiles[0] != 2 || tiles[1] != 1 || tiles[2] != 0 {
		t.Errorf("tiles %v", tiles)
	}
	// Tile 2 is not on the map, so its characters do not count.
	if chars[0] != 1 || chars[1] != 2 || chars[2] != 1 {
		t.Errorf("chars %v", chars)
	}
}

func TestStructuralStepsKeepOnlyWhatChanged(t *testing.T) {
	m, err := NewTileMap(TileHires, 2, 2, 1024, 1024)
	if err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	if _, err := m.AddChar(); err != nil {
		t.Fatal(err)
	}
	if b := m.HistoryBytes(); b > 4096 {
		t.Errorf("adding a character holds %d bytes of the 2 MB map", b)
	}
	if !m.Undo() || m.Chars() != 1 || !m.Redo() || m.Chars() != 2 {
		t.Error("undo and redo of the character")
	}
	if err := m.SetTileName(0, "x"); err != nil {
		t.Fatal(err)
	}
	if b := m.HistoryBytes(); b > 4096 {
		t.Errorf("a name holds %d bytes", b)
	}
}

func TestHistoryCapDropsTheOldestSteps(t *testing.T) {
	m, err := NewTileMap(TileHires, 1, 1, 1024, 1024)
	if err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	const steps = 40
	for i := 0; i < steps; i++ {
		// Each resize keeps a 2 MB map before and after.
		if err := m.ResizeMap(1024-(i&1), 1024); err != nil {
			t.Fatal(err)
		}
		if b := m.HistoryBytes(); b > HistoryCap {
			t.Fatalf("step %d: history holds %d bytes", i, b)
		}
	}
	if m.UndoSteps() >= steps || m.UndoSteps() < 2 {
		t.Errorf("%d steps kept", m.UndoSteps())
	}
	if m.UndoDepth() != steps {
		t.Errorf("position %d, want %d: it must count the dropped steps", m.UndoDepth(), steps)
	}
	kept := m.UndoSteps()
	n := 0
	for m.Undo() {
		n++
	}
	if n != kept || m.RedoDepth() != kept {
		t.Errorf("undid %d of %d steps", n, kept)
	}
	// A new step clears the redo steps and their bytes.
	_ = m.ResizeMap(1000, 1000)
	if m.RedoDepth() != 0 || m.HistoryBytes() > 8<<20 {
		t.Errorf("redo %d, bytes %d", m.RedoDepth(), m.HistoryBytes())
	}
}

func TestOptimiseUndoRedoSoak(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	var m *TileMap
	for m == nil || m.PlanOptimise().Nothing() {
		m = randomProject(t, r)
	}
	// A big map makes a leak visible.
	_ = m.ResizeMap(512, 512)
	m.ClearHistory()
	before := allBytes(m)
	run := func(n int) {
		for i := 0; i < n; i++ {
			if rep, err := m.Optimise(); err != nil || rep.Nothing() {
				t.Fatalf("round %d: %+v %v", i, rep, err)
			}
			if !m.Undo() || !sameBytes(before, allBytes(m)) {
				t.Fatalf("round %d: undo", i)
			}
			if !m.Redo() || !m.Undo() || !sameBytes(before, allBytes(m)) {
				t.Fatalf("round %d: redo", i)
			}
		}
	}
	run(3)
	steady := m.HistoryBytes()
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	run(150)
	runtime.GC()
	runtime.ReadMemStats(&b)
	if m.HistoryBytes() != steady || m.UndoSteps() != 0 || m.RedoDepth() != 1 {
		t.Errorf("history %d bytes, %d undo, %d redo (was %d bytes)", m.HistoryBytes(), m.UndoSteps(), m.RedoDepth(), steady)
	}
	if grown := int64(b.HeapAlloc) - int64(a.HeapAlloc); grown > 4<<20 {
		t.Errorf("the heap grew by %d bytes over 150 rounds", grown)
	}
}

func BenchmarkPlanOptimise(b *testing.B) {
	m := randomProject(b, rand.New(rand.NewSource(1)))
	_ = m.ResizeMap(256, 256)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.PlanOptimise()
	}
}
