package source

import "strings"

// parseDecList reads comma-separated decimal numbers 0..255 from code[from:].
func parseDecList(code string, from int) ([]Token, bool) {
	var toks []Token
	i := from
	for {
		j := strings.IndexByte(code[i:], ',')
		pe := len(code)
		if j >= 0 {
			pe = i + j
		}
		a, b := trimBlanks(code, i, pe)
		if a == b || b-a > 3 {
			return nil, false
		}
		v, ok := parseDigits(code[a:b], 10)
		if !ok {
			return nil, false
		}
		toks = append(toks, Token{Start: a, End: b, Value: byte(v)})
		if len(toks) > MaxValues {
			return nil, false
		}
		if j < 0 {
			return toks, true
		}
		i = pe + 1
	}
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// classifyBasic classifies one line of a BASIC source: an optional line
// number, then DATA with decimal values (data), nothing or REM (blank), or
// anything else.
func classifyBasic(line string) asmLine {
	n := len(line)
	i := 0
	for i < n && isBlank(line[i]) {
		i++
	}
	a := asmLine{num: -1}
	ns := i
	for i < n && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i > ns {
		if i-ns > 5 {
			return asmLine{}
		}
		v := 0
		for k := ns; k < i; k++ {
			v = v*10 + int(line[k]-'0')
		}
		a.num, a.numStart, a.numEnd = v, ns, i
	}
	for i < n && isBlank(line[i]) {
		i++
	}
	if i == n {
		a.kind = kindBlank
		return a
	}
	if i+3 <= n && strings.EqualFold(line[i:i+3], "rem") && (i+3 == n || !isLetter(line[i+3])) {
		a.kind = kindBlank
		return a
	}
	if i+4 > n || !strings.EqualFold(line[i:i+4], "data") || (i+4 < n && isLetter(line[i+4])) {
		return asmLine{}
	}
	a.dirAt, a.dirEnd = i, i+4
	toks, ok := parseDecList(line, i+4)
	if !ok {
		return asmLine{}
	}
	a.kind, a.toks, a.head = kindData, toks, toks[0].Start
	return a
}

// findBasic finds the run of DATA lines around pos.
func findBasic(text string, pos int) ([]Segment, int, error) {
	segs, caret, err := findRun(text, pos, BASIC, classifyBasic)
	if err != nil {
		return nil, 0, err
	}
	for i := range segs {
		s := &segs[i]
		s.step = 10
		var nums []int
		for _, r := range s.rows {
			if len(r.toks) > 0 && r.num >= 0 {
				nums = append(nums, r.num)
			}
		}
		if n := len(nums); n >= 2 && nums[n-1] > nums[n-2] {
			s.step = nums[n-1] - nums[n-2]
		}
		s.nextNum = nextLineNumber(text, s.End)
	}
	return segs, caret, nil
}

// leadingNumber returns the line number a BASIC line starts with, -1 when it
// has none.
func leadingNumber(line string) int {
	i := 0
	for i < len(line) && isBlank(line[i]) {
		i++
	}
	v, k := 0, i
	for k < len(line) && line[k] >= '0' && line[k] <= '9' && k-i < 6 {
		v = v*10 + int(line[k]-'0')
		k++
	}
	if k == i {
		return -1
	}
	return v
}

// nextLineNumber returns the line number of the first numbered line after
// offset end, 0 when there is none.
func nextLineNumber(text string, end int) int {
	pos := end
	for k := 0; k < 4096 && pos < len(text); k++ {
		nl := strings.IndexByte(text[pos:], '\n')
		if nl < 0 {
			return 0
		}
		start := pos + nl + 1
		if start >= len(text) {
			return 0
		}
		le := len(text)
		if e := strings.IndexByte(text[start:], '\n'); e >= 0 {
			le = start + e
		}
		if n := leadingNumber(strings.TrimRight(text[start:le], "\r")); n >= 0 {
			return n
		}
		if strings.TrimSpace(text[start:le]) != "" {
			return 0
		}
		pos = start
	}
	return 0
}
