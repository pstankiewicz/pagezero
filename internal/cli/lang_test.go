package cli

import (
	"os"
	"strings"
	"testing"
)

// The texts must not depend on the language of the machine that runs the tests.
func TestMain(m *testing.M) {
	os.Setenv("LC_ALL", "en_US.UTF-8")
	os.Exit(m.Run())
}

// With no [ui] language the command line follows the system language, as the
// app does.
func TestLanguageFollowsSystemWhenNotSet(t *testing.T) {
	bad := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "* = $0801\n lda #$zz\n"})
	_, out := execBoth(t, Env{}, "build", bad)
	if !strings.Contains(out, "build failed") {
		t.Fatalf("English system:\n%s", out)
	}
	t.Setenv("LC_ALL", "pl_PL.UTF-8")
	_, out = execBoth(t, Env{}, "build", bad)
	if !strings.Contains(out, "budowanie nie powiodło się") {
		t.Fatalf("Polish system:\n%s", out)
	}
}
