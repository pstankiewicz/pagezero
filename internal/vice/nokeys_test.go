package vice

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

func TestArgsNoHostKeys(t *testing.T) {
	if got := (Config{}).args(1, 0, Program{}); slices.Contains(got, "-keymap") || slices.Contains(got, "-joydev1") {
		t.Fatalf("default has host key options: %q", got)
	}
	// without the file launch makes, nothing is passed
	if got := (Config{NoHostKeys: true}).args(1, 0, Program{}); slices.Contains(got, "-keymap") {
		t.Fatalf("no file: %q", got)
	}
	c := Config{NoHostKeys: true, noKeysFile: "/x/nokeys.vkm", ExtraArgs: []string{"-joydev1", "1"}}
	got := c.args(1, 0, Program{})
	for _, w := range [][2]string{{"-keymap", "2"}, {"-symkeymap", "/x/nokeys.vkm"}, {"-joydev1", "0"}, {"-joydev2", "0"}} {
		if i := slices.Index(got, w[0]); i < 0 || got[i+1] != w[1] {
			t.Fatalf("%s: %q", w[0], got)
		}
	}
	if !slices.Contains(got, "+keyset") {
		t.Fatalf("keyset: %q", got)
	}
	// the user's own options come last and win
	if i := slices.Index(got, "-joydev1"); got[len(got)-2] != "-joydev1" || i == len(got)-2 {
		t.Fatalf("extra args not after: %q", got)
	}
}

func TestWriteNoKeysMap(t *testing.T) {
	dir, file, err := writeNoKeysMap()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" && !strings.HasPrefix(l, "#") && l != "!CLEAR" {
			t.Errorf("keymap line %q maps something", l)
		}
	}
}

// A VICE started with NoHostKeys has the empty keymap and no keyboard
// joystick, takes keys fed through the monitor all the same, and the keymap
// folder is gone after Stop.
func TestRealVICENoHostKeys(t *testing.T) {
	cfg := realConfig(t)
	cfg.NoHostKeys = true
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s, err := Launch(ctx, cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	stopped := false
	defer func() {
		if !stopped {
			s.Stop()
		}
	}()
	c := s.Client()
	for name, want := range map[string]int{"KeymapIndex": 2, "JoyDevice1": 0, "JoyDevice2": 0, "KeySetEnable": 0} {
		if n, err := c.ResourceInt(ctx, name); err != nil || n != want {
			t.Errorf("%s = %d, %v; want %d", name, n, err, want)
		}
	}
	file, err := c.ResourceString(ctx, "KeymapUserSymFile")
	if err != nil || !strings.HasSuffix(file, "nokeys.vkm") {
		t.Fatalf("KeymapUserSymFile = %q, %v", file, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second) // boot to READY.
	if err := c.KeyboardFeed(ctx, "POKE828,77\r"); err != nil {
		t.Fatal(err)
	}
	r := binmon.MemoryRange{Space: binmon.MemMain, Start: 828, End: 828}
	var got byte
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		b, err := c.MemoryGet(ctx, r)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.Resume(ctx)
		if got = b[0]; got == 77 {
			break
		}
	}
	if got != 77 {
		t.Errorf("fed keys did not run: 828 = %d", got)
	}
	if err := s.Stop(); err != nil {
		t.Log(err)
	}
	stopped = true
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("keymap file left behind: %v", err)
	}
}
