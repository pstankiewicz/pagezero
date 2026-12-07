package debugger

import "testing"

// FuzzParseHistory checks that whatever a monitor sends, the parser neither
// panics nor returns more than was asked for, and that every entry it does
// return is well formed.
func FuzzParseHistory(f *testing.F) {
	f.Add([]byte(sampleHistory), 6)
	f.Add([]byte("(C:$081a) "+sampleHistory), 100)
	f.Add([]byte(""), 1)
	f.Add([]byte("ERROR -- Unexpected token:\n"), 3)
	f.Add([]byte(".C:2000  0A          ASL A          A:01 X:00 Y:00 SP:ff ..-.....\r\n"), 2)
	f.Add([]byte(".C:ffff  FF FF FF    ISC $FFFF,X    A:ff X:ff Y:ff SP:ff NV-BDIZC      18446744073709551615\n"), 2)
	f.Fuzz(func(t *testing.T, data []byte, max int) {
		if max < 0 || max > 2*MaxHistory {
			max = MaxHistory
		}
		es, err := ParseHistory(data, max)
		if err != nil {
			if es != nil {
				t.Fatal("entries with an error")
			}
			return
		}
		if len(es) > max {
			t.Fatalf("%d entries, asked for %d", len(es), max)
		}
		var prev uint64
		for i, e := range es {
			if n := len(e.Bytes); n < 1 || n > 3 {
				t.Fatalf("entry %d has %d bytes", i, n)
			}
			if (DefaultDecoder{}).Len(e.Bytes[0]) != len(e.Bytes) {
				t.Fatalf("entry %d: opcode %02x, %d bytes", i, e.Bytes[0], len(e.Bytes))
			}
			if e.P&FlagU == 0 || e.Text == "" {
				t.Fatalf("entry %d: %+v", i, e)
			}
			if e.HasCycle {
				if e.Cycle < prev {
					t.Fatalf("entry %d: cycles go backwards", i)
				}
				prev = e.Cycle
			}
		}
	})
}
