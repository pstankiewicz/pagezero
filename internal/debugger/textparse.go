package debugger

import (
	"bytes"
	"strconv"
)

// textAnswered reports whether b ends with the monitor's prompt "(C:$xxxx) ".
func textAnswered(b []byte) bool {
	b = bytes.TrimRight(b, " \t\r\n")
	if len(b) == 0 || b[len(b)-1] != ')' {
		return false
	}
	tail := b
	if len(tail) > 10 {
		tail = tail[len(tail)-10:]
	}
	// The prompt names the default device: "(C:$e5cf)" for the computer,
	// "(8:$0502)" ... "(11:$0502)" for a drive (VICE sets it to a drive when
	// a drive checkpoint stops the CPU, and on "device 8:").
	for _, p := range promptDevices {
		if bytes.Contains(tail, p) {
			return true
		}
	}
	return false
}

var promptDevices = [][]byte{[]byte("(C:$"), []byte("(8:$"), []byte("(9:$"), []byte("(10:$"), []byte("(11:$")}

// parseStopwatch finds the last "Stopwatch:" in the text and the number after
// it (at most 20 digits, which must fit a uint64).
func parseStopwatch(b []byte) (uint64, bool) {
	i := bytes.LastIndex(b, []byte("Stopwatch:"))
	if i < 0 {
		return 0, false
	}
	b = bytes.TrimLeft(b[i+len("Stopwatch:"):], " \t")
	n := 0
	for n < len(b) && n < 20 && b[n] >= '0' && b[n] <= '9' {
		n++
	}
	if n == 0 {
		return 0, false
	}
	v, err := strconv.ParseUint(string(b[:n]), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func truncate(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}
