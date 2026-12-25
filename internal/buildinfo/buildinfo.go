// Package buildinfo tells builds of the same version apart: the commit and
// the commit time the binary was built from, with a mark for a modified tree.
// Release builds set them with -ldflags "-X pagezero/internal/buildinfo.commit=..."
// (and date, dirty), so every OS gets the same text. A plain "go build" inside
// a git checkout has the Go tool's vcs.* settings, which are the fallback.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// Info is what a binary knows about its own build.
type Info struct {
	Version  string `json:"version"`
	Commit   string `json:"commit,omitempty"`   // full hash; empty when unknown
	Date     string `json:"date,omitempty"`     // commit time, RFC 3339
	Modified bool   `json:"modified,omitempty"` // the tree had uncommitted changes
}

// Set at link time by the release tool. dirty is "true" for a tree with
// uncommitted changes to tracked files.
var commit, date, dirty string

// Get returns the build information for the given version string.
func Get(version string) Info {
	if commit != "" {
		return Info{Version: version, Commit: commit, Date: date, Modified: dirty == "true"}
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return Info{Version: version}
	}
	return fromSettings(version, bi.Settings)
}

func fromSettings(version string, settings []debug.BuildSetting) Info {
	in := Info{Version: version}
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			in.Commit = s.Value
		case "vcs.time":
			in.Date = s.Value
		case "vcs.modified":
			in.Modified = s.Value == "true"
		}
	}
	return in
}

// String is the one-line form: "1.9.0 (commit 1a2b3c4d5e6f, 2026-12-24T23:19:00Z, modified)".
func (in Info) String() string {
	if in.Commit == "" {
		return in.Version
	}
	c := in.Commit
	if len(c) > 12 {
		c = c[:12]
	}
	parts := []string{"commit " + c}
	if in.Date != "" {
		parts = append(parts, in.Date)
	}
	if in.Modified {
		parts = append(parts, "modified")
	}
	return in.Version + " (" + strings.Join(parts, ", ") + ")"
}
