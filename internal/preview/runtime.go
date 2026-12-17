package preview

import (
	"sort"
	"strings"
)

// The cc65 runtime library keeps arguments and locals on its own stack
// (reached through the zero page pointer sp); A and X hold an int, the low
// byte in A. The code cc65 makes calls these routines all the time, so the
// panel says what the common ones do. The table is ported from the C64
// Studio plugin (cgen.py, MIT, see THIRD_PARTY_NOTICES.md); only routines
// whose job is certain are described. The texts are technical English, like
// opcode names.
var runtimeHelp = map[string]string{
	"pushax":    "pushes the int in A / X onto the C stack (an argument or a local)",
	"pusha":     "pushes the byte in A onto the C stack",
	"pusha0":    "pushes A as an int (high byte 0) onto the C stack",
	"popax":     "pops an int from the C stack into A / X",
	"popa":      "pops a byte from the C stack into A",
	"addysp":    "drops Y bytes from the C stack",
	"subysp":    "reserves Y bytes on the C stack",
	"ldax0sp":   "loads the int on top of the C stack into A / X",
	"ldaxysp":   "loads the int at offset Y of the C stack into A / X",
	"ldaxi":     "loads the int at the address in A / X into A / X",
	"ldaxidx":   "loads the int at the address in A / X plus Y into A / X",
	"ldauidx":   "loads the unsigned byte at the address in A / X plus Y into A / X",
	"ldaidx":    "loads the signed byte at the address in A / X plus Y into A / X",
	"stax0sp":   "stores A / X into the int on top of the C stack",
	"staxysp":   "stores A / X into the int at offset Y of the C stack",
	"staspidx":  "stores A at the address popped from the C stack plus Y",
	"leaaxsp":   "loads the address of a C stack slot (sp + A / X) into A / X",
	"tosaddax":  "pops an int and adds A / X to it (result in A / X)",
	"tossubax":  "pops an int and subtracts A / X from it (result in A / X)",
	"tosmulax":  "pops an int and multiplies it by A / X: a software loop, many cycles",
	"tosumulax": "pops an unsigned int and multiplies it by A / X: a software loop",
	"tosdivax":  "pops an int and divides it by A / X: a software loop, many cycles",
	"tosudivax": "pops an unsigned int and divides it by A / X: a software loop",
	"tosmodax":  "pops an int and gives the remainder of dividing it by A / X",
	"tosumodax": "pops an unsigned int and gives the remainder of dividing it by A / X",
	"tosandax":  "pops an int and ANDs it with A / X",
	"tosorax":   "pops an int and ORs it with A / X",
	"tosxorax":  "pops an int and XORs it with A / X",
	"tosaslax":  "pops an int and shifts it left by A bits",
	"tosasrax":  "pops a signed int and shifts it right by A bits",
	"tosshlax":  "pops an unsigned int and shifts it left by A bits",
	"tosshrax":  "pops an unsigned int and shifts it right by A bits",
	"tosicmp":   "pops an int and compares it with A / X (sets the flags)",
	"toseqax":   "pops an int: A / X = 1 when it equals A / X, else 0",
	"tosneax":   "pops an int: A / X = 1 when it differs from A / X, else 0",
	"tosltax":   "pops an int: A / X = 1 when it is less than A / X (signed)",
	"tosleax":   "pops an int: A / X = 1 when it is less than or equal to A / X (signed)",
	"tosgtax":   "pops an int: A / X = 1 when it is greater than A / X (signed)",
	"tosgeax":   "pops an int: A / X = 1 when it is greater than or equal to A / X (signed)",
	"tosultax":  "pops an int: A / X = 1 when it is less than A / X (unsigned)",
	"tosuleax":  "pops an int: A / X = 1 when it is less than or equal to A / X (unsigned)",
	"tosugtax":  "pops an int: A / X = 1 when it is greater than A / X (unsigned)",
	"tosugeax":  "pops an int: A / X = 1 when it is greater than or equal to A / X (unsigned)",
	"negax":     "negates the int in A / X",
	"complax":   "inverts every bit of the int in A / X (~)",
	"bnegax":    "logical not of A / X (!): 1 when it was 0, else 0",
	"bnega":     "logical not of A (!): 1 when it was 0, else 0",
	"axlong":    "widens the signed int in A / X to a long (high word in sreg)",
	"axulong":   "widens the unsigned int in A / X to a long (high word 0 in sreg)",
	"callax":    "calls the function whose address is in A / X (a function pointer)",
}

