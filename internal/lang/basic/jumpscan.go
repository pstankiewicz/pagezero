package basic

// The cost of finding a line number. BASIC V2 runs GOTO, GOSUB and IF ... THEN
// <line> through FNDLIN ($A613): when the target number is above the line
// that runs, the search starts at the line after it; otherwise (a jump back,
// or to the same line) it starts at the first line of the program and
// follows the link pointers down to the target. FOR ... NEXT has no such
// search: NEXT returns through the frame on the stack.
//
// One step of the search, as the ROM loop at $A61D-$A63F runs it for a line
// that is not the target (LDY/STA/STX of the pointer, the link-high test,
// the compare of the line number high and low byte, and the load of the next
// link), takes about 60 cycles. That is counted from the ROM listing, not
// measured: it is right to a few cycles, and the page crossings of
// (zp),Y reads add one cycle now and then.
const (
	// ScanLineCycles is the cycles of one step of the line search.
	ScanLineCycles = 60
	// LoopScanWarn is the number of lines a jump back scans from which the
	// structured BASIC compiler reports it: 200 lines are 12000 cycles, over
	// half a PAL frame (19656 cycles) for every turn of the loop.
	LoopScanWarn = 200
)

// BackJumpLines is how many lines BASIC V2 looks at to find the line at
// index (0-based, counted from the first line of the program) when the jump
// goes back or stays on its line: the search starts at the first line, so it
// looks at index+1 lines.
func BackJumpLines(index int) int { return index + 1 }

// ScanCycles is the cycles of a search that looks at the given number of
// lines.
func ScanCycles(lines int) int { return lines * ScanLineCycles }

// JumpTargets returns the line numbers the tokenized body of one BASIC line
// (the bytes after the 4-byte link and number, with or without the closing
// zero) jumps to with GOTO, GO TO, GOSUB (also ON ... GOTO a,b,c) and THEN.
// Text in strings and after REM or DATA is not read. It is linear in the
// length of the body.
func JumpTargets(body []byte) []int {
	var out []int
	quote := false
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case c == 0:
			return out
		case c == '"':
			quote = !quote
		case quote:
		case c == 0x8F: // REM: the rest of the line is text
			return out
		case c == 0x83: // DATA: up to the next colon outside quotes
			q := false
			for i+1 < len(body) && (q || body[i+1] != ':') {
				if body[i+1] == '"' {
					q = !q
				}
				i++
			}
		case c == tokenGoto || c == tokenGosub:
			i = jumpList(body, i+1, &out) - 1
		case c == tokenGo: // GO, then TO
			j := i + 1
			for j < len(body) && body[j] == ' ' {
				j++
			}
			if j < len(body) && body[j] == tokenTo {
				i = jumpList(body, j+1, &out) - 1
			}
		case c == tokenThen:
			j, _ := jumpNumber(body, i+1, &out)
			i = j - 1
		}
	}
	return out
}

// jumpNumber reads a line number at body[i:] after blanks, adds it to out
// and returns the index after it and whether there was one.
func jumpNumber(body []byte, i int, out *[]int) (int, bool) {
	for i < len(body) && body[i] == ' ' {
		i++
	}
	j, n := i, 0
	for j < len(body) && body[j] >= '0' && body[j] <= '9' {
		if n < 1<<20 {
			n = n*10 + int(body[j]-'0')
		}
		j++
	}
	if j == i {
		return i, false
	}
	*out = append(*out, n)
	return j, true
}

// jumpList reads "n" or "n,n,n" at body[i:] and returns the index after it.
func jumpList(body []byte, i int, out *[]int) int {
	j, ok := jumpNumber(body, i, out)
	for ok {
		k := j
		for k < len(body) && body[k] == ' ' {
			k++
		}
		if k >= len(body) || body[k] != ',' {
			return j
		}
		next, more := jumpNumber(body, k+1, out)
		if !more {
			return j
		}
		j = next
	}
	return j
}
