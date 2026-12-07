package basic

// Token tables of the BASIC of the machines other than the C64: BASIC 3.5
// (C16, C116, Plus/4) and BASIC 7.0 (C128). Both start with the words of
// BASIC V2 ($80-$CB, the same bytes) and go on with their own, one byte
// each from $CC; BASIC 7.0 also has two tokens that are prefixes ($CE and
// $FE) of a second byte, which hold the words that did not fit.
//
// The words and numbers were read from a real VICE (xplus4 and x128, see
// TestRealVICEMachineWords) and agree with the lists of `petcat -k3` and
// `petcat -k70` of VICE 3.10. An empty string is a number without a word.

// tail35 lists the words of BASIC 3.5 after "go" ($CB), from $CC.
var tail35 = []string{
	"rgr", "rclr", "rlum", "joy", // $CC-$CF
	"rdot", "dec", "hex$", "err$", // $D0-$D3
	"instr", "else", "resume", "trap", // $D4-$D7
	"tron", "troff", "sound", "vol", // $D8-$DB
	"auto", "pudef", "graphic", "paint", // $DC-$DF
	"char", "box", "circle", "gshape", // $E0-$E3
	"sshape", "draw", "locate", "color", // $E4-$E7
	"scnclr", "scale", "help", "do", // $E8-$EB
	"loop", "exit", "directory", "dsave", // $EC-$EF
	"dload", "header", "scratch", "collect", // $F0-$F3
	"copy", "rename", "backup", "delete", // $F4-$F7
	"renumber", "key", "monitor", "using", // $F8-$FB
	"until", "while", // $FC-$FD
}

// tail7 lists the words of BASIC 7.0 after "go" ($CB), from $CC. $CE and
// $FE are prefixes (the words are in ext7CE and ext7FE).
var tail7 = []string{
	"rgr", "rclr", "", "joy", // $CC-$CF
	"rdot", "dec", "hex$", "err$", // $D0-$D3
	"instr", "else", "resume", "trap", // $D4-$D7
	"tron", "troff", "sound", "vol", // $D8-$DB
	"auto", "pudef", "graphic", "paint", // $DC-$DF
	"char", "box", "circle", "gshape", // $E0-$E3
	"sshape", "draw", "locate", "color", // $E4-$E7
	"scnclr", "scale", "help", "do", // $E8-$EB
	"loop", "exit", "directory", "dsave", // $EC-$EF
	"dload", "header", "scratch", "collect", // $F0-$F3
	"copy", "rename", "backup", "delete", // $F4-$F7
	"renumber", "key", "monitor", "using", // $F8-$FB
	"until", "while", // $FC-$FD
}

// ext7CE lists the words of $CE n, from n = 2.
var ext7CE = []string{
	"pot", "bump", "pen", "rsppos", // 2-5
	"rsprite", "rspcolor", "xor", "rwindow", // 6-9
	"pointer", // 10
}

// ext7FE lists the words of $FE n, from n = 2.
var ext7FE = []string{
	"bank", "filter", "play", "tempo", // 2-5
	"movspr", "sprite", "sprcolor", "rreg", // 6-9
	"envelope", "sleep", "catalog", "dopen", // 10-13
	"append", "dclose", "bsave", "bload", // 14-17
	"record", "concat", "dverify", "dclear", // 18-21
	"sprsav", "collision", "begin", "bend", // 22-25
	"window", "boot", "width", "sprdef", // 26-29
	"quit", "stash", "", "fetch", // 30-33
	"", "swap", "off", "fast", // 34-37
	"slow", // 38
}