// runtimeFamily is a group of routines whose names are a prefix and a
// suffix from a short list (incsp1 to incsp8, booleq, ...). Format has one
// %s for the suffix.
type runtimeFamily struct {
	prefix   string
	suffixes []string
	format   string // %u is the unit, see unit
}

var (
	digits1to8 = []string{"1", "2", "3", "4", "5", "6", "7", "8"}
	digits1to4 = digits1to8[:4]
)

var runtimeFamilies = []runtimeFamily{
	{"incsp", digits1to8, "drops %s %u from the C stack (arguments, locals)"},
	{"decsp", digits1to8, "reserves %s %u on the C stack (locals)"},
	{"push", []string{"0", "1", "2", "3", "4", "5", "6", "7"}, "pushes the int %s onto the C stack"},
	{"incax", digits1to8, "adds %s to the int in A / X"},
	{"decax", digits1to8, "subtracts %s from the int in A / X"},
	{"aslax", digits1to4, "shifts the int in A / X left by %s %u"},
	{"asrax", digits1to4, "shifts the signed int in A / X right by %s %u"},
	{"shlax", digits1to4, "shifts the unsigned int in A / X left by %s %u"},
	{"shrax", digits1to4, "shifts the unsigned int in A / X right by %s %u"},
	{"mulax", []string{"3", "5", "6", "7", "9", "10"}, "multiplies the int in A / X by %s"},
	{"bool", []string{"eq", "ne", "lt", "le", "gt", "ge", "ult", "ule", "ugt", "uge"},
		"turns the flags of the compare before into 0 or 1 in A / X (%s)"},
}

// RuntimeHelp says what the cc65 runtime routine name does; ok is false for
// a routine that is not a common one.
// It is the English text; the panel shows the translated one, found by
// RuntimeRoutine.
func RuntimeHelp(name string) (help string, ok bool) {
	if h, found := runtimeHelp[name]; found {
		return h, true
	}
	for _, f := range runtimeFamilies {
		if arg, found := f.match(name); found {
			return strings.Replace(strings.Replace(f.format, "%s", arg, 1), "%u", f.unit(arg), 1), true
		}
	}
	return "", false
}

// unit is the noun a count of the family takes ("byte", "bits"), plural
// unless the count is 1.
func (f runtimeFamily) unit(arg string) string {
	u := "bit"
	if f.prefix == "incsp" || f.prefix == "decsp" {
		u = "byte"
	}
	if arg != "1" {
		u += "s"
	}
	return u
}

func (f runtimeFamily) match(name string) (arg string, ok bool) {
	rest, found := strings.CutPrefix(name, f.prefix)
	if !found {
		return "", false
	}
	for _, s := range f.suffixes {
		if rest == s {
			return s, true
		}
	}
	return "", false
}

// RuntimeRoutine says which message describes the routine name: for a single
// routine base is its name and arg is empty; for a member of a family base is
// the family's prefix ("incsp") and arg the number or word after it ("2").
func RuntimeRoutine(name string) (base, arg string, family, ok bool) {
	if _, found := runtimeHelp[name]; found {
		return name, "", false, true
	}
	for _, f := range runtimeFamilies {
		if a, found := f.match(name); found {
			return f.prefix, a, true, true
		}
	}
	return "", "", false, false
}

// RuntimeNames lists every routine that has a description, sorted.
func RuntimeNames() []string {
	var out []string
	for n := range runtimeHelp {
		out = append(out, n)
	}
	for _, f := range runtimeFamilies {
		for _, s := range f.suffixes {
			out = append(out, f.prefix+s)
		}
	}
	sort.Strings(out)
	return out
}

// isRuntimeName tells whether the symbol a JSR or JMP goes to is a routine of
// the cc65 runtime library: a plain name that is not a C function (_name),
// not a label of a C file (Lxxxx, the four hex digits cc65 numbers its
// labels with) and not a label made up for the listing (.Lxxxx).
func isRuntimeName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	if name[0] == '_' {
		return false
	}
	if len(name) == 5 && name[0] == 'L' {
		for i := 1; i < 5; i++ {
			c := name[i]
			if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'F' || c >= 'a' && c <= 'f') {
				return true
			}
		}
		return false
	}
	return true
}
