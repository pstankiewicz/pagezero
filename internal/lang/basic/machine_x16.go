package basic

// The BASIC of the Commander X16: BASIC V2 ($80-$CB, the same bytes) and
// the X16's own words, each the prefix token $CE followed by a number.
// Statements are numbered from $80 in table order and functions from $D0.
//
// The words, their order and the numbering come from the X16 ROM (BSD
// 2-clause additions to the CBM BASIC, github.com/X16Community/x16-rom):
// the tables reslst2 and reslst3 in basic/token2.s, the dispatch tables
// stmdsp2 and ptrfunc in basic/tokens.s, and the tokenizer in
// basic/code2.s (it searches BASIC V2's table first, then reslst2 and
// reslst3 in order; a statement's number is $80 plus its position, a
// function's $D0 plus its position among the functions). See
// THIRD_PARTY_NOTICES.md.

// x16Statements are the X16's statements in table order: $CE $80 ...
var x16Statements = []string{
	"mon", "dos", "old", "geos", "vpoke", "vload", "screen", "pset", // $80-$87
	"line", "frame", "rect", "char", "mouse", "color", "test", "reset", // $88-$8F
	"cls", "codex", "locate", "boot", "keymap", "bload", "bvload", "bverify", // $90-$97
	"bank", "fminit", "fmnote", "fmdrum", "fminst", "fmvib", "fmfreq", "fmvol", // $98-$9F
	"fmpan", "fmplay", "fmchord", "fmpoke", "psginit", "psgnote", "psgvol", "psgwav", // $A0-$A7
	"psgfreq", "psgpan", "psgplay", "psgchord", "reboot", "poweroff", "i2cpoke", "sleep", // $A8-$AF
	"bsave", "menu", "ren", "linput#", "linput", "binput#", "help", "banner", // $B0-$B7
	"exec", "tile", "edit", "sprite", "sprmem", "movspr", "basload", "oval", // $B8-$BF
	"ring", "hbload", // $C0-$C1
}

// x16Functions are the X16's functions in table order: $CE $D0 ...
var x16Functions = []string{
	"vpeek", "mx", "my", "mb", "joy", "hex$", "bin$", "i2cpeek", // $D0-$D7
	"pointer", "strptr", "rpt$", "mwheel", "tdata", "tattr", "mod", // $D8-$DE
}

// x16Group is the $CE table: the statements, then the functions, in the
// ROM's search order with their numbers.
func x16Group() extGroup {
	g := extGroup{prefix: 0xce}
	for i, w := range x16Statements {
		g.words = append(g.words, w)
		g.nums = append(g.nums, byte(0x80+i))
	}
	for i, w := range x16Functions {
		g.words = append(g.words, w)
		g.nums = append(g.nums, byte(0xd0+i))
	}
	return g
}

var tableX16 = buildMachineTable(singleWords(nil), []extGroup{x16Group()}, true)
