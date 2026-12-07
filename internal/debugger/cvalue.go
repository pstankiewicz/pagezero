package debugger

import (
	"context"
	"fmt"
	"strings"
)

// Limits of a variable read from the program.
const (
	MaxVariables     = 64
	MaxVariableBytes = 256
)

// FormatValue shows a variable's bytes as the variables pane does (the debug
// files have no C types): a number for 1 and 2 bytes (little endian, signed
// too when it differs), else the bytes, with the number for 4 (a long) and the
// text of a longer one. It follows format_value of c64_asm/dbgfile.py of the
// C64 Studio plugin (MIT; see THIRD_PARTY_NOTICES.md).
func FormatValue(data []byte) string { return FormatValueWords(data, "signed", "as a long") }

// FormatValueWords is [FormatValue] with the two words it prints given, for
// translating them.
func FormatValueWords(data []byte, signed, long string) string {
	switch len(data) {
	case 0:
		return ""
	case 1, 2:
		v := int(data[0])
		sv := int(int8(data[0]))
		if len(data) == 2 {
			v |= int(data[1]) << 8
			sv = int(int16(v))
		}
		s := fmt.Sprintf("%d ($%0*X)", v, len(data)*2, v)
		if sv != v {
			s += fmt.Sprintf(", %s %d", signed, sv)
		}
		return s
	}
	var sb strings.Builder
	for i, b := range data[:min(len(data), 16)] {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02x", b)
	}
	if len(data) > 16 {
		sb.WriteString(" …")
	}
	shown := sb.String()
	if len(data) == 4 {
		v := int32(uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24)
		return fmt.Sprintf("%s (%s: %d)", shown, long, v)
	}
	text := make([]byte, 0, 32)
	for _, b := range data[:min(len(data), 32)] {
		if b >= 0x20 && b < 0x7F {
			text = append(text, b)
		} else {
			text = append(text, '.')
		}
	}
	return fmt.Sprintf("%s  \"%s\"", shown, text)
}

// VarSpec is a variable to read: where it is and how many bytes.
type VarSpec struct {
	Addr uint16
	Size int
}

// ReadVariables reads the bytes of variables from the CPU's view of memory.
// At most [MaxVariables] are read, each of 1 to [MaxVariableBytes] bytes and
// cut at the end of memory; the answer has one slice per variable read.
func (s *Session) ReadVariables(ctx context.Context, specs []VarSpec) ([][]byte, error) {
	if len(specs) > MaxVariables {
		specs = specs[:MaxVariables]
	}
	out := make([][]byte, 0, len(specs))
	for _, v := range specs {
		n := max(1, min(v.Size, MaxVariableBytes))
		n = min(n, 0x10000-int(v.Addr))
		mv, err := s.ReadMemory(ctx, BankCPU, v.Addr, n)
		if err != nil {
			return out, err
		}
		out = append(out, mv.Data)
	}
	return out, nil
}
