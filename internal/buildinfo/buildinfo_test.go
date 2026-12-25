package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestString(t *testing.T) {
	in := fromSettings("1.9.0", []debug.BuildSetting{
		{Key: "vcs.revision", Value: "0123456789abcdef0123"}, {Key: "vcs.time", Value: "2026-12-24T23:19:00Z"}, {Key: "vcs.modified", Value: "true"}, {Key: "other", Value: "x"},
	})
	want := "1.9.0 (commit 0123456789ab, 2026-12-24T23:19:00Z, modified)"
	if got := in.String(); got != want || !in.Modified {
		t.Errorf("%q, want %q", got, want)
	}
	if got := fromSettings("dev", nil).String(); got != "dev" {
		t.Errorf("no vcs: %q", got)
	}
	if got := fromSettings("1", []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}}).String(); got != "1 (commit abc)" {
		t.Errorf("short: %q", got)
	}
	if Get("x").Version != "x" {
		t.Error("Get")
	}
}
