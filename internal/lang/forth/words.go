// Package forth supports durexForth sources (.fs, .fth, .4th): the Forth
// system for the C64 whose interpreter runs inside the emulator. It has the
// word table (the core and the extensions of durexForth 5), a scanner that
// splits source into words, numbers, strings and comments the way
// durexForth's own interpreter does, the colouring lexer, light checks,
// the definitions of a file, and the conversion of a source text to what
// durexForth reads from disk (see encode.go).
//
// The word list and the stack effects follow the durexForth manual (MIT
// licence, see THIRD_PARTY_NOTICES.md); the descriptions are our own.
package forth

import (
	"sort"
	"strings"
	"sync"
)

// Groups of words, for the completion detail and the help.
const (
	GroupStack    = "stack"
	GroupOutput   = "output"
	GroupMath     = "math"
	GroupDouble   = "double"
	GroupLogic    = "logic"
	GroupMemory   = "memory"
	GroupCompile  = "compile"
	GroupWordlist = "wordlist"
	GroupVar      = "variable"
	GroupControl  = "control"
	GroupInput    = "input"
	GroupString   = "string"
	GroupNumFmt   = "numfmt"
	GroupVector   = "vector"
	GroupDebug    = "debug"
	GroupDisk     = "disk"
	GroupIO       = "io"
	GroupCompat   = "compat"
	GroupKernel   = "kernel"
	GroupTurnkey  = "turnkey"
	GroupTurtle   = "turtle"
	GroupGfx      = "gfx"
	GroupSID      = "sid"
	GroupSprite   = "sprite"
	GroupAsm      = "asm"
	GroupMnemonic = "mnemonic"
	GroupMisc     = "misc"
)

// Word is one word of the system.
type Word struct {
	Name   string // lower case
	Effect string // the stack effect, without the parentheses; "" when there is none
	Group  string
	// Module is the module to include before the word exists ("" for the
	// words in the boot image of the cartridge).
	Module string
}

