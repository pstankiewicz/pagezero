package extools

import (
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/testenv"
)

func TestUserFoldersAreIsolated(t *testing.T) { testenv.RequireIsolated(t) }

func TestRegistryConsistent(t *testing.T) {
	seen := map[string]bool{}
	keys := map[Setting]string{}
	for _, tl := range All() {
		if tl.ID == "" || seen[tl.ID] {
			t.Errorf("empty or duplicate ID %q", tl.ID)
		}
		seen[tl.ID] = true
		for _, c := range tl.ID {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
				t.Errorf("%s: the ID is part of i18n keys: only a-z, 0-9 and _", tl.ID)
			}
		}
		if tl.Name == "" || tl.Licence == "" {
			t.Errorf("%s: no name or licence", tl.ID)
		}
		if tl.Setting == "" && tl.Program == "" {
			t.Errorf("%s: neither a settings key nor a PATH name", tl.ID)
		}
		if tl.Setting != "" {
			if other, dup := keys[tl.Setting]; dup && tl.Probe.Kind != ProbeROM {
				t.Errorf("%s: settings key %s also used by %s", tl.ID, tl.Setting, other)
			}
			if tl.Probe.Kind != ProbeROM {
				keys[tl.Setting] = tl.ID
			}
			// Every key must be one the settings writer accepts.
			if err := settings.SetPath(t.TempDir()+"/s.toml", string(tl.Setting), "/x"); err != nil {
				t.Errorf("%s: %v", tl.ID, err)
			}
		}
		switch tl.Probe.Kind {
		case ProbeExec:
			if tl.Probe.Parse == nil || tl.Program == "" {
				t.Errorf("%s: an exec probe needs a parser and a program name", tl.ID)
			}
		case ProbeFolder:
			if tl.Probe.Marker == "" {
				t.Errorf("%s: a folder probe needs a marker", tl.ID)
			}
		}
		if tl.Homepage != "" && CheckURL(tl.Homepage) != nil {
			t.Errorf("%s: homepage %q is not https", tl.ID, tl.Homepage)
		}
		if tl.Access == LocateOnly && (len(tl.Recipes) > 0 || len(tl.RecipesFor("darwin")) > 0) {
			t.Errorf("%s: locate-only entries have no recipes", tl.ID)
		}
		if tl.Access == Free && tl.Homepage == "" {
			t.Errorf("%s: free tools need a homepage", tl.ID)
		}
		for _, n := range tl.Needs {
			if _, ok := ByID(n); !ok {
				t.Errorf("%s: needs unknown %q", tl.ID, n)
			}
		}
		for _, r := range tl.Recipes {
			checkRecipe(t, tl, r)
		}
	}
	for _, id := range []string{"vice_c64", "vice_vic20", "vice_plus4", "vice_c128", "x16emu", "xmega65", "mega65_rom", "acme", "tass64", "kickass", "ca65", "dasm",
		"cc65", "cl65", "oscar64", "llvm_mos", "prog8c", "mospeed", "java", "exomizer", "clangd", "git", "sidreloc", "goattracker",
		"sidwizard", "cheesecutter", "hvsc", "vice_roms", "comal80", "logo", "durexforth", "oxford_pascal", "pascal64", "simons"} {
		if !seen[id] {
			t.Errorf("missing tool %s", id)
		}
	}
}

func checkRecipe(t *testing.T, tl Tool, r Recipe) {
	t.Helper()
	switch r.OS {
	case "darwin", "windows", "linux":
	default:
		t.Errorf("%s: recipe OS %q", tl.ID, r.OS)
	}
	if r.Verified == "" {
		t.Errorf("%s: recipe %s has no note on how it was verified", tl.ID, r.Method)
	}
	if r.Method == Download {
		if CheckURL(r.URL) != nil || len(r.SHA256) != 64 || strings.ToLower(r.SHA256) != r.SHA256 || r.Size <= 0 || r.Size > MaxDownload || r.Version == "" || r.Dir == "" || r.Binary == "" {
			t.Errorf("%s: incomplete download recipe %+v", tl.ID, r)
		}
		if _, err := safeName(r.Binary); err != nil {
			t.Errorf("%s: binary %q", tl.ID, r.Binary)
		}
		return
	}
	if len(r.Packages) == 0 || r.URL != "" || r.SHA256 != "" {
		t.Errorf("%s: package recipe %+v", tl.ID, r)
	}
	okOS := map[Method]string{Brew: "darwin", Winget: "windows", Scoop: "windows", Apt: "linux", Dnf: "linux"}
	if okOS[r.Method] != r.OS {
		t.Errorf("%s: %s recipe for %s", tl.ID, r.Method, r.OS)
	}
	for _, p := range r.Packages {
		if p == "" || strings.HasPrefix(p, "-") || strings.ContainsAny(p, " ;&|$`'\"") {
			t.Errorf("%s: package name %q", tl.ID, p)
		}
	}
}

