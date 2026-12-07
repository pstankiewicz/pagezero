package m6502

import "testing"

// styled is a DataMarker with one style for all its data.
type styled struct {
	DataRanges
	style DataStyle
}

func (s *styled) StyleAt(uint16) DataStyle { return s.style }

func TestDisassembleDataStyles(t *testing.T) {
	text := []byte("HELLO\x0d\"AB\xff")
	var tx styled
	tx.style = DataText
	tx.Add(0x0800, 0x0800+uint32(len(text)))
	got := DisassembleWith(text, 0x0800, 20, nil, &tx)
	eq(t, texts(got), []string{
		"0800 .text \"HELLO\"", "0805 .byte $0d,$22", "0807 .text \"AB\"", "0809 .byte $ff",
	})
	var sc styled
	sc.style = DataScreen
	sc.Add(0x0800, 0x0806)
	got = DisassembleWith([]byte{8, 5, 12, 12, 15, 0x20}, 0x0800, 20, nil, &sc)
	eq(t, texts(got), []string{"0800 .screen \"HELLO \""})
	var w styled
	w.style = DataWords
	w.Add(0x0800, 0x0807)
	got = DisassembleWith([]byte{0x34, 0x12, 0x78, 0x56, 0xBC, 0x9A, 0xEF}, 0x0800, 20, nil, &w)
	eq(t, texts(got), []string{"0800 .word $1234,$5678,$9abc", "0806 .byte $ef"})
	for _, in := range got {
		if !in.Data || in.Size < 1 {
			t.Errorf("%+v is no data line", in)
		}
	}
}