// table is "name|effect|group|module", one word per line.
const table = `
drop|a --|stack|
dup|a -- a a|stack|
swap|a b -- b a|stack|
over|a b -- a b a|stack|
rot|a b c -- b c a|stack|
-rot|a b c -- c a b|stack|
2drop|a b --|stack|
2dup|a b -- a b a b|stack|
?dup|a -- a a?|stack|
nip|a b -- b|stack|
tuck|a b -- b a b|stack|
pick|xu .. x0 u -- xu .. x0 xu|stack|
>r|a --|stack|
r>|-- a|stack|
r@|-- a|stack|
depth|-- n|stack|
lsb|-- addr|stack|
msb|-- addr|stack|
.|n --|output|
u.|u --|output|
.s||output|
emit|c --|output|
cr||output|
bl|-- char|output|
space||output|
spaces|n --|output|
page||output|
rvs||output|
1+|a -- b|math|
1-|a -- b|math|
2+|a -- b|math|
2*|a -- b|math|
2/|a -- b|math|
+!|n a --|math|
+|a b -- c|math|
-|a b -- c|math|
*|a b -- c|math|
/|a b -- q|math|
/mod|a b -- r q|math|
mod|a b -- r|math|
*/|a b c -- q|math|
*/mod|a b c -- r q|math|
0<|a -- b|math|
negate|a -- b|math|
abs|a -- b|math|
min|a b -- c|math|
max|a b -- c|math|
within|n lo hi -- flag|math|
<|n1 n2 -- flag|math|
>|n1 n2 -- flag|math|
u<|u1 u2 -- flag|math|
u>|u1 u2 -- flag|math|
lshift|a b -- c|math|
rshift|a b -- c|math|
split|n -- lsb msb|math|
base|-- addr|math|
decimal||math|
hex||math|
dabs|d -- ud|double|
dnegate|d -- d|double|
s>d|n -- d|double|
m+|d n -- d|double|
m*|a b -- d|double|
um*|a b -- ud|double|
um/mod|ud n -- r q|double|
fm/mod|d n -- r q|double|
0=|a -- flag|logic|
0<>|a -- flag|logic|
=|a b -- flag|logic|
<>|a b -- flag|logic|
and|a b -- c|logic|
or|a b -- c|logic|
xor|a b -- c|logic|
invert|a -- b|logic|
true|-- flag|logic|
false|-- flag|logic|
!|value address --|memory|
@|address -- value|memory|
c!|value address --|memory|
c@|address -- value|memory|
erase|addr len --|memory|
fill|addr len char --|memory|
move|src dst len --|memory|
pad|-- addr|memory|
:|"name" --|compile|
:noname|-- xt|compile|
;||compile|
code|"name" --|compile|
end-code||compile|
,|n --|compile|
c,|n --|compile|
allot|n --|compile|
literal|n --|compile|
[char]|"c" --|compile|
[||compile|
]||compile|
immediate||compile|
[']|-- xt|compile|
compile,|xt --|compile|
postpone||compile|
header|"name" --|compile|
create|"name" --|compile|
does>||compile|
state|-- addr|compile|
latest|-- value|compile|
here|-- value|compile|
marker|"name" --|compile|
hide|"name" --|wordlist|
define|"name" --|wordlist|
defcode|"name" --|wordlist|
dowords|xt --|wordlist|
value|n "name" --|variable|
constant|n "name" --|variable|
to|n "name" --|variable|
variable|"name" --|variable|
if||control|
then||control|
else||control|
do||control|
?do||control|
loop||control|
+loop||control|
i|-- n|control|
j|-- n|control|
leave||control|
unloop||control|
begin||control|
again||control|
until|flag --|control|
while|flag --|control|
repeat||control|
exit||control|
recurse||control|
case||control|
endcase||control|
of||control|
endof||control|
key|-- c|input|
key?|-- flag|input|
char|-- c|input|
>in|-- addr|input|
refill|-- flag|input|
source|-- caddr u|input|
source-id|-- n|input|
word|char -- addr|input|
parse|char -- addr u|input|
parse-name|-- caddr u|input|
accept|addr u -- u|input|
evaluate|addr len --|input|
abort||input|
abort"|f --|input|
quit||input|
.(||string|
."||string|
s"|-- caddr u|string|
count|str -- caddr u|string|
type|caddr u --|string|
/string|caddr u n -- caddr+n u-n|string|
<#||numfmt|
#|ud -- ud|numfmt|
#s|ud -- ud|numfmt|
hold|ch --|numfmt|
sign|a --|numfmt|
#>|xd -- addr u|numfmt|
'|"name" -- addr|vector|
find|cstr -- cstr 0 / xt -1 / xt 1|vector|
find-name|caddr u -- 0 / nt|vector|
execute|xt --|vector|
>xt|addr -- xt|vector|
words||debug|
size|"name" --|debug|
dump|n --|debug|
n||debug|
see|"name" --|debug|see
include|"filename" --|disk|
included|filenameptr len --|disk|
require|"filename" --|disk|
required|filenameptr len --|disk|
loadb|filenameptr len dst -- endaddr|disk|
saveb|start end+1 filenameptr len --|disk|
device|device# --|disk|
save-forth|"filename" --|disk|
ls||disk|
rdir|addr --|disk|
rderr||disk|
send-cmd|c-addr u --|disk|dos
dos|"cmd" --|disk|dos
open|filenameptr len file# sa -- ioresult|io|io
chkin|file# -- ioresult|io|io
chkout|file# -- ioresult|io|io
clrchn||io|io
close|file# --|io|io
readst|-- status|io|io
chrin|-- char|io|io
ioabort|ioresult --|io|io
listen|dv -- ioresult|io|iec
second|command+sa -- ioresult|io|iec
unlisten||io|iec
ciout|-- u|io|iec
talk|dv -- ioresult|io|iec
tksa|command+sa -- ioresult|io|iec
untalk||io|iec
acptr|u --|io|iec
bsave|start end+1 filenameptr len --|io|iec
dir||io|iec
environment?|addr u -- 0|compat|compat
cell+|n -- n+2|compat|compat
cells|n -- n*2|compat|compat
char+|n -- n+1|compat|compat
align||compat|compat
aligned||compat|compat
chars||compat|compat
d+|d1 d2 -- d3|compat|compat
2@|addr -- x1 x2|compat|compat
2!|x1 x2 addr --|compat|compat
2over|a b c d -- a b c d a b|compat|compat
2swap|a b c d -- c d a b|compat|compat
>number|ud addr u -- ud addr2 u2|compat|compat
>body|xt -- addr|compat|compat
sm/rem|d n -- r q|compat|compat
sys|addr --|kernel|
ar|-- addr|kernel|
xr|-- addr|kernel|
yr|-- addr|kernel|
sr|-- addr|kernel|
top|-- addr|turnkey|turnkey
top!|addr --|turnkey|turnkey
save-pack|"filename" --|turnkey|turnkey
save-prg|"filename" --|turnkey|turnkey
restore-forth||turnkey|turnkey
v|"file" --|misc|
---modules---||misc|
---editor---||misc|
init||turtle|turtle
forward|px --|turtle|turtle
back|px --|turtle|turtle
left|deg --|turtle|turtle
right|deg --|turtle|turtle
penup||turtle|turtle
pendown||turtle|turtle
turtle@|-- state|turtle|turtle
turtle!|state --|turtle|turtle
moveto|x y deg --|turtle|turtle
hires||gfx|gfx
lores||gfx|gfx
clrcol|colors --|gfx|gfx
blkcol|col row colors --|gfx|gfx
plot|x y --|gfx|gfx
peek|x y -- p|gfx|gfx
line|x y --|gfx|gfx
circle|x y r --|gfx|gfx
pen|mode --|gfx|gfx
paint|x y --|gfx|gfx
text|column row str strlen --|gfx|gfx
drawchar|column row addr --|gfx|gfx
voice!|n --|sid|sid
freq!|n --|sid|sid
pulse!|n --|sid|sid
control!|n --|sid|sid
srad!|srad --|sid|sid
note!|n --|sid|sid
cutoff!|n --|sid|sid
filter!|n --|sid|sid
volume!|n --|sid|sid
sid-demo||sid|sid
play-mml|a1 n1 a2 n2 a3 n3 --|sid|mml
mml"||sid|mml
sp-x!|x --|sprite|sprite
sp-y!|y --|sprite|sprite
sp-xy!|x y --|sprite|sprite
sp-1w||sprite|sprite
sp-2w||sprite|sprite
sp-1h||sprite|sprite
sp-2h||sprite|sprite
sp-on||sprite|sprite
sp-off||sprite|sprite
sp-col!|c --|sprite|sprite
sp-data|addr --|sprite|sprite
rnd|n -- r|misc|rnd
sin|n -- r|misc|sin
cos|n -- r|misc|sin
w|-- addr|asm|
w2|-- addr|asm|
w3|-- addr|asm|
+branch|-- addr|asm|
:+|addr --|asm|
:-|-- addr|asm|
-branch|addr --|asm|
@:|n --|asm|labels
@@|n --|asm|labels
`

