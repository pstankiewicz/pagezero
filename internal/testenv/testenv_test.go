package testenv

import (
	"os"
	"testing"
)

func TestIsolated(t *testing.T) {
	RequireIsolated(t)
	if Real.Home != "" && Root == Real.Home {
		t.Fatal("test root is the real home")
	}
	// The Windows variables are covered too, whatever the host.
	for _, k := range []string{"APPDATA", "LOCALAPPDATA", "USERPROFILE", "XDG_CONFIG_HOME", "HOME"} {
		if v := os.Getenv(k); !within(Root, v) {
			t.Errorf("%s=%q is outside %q", k, v, Root)
		}
	}
}

func TestWithin(t *testing.T) {
	if !within("/a/b", "/a/b/c") || !within("/a/b", "/a/b") || within("/a/b", "/a/bc") || within("/a/b", "/a") {
		t.Error("within is wrong")
	}
}
