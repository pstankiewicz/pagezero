package mcp

import (
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/profiler"
)

// heapImage is a C64 memory image with a small BASIC heap: a real, an
// integer, a literal string, a string in the string area, X%(10) and S$(2).
type heapImage struct {
	mem    [0x10000]byte
	xArray int // address of X%(10)
	sArray int // address of S$(2)
}

func (m *heapImage) w(a, v int) { m.mem[a], m.mem[a+1] = byte(v), byte(v>>8) }

func newHeapImage() *heapImage {
	m := &heapImage{}
	const txttab, vartab = 0x0801, 0x0810
	copy(m.mem[0x0805:], "HEY")
	a := vartab
	copy(m.mem[a:], []byte{'A', 0}) // A: real
	a += 7
	copy(m.mem[a:], []byte{'I' | 0x80, 0x80}) // I%: integer
	a += 7
	copy(m.mem[a:], []byte{'B', 0x80}) // B$: literal "HEY"
	m.mem[a+2] = 3
	m.w(a+3, 0x0805)
	a += 7
	copy(m.mem[a:], []byte{'C', 0x80}) // C$: in the string area
	m.mem[a+2] = 5
	m.w(a+3, 0x9100)
	a += 7
	arytab := a
	m.xArray = a
	copy(m.mem[a:], []byte{'X' | 0x80, 0x80})
	m.w(a+2, 5+2+11*2)
	m.mem[a+4] = 1
	m.mem[a+5], m.mem[a+6] = 0, 11
	a += 5 + 2 + 22
	m.sArray = a
	copy(m.mem[a:], []byte{'S', 0x80})
	m.w(a+2, 5+2+3*3)
	m.mem[a+4] = 1
	m.mem[a+5], m.mem[a+6] = 0, 3
	m.mem[a+7] = 2 // S$(0): 2 bytes in the string area
	m.w(a+8, 0x9200)
	a += 5 + 2 + 9
	m.w(0x2B, txttab)
	m.w(0x2D, vartab)
	m.w(0x2F, arytab)
	m.w(0x31, a)
	m.w(0x33, 0x9000)
	m.w(0x35, 0x9000)
	m.w(0x37, 0xA000)
	return m
}

func (m *heapImage) read(addr uint16, n int) ([]byte, error) {
	return append([]byte(nil), m.mem[addr:int(addr)+n]...), nil
}

func heapNum(t *testing.T, out map[string]any, path ...string) float64 {
	t.Helper()
	var v any = out
	for _, p := range path {
		v = v.(map[string]any)[p]
	}
	return v.(float64)
}

func TestAnalyzeBasicHeapClean(t *testing.T) {
	m := newHeapImage()
	out, err := analyzeBasicHeap(m.read)
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["problem_count"] != 0 {
		t.Fatalf("%v", out)
	}
	vars := out["variables"].(map[string]any)
	if vars["count"] != 4 || vars["by_type"].(map[string]int)["string"] != 2 {
		t.Errorf("variables %v", vars)
	}
	table := vars["table"].([]map[string]any)
	wantNames := []string{"A", "I%", "B$", "C$"}
	if len(table) != 4 {
		t.Fatalf("table %v", table)
	}
	for i, n := range wantNames {
		if table[i]["name"] != n || table[i]["position"] != i {
			t.Errorf("table[%d] = %v, want %s", i, table[i], n)
		}
	}
	arrays := out["arrays"].(map[string]any)
	if arrays["count"] != 2 || arrays["bytes"] != 29+16 {
		t.Errorf("arrays %v", arrays)
	}
	str := out["strings"].(map[string]any)
	if str["in_program"] != 1 || str["in_string_area_bytes"] != 7 || str["bad_pointers"] != 0 {
		t.Errorf("strings %v", str)
	}
	if out["free_bytes"] != 0x9000-(0x0810+28+45) {
		t.Errorf("free %v", out["free_bytes"])
	}
}

func problemsOf(t *testing.T, m *heapImage) []string {
	t.Helper()
	out, err := analyzeBasicHeap(m.read)
	if err != nil {
		t.Fatal(err)
	}
	var ps []string
	for _, p := range out["problems"].([]string) {
		ps = append(ps, p)
	}
	if out["ok"] != (len(ps) == 0) {
		t.Errorf("ok %v with %d problems", out["ok"], len(ps))
	}
	return ps
}