func TestRecipeSelection(t *testing.T) {
	vice, _ := ByID("vice_c64")
	methods := func(goos string) []Method {
		var out []Method
		for _, r := range vice.RecipesFor(goos) {
			out = append(out, r.Method)
		}
		return out
	}
	if got := methods("darwin"); len(got) != 1 || got[0] != Brew {
		t.Errorf("darwin: %v", got)
	}
	if got := methods("windows"); len(got) != 2 || got[0] != Winget || got[1] != Download {
		t.Errorf("windows: %v", got)
	}
	if got := methods("linux"); len(got) != 1 || got[0] != Apt {
		t.Errorf("linux: %v", got)
	}
	// The runnable ones come first, a package manager before a download.
	dasm, _ := ByID("dasm")
	if got := dasm.RecipesFor("darwin"); got[0].Method != Brew || got[1].Method != Download {
		t.Errorf("dasm darwin: %v", got)
	}
	if got := dasm.RecipesFor("linux"); got[0].Method != Download || got[1].Method != Apt {
		t.Errorf("dasm linux: %v", got)
	}
	c, _ := ByID("comal80")
	if len(c.RecipesFor("windows")) != 0 {
		t.Error("commercial tool with a recipe")
	}
	if tl, ok := BySetting("vice.c64"); !ok || tl.ID != "vice_c64" {
		t.Errorf("BySetting(vice.c64) = %s", tl.ID)
	}
}

func TestCommands(t *testing.T) {
	java, _ := ByID("java")
	got := map[Method]string{}
	for _, goos := range []string{"darwin", "windows", "linux"} {
		for _, r := range java.RecipesFor(goos) {
			var parts []string
			for _, c := range r.Commands() {
				parts = append(parts, Display(c))
			}
			got[r.Method] = strings.Join(parts, " && ")
		}
	}
	want := map[Method]string{
		Brew:   "brew install openjdk",
		Winget: "winget install --id EclipseAdoptium.Temurin.21.JRE --exact --source winget --disable-interactivity --accept-source-agreements",
		Scoop:  "scoop bucket add java && scoop install java/temurin21-jre",
		Apt:    "sudo apt install default-jre-headless",
		Dnf:    "sudo dnf install java-25-openjdk-headless",
	}
	for m, w := range want {
		if got[m] != w {
			t.Errorf("%s: %q, want %q", m, got[m], w)
		}
	}
	for _, m := range []Method{Scoop, Apt, Dnf} {
		if m.Runs() {
			t.Errorf("%s must be shown, not run", m)
		}
	}
	if Display([]string{"a", `C:\Program Files\x`, ""}) != `a "C:\Program Files\x" ""` {
		t.Error(Display([]string{"a", `C:\Program Files\x`, ""}))
	}
}

// The MEGA65 ROM is copyrighted: locate only, no recipe. Without it,
// PageZero runs the Open-ROMs built into Xemu.
func TestMEGA65ROMLocateOnly(t *testing.T) {
	tl, ok := ByID("mega65_rom")
	if !ok || tl.Access != LocateOnly || tl.Setting != "images.mega65_rom" || tl.WhereKey == "" {
		t.Fatalf("tool %+v", tl)
	}
	for _, goos := range []string{"darwin", "windows", "linux"} {
		if rs := tl.RecipesFor(goos); len(rs) != 0 {
			t.Errorf("%s: recipes %+v", goos, rs)
		}
	}
}

func TestOpenCBMVersions(t *testing.T) {
	if got := ParseD64Copy("d64copy 0.4.99.104\n"); got != "0.4.99.104" {
		t.Errorf("d64copy: %q", got)
	}
	if got := ParseCbmCtrl("cbmctrl version 0.4.99.104, built on Jun 19 2025\n"); got != "0.4.99.104," && got != "0.4.99.104" {
		t.Errorf("cbmctrl: %q", got)
	}
	if ParseD64Copy("command not found") != "" || ParseCbmCtrl("") != "" {
		t.Error("garbage parsed")
	}
	for _, id := range []string{"d64copy", "cbmctrl"} {
		tl, ok := ByID(id)
		if !ok || tl.Setting == "" || len(tl.RecipesFor("darwin")) == 0 {
			t.Errorf("%s: %+v", id, tl)
		}
	}
}
