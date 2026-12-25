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

func TestGetLinkerValues(t *testing.T) {
	oc, od, odi := commit, date, dirty
	defer func() { commit, date, dirty = oc, od, odi }()
	commit, date, dirty = "0123456789abcdef0123", "2026-12-25T16:30:23Z", "false"
	in := Get("1.10.0")
	if want := "1.10.0 (commit 0123456789ab, 2026-12-25T16:30:23Z)"; in.String() != want {
		t.Errorf("%q, want %q", in.String(), want)
	}
	dirty = "true"
	if in := Get("1.10.0"); !in.Modified || in.String() != "1.10.0 (commit 0123456789ab, 2026-12-25T16:30:23Z, modified)" {
		t.Errorf("dirty: %q", in.String())
	}
	commit = ""
	if in := Get("x"); in.Date == "2026-12-25T16:30:23Z" {
		t.Error("fallback used linker date")
	}
}
