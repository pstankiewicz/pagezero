package comal

import (
	"sort"
	"strings"
	"sync"
)

// Groups of words, for the completion detail and the help.
const (
	GroupStructure = "structure" // blocks and the words inside them
	GroupStatement = "statement" // orders of a program
	GroupCommand   = "command"   // orders of the editor and the disk
	GroupFunction  = "function"  // functions and constants
	GroupOperator  = "operator"  // words that are operators
	GroupPackage   = "package"   // procedures and functions of a package
)

// Packages are the names USE takes, as the COMAL 80 manual lists them. The
// error message packages (english, dansk) have no procedures.
var Packages = []string{"english", "dansk", "graphics", "turtle", "sprites", "sound", "system", "font", "paddles", "joysticks", "lightpen"}

// Word is one word of the language.
type Word struct {
	Name    string // lower case
	Group   string
	Package string // the package to activate with USE first, "" for the core
}

// table is "group|words", the words separated by blanks. A group that starts
// with "pkg:" is a package (several are written "graphics or turtle"). The word
// list follows the COMAL 80 manual for the Commodore 64 (cartridge, revision
// 2.01); the descriptions are our own.
const table = `structure|proc endproc func endfunc if then elif else endif for to step do endfor while endwhile repeat until loop exit endloop case of when otherwise endcase trap handler endtrap return closed import external ref goto
statement|print input at using zone tab page cursor read data restore dim open file write append random close create mount unit units select output stop end null poke sys use link discard trace randomize report let
command|new auto renum edit find change del scan setexec size cat dir list enter merge display save load run chain con status verify copy delete rename pass basic
function|abs int sgn sqr pi cos sin tan atn log exp chr$ str$ spc$ ord val len true false time rnd esc err errfile errtext$ eod eof key$ peek
operator|div mod not and or in bitand bitor bitxor
pkg:graphics or turtle|viewport window graphicscreen textscreen fullscreen splitscreen clearscreen clear textcolor textbackground textborder pencolor background border getcolor plot drawto moveto draw move setxy circle arc xcor ycor fill paint textstyle plottext savescreen loadscreen printscreen
pkg:turtle|showturtle hideturtle turtlesize home setheading heading penup pendown left right forward back arcl arcr bk bg cs fd ht lt pc pd pu rt
pkg:sprites|define identify spritecolor spriteback spritesize spritepos movesprite startsprites stopsprite moving spritex spritey animate showsprite hidesprite priority spritecollision datacollision spriteing stampsprite saveshape loadshape linkshape
pkg:sound|volume note gate soundtype adsr play playscore stopplay waitscore frequency setfrequency sync
pkg:system|textcolors keywords'in'upper'case names'in'upper'case quote'mode inkey$ settime gettime$ getscreen setscreen hardcopy currow curcol bell free def'key showkeys serial setprinter setrecorddelay setpage
pkg:paddles|paddle
pkg:joysticks|joystick
`

var (
	once  sync.Once
	words []Word
	index map[string]int
)

func load() {
	once.Do(func() {
		index = map[string]int{}
		for _, line := range strings.Split(table, "\n") {
			head, list, ok := strings.Cut(line, "|")
			if !ok {
				continue
			}
			group, pkg := head, ""
			if p, found := strings.CutPrefix(head, "pkg:"); found {
				group, pkg = GroupPackage, p
			}
			for _, w := range strings.Fields(list) {
				if _, dup := index[w]; dup {
					continue
				}
				index[w] = len(words)
				words = append(words, Word{Name: w, Group: group, Package: pkg})
			}
		}
		sort.SliceStable(words, func(i, j int) bool { return words[i].Name < words[j].Name })
		for i := range words {
			index[words[i].Name] = i
		}
	})
}

// Lookup finds a word by its lower case name.
func Lookup(name string) (Word, bool) {
	load()
	if i, ok := index[name]; ok {
		return words[i], true
	}
	return Word{}, false
}

// Known reports a word of the language.
func Known(name string) bool {
	load()
	_, ok := index[name]
	return ok
}

// All lists the words, sorted by name. The slice is shared; do not change it.
func All() []Word {
	load()
	return words
}

// IsStructure reports a word that opens, closes or divides a block, or
// otherwise steers the program (colouring: these are the keywords).
func IsStructure(name string) bool {
	w, ok := Lookup(name)
	return ok && w.Group == GroupStructure
}
