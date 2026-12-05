package ide

import "testing"

// The code bytes are the real functions of oscar64 1.32.273 (-O1) from the
// generated program of real_debug_params_test.go; the cells are the ones its
// debug file names.
func TestPlaceParamsOnRealOscar64Code(t *testing.T) {
	const start = 0x0978
	cases := []struct {
		name   string
		code   []byte
		params []paramSlot
		entry  []paramShown
		body   []paramShown
	}{
		{"f1(u8) in A", []byte{0x8D, 0x84, 0x0A, 0x60}, []paramSlot{{13, 1}},
			[]paramShown{paramRegs}, []paramShown{paramMissing}},
		{"f5(u16) in A and X", []byte{0x8D, 0x85, 0x0A, 0x8E, 0x86, 0x0A, 0x60}, []paramSlot{{13, 2}},
			[]paramShown{paramRegs}, []paramShown{paramMissing}},
		{"f2(u8,u8) in cells", []byte{0xA5, 0x0D, 0x8D, 0x84, 0x0A, 0xA5, 0x0E, 0x8D, 0x84, 0x0A, 0x60}, []paramSlot{{13, 1}, {14, 1}},
			[]paramShown{paramCells, paramCells}, []paramShown{paramCells, paramCells}},
		{"f12(unused,u8)", []byte{0xA5, 0x0E, 0x8D, 0x84, 0x0A, 0x60}, []paramSlot{{13, 1}, {14, 1}},
			[]paramShown{paramMissing, paramCells}, []paramShown{paramMissing, paramCells}},
		{"f18(u8) calls: cells only at the entry", []byte{0xA5, 0x0E, 0xAA, 0x20, 0x78, 0x09, 0x8E, 0x84, 0x0A, 0x60}, []paramSlot{{14, 1}},
			[]paramShown{paramCells}, []paramShown{paramMissing}},
		{"two unread: no register guess", []byte{0x8D, 0x84, 0x0A, 0x60}, []paramSlot{{13, 1}, {14, 1}},
			[]paramShown{paramMissing, paramMissing}, []paramShown{paramMissing, paramMissing}},
		{"u16 in A only: no guess", []byte{0x8D, 0x85, 0x0A, 0x60}, []paramSlot{{13, 2}},
			[]paramShown{paramMissing}, []paramShown{paramMissing}},
		{"cell written first", []byte{0xA9, 0x01, 0x85, 0x0D, 0xA5, 0x0D, 0x60}, []paramSlot{{13, 1}},
			[]paramShown{paramMissing}, []paramShown{paramMissing}},
		{"cell written later: not in the body", []byte{0xA5, 0x0D, 0x8D, 0x84, 0x0A, 0xE6, 0x0D, 0x60}, []paramSlot{{13, 1}},
			[]paramShown{paramCells}, []paramShown{paramMissing}},
		{"indexed zero page access", []byte{0xA5, 0x0D, 0xB5, 0x10, 0x60}, []paramSlot{{13, 1}},
			[]paramShown{paramMissing}, []paramShown{paramMissing}},
	}
	for _, c := range cases {
		f := analyzeCode(c.code, start)
		for i, got := range placeParams(&f, c.params, true) {
			if got != c.entry[i] {
				t.Errorf("%s: parameter %d at the entry: %v, want %v", c.name, i, got, c.entry[i])
			}
		}
		for i, got := range placeParams(&f, c.params, false) {
			if got != c.body[i] {
				t.Errorf("%s: parameter %d in the body: %v, want %v", c.name, i, got, c.body[i])
			}
		}
	}
}
