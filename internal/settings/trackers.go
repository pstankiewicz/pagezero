package settings

import (
	"fmt"
	"sort"
	"strings"
)

// The external trackers PageZero can start for a song of a project. The IDs
// are what a project file names (`tracker = "goattracker"`); the programs are
// here, in the user's settings, and nowhere else.
const (
	TrackerGoatTracker  = "goattracker"
	TrackerSIDWizard    = "sidwizard"
	TrackerCheeseCutter = "cheesecutter"
)

// TrackerIDs lists the IDs in the order a menu shows them.
func TrackerIDs() []string {
	return []string{TrackerGoatTracker, TrackerSIDWizard, TrackerCheeseCutter}
}

// KnownTracker reports whether id is a tracker ID.
func KnownTracker(id string) bool {
	for _, k := range TrackerIDs() {
		if k == id {
			return true
		}
	}
	return false
}

// Limits of a Tracker.
const (
	MaxExportArgs   = 32
	MaxExportArgLen = 512
)

// Tracker is how one tracker is set up.
//
//	[trackers.goattracker]
//	program = "/opt/goattracker2/goattrk2"
//	exporter = "/opt/goattracker2/gt2reloc"
//	export_args = ["{song}", "{out}"]
//
// The program is the tracker itself; PageZero starts it with the song file
// when the user asks. The exporter is the tracker's own command-line tool
// that turns the song into a .sid or .bin; its arguments are the ones of
// export_args, in which {song} is the song file and {out} the output file.
// When export_args is empty the default of the tracker is used (see package
// music).
type Tracker struct {
	Program    string   `toml:"program"`
	Exporter   string   `toml:"exporter"`
	ExportArgs []string `toml:"export_args"`
}

func (s Settings) validateTrackers() error {
	ids := make([]string, 0, len(s.Trackers))
	for id := range s.Trackers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !KnownTracker(id) {
			return fmt.Errorf("settings: trackers.%s: unknown tracker (%s)", id, strings.Join(TrackerIDs(), ", "))
		}
		t := s.Trackers[id]
		if err := checkValue(t.Program); err != nil {
			return fmt.Errorf("settings: trackers.%s.program: %w", id, err)
		}
		if err := checkValue(t.Exporter); err != nil {
			return fmt.Errorf("settings: trackers.%s.exporter: %w", id, err)
		}
		if len(t.ExportArgs) > MaxExportArgs {
			return fmt.Errorf("settings: trackers.%s.export_args: more than %d arguments", id, MaxExportArgs)
		}
		for _, a := range t.ExportArgs {
			if len(a) > MaxExportArgLen || strings.ContainsAny(a, "\x00\r\n") {
				return fmt.Errorf("settings: trackers.%s.export_args: an argument is too long or has a control character", id)
			}
		}
	}
	return nil
}
