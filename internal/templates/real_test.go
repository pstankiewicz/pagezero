package templates_test

// Opt-in tests that create every template project and build it through the
// IDE's build path (build.Build) with the real toolchain. The C templates
// need PAGEZERO_C_TOOLS=1, Prog8 needs PAGEZERO_REAL_TOOLS=1; each is skipped
// when its compiler is not found.
//
//	PAGEZERO_C_TOOLS=1 PAGEZERO_REAL_TOOLS=1 \
//	PAGEZERO_OSCAR64=/path/oscar64 PAGEZERO_LLVM_MOS=/path/mos-c64-clang \
//	PAGEZERO_JAVA=/path/java PAGEZERO_PROG8C=/path/prog8c.jar \
//	go test ./internal/templates -run Real -v
//
// cc65 (cc65, ca65, ld65) is taken from PATH. The other templates use the
// built-in assembler and BASIC tools, so they build without any program.

import (
	"context"
	"os"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/settings"
)

func realBuild(t *testing.T, id string, s settings.Settings) {
	t.Helper()
	p := create(t, id)
	res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
		Settings: s, Compilers: builtin.Compilers(), Trusted: true,
	})
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	if !res.OK {
		t.Fatalf("%s: build failed: %+v\n%s", id, res.Diagnostics, res.ToolOutput)
	}
	if st, err := os.Stat(res.Output); err != nil || st.Size() < 20 {
		t.Fatalf("%s: output %q: %v", id, res.Output, err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("%s: %v", id, d)
	}
}

func resolveOrSkip(t *testing.T, env, name string) string {
	t.Helper()
	path, err := settings.Resolve(os.Getenv(env), name)
	if err != nil {
		t.Skipf("%s not found: %v", name, err)
	}
	return path
}

func needEnv(t *testing.T, env string) {
	t.Helper()
	if os.Getenv(env) != "1" {
		t.Skipf("set %s=1 to build the templates with the real compilers", env)
	}
}

func TestRealTemplateCC65(t *testing.T) {
	needEnv(t, "PAGEZERO_C_TOOLS")
	s := settings.Default()
	s.Tools.CC65 = resolveOrSkip(t, "PAGEZERO_CC65", "cc65")
	s.Tools.Ca65 = resolveOrSkip(t, "PAGEZERO_CA65", "ca65")
	s.Tools.Ld65 = resolveOrSkip(t, "PAGEZERO_LD65", "ld65")
	realBuild(t, "c-cc65", s)
}

func TestRealTemplateOscar64(t *testing.T) {
	needEnv(t, "PAGEZERO_C_TOOLS")
	s := settings.Default()
	s.Tools.Oscar64 = resolveOrSkip(t, "PAGEZERO_OSCAR64", "oscar64")
	realBuild(t, "c-oscar64", s)
}

func TestRealTemplateLLVMMOS(t *testing.T) {
	needEnv(t, "PAGEZERO_C_TOOLS")
	s := settings.Default()
	s.Tools.LLVMMOS = resolveOrSkip(t, "PAGEZERO_LLVM_MOS", "mos-c64-clang")
	realBuild(t, "c-llvm-mos", s)
}

func TestRealTemplateProg8(t *testing.T) {
	needEnv(t, "PAGEZERO_REAL_TOOLS")
	jar := os.Getenv("PAGEZERO_PROG8C")
	if jar == "" {
		jar = os.Getenv("PAGEZERO_PROG8")
	}
	if jar == "" {
		t.Skip("set PAGEZERO_PROG8C to the prog8c jar")
	}
	s := settings.Default()
	s.Tools.Prog8c = jar
	s.Tools.Java = resolveOrSkip(t, "PAGEZERO_JAVA", "java")
	s.Tools.Tass64 = resolveOrSkip(t, "PAGEZERO_TASS64", "64tass")
	realBuild(t, "prog8", s)
}

// Every template builds with the settings of the real toolchain too: the
// built-in tools must not depend on external programs being absent.
func TestRealAllOtherTemplates(t *testing.T) {
	needEnv(t, "PAGEZERO_REAL_TOOLS")
	for _, id := range []string{"basic-game", "sbasic-asm", "asm-irq", "simons-basic", "tsb", "intro", "cart-8k", "cart-easyflash"} {
		t.Run(id, func(t *testing.T) { realBuild(t, id, settings.Default()) })
	}
}
