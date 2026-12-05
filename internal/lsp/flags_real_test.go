package lsp

import (
	"slices"
	"testing"
)

// What a real clangd needed to read the headers of oscar64 1.32.273 and the
// llvm-mos SDK 23.4.0 without false errors (see clangd_c_real_test.go).
func TestFlagsOfOscar64AndLLVMMOSForRealHeaders(t *testing.T) {
	o := Toolchain{Kind: Oscar64}
	fl := o.Flags()
	for _, want := range []string{"c++", "-std=gnu++17", "-nostdinc"} {
		if !slices.Contains(fl, want) {
			t.Errorf("oscar64 flags lack %q: %v", want, fl)
		}
	}
	if args := o.CommandFor("/p/a.h").Arguments; !slices.Contains(args, "c++-header") || slices.Contains(args, "c-header") {
		t.Errorf("oscar64 header command: %v", args)
	}
	l := Toolchain{Kind: LLVMMOS, Program: "/opt/llvm-mos/bin/mos-c64-clang"}
	fl = l.Flags()
	for _, want := range []string{"-D__C64__=1", "-D__mos6502__=1", "-D__mos__=1"} {
		if !slices.Contains(fl, want) {
			t.Errorf("llvm-mos flags lack %q: %v", want, fl)
		}
	}
	if args := l.CommandFor("/p/a.h").Arguments; !slices.Contains(args, "c-header") {
		t.Errorf("llvm-mos header command: %v", args)
	}
}
