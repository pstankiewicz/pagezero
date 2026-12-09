package vice

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pagezero/internal/vice/binmon"
)

func TestArgsTextMonitor(t *testing.T) {
	c := Config{ConfirmOnExit: true, TextMonitor: true}
	got := c.args(4711, 4712, Program{})
	want := []string{
		"-binarymonitor", "-binarymonitoraddress", "ip4://127.0.0.1:4711",
		"-remotemonitor", "-remotemonitoraddress", "ip4://127.0.0.1:4712",
		"-model", "c64", "+warp", "-raminitrandomchance", "0", "+autostart-warp",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	// Off by default: a plain run never opens the text monitor.
	if got := (Config{}).args(4711, 4712, Program{}); slices.Contains(got, "-remotemonitor") {
		t.Fatalf("text monitor without the option: %q", got)
	}
}

func TestLaunchTextMonitor(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	t.Setenv("PAGEZERO_FAKE_ARGS", argsFile)
	cfg := fakeConfig(t, "ok")
	cfg.TextMonitor = true
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	ap, err := binmon.CheckAddr(s.TextAddr())
	if err != nil {
		t.Fatalf("text address %q: %v", s.TextAddr(), err)
	}
	if s.TextAddr() == s.Addr() {
		t.Fatal("both monitors on one address")
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(strings.Split(string(args), "\n"), "ip4://"+ap.String()) {
		t.Fatalf("args %q lack the text monitor address", args)
	}
	// Without the option there is no text monitor address.
	_ = s.Stop()
	waitFor(t, func() bool { return Active() == nil })
	s2, err := launchFake(t, "ok", Program{})
	if err != nil {
		t.Fatal(err)
	}
	if s2.TextAddr() != "" {
		t.Fatalf("text address %q without the option", s2.TextAddr())
	}
}
