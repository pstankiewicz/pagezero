package debugger

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"pagezero/internal/vice/binmon"
)

// Logpoint templates are text with {fields}; {{ and }} give literal braces.
// A field is a register (A X Y SP PC P LIN), or memory: $hhhh is the byte at
// that address and $hhhh.w the little-endian word. A format may follow a colon:
// x (hexadecimal, the default), d (decimal), b (binary), and for P also c (the
// NV-BDIZC string). Examples: "x={X:d} border={$d020}", "flags={P:c}".

const (
	maxLogTemplate = 200
	maxLogFields   = 16
	maxLogMessage  = 500
)

type logSeg struct {
	lit    string
	reg    string // "" for a literal or a memory field
	mem    bool
	addr   uint16
	word   bool
	format byte
}

func parseLogTemplate(t string) ([]logSeg, error) {
	if len(t) > maxLogTemplate {
		return nil, fmt.Errorf("debugger: a logpoint template has at most %d characters", maxLogTemplate)
	}
	var segs []logSeg
	var lit strings.Builder
	fields := 0
	flush := func() {
		if lit.Len() > 0 {
			segs = append(segs, logSeg{lit: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(t); i++ {
		ch := t[i]
		switch {
		case ch == '{' && i+1 < len(t) && t[i+1] == '{':
			lit.WriteByte('{')
			i++
		case ch == '}' && i+1 < len(t) && t[i+1] == '}':
			lit.WriteByte('}')
			i++
		case ch == '}':
			return nil, errors.New("debugger: logpoint template has a } without {")
		case ch == '{':
			end := strings.IndexByte(t[i:], '}')
			if end < 0 {
				return nil, errors.New("debugger: logpoint template has a { without }")
			}
			fields++
			if fields > maxLogFields {
				return nil, fmt.Errorf("debugger: a logpoint template has at most %d fields", maxLogFields)
			}
			seg, err := parseLogField(t[i+1 : i+end])
			if err != nil {
				return nil, err
			}
			flush()
			segs = append(segs, seg)
			i += end
		case ch < 0x20 && ch != '\t':
			return nil, errors.New("debugger: control character in a logpoint template")
		default:
			lit.WriteByte(ch)
		}
	}
	flush()
	return segs, nil
}

func parseLogField(f string) (logSeg, error) {
	expr, format := f, byte('x')
	if i := strings.IndexByte(f, ':'); i >= 0 {
		expr = f[:i]
		if len(f)-i-1 != 1 || strings.IndexByte("xdbc", f[i+1]) < 0 {
			return logSeg{}, fmt.Errorf("debugger: unknown format in {%s}: want x, d, b or c", f)
		}
		format = f[i+1]
	}
	expr = strings.TrimSpace(expr)
	if strings.HasPrefix(expr, "$") {
		word := false
		hexPart := expr[1:]
		if strings.HasSuffix(hexPart, ".w") {
			word, hexPart = true, hexPart[:len(hexPart)-2]
		}
		v, err := strconv.ParseUint(hexPart, 16, 16)
		if err != nil || hexPart == "" {
			return logSeg{}, fmt.Errorf("debugger: bad address in {%s}", f)
		}
		if format == 'c' {
			return logSeg{}, errors.New("debugger: format c is for P only")
		}
		if word && v == 0xFFFF {
			return logSeg{}, fmt.Errorf("debugger: word at $ffff in {%s}", f)
		}
		return logSeg{mem: true, addr: uint16(v), word: word, format: format}, nil
	}
	name := strings.ToUpper(expr)
	switch name {
	case "A", "X", "Y", "SP", "PC", "P", "LIN":
	default:
		return logSeg{}, fmt.Errorf("debugger: unknown name {%s} in a logpoint template", f)
	}
	if format == 'c' && name != "P" {
		return logSeg{}, errors.New("debugger: format c is for P only")
	}
	return logSeg{reg: name, format: format}, nil
}

// ValidateLogTemplate checks a logpoint template without a stop to format
// it for; "" is valid (no logpoint).
func ValidateLogTemplate(t string) error { return checkLogTemplate(t) }

func checkLogTemplate(t string) error {
	_, err := parseLogTemplate(t)
	return err
}

// FormatLog renders a logpoint template for the registers of a stop. read
// fetches memory for {$addr} fields; it may be nil if the template has none.
func FormatLog(template string, regs Registers, read func(addr uint16, n int) ([]byte, error)) (string, error) {
	segs, err := parseLogTemplate(template)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, sg := range segs {
		switch {
		case sg.lit != "":
			sb.WriteString(sg.lit)
		case sg.mem:
			n := 1
			if sg.word {
				n = 2
			}
			if read == nil {
				return "", errors.New("debugger: no memory to read")
			}
			b, err := read(sg.addr, n)
			if err != nil || len(b) != n {
				return "", fmt.Errorf("debugger: reading %s: %v", hex4(sg.addr), err)
			}
			v := uint16(b[0])
			if sg.word {
				v |= uint16(b[1]) << 8
			}
			sb.WriteString(formatValue(v, sg.word, sg.format, 0))
		default:
			var v uint16
			wide := false
			switch sg.reg {
			case "A":
				v = uint16(regs.A)
			case "X":
				v = uint16(regs.X)
			case "Y":
				v = uint16(regs.Y)
			case "SP":
				v = uint16(regs.SP)
			case "PC":
				v, wide = regs.PC, true
			case "P":
				v = uint16(regs.P)
			case "LIN":
				v, wide = regs.Raster, true
			}
			if sg.format == 'c' {
				sb.WriteString(regs.FlagString())
				continue
			}
			sb.WriteString(formatValue(v, wide, sg.format, 0))
		}
		if sb.Len() > maxLogMessage {
			break
		}
	}
	out := sb.String()
	if len(out) > maxLogMessage {
		out = out[:maxLogMessage]
	}
	return out, nil
}

func formatValue(v uint16, wide bool, format byte, _ int) string {
	switch format {
	case 'd':
		return strconv.Itoa(int(v))
	case 'b':
		if wide {
			return fmt.Sprintf("%%%016b", v)
		}
		return fmt.Sprintf("%%%08b", v)
	}
	if wide {
		return fmt.Sprintf("$%04x", v)
	}
	return fmt.Sprintf("$%02x", v)
}

// fireLog formats and reports a logpoint hit. It runs on the event loop with
// the CPU halted.
func (s *Session) fireLog(ctx context.Context, c *binmon.Client, b *binding, p *point, regs Registers) {
	s.mu.Lock()
	tmpl, id := p.Log, p.ID
	s.mu.Unlock()
	msg, err := FormatLog(tmpl, regs, func(a uint16, n int) ([]byte, error) { return s.readCPU(ctx, c, b, a, n) })
	if err != nil {
		s.report(err)
		return
	}
	s.emit(Event{Kind: EventLog, State: Running, PointID: id, Message: msg})
}
