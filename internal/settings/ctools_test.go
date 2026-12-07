package settings

import (
	"strings"
	"testing"
)

func TestCCompilerTools(t *testing.T) {
	s, unknown, err := Parse([]byte(`
[tools]
cc65 = "/opt/cc65/bin/cc65"
oscar64 = "oscar64"
llvm_mos = "/opt/llvm-mos/bin/mos-c64-clang"
default_compiler = "oscar64"
`))
	if err != nil || len(unknown) != 0 {
		t.Fatalf("%v %v", err, unknown)
	}
	if s.Tools.CC65 != "/opt/cc65/bin/cc65" || s.Tools.Oscar64 != "oscar64" || s.Tools.LLVMMOS != "/opt/llvm-mos/bin/mos-c64-clang" || s.Tools.DefaultCompiler != "oscar64" {
		t.Errorf("tools: %+v", s.Tools)
	}
	for _, key := range []string{"cc65", "oscar64", "llvm_mos", "default_compiler"} {
		_, _, err := Parse([]byte("[tools]\n" + key + " = \"a\\nb\"\n"))
		if err == nil || !strings.Contains(err.Error(), "tools."+key) {
			t.Errorf("%s with a control character: %v", key, err)
		}
	}
}
