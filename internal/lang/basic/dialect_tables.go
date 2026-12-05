package basic

// Token tables of the BASIC dialects. A word at index i (0-based) is the
// token $64, i+1. An empty string is a slot the dialect does not use.
//
// Sources:
//   - Simons' BASIC: the word list of petcat from VICE 3.10 (`petcat -ksimon`),
//     checked against the tokens `petcat -wsimon` writes (HIRES is $64 $01,
//     ON ERROR $64 $43, END PROC $64 $34); petcat's ">>" placeholders are
//     empty slots here.
//   - TSB (Tuned Simons' BASIC, Arndt Dettke, 1986): the command table
//     "tabbef" of TSB/tsb_pt1.a in https://github.com/godot64/TSB (MIT
//     License, see THIRD_PARTY_NOTICES.md). The TSB tokenizer writes $64 and
//     the 1-based position in that table (tsb_pt4.a, "token1/token2").
//   - TSBneo (2023 and later): the table "tabbef" of TSBneo/tsbneo.a of the
//     same repository. It is not token compatible with TSB from entry 64 on.

// simonsWords is the token table of Simons' BASIC.
var simonsWords = []string{
	"hires", "plot", "line", "block", // 1-4
	"fchr", "fcol", "fill", "rec", // 5-8
	"rot", "draw", "char", "hi col", // 9-12
	"inv", "frac", "move", "place", // 13-16
	"upb", "upw", "leftw", "leftb", // 17-20
	"downb", "downw", "rightb", "rightw", // 21-24
	"multi", "colour", "mmob", "bflash", // 25-28
	"mob set", "music", "flash", "repeat", // 29-32
	"play", "", "centre", "envelope", // 33-36
	"cgoto", "wave", "fetch", "at(", // 37-40
	"until", "", "", "use", // 41-44
	"", "global", "", "reset", // 45-48
	"proc", "call", "exec", "end proc", // 49-52
	"exit", "end loop", "on key", "disable", // 53-56
	"resume", "loop", "delay", "", // 57-60
	"", "", "", "secure", // 61-64
	"disapa", "circle", "on error", "no error", // 65-68
	"local", "rcomp", "else", "retrace", // 69-72
	"trace", "dir", "page", "dump", // 73-76
	"find", "option", "auto", "old", // 77-80
	"joy", "mod", "div", "", // 81-84
	"dup", "inkey", "inst", "test", // 85-88
	"lin", "exor", "insert", "pot", // 89-92
	"penx", "", "peny", "sound", // 93-96
	"graphics", "design", "rlocmob", "cmob", // 97-100
	"bckgnds", "pause", "nrm", "mob off", // 101-104
	"off", "angl", "arc", "cold", // 105-108
	"scrsv", "scrld", "text", "cset", // 109-112
	"vol", "disk", "hrdcpy", "key", // 113-116
	"paint", "low col", "copy", "merge", // 117-120
	"renumber", "mem", "detect", "check", // 121-124
	"display", "err", "out", // 125-127
}

// tsbWords is the token table of TSB (1986).
var tsbWords = []string{
	"hires", "plot", "line", "block", // 1-4
	"fchr", "fcol", "fill", "rec", // 5-8
	"rot", "draw", "char", "hi col", // 9-12
	"inv", "frac", "move", "place", // 13-16
	"upb", "upw", "leftw", "leftb", // 17-20
	"downb", "downw", "rightb", "rightw", // 21-24
	"multi", "colour", "mmob", "bflash", // 25-28
	"mob set", "music", "flash", "repeat", // 29-32
	"play", "do", "centre", "envelope", // 33-36
	"cgoto", "wave", "fetch", "at(", // 37-40
	"until", "", "", "use", // 41-44
	"", "global", "", "reset", // 45-48
	"proc", "call", "exec", "end proc", // 49-52
	"exit", "end loop", "on key", "disable", // 53-56
	"resume", "loop", "delay", "cls", // 57-60
	"x!", "map", "", "secure", // 61-64
	"disapa", "circle", "on error", "no error", // 65-68
	"local", "rcomp", "else", "retrace", // 69-72
	"trace", "dir", "page", "dump", // 73-76
	"find", "option", "auto", "old", // 77-80
	"joy", "mod", "div", "d!", // 81-84
	"dup", "inkey", "inst", "test", // 85-88
	"lin", "exor", "insert", "pot", // 89-92
	"penx", "", "peny", "sound", // 93-96
	"graphics", "design", "rlocmob", "cmob", // 97-100
	"bckgnds", "pause", "nrm", "mob", // 101-104
	"off", "angl", "arc", "cold", // 105-108
	"scrsv", "scrld", "text", "cset", // 109-112
	"vol", "disk", "hrdcpy", "key", // 113-116
	"paint", "low col", "copy", "merge", // 117-120
	"renumber", "mem", "detect", "check", // 121-124
	"display", "err", "out", // 125-127
}

// tsbneoWords is the token table of TSBneo.
var tsbneoWords = []string{
	"hires", "plot", "line", "block", // 1-4
	"fchr", "fcol", "fill", "rec", // 5-8
	"rot", "draw", "char", "hi col", // 9-12
	"inv", "frac", "move", "place", // 13-16
	"upb", "upw", "leftw", "leftb", // 17-20
	"downb", "downw", "rightb", "rightw", // 21-24
	"multi", "color", "mmob", "bflash", // 25-28
	"mob set", "music", "flash", "repeat", // 29-32
	"play", "do", "center", "envelope", // 33-36
	"cgoto", "wave", "fetch", "at(", // 37-40
	"until", "", "", "use", // 41-44
	"", "global", "", "reset", // 45-48
	"proc", "call", "exec", "end proc", // 49-52
	"exit", "end loop", "on key", "disable", // 53-56
	"resume", "loop", "delay", "cls", // 57-60
	"x!", "map", "", "monitor", // 61-64
	"secure", "mobcol", "circle", "on error", // 65-68
	"no error", "local", "rcomp", "else", // 69-72
	"retrace", "trace", "dir", "page", // 73-76
	"dump", "find", "option", "auto", // 77-80
	"old", "joy", "mod", "div", // 81-84
	"d!", "dup", "inkey", "inst", // 85-88
	"test", "lin", "exor", "insert", // 89-92
	"pot", "penx", "", "peny", // 93-96
	"sound", "graphics", "design", "rlocmob", // 97-100
	"cmob", "bckgnds", "pause", "nrm", // 101-104
	"mob", "off", "angl", "arc", // 105-108
	"cold", "scrsv", "scrld", "text", // 109-112
	"cset", "vol", "disk", "hrdcpy", // 113-116
	"key", "paint", "low col", "copy", // 117-120
	"merge", "renumber", "mem", "detect", // 121-124
	"check", "display", "err", "out", // 125-128
}
