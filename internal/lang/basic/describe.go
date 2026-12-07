package basic

// The one-line help of the BASIC V2 keywords and control codes, for hover
// and completion. The texts follow c64_asm/basic.py of the C64 Studio plugin
// (MIT License, see THIRD_PARTY_NOTICES.md); the C64's own manual has the
// details.

// Describe returns what a keyword does, as petcat writes it ("print#"); ""
// for an unknown one.
func Describe(keyword string) string { return descriptions[keyword] }

// ControlHelp returns what a control code does ("clear screen"); "" when the
// code has no help text.
func ControlHelp(code byte) string { return controlHelp[code] }

var descriptions = map[string]string{
	"end":     "Ends the program (READY.); CONT carries on after it.",
	"for":     "Starts a loop: FOR I=1 TO 10 [STEP 2] … NEXT I.",
	"next":    "Ends a FOR loop: adds the step and loops while the variable is within the limit.",
	"data":    "Values for READ, kept as written up to the next colon.",
	"input#":  "Reads values from an open file or device: INPUT#1,A$.",
	"input":   "Asks the user for values: INPUT \"NAME\";N$.",
	"dim":     "Sets up arrays: DIM A(20),B$(5,5) (arrays up to 10 need no DIM).",
	"read":    "Takes the next values from the DATA lines.",
	"let":     "Assigns a value (LET is optional: A=1 is the same).",
	"goto":    "Jumps to a line number.",
	"run":     "Clears the variables and starts the program (at a line number if given).",
	"if":      "IF condition THEN line number or statements: the rest of the line runs only if true.",
	"restore": "Makes the next READ start at the first DATA value again.",
	"gosub":   "Calls the subroutine at a line number; RETURN comes back.",
	"return":  "Returns from a GOSUB to the statement after it.",
	"rem":     "A remark: the rest of the line is ignored.",
	"stop":    "Stops the program with BREAK IN line; CONT carries on.",
	"on":      "ON X GOTO / GOSUB a,b,c: jumps to the X-th line number of the list.",
	"wait":    "WAIT address,mask[,xor]: waits until a bit of the address is set.",
	"load":    "Loads a program or file: LOAD \"NAME\",8[,1].",
	"save":    "Saves the program: SAVE \"NAME\",8.",
	"verify":  "Compares the program in memory with a saved one.",
	"def":     "DEF FN A(X)=expression: defines a function of one variable.",
	"poke":    "POKE address,value: writes a byte (0-255) into memory.",
	"print#":  "Writes to an open file or device: PRINT#1,A$.",
	"print":   "Prints values; ; keeps the cursor, , goes to the next 10-column zone.",
	"cont":    "Continues a program stopped by STOP, END or the RUN/STOP key.",
	"list":    "Lists the program (LIST 10-50).",
	"clr":     "Clears all variables (not the screen: PRINT CHR$(147) does that).",
	"cmd":     "Sends the output of PRINT to an open file or device (CMD 4 for a printer).",
	"sys":     "SYS address: calls a machine code routine (it returns with RTS).",
	"open":    "Opens a file or device: OPEN 1,8,2,\"FILE,S,R\".",
	"close":   "Closes a file opened by OPEN.",
	"get":     "Reads one key from the keyboard buffer without waiting (\"\" if none).",
	"new":     "Erases the program and the variables.",
	"tab(":    "In PRINT: moves the cursor to a column.",
	"to":      "In FOR: the loop's limit.",
	"fn":      "Calls a function defined with DEF FN.",
	"spc(":    "In PRINT: prints a number of spaces (cursor rights).",
	"then":    "In IF: what follows runs when the condition is true (a line number jumps there).",
	"not":     "Logical / bitwise NOT (16-bit): NOT 0 = -1.",
	"step":    "In FOR: the amount added at each NEXT (default 1).",
	"+":       "Adds numbers or joins strings.",
	"-":       "Subtracts (or negates).",
	"*":       "Multiplies.",
	"/":       "Divides.",
	"^":       "Raises to a power (the up arrow on the C64's keyboard).",
	"and":     "Logical / bitwise AND (16-bit): true is -1, false 0.",
	"or":      "Logical / bitwise OR (16-bit).",
	">":       "Greater than: -1 when true, 0 when false.",
	"=":       "Assigns, or compares (-1 when equal, 0 when not).",
	"<":       "Less than: -1 when true, 0 when false.",
	"sgn":     "The sign of a number: -1, 0 or 1.",
	"int":     "Rounds down to a whole number: INT(-1.5) = -2.",
	"abs":     "The absolute value.",
	"usr":     "Calls the machine code routine whose address is at $0311/$0312, with a value.",
	"fre":     "The free BASIC memory (below 0: add 65536).",
	"pos":     "The cursor's column.",
	"sqr":     "The square root.",
	"rnd":     "A random number between 0 and 1: RND(1); RND(-X) seeds, RND(0) from the clock.",
	"log":     "The natural logarithm.",
	"exp":     "e to the power of a number.",
	"cos":     "The cosine (radians).",
	"sin":     "The sine (radians).",
	"tan":     "The tangent (radians).",
	"atn":     "The arc tangent (radians).",
	"peek":    "PEEK(address): reads a byte from memory.",
	"len":     "The length of a string.",
	"str$":    "A number as a string (with a leading space for positive numbers).",
	"val":     "The number at the start of a string (0 if none).",
	"asc":     "The PETSCII code of a string's first character.",
	"chr$":    "The character of a PETSCII code: CHR$(147) clears the screen.",
	"left$":   "The first characters of a string: LEFT$(A$,3).",
	"right$":  "The last characters of a string: RIGHT$(A$,3).",
	"mid$":    "Characters from the middle of a string: MID$(A$,2,3).",
	"go":      "Only in GO TO (GO TO 100 is GOTO 100).",
}

var controlHelp = map[byte]string{
	0x05: "white text", 0x0D: "return", 0x0E: "lower case character set",
	0x11: "cursor down", 0x12: "reverse on", 0x13: "cursor home", 0x14: "delete",
	0x1C: "red text", 0x1D: "cursor right", 0x1E: "green text", 0x1F: "blue text",
	0x81: "orange text", 0x8E: "upper case character set", 0x90: "black text",
	0x91: "cursor up", 0x92: "reverse off", 0x93: "clear screen", 0x94: "insert",
	0x95: "brown text", 0x96: "light red text", 0x97: "dark grey text", 0x98: "grey text",
	0x99: "light green text", 0x9A: "light blue text", 0x9B: "light grey text",
	0x9C: "purple text", 0x9D: "cursor left", 0x9E: "yellow text", 0x9F: "cyan text",
	0x08: "disable the Shift+C= case switch", 0x09: "enable the Shift+C= case switch",
}

// TextColour returns the C64 colour number a control code sets as the text
// colour (0-15), or false when it is not a colour code.
func TextColour(code byte) (int, bool) {
	c, ok := textColours[code]
	return c, ok
}

var textColours = map[byte]int{
	0x90: 0, 0x05: 1, 0x1C: 2, 0x9F: 3, 0x9C: 4, 0x1E: 5, 0x1F: 6, 0x9E: 7,
	0x81: 8, 0x95: 9, 0x96: 10, 0x97: 11, 0x98: 12, 0x99: 13, 0x9A: 14, 0x9B: 15,
}
