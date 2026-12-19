package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/assetdiff"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/gitrepo"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// Synthetic sprite files; nothing here is a real asset.
func assetSPD(t *testing.T, mark ...int) []byte {
	t.Helper()
	s := gfx.NewSpriteSet(4)
	for _, i := range mark {
		b := make([]byte, 63)
		b[0] = 0xF0
		if err := s.Sprite(i).SetBytes(b); err != nil {
			t.Fatal(err)
		}
	}
	b, err := gfxfile.WriteSPD(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// assetRepo makes a project with a committed sprite file, changed in the work
// tree in sprites 1 and 3.
func assetRepo(t *testing.T) (root string, prog string) {
	prog = gitEnvUI(t)
	root = gitProject(t)
	p := filepath.Join(root, "hero.spd")
	if err := os.WriteFile(p, assetSPD(t, 0), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "sprites")
	if err := os.WriteFile(p, assetSPD(t, 0, 1, 3), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, prog
}

func openAssetDiff(t *testing.T, h *harness, cfg *ide.UserConfig, root, name string) *assetView {
	t.Helper()
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	found := false
	for i, r := range gp.rows {
		if !r.header && r.e.Path == name {
			gp.sel, found = i, true
		}
	}
	if !found {
		t.Fatalf("%s is not in the changes: %+v", name, gp.rows)
	}
	s.gitOpenDiff(gp.rows[gp.sel])
	h.gitReady(func() bool { return s.cur != nil && s.cur.avd != nil }, "the diff tab")
	return s.cur.avd
}

func TestAssetDiffChangesTabShowsVisualDiff(t *testing.T) {
	root, _ := assetRepo(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	av := openAssetDiff(t, h, cfg, root, "hero.spd")
	h.gitReady(func() bool { return av.res != nil }, "the comparison")
	if !av.visual || av.res.Counts.Sprites != 2 || len(av.res.Items) != 2 {
		t.Fatalf("visual=%v counts=%+v", av.visual, av.res.Counts)
	}
	if got := s.assetSummary(av.res); got != "2 sprites changed" {
		t.Fatalf("summary %q", got)
	}
	// The text diff is under it, and the toggle command reaches it.
	if !strings.Contains(string(s.cur.doc.Buf.Bytes()), "Binary") && !strings.Contains(string(s.cur.doc.Buf.Bytes()), "hero.spd") {
		t.Fatalf("text diff: %q", s.cur.doc.Buf.Bytes())
	}
	if !s.cmdEnabled(ide.CmdGitToggleVisualDiff) || !s.cmdEnabled(ide.CmdGitNextAssetChange) {
		t.Fatal("the commands are enabled on a visual diff")
	}
	h.frame()
	s.disp.Do(ide.CmdGitToggleVisualDiff)
	if av.visual {
		t.Fatal("toggled to text")
	}
	if s.cmdEnabled(ide.CmdGitNextAssetChange) {
		t.Fatal("stepping needs the visual view")
	}
	h.frame()
	s.disp.Do(ide.CmdGitToggleVisualDiff)
	if !av.visual {
		t.Fatal("toggled back")
	}
	// Closing the tab lets the pictures go.
	od := s.cur
	s.closeGit(od)
	if od.avd != nil {
		t.Fatal("the view is dropped with the tab")
	}
}

func TestAssetDiffSteppingByCommandAndArrows(t *testing.T) {
	root, _ := assetRepo(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	av := openAssetDiff(t, h, cfg, root, "hero.spd")
	h.gitReady(func() bool { return av.res != nil }, "the comparison")
	h.frame()
	h.frame()
	if av.sel != 0 {
		t.Fatalf("first change selected, sel=%d", av.sel)
	}
	s.disp.Do(ide.CmdGitNextAssetChange)
	if av.sel != 1 || !strings.Contains(s.status, "Sprite 3") || !strings.Contains(s.status, "2 of 2") {
		t.Fatalf("sel %d status %q", av.sel, s.status)
	}
	s.disp.Do(ide.CmdGitNextAssetChange)
	if av.sel != 0 {
		t.Fatalf("wraps round, sel=%d", av.sel)
	}
	s.disp.Do(ide.CmdGitPrevAssetChange)
	if av.sel != 1 {
		t.Fatalf("previous wraps, sel=%d", av.sel)
	}
	// The arrow keys step too, when the view has the keyboard.
	h.frame()
	h.press(key.NameLeftArrow, 0)
	if av.sel != 0 {
		t.Fatalf("left arrow, sel=%d", av.sel)
	}
	h.press(key.NameRightArrow, 0)
	if av.sel != 1 {
		t.Fatalf("right arrow, sel=%d", av.sel)
	}
}

func TestAssetDiffCommandsSayWhyWhenDisabled(t *testing.T) {
	h := newHarness(t, "", nil)
	for _, c := range []ide.Command{ide.CmdGitToggleVisualDiff, ide.CmdGitNextAssetChange, ide.CmdGitPrevAssetChange} {
		on, why := h.s.cmdState(c)
		if on || why == "" {
			t.Errorf("%s: on=%v why=%q", c, on, why)
		}
		if r := h.s.specificReason(c); !strings.Contains(r, "graphics or music") {
			t.Errorf("%s: reason %q", c, r)
		}
		if h.s.cmdTitle(c) == "" {
			t.Errorf("%s has no title", c)
		}
	}
}

func TestAssetDiffLayoutsNarrowAndWide(t *testing.T) {
	root, _ := assetRepo(t)
	h, cfg := gitWindow(t, root)
	av := openAssetDiff(t, h, cfg, root, "hero.spd")
	h.gitReady(func() bool { return av.res != nil }, "the comparison")
	for _, w := range []int{500, 600, 1100, 2400} {
		h.size = image.Pt(w, 700)
		for pane := 0; pane < 3; pane++ {
			av.pane = pane
			h.frame()
			h.frame()
		}
	}
	if !av.opsOK {
		t.Fatal("the pictures were made for the frame")
	}
}

func TestAssetDiffNoBlobReadOnTheUIThread(t *testing.T) {
	root, _ := assetRepo(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	release := make(chan struct{})
	var calls atomic.Int32
	gitrepo.BlobHook = func(rev, path string) {
		calls.Add(1)
		<-release // the read waits here until the test lets it go
	}
	defer func() { gitrepo.BlobHook = nil }()
	for i, r := range s.gp.rows {
		if !r.header && r.e.Path == "hero.spd" {
			s.gp.sel = i
		}
	}
	s.gitOpenDiff(s.gp.rows[s.gp.sel])
	h.gitReady(func() bool { return s.cur != nil && s.cur.avd != nil }, "the tab with the text diff")
	av := s.cur.avd
	// The blob read is blocked, and the window still draws frames.
	h.waitFor("the read to start", func() bool { return calls.Load() > 0 })
	if !av.loading || av.res != nil || av.visual {
		t.Fatal("loading: the text shows, nothing visual yet")
	}
	for i := 0; i < 3; i++ {
		h.frame()
	}
	close(release)
	h.gitReady(func() bool { return av.res != nil }, "the comparison")
}

func TestAssetDiffFallsBackWithAReason(t *testing.T) {
	root, _ := assetRepo(t)
	if err := os.WriteFile(filepath.Join(root, "hero.spd"), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, cfg := gitWindow(t, root)
	s := h.s
	av := openAssetDiff(t, h, cfg, root, "hero.spd")
	h.gitReady(func() bool { return !av.loading }, "the failure")
	if av.visual || av.res != nil || !strings.Contains(av.why, "new version") || !strings.Contains(av.why, "text diff") {
		t.Fatalf("why %q", av.why)
	}
	if s.status != av.why {
		t.Fatalf("status %q", s.status)
	}
	s.disp.Do(ide.CmdGitToggleVisualDiff)
	if av.visual || s.status != av.why {
		t.Fatalf("toggle keeps the text and says why: %q", s.status)
	}
}

func TestAssetDiffNotAnAssetStaysText(t *testing.T) {
	root := gitProject(t)
	if err := os.WriteFile(filepath.Join(root, "main.asm"), []byte("nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	s := h.s
	for i, r := range s.gp.rows {
		if !r.header && r.e.Path == "main.asm" {
			s.gp.sel = i
		}
	}
	s.gitOpenDiff(s.gp.rows[s.gp.sel])
	h.gitReady(func() bool { return s.cur != nil && s.cur.gitDiff != nil }, "the diff")
	if s.cur.avd != nil {
		t.Fatal("a source file has no visual diff")
	}
}

func TestAssetDiffOfACommitAndCompareWithHEAD(t *testing.T) {
	root, prog := assetRepo(t)
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "more sprites")
	hash := strings.TrimSpace(cli(t, prog, root, "rev-parse", "HEAD"))
	// A further change for Compare with HEAD.
	if err := os.WriteFile(filepath.Join(root, "hero.spd"), assetSPD(t, 0, 1, 2, 3), 0o644); err != nil {
		t.Fatal(err)
	}
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	od := s.gitOpenText("commit", "x")
	s.attachAssetDiff(od, assetSrc{path: "hero.spd", old: assetRef{rev: hash + "^"}, cur: assetRef{rev: hash}})
	h.gitReady(func() bool { return od.avd.res != nil }, "the commit comparison")
	if od.avd.res.Counts.Sprites != 2 {
		t.Fatalf("commit: %+v", od.avd.res.Counts)
	}
	// Compare with HEAD from an open sprite file.
	if !s.openPath(filepath.Join(root, "hero.spd")) {
		t.Fatal("open")
	}
	s.disp.Do(ide.CmdGitCompare)
	h.gitReady(func() bool { c := s.curAssetView(); return c != nil && c.res != nil }, "the HEAD comparison")
	c := s.curAssetView()
	if c.res.Counts.Sprites != 1 || c.res.Items[0].A != 2 {
		t.Fatalf("HEAD: %+v %+v", c.res.Counts, c.res.Items)
	}
}

func TestAssetSummaryTextsAndPlurals(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		res := func(c assetdiff.Counts) *assetdiff.Result { return &assetdiff.Result{Counts: c} }
		got := map[int]string{}
		for _, n := range []int{1, 2, 5, 12, 22, 25} {
			got[n] = s.assetSummary(res(assetdiff.Counts{Chars: n}))
		}
		full := s.assetSummary(res(assetdiff.Counts{Chars: 12, Sprites: 3, MapCells: 41}))
		if lang == "en" {
			if got[1] != "1 character changed" || got[2] != "2 characters changed" || got[5] != "5 characters changed" {
				t.Errorf("en: %v", got)
			}
			if full != "12 characters changed, 3 sprites changed, map: 41 cells" {
				t.Errorf("en full: %q", full)
			}
			continue
		}
		want := map[int]string{1: "zmieniono 1 znak", 2: "zmieniono 2 znaki", 5: "zmieniono 5 znaków", 12: "zmieniono 12 znaków", 22: "zmieniono 22 znaki", 25: "zmieniono 25 znaków"}
		for n, w := range want {
			if got[n] != w {
				t.Errorf("pl %d: %q, want %q", n, got[n], w)
			}
		}
		if full != "zmieniono 12 znaków, zmieniono 3 sprite'y, mapa: 41 komórek" {
			t.Errorf("pl full: %q", full)
		}
		for _, r := range []*assetdiff.Result{{Added: true}, {Removed: true}, {Same: true}, {Counts: assetdiff.Counts{Colours: true}}, {Counts: assetdiff.Counts{Cells: 4, ColourCells: 1}}} {
			if s.assetSummary(r) == "" {
				t.Errorf("%s: empty summary of %+v", lang, r)
			}
		}
	}
}

func TestAssetDiffSIDDrawsInBothLocales(t *testing.T) {
	root := gitProject(t)
	prog := gitEnvUI(t)
	sidFile := func(title string) []byte {
		h := make([]byte, 0x7C)
		copy(h, "PSID")
		h[5], h[7], h[10], h[11], h[15], h[17] = 2, 0x7C, 0x10, 0x00, 1, 1
		copy(h[0x16:], title)
		return append(h, 0x00, 0x10, 0x60, 0x60)
	}
	p := filepath.Join(root, "t.sid")
	_ = os.WriteFile(p, sidFile("One"), 0o644)
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "sid")
	_ = os.WriteFile(p, sidFile("Two"), 0o644)
	h, cfg := gitWindow(t, root)
	av := openAssetDiff(t, h, cfg, root, "t.sid")
	h.gitReady(func() bool { return av.res != nil }, "the SID comparison")
	if av.res.SID == nil || !av.res.SID.Fields[0].Changed {
		t.Fatalf("%+v", av.res.SID)
	}
	if got := h.s.assetSummary(av.res); !strings.Contains(got, "header") {
		t.Fatalf("summary %q", got)
	}
	for _, w := range []int{500, 1100} {
		h.size = image.Pt(w, 600)
		h.frame()
		h.frame()
	}
	tr, _ := i18n.New("pl")
	h.s.tr = tr
	h.frame()
	if got := h.s.assetSummary(av.res); !strings.Contains(got, "nagłówek") {
		t.Fatalf("pl summary %q", got)
	}
}

func TestAssetDiffResultsStayBounded(t *testing.T) {
	// A result holds its two pictures and nothing else of the files.
	r, err := assetdiff.Compare(nil, &assetdiff.Asset{Kind: assetdiff.KindSprites, Model: gfx.NewSpriteSet(gfx.MaxSprites)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Bytes() > 4*assetdiff.MaxPixels*assetdiff.MaxPixels {
		t.Fatalf("%d bytes", r.Bytes())
	}
}

// The History tab: select the commit, the file, and use the panel's own
// "open in tab" action.
func openHistoryAsset(t *testing.T, h *harness, cfg *ide.UserConfig, root, file string) *assetView {
	t.Helper()
	s := h.s
	h.showGit(cfg, root)
	s.showGitTab(gitTabHistory)
	gp := &s.gp
	h.gitReady(func() bool { return len(gp.commits) > 0 }, "the commits")
	gp.csel = 0
	h.gitReady(func() bool { h.frame(); return gp.hd.d != nil && gp.hd.hash == gp.commits[0].Hash }, "the commit detail")
	idx := -1
	for i, f := range gp.hd.d.Files {
		if f.Path == file {
			idx = i + 1
		}
	}
	if idx < 0 {
		t.Fatalf("no %s in %+v", file, gp.hd.d.Files)
	}
	gp.hd.sel = idx
	s.gitOpenHistFile()
	h.gitReady(func() bool { return s.cur != nil && s.cur.avd != nil }, "the history tab")
	return s.cur.avd
}

func TestAssetDiffHistoryRowOpensVisualDiff(t *testing.T) {
	root, prog := assetRepo(t)
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "more sprites")
	h, cfg := gitWindow(t, root)
	av := openHistoryAsset(t, h, cfg, root, "hero.spd")
	h.gitReady(func() bool { return av.res != nil }, "the comparison")
	if !av.visual || av.res.Counts.Sprites != 2 || !strings.Contains(h.s.assetHow(av.src), "parent") {
		t.Fatalf("%+v %q", av.res.Counts, h.s.assetHow(av.src))
	}
}

func TestAssetDiffHistoryRenameComparesOldPath(t *testing.T) {
	root, prog := assetRepo(t)
	cli(t, prog, root, "add", "-A")
	cli(t, prog, root, "commit", "-qm", "more sprites")
	cli(t, prog, root, "mv", "hero.spd", "villain.spd")
	cli(t, prog, root, "commit", "-qm", "rename")
	h, cfg := gitWindow(t, root)
	av := openHistoryAsset(t, h, cfg, root, "villain.spd")
	h.gitReady(func() bool { return av.res != nil }, "the comparison")
	if av.src.oldPath != "hero.spd" || av.res.Added || !av.res.Same {
		t.Fatalf("old path %q added=%v same=%v", av.src.oldPath, av.res.Added, av.res.Same)
	}
}

func TestAssetDiffCompareWithHEADUsesHEADForPicturesAndText(t *testing.T) {
	root, prog := assetRepo(t)
	// Stage the change, then change the file again: the index differs from
	// both HEAD and the work tree.
	cli(t, prog, root, "add", "hero.spd")
	if err := os.WriteFile(filepath.Join(root, "hero.spd"), assetSPD(t, 0, 1, 2, 3), 0o644); err != nil {
		t.Fatal(err)
	}
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	if !s.openPath(filepath.Join(root, "hero.spd")) {
		t.Fatal("open")
	}
	s.disp.Do(ide.CmdGitCompare)
	h.gitReady(func() bool { c := s.curAssetView(); return c != nil && c.res != nil }, "the HEAD comparison")
	c := s.curAssetView()
	if c.res.Counts.Sprites != 3 || s.assetHow(c.src) != "Comparing HEAD with the work tree" {
		t.Fatalf("%+v %q", c.res.Counts, s.assetHow(c.src))
	}
	text := string(s.cur.doc.Buf.Bytes())
	if strings.Contains(text, "No changes") {
		t.Fatalf("the text compares HEAD with the work tree too: %q", text)
	}
}

func TestAssetDiffChangesRowStagedHowAndPolish(t *testing.T) {
	root, prog := assetRepo(t)
	cli(t, prog, root, "add", "hero.spd")
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	s := h.s
	for i, r := range s.gp.rows {
		if !r.header && r.group == ggStaged && r.e.Path == "hero.spd" {
			s.gp.sel = i
		}
	}
	s.gitOpenDiff(s.gp.rows[s.gp.sel])
	h.gitReady(func() bool { return s.cur != nil && s.cur.avd != nil && s.cur.avd.res != nil }, "the staged comparison")
	av := s.cur.avd
	if av.src.how != "staged" || av.res.Counts.Sprites != 2 {
		t.Fatalf("%+v", av.src)
	}
	tr, _ := i18n.New("pl")
	s.tr = tr
	if s.assetHow(av.src) == "" || !strings.Contains(s.assetHow(av.src), "HEAD") {
		t.Fatal(s.assetHow(av.src))
	}
	h.frame()
}
