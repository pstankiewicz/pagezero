package rascal

// Builtin is a built-in method of the C64 target with its arguments (b byte,
// i integer, a address or pointer, n constant number, s string, p procedure).
type Builtin struct {
	Name string
	Sig  string
}

// Builtins are the methods completion offers, the most used of the C64
// target. The help pages (internal/helpref/data/rascal.txt) describe them.
var Builtins = []Builtin{
	{"Poke", "(a, b, b)"}, {"Peek", "(a, b)"}, {"MemCpy", "(a, b, a, b)"}, {"MemCpyFast", "(a, b, a, b)"},
	{"MemCpyUnroll", "(a, b, a, b)"}, {"Fill", "(a, b, b)"}, {"FillFast", "(a, b, b)"},
	{"ClearScreen", "(b, a)"}, {"MoveTo", "(b, b, b)"}, {"PrintString", "(s, b, b)"},
	{"PrintDecimal", "(i, n)"}, {"PrintNumber", "(b)"}, {"Loop", "()"},
	{"RasterIRQ", "(p, b, n)"}, {"StartIRQ", "(n)"}, {"CloseIRQ", "()"},
	{"WaitForRaster", "(b)"}, {"WaitNoRaster", "(b)"}, {"WaitForVerticalBlank", "()"},
	{"Hi", "(a)"}, {"Lo", "(a)"}, {"Inc", "(a)"}, {"Dec", "(a)"}, {"Random", "()"},
	{"initrandom", "()"}, {"initrandom256", "()"}, {"initprintdecimal", "()"}, {"initmoveto", "()"},
	{"initjoystick", "()"}, {"ReadJoy1", "()"}, {"ReadJoy2", "()"},
	{"SetBank", "(b)"}, {"SetScreenLocation", "(n)"}, {"SetCharsetLocation", "(n)"},
	{"SetBitmapMode", "()"}, {"SetTextMode", "()"}, {"SetMultiColorMode", "()"}, {"SetRegularColorMode", "()"},
	{"ScreenOn", "()"}, {"ScreenOff", "()"}, {"ScrollX", "(b)"}, {"ScrollY", "(b)"},
	{"SpritePos", "(ib, b, b)"}, {"SetSpriteLoc", "(b, b, n)"},
	{"InitSid", "(a)"}, {"PlaySound", "(b, b, b, b, b, b, b)"}, {"ClearSound", "()"},
	{"Swap", "(b, b)"}, {"min", "(b, b)"}, {"max", "(b, b)"}, {"Abs", "(ib)"}, {"Sqrt", "(ib)"},
	{"mod", "(ib, b)"}, {"Call", "(a)"}, {"ToPointer", "(b, b)"},
}
