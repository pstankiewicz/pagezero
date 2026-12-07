package basic

// ControlCode is a {name} that petcat reads inside a string and turns into
// one PETSCII byte.
type ControlCode struct {
	Name string
	Code byte
}

// ControlCodes returns every named control code of petcat 3.10 (V2), sorted
// by byte and then name. The slice is shared: do not modify it.
func ControlCodes() []ControlCode { return controlCodes }

var controlByName = func() map[string]byte {
	m := make(map[string]byte, len(controlCodes))
	for _, c := range controlCodes {
		m[c.Name] = c.Code
	}
	return m
}()

// LookupControlCode finds a named control code. Names are case sensitive,
// as in petcat without -ic. The numeric forms ({$93}, {147}) are not in the
// table; ParseControlCode handles them.
func LookupControlCode(name string) (byte, bool) {
	b, ok := controlByName[name]
	return b, ok
}

// ControlName returns the name petcat -2 prints for a byte inside quotes,
// without braces. Bytes petcat prints as {$xx} give false.
func ControlName(b byte) (string, bool) {
	n := listNames[b]
	return n, n != ""
}

// ParseControlCode decodes the text between { and } of a control code the way
// petcat does: an optional repeat count (strtol syntax: blanks, a sign,
// digits), then a name from the table or $xx (two lower case hex digits).
// A count with nothing after it ("3", " 9") is a plain numeric code: the
// number, modulo 256, once. It returns the bytes the code stands for and
// ok=false with a reason when petcat would reject it.
func ParseControlCode(inner []byte) (out []byte, reason string) {
	p := 0
	for p < len(inner) && isCSpace(inner[p]) {
		p++
	}
	q := p
	neg := false
	if q < len(inner) && (inner[q] == '+' || inner[q] == '-') {
		neg = inner[q] == '-'
		q++
	}
	digits := q
	var n uint32 // petcat counts in a 32 bit int: wrap around
	for q < len(inner) && inner[q] >= '0' && inner[q] <= '9' {
		n = n*10 + uint32(inner[q]-'0')
		q++
	}
	have := q > digits
	name := inner
	count := 1
	if have {
		v := int32(n)
		if neg {
			v = -v
		}
		if q == len(inner) {
			return []byte{byte(v)}, ""
		}
		if v < 0 || v > maxRepeat {
			return nil, "repeat count out of range"
		}
		count = int(v)
		if inner[q] == ' ' {
			q++
		}
		name = inner[q:]
	}
	b, ok := LookupControlCode(string(name))
	if !ok {
		b, ok = parseHexCode(name)
	}
	if !ok {
		return nil, "unknown control code"
	}
	out = make([]byte, count)
	for i := range out {
		out[i] = b
	}
	return out, ""
}

// maxRepeat bounds "{n name}". petcat copes with more, but a BASIC line
// cannot hold that many bytes anyway.
const maxRepeat = 255

func parseHexCode(name []byte) (byte, bool) {
	if len(name) != 3 || name[0] != '$' {
		return 0, false
	}
	hi, ok1 := lowerHex(name[1])
	lo, ok2 := lowerHex(name[2])
	return hi<<4 | lo, ok1 && ok2
}

func lowerHex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	}
	return 0, false
}

func isCSpace(c byte) bool {
	return c == ' ' || c >= '\t' && c <= '\r'
}
