package basic

// BASIC 65, the BASIC of the MEGA65 (a successor of the C65's BASIC 10). Its
// tokens follow the scheme of BASIC 7.0: BASIC V2 at $80-$CB, then single
// bytes up to $FD, and two prefix tokens, $CE and $FE, each followed by the
// number of a word (the first is 2). The ROM searches the prefix tables
// before the main table, as BASIC 7.0 does, which is why DOPEN is $FE $0D
// and not DO and PEN.
//
// The token numbers were checked against petcat of VICE 3.10 (its BASIC 65
// table, -w65), which tokenizes the same words to the same bytes; see
// TestBASIC65PetcatGolden. Empty strings are numbers the table leaves free.

// tail65 lists BASIC 65's single-byte words after "go" ($CB), from $CC.
// $CE and $FE are the prefixes.
var tail65 = []string{
	"rgraphic", "rcolor", "", "joy", "rpen", "dec", "hex$", "err$", // $CC-$D3
	"instr", "else", "resume", "trap", "tron", "troff", "sound", "vol", // $D4-$DB
	"auto", "pudef", "graphic", "paint", "char", "box", "circle", "paste", // $DC-$E3
	"cut", "line", "merge", "color", "scnclr", "xor", "help", "do", // $E4-$EB
	"loop", "exit", "dir", "dsave", "dload", "header", "scratch", "collect", // $EC-$F3
	"copy", "rename", "backup", "delete", "renumber", "key", "monitor", "using", // $F4-$FB
	"until", "while", // $FC-$FD
}

// ext65CE are the functions behind $CE, from $CE $02.
var ext65CE = []string{
	"pot", "bump", "lpen", "rsppos", "rsprite", "rspcolor", "log10", "rwindow", // $02-$09
	"pointer", "mod", "pixel", "rpalette", "rspeed", "rplay", "wpeek", // $0A-$10
}

// ext65FE are the statements behind $FE, from $FE $02.
var ext65FE = []string{
	"bank", "filter", "play", "tempo", "movspr", "sprite", "sprcolor", "rreg", // $02-$09
	"envelope", "sleep", "catalog", "dopen", "append", "dclose", "bsave", "bload", // $0A-$11
	"record", "concat", "dverify", "dclear", "sprsav", "collision", "begin", "bend", // $12-$19
	"window", "boot", "fread#", "wpoke", "fwrite#", "dma", "", "edma", // $1A-$21
	"", "mem", "off", "fast", "speed", "type", "bverify", "ectory", // $22-$29
	"erase", "find", "change", "set", "screen", "polygon", "ellipse", "viewport", // $2A-$31
	"gcopy", "pen", "palette", "dmode", "dpat", "format", "genlock", "foreground", // $32-$39
	"", "background", "border", "highlight", "mouse", "rmouse", "disk", "cursor", // $3A-$41
	"rcursor", "loadiff", "saveiff", "edit", "font", "fgoto", "fgosub", "mount", // $42-$49
	"freezer", "chdir", "dot", "info", "bit", "unlock", "lock", "mkdir", // $4A-$51
	"<<", ">>", "vsync", // $52-$54
}

var table65 = newMachineTable(singleWords(tail65), []extGroup{{prefix: 0xce, words: ext65CE}, {prefix: 0xfe, words: ext65FE}})
