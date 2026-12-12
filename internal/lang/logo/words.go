package logo

import (
	"sort"
	"strings"
	"sync"
)

// Word is one primitive of Commodore 64 Logo.
type Word struct {
	Name  string // lower case, the long form
	Alias string // the abbreviation, "" when there is none
	Group string
	Args  string // the inputs, "" for none
}

// table is "name [alias]|group|inputs" per entry.
const table = `forward fd|graphics|distance
back bk|graphics|distance
right rt|graphics|degrees
left lt|graphics|degrees
home|graphics|
clearscreen cs|graphics|
draw|graphics|
nodraw nd|graphics|
penup pu|graphics|
pendown pd|graphics|
penerase|graphics|
pencolor pc|graphics|color
background bg|graphics|color
singlecolor|graphics|
doublecolor|graphics|
hideturtle ht|graphics|
showturtle st|graphics|
setheading seth|graphics|degrees
heading|graphics|
setx|graphics|x
sety|graphics|y
setxy|graphics|x y
xcor|graphics|
ycor|graphics|
towards|graphics|x y
wrap|graphics|
nowrap|graphics|
fullscreen|graphics|
splitscreen|graphics|
textscreen|graphics|
stampchar|graphics|letter
drawstate|graphics|
textbg|graphics|color
textcolor|graphics|color
tell|sprites|number
who|sprites|
setshape|sprites|number
shape|sprites|
repeat|control|count list
run|control|list
stop|control|
output op|control|value
go|control|label
toplevel|control|
pause|control|
continue co|control|
if|control|condition
then|control|
else|control|
test|control|condition
iftrue ift|control|
iffalse iff|control|
make|variables|name value
local|variables|name
thing|variables|name
thing?|variables|name
print pr|io|value
print1|io|value
fprint|io|value
request rq|io|
readcharacter rc|io|
rc?|io|
cleartext|io|
clearinput|io|
cursor|io|column row
cursorpos|io|
ascii|io|char
char|io|code
joystick|io|port
joybutton|io|port
paddle|io|number
paddlebutton|io|number
printer|io|
noprinter|io|
first|lists|thing
last|lists|thing
butfirst bf|lists|thing
butlast bl|lists|thing
fput|lists|item list
lput|lists|item list
list|lists|a b
sentence se|lists|a b
word|lists|a b
item|lists|n thing
count|lists|thing
empty?|lists|thing
member?|lists|a b
list?|lists|thing
word?|lists|thing
number?|lists|thing
allof|logic|a b
anyof|logic|a b
not|logic|value
true|logic|
false|logic|
abs|math|n
atan|math|x y
bitand|math|a b
bitor|math|a b
bitxor|math|a b
cos|math|degrees
sin|math|degrees
integer|math|n
quotient|math|a b
random|math|n
randomize|math|
remainder|math|a b
round|math|n
sqrt|math|n
define|procedures|name definition
edit ed|procedures|name
erase er|procedures|name
text|procedures|name
printout po|procedures|name
pots|procedures|
catalog|disk|
dos|disk|commands
erasefile|disk|name
read|disk|name
save|disk|name
readpict|disk|name
savepict|disk|name
setdisk|disk|device
bload|disk|name
bsave|disk|name start end
goodbye|system|
trace|system|
notrace|system|`

var (
	once   sync.Once
	byName map[string]*Word
	all    []Word
)

func load() {
	byName = map[string]*Word{}
	for _, ln := range strings.Split(table, "\n") {
		p := strings.Split(ln, "|")
		names := strings.Fields(p[0])
		w := Word{Name: names[0], Group: p[1], Args: p[2]}
		if len(names) > 1 {
			w.Alias = names[1]
		}
		all = append(all, w)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	for i := range all {
		byName[all[i].Name] = &all[i]
		if all[i].Alias != "" {
			byName[all[i].Alias] = &all[i]
		}
	}
}

// Lookup finds a primitive by its lower case name or abbreviation.
func Lookup(name string) (Word, bool) {
	once.Do(load)
	w, ok := byName[name]
	if !ok {
		return Word{}, false
	}
	return *w, true
}

// Known reports whether name is a primitive (or abbreviation).
func Known(name string) bool { _, ok := Lookup(name); return ok }

// All returns the primitives sorted by name.
func All() []Word {
	once.Do(load)
	return all
}
