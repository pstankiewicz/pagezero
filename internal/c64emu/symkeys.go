package c64emu

// Symbolic keyboard mapping: the character a host key produces is the
// character typed on the C64, whatever the host layout. SymbolicKeys gives
// the keys of the matrix (row*8+column) that make r in the C64's standard
// mode: letters come out as the key's own character (lowercase a is the A key
// alone, uppercase A is Shift+A), the characters the C64 has on shifted keys
// (" ! # $ % & ' ( ) < > ? [ ]) come with SHIFT, and the ones it has
// unshifted (: ; = + - * @ , . /) come without it, whichever Shift the host
// needed for them.

const (
	symShift = 1<<3 | 7 // left SHIFT: row 1, column 7
	symSpace = 7<<3 | 4
)

var symTable = func() map[rune][]int {
	m := map[rune][]int{}
	k := func(row, col int) int { return row<<3 | col }
	// Letters: the C64 key of each, by the matrix.
	letters := map[rune]int{
		'a': k(1, 2), 'b': k(3, 4), 'c': k(2, 4), 'd': k(2, 2), 'e': k(1, 6), 'f': k(2, 5),
		'g': k(3, 2), 'h': k(3, 5), 'i': k(4, 1), 'j': k(4, 2), 'k': k(4, 5), 'l': k(5, 2),
		'm': k(4, 4), 'n': k(4, 7), 'o': k(4, 6), 'p': k(5, 1), 'q': k(7, 6), 'r': k(2, 1),
		's': k(1, 5), 't': k(2, 6), 'u': k(3, 6), 'v': k(3, 7), 'w': k(1, 1), 'x': k(2, 7),
		'y': k(3, 1), 'z': k(1, 4),
	}
	for r, c := range letters {
		m[r] = []int{c}
		m[r-'a'+'A'] = []int{symShift, c}
	}
	digits := [10]int{k(4, 3), k(7, 0), k(7, 3), k(1, 0), k(1, 3), k(2, 0), k(2, 3), k(3, 0), k(3, 3), k(4, 0)}
	for i, c := range digits {
		m[rune('0'+i)] = []int{c}
	}
	// Shifted digits of the C64's keyboard.
	for i, r := range []rune{'!', '"', '#', '$', '%', '&', '\'', '(', ')'} {
		m[r] = []int{symShift, digits[i+1]}
	}
	comma, period, colon, semi, slash := k(5, 7), k(5, 4), k(5, 5), k(6, 2), k(6, 7)
	m[' '] = []int{symSpace}
	m['+'] = []int{k(5, 0)}
	m['-'] = []int{k(5, 3)}
	m['@'] = []int{k(5, 6)}
	m['*'] = []int{k(6, 1)}
	m['='] = []int{k(6, 5)}
	m[':'] = []int{colon}
	m[';'] = []int{semi}
	m[','] = []int{comma}
	m['.'] = []int{period}
	m['/'] = []int{slash}
	m['<'] = []int{symShift, comma}
	m['>'] = []int{symShift, period}
	m['?'] = []int{symShift, slash}
	m['['] = []int{symShift, colon}
	m[']'] = []int{symShift, semi}
	m['£'] = []int{k(6, 0)}
	m['^'] = []int{k(6, 6)} // the up arrow, PETSCII $5E
	m['_'] = []int{k(7, 1)} // the left arrow, PETSCII $5F
	return m
}()

// SymbolicKeys returns the matrix keys (row*8+column, pressed together) that
// type r on the C64, or false when the C64 has no key for it (\ | ~ { } ` and
// every character outside its keyboard). The slice is shared: do not change it.
func SymbolicKeys(r rune) ([]int, bool) {
	c, ok := symTable[r]
	return c, ok
}