// mnemonicForms are the forms of the assembler: the mnemonics and the
// suffixes after "name," ("-" is the plain form).
var mnemonicForms = []struct{ ops, forms string }{
	{"adc and cmp eor lda ora sbc", "# x y (x) (y) -"},
	{"sta", "x y (x) (y) -"},
	{"asl lsr rol ror", "a x -"},
	{"cpx cpy", "# -"},
	{"dec inc", "x -"},
	{"ldx", "# y -"},
	{"ldy", "# x -"},
	{"stx", "y -"},
	{"sty", "x -"},
	{"bit brk jsr jmp", "-"},
	{"bcc bcs beq bmi bne bpl bvc bvs", "-"},
	{"clc cld cli clv dex dey inx iny nop pha php pla plp rti rts sec sed sei tax tay tsx txa txs tya", "-"},
}

var (
	once    sync.Once
	byName  map[string]Word
	ordered []Word
)

func build() {
	byName = map[string]Word{}
	for _, line := range strings.Split(table, "\n") {
		f := strings.Split(line, "|")
		if len(f) != 4 || f[0] == "" {
			continue
		}
		w := Word{Name: f[0], Effect: f[1], Group: f[2], Module: f[3]}
		if _, dup := byName[w.Name]; !dup {
			byName[w.Name] = w
			ordered = append(ordered, w)
		}
	}
	add := func(name string) {
		if _, dup := byName[name]; !dup {
			w := Word{Name: name, Group: GroupMnemonic}
			byName[name] = w
			ordered = append(ordered, w)
		}
	}
	for _, m := range mnemonicForms {
		for _, op := range strings.Fields(m.ops) {
			for _, f := range strings.Fields(m.forms) {
				if f == "-" {
					add(op + ",")
				} else {
					add(op + "," + f)
				}
			}
		}
	}
	add("(jmp),")
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
}

// Lookup returns the word of a lower case name.
func Lookup(name string) (Word, bool) {
	once.Do(build)
	w, ok := byName[name]
	return w, ok
}

// All lists every known word, sorted by name.
func All() []Word {
	once.Do(build)
	return ordered
}

// Known reports whether a lower case name is a word of the system.
func Known(name string) bool {
	once.Do(build)
	_, ok := byName[name]
	return ok
}

// defining words take the name of the new word from the input.
var defining = map[string]bool{
	":": true, "code": true, "defcode": true, "define": true, "variable": true, "constant": true,
	"value": true, "create": true, "marker": true, "header": true,
}

// fileWords take a file name from the input.
// (v is left out: it is a common name of a user's variable.)
var fileWords = map[string]bool{"include": true, "require": true, "save-forth": true, "save-pack": true, "save-prg": true}

// stringWords start a string that ends at the next double quote.
var stringWords = map[string]bool{`s"`: true, `."`: true, `abort"`: true, `mml"`: true}

// IsDefining reports whether a lower case word defines the name that follows.
func IsDefining(w string) bool { return defining[w] }

// IsControl reports a word of the control structures (they work in compile
// mode only).
func IsControl(w string) bool {
	switch w {
	case "if", "then", "else", "do", "?do", "loop", "+loop", "begin", "again", "until", "while", "repeat",
		"case", "endcase", "of", "endof", "leave", "unloop", "exit", "recurse", "i", "j":
		return true
	}
	return false
}

// IsStructure reports the words that open or close a block or define a
// name: they get the keyword colour.
func IsStructure(w string) bool {
	switch w {
	case ":", ";", ":noname", "code", "end-code", "defcode", "define", "does>", "create", "variable", "constant", "value", "marker", "immediate", "postpone":
		return true
	}
	return IsControl(w) && w != "i" && w != "j"
}
