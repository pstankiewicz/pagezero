package ui

import (
	"strings"
	"testing"

	"pagezero/internal/tools"
)

// The column header lines its byte numbers up with the bytes of a row.
func TestHexColumnHeaderAligns(t *testing.T) {
	row := tools.NewHexDoc([]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0x00}).Row(0)
	h := hexColumnHeader("Text")
	for i, b := range []string{"00", "07", "08", "0F"} {
		hi := strings.Index(h, b+" ")
		if hi < 0 {
			t.Fatalf("no %s in %q", b, h)
		}
		_ = i
	}
	// Byte 0 of the row starts where "00" starts in the header.
	if strings.Index(row, "AA") != strings.Index(h, "00") {
		t.Fatalf("row %q header %q", row, h)
	}
	if strings.Index(row, "00") < 0 || strings.Index(row, "99") != strings.Index(h, "0F")-3 {
		t.Fatalf("row %q header %q", row, h)
	}
}
