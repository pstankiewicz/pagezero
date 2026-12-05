package debuginfo

import "testing"

// KickAssembler prints canonical paths: a project reached through a symbolic
// link (macOS /var -> /private/var) is named by its real folder.
func TestResolverRealRoot(t *testing.T) {
	r := Resolver{Root: "/var/p", RealRoot: "/private/var/p", Dir: "/var/p/src"}
	for raw, want := range map[string]string{
		"/private/var/p/src/main.asm": "src/main.asm",
		"/var/p/src/main.asm":         "src/main.asm",
		"inc/lib.asm":                 "src/inc/lib.asm",
	} {
		if got, ok := r.Resolve(raw); !ok || got != want {
			t.Errorf("%q: %q %v, want %q", raw, got, ok, want)
		}
	}
	if got, ok := r.Resolve("/private/var/other/x.asm"); ok {
		t.Errorf("outside the project: %q", got)
	}
	if got, ok := r.Resolve("/private/var/p/../other/x.asm"); ok {
		t.Errorf("escape: %q", got)
	}
}