func TestAnalyzeBasicHeapCorrupt(t *testing.T) {
	cases := map[string]struct {
		damage func(m *heapImage)
		want   string
	}{
		"array size":        {func(m *heapImage) { m.w(m.xArray+2, 30) }, "need 29"},
		"chain past strend": {func(m *heapImage) { m.w(m.sArray+2, 16+40) }, "need"},
		"element pointer":   {func(m *heapImage) { m.w(m.sArray+8, 0x1000) }, "outside the string area"},
		"variable pointer":  {func(m *heapImage) { m.w(0x0810+7*3+3, 0xFF00) }, "outside the string area"},
		"pointer order":     {func(m *heapImage) { m.w(0x33, 0x0820) }, "not in order"},
		"strend short":      {func(m *heapImage) { m.w(0x31, 0x0810+28+30) }, "STREND"},
		"name byte":         {func(m *heapImage) { m.mem[0x0810] = 0x01 }, "no BASIC name"},
		"dimension zero":    {func(m *heapImage) { m.mem[m.xArray+5], m.mem[m.xArray+6] = 0, 0 }, "dimension"},
	}
	for name, c := range cases {
		m := newHeapImage()
		c.damage(m)
		ps := problemsOf(t, m)
		if len(ps) == 0 || !strings.Contains(strings.Join(ps, "\n"), c.want) {
			t.Errorf("%s: %q", name, ps)
		}
	}
}

// A heap with thousands of bad descriptors reports only the first problems.
func TestAnalyzeBasicHeapProblemsCapped(t *testing.T) {
	m := &heapImage{}
	m.w(0x2B, 0x0801)
	m.w(0x2D, 0x0801)
	m.w(0x2F, 0x0801+7*1000)
	m.w(0x31, 0x0801+7*1000)
	m.w(0x33, 0x9000)
	m.w(0x37, 0xA000)
	for i := 0; i < 1000; i++ {
		a := 0x0801 + 7*i
		m.mem[a], m.mem[a+1], m.mem[a+2] = 'A', 0x80, 4
		m.w(a+3, 0x2000)
	}
	out, err := analyzeBasicHeap(m.read)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(out["problems"].([]string)); n != heapProblemsMax || out["problem_count"] != 1000 || out["problems_cut"] != 1000-heapProblemsMax {
		t.Fatalf("problems %d %v %v", n, out["problem_count"], out["problems_cut"])
	}
}

// The tool on a stopped fake session; a pause in a ROM routine names it and
// (the BASIC line needs a BASIC program, which the fake cannot build).
func TestBasicHeapToolAndROMStop(t *testing.T) {
	r := liveRig(t)
	m := newHeapImage()
	copy(r.dbg.Mem[:], m.mem[:])
	r.dbg.Mem[0x01] = 0x37
	r.dbg.Mem[0x39], r.dbg.Mem[0x3A] = 0xE8, 0x03 // line 1000
	r.dbg.StopAt(0xB526, debugger.ReasonPause, "", 0)
	n, start, ok := profiler.C64ROMNames().ROMRoutine(0xB526)
	if !ok {
		t.Skip("no ROM name at $B526")
	}
	st := r.ok("pause", nil)
	if got := st["rom_routine"]; got != n+" $"+strings.ToUpper(strings.TrimLeft(hex4(start), " ")) || st["basic_line"] != nil {
		t.Fatalf("pause %v (want %s)", st, n)
	}
	out := r.ok("basic_heap", nil)
	if out["ok"] != true || heapNum(t, out, "variables", "count") != 4 {
		t.Fatalf("basic_heap %v", out)
	}
	// RAM banked in at $B526: no ROM routine
	r.dbg.Mem[0x01] = 0x30
	if st := r.ok("pause", nil); st["rom_routine"] != nil {
		t.Errorf("RAM banked in: %v", st)
	}
}

// R71-P2: a machine-code program gets no basic_line, even in a ROM routine.
func TestROMStopNoBasicLineForAssembler(t *testing.T) {
	r := liveRig(t)
	r.dbg.Mem[0x01] = 0x37
	r.dbg.Mem[0x39], r.dbg.Mem[0x3A] = 10, 0
	r.dbg.StopAt(0xB526, debugger.ReasonPause, "", 0)
	st := r.ok("pause", nil)
	if st["basic_line"] != nil || st["rom_routine"] == nil {
		t.Errorf("%v", st)
	}
}

func hex4(v uint16) string {
	const d = "0123456789ABCDEF"
	return string([]byte{d[v>>12], d[v>>8&15], d[v>>4&15], d[v&15]})
}
