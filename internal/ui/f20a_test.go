package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"pagezero/internal/extools"
	"pagezero/internal/ide"

	"gioui.org/unit"
)

// A list title that does not fit ends in an ellipsis and fits the width.
func TestEllipsizeWFitsAndMarksTheCut(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "\tnop\n"}, "main.asm")
	gtx := h.gtxNow()
	sp := unit.Sp(13)
	long := "Raster interrupts: stable timing and more"
	if got := h.s.ellipsizeW(gtx, "Short", sp, 400); got != "Short" {
		t.Errorf("fitting text changed: %q", got)
	}
	w := h.s.textW(gtx, long, sp) / 2
	got := h.s.ellipsizeW(gtx, long, sp, w)
	if !strings.HasSuffix(got, "…") || !strings.HasPrefix(long, strings.TrimSuffix(got, "…")) {
		t.Fatalf("cut text %q", got)
	}
	if h.s.textW(gtx, got, sp) > w {
		t.Errorf("cut text is %d px, room %d", h.s.textW(gtx, got, sp), w)
	}
	if got := h.s.ellipsizeW(gtx, long, sp, 1); got != "…" {
		t.Errorf("no room: %q", got)
	}
}

// In a low window the panel takes 60% of the height, in a tall one it stays
// at 360 dp and at most half.
func TestEncPanelHeightLowWindow(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "\tnop\n"}, "main.asm")
	g := h.gtxNow()
	g.Constraints.Max.Y = g.Dp(500)
	if got, want := encPanelHeight(g), g.Dp(500)*6/10; got != want {
		t.Errorf("low window: %d, want %d", got, want)
	}
	g.Constraints.Max.Y = g.Dp(900)
	if got, want := encPanelHeight(g), g.Dp(encPanelDp); got != want {
		t.Errorf("tall window: %d, want %d", got, want)
	}
}

// The Tools title keeps its text; the scan note is drawn on its own, only
// after a wait.
func TestToolsTitleHasNoScanSuffix(t *testing.T) {
	h := startHarness(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}})
	s := h.s
	s.xtInit()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	s.xt.check = func(ctx context.Context, tl extools.Tool, _ extools.Env) extools.State {
		select {
		case <-ctx.Done():
		case <-release:
		}
		return extools.State{Tool: tl}
	}
	s.openTools("")
	h.frame()
	var texts []string
	textSpy = func(x string) { texts = append(texts, x) }
	defer func() { textSpy = nil }()
	has := func(want string) bool {
		for _, x := range texts {
			if x == want {
				return true
			}
		}
		return false
	}
	note := s.tr.T("xt_checking")
	s.xt.pending, s.xt.scanSince = 1, time.Now()
	h.frame()
	if has(note) {
		t.Error("the scan note shows at once")
	}
	if !has(s.tr.T("xt_title")) {
		t.Fatalf("no plain title in %q", texts)
	}
	texts = nil
	s.xt.scanSince = time.Now().Add(-time.Second)
	h.frame()
	if !has(note) || !has(s.tr.T("xt_title")) {
		t.Errorf("after the wait: %q", texts)
	}
}
