package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/prginfo"
)

func listingRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.sbas\"]\n",
		"src/main.sbas": sbasSrc,
	}})
	r.init()
	return r
}

func readRoot(t *testing.T, r *rig, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestListingParts(t *testing.T) {
	r := listingRig(t)
	full := r.ok("listing", nil)
	if full["lines"] == nil || full["source_lines"] == nil || full["variables"] == nil || full["total_lines"] == nil {
		t.Fatalf("default result lacks a part: %v", full)
	}
	only := r.ok("listing", map[string]any{"parts": []string{"variables"}})
	if only["lines"] != nil || only["source_lines"] != nil || only["variables"] == nil {
		t.Errorf("parts variables: %v", only)
	}
	_, isErr, text := r.tool("listing", map[string]any{"parts": []string{"variables"}})
	if isErr || strings.HasPrefix(text, "10 ") {
		t.Errorf("text of variables only starts with the listing: %q", text)
	}
	rng := r.ok("listing", map[string]any{"parts": []string{"lines", "source_lines"}, "from_line": 20, "to_line": 30})
	lines := rng["lines"].([]any)
	if len(lines) != 2 || lines[0].(map[string]any)["number"].(float64) != 20 {
		t.Errorf("range lines %v", lines)
	}
	for _, sl := range rng["source_lines"].([]any) {
		if b := sl.(map[string]any)["basic_line"].(float64); b < 20 || b > 30 {
			t.Errorf("source line outside the range: %v", sl)
		}
	}
	if rng["total_lines"].(float64) != float64(len(full["lines"].([]any))) {
		t.Errorf("total_lines %v", rng["total_lines"])
	}
	for _, bad := range []map[string]any{
		{"parts": []string{"text"}}, {"from_line": 30, "to_line": 20}, {"to_line": 70000},
	} {
		if _, isErr, _ := r.tool("listing", bad); !isErr {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestListingToFile(t *testing.T) {
	r := listingRig(t)
	got := r.ok("listing", map[string]any{"path": "build/list.json"})
	if got["path"] != "build/list.json" || got["lines"].(float64) < 4 || got["variables"].(float64) != 2 || got["bytes"].(float64) < 100 {
		t.Fatalf("summary %v", got)
	}
	if body := readRoot(t, r, "build/list.json"); !strings.Contains(body, `"player_x"`) {
		t.Errorf("file %q", body)
	}
	if _, isErr, text := r.tool("listing", map[string]any{"path": "build/list.json"}); !isErr || !strings.Contains(text, "overwrite") {
		t.Errorf("existing file: %v %q", isErr, text)
	}
	r.ok("listing", map[string]any{"path": "build/list.json", "overwrite": true, "parts": []string{"lines"}})
	for _, p := range []string{"../x.json", "/etc/x.json", "a/../../x.json", ".git/x.json", "run.sh", "pagezero.toml"} {
		if _, isErr, _ := r.tool("listing", map[string]any{"path": p, "overwrite": true}); !isErr {
			t.Errorf("path %q accepted", p)
		}
	}
}

func TestExportListing(t *testing.T) {
	r := listingRig(t)
	got := r.ok("export_listing", nil)
	if got["path"] != "build/main.bas" && !strings.HasSuffix(got["path"].(string), ".bas") {
		t.Fatalf("path %v", got["path"])
	}
	body := readRoot(t, r, got["path"].(string))
	// the same text the IDE writes for the built PRG
	prg, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(got["output"].(string))))
	if err != nil {
		t.Fatal(err)
	}
	info, err := prginfo.Analyze(prg)
	if err != nil || body != prginfo.ExportText(info.Listings[0], prginfo.ExportOptions{}) {
		t.Errorf("export differs from the IDE text:\n%s", body)
	}
	if !strings.Contains(body, `print"{clr}score"`) || got["lines"].(float64) < 4 || got["variables"].(float64) != 0 {
		t.Errorf("body %q, result %v", body, got)
	}
	if _, isErr, text := r.tool("export_listing", nil); !isErr || !strings.Contains(text, "overwrite") {
		t.Errorf("second export: %v %q", isErr, text)
	}

	up := r.ok("export_listing", map[string]any{"case": "upper", "variables": true, "path": "out/print.txt"})
	body = readRoot(t, r, "out/print.txt")
	if !strings.Contains(body, `PRINT"{clr}SCORE"`) || !strings.Contains(body, "Variables:\nPLAYER_X = PL\nSCORE = SC\n") || up["variables"].(float64) != 2 {
		t.Errorf("upper export %q", body)
	}
	for _, c := range []map[string]any{
		{"case": "lower"}, {"dialect": "nope", "overwrite": true}, {"path": "../x.bas"}, {"path": "evil.sh"}, {"path": ".git/x.bas"},
	} {
		if _, isErr, _ := r.tool("export_listing", c); !isErr {
			t.Errorf("%v accepted", c)
		}
	}
}

func TestExportListingNeedsStructuredForVariables(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.bas\"]\n",
		"src/main.bas":  "10 print 1\n",
	}})
	r.init()
	r.ok("export_listing", map[string]any{"path": "plain.bas"})
	if _, isErr, text := r.tool("export_listing", map[string]any{"variables": true, "path": "v.bas"}); !isErr || !strings.Contains(text, "structured") {
		t.Errorf("%v %q", isErr, text)
	}
}

// listing writes JSON only, never a source (R3), and export_listing counts a
// last line without a newline (R8).
func TestListingPathMustBeJSON(t *testing.T) {
	r := listingRig(t)
	for _, p := range []string{"src/main.sbas", "build/list.txt", "build/list"} {
		if _, isErr, text := r.tool("listing", map[string]any{"path": p, "overwrite": true}); !isErr || !strings.Contains(text, ".json") {
			t.Errorf("path %q: %v %q", p, isErr, text)
		}
	}
	r.ok("listing", map[string]any{"path": "build/ok.JSON"})
}

func TestTextLines(t *testing.T) {
	for in, want := range map[string]int{"": 0, "a": 1, "a\n": 1, "a\nb": 2, "a\nb\n": 2} {
		if got := textLines([]byte(in)); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}
