package opencbm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/leakcheck"
)

func TestMain(m *testing.M) { leakcheck.VerifyTestMain(m) }

func TestArgs(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "disk.d64")
	args, err := WriteArgs(abs, 9)
	if err != nil || len(args) != 2 || args[0] != abs || args[1] != "9" {
		t.Errorf("%v %v", args, err)
	}
	for _, d := range []int{0, 7, 12, -8} {
		if _, err := WriteArgs(abs, d); !errors.Is(err, ErrDrive) {
			t.Errorf("drive %d: %v", d, err)
		}
		if _, err := DetectArgs(d); !errors.Is(err, ErrDrive) {
			t.Errorf("detect %d: %v", d, err)
		}
	}
	if _, err := WriteArgs("disk.d64", 8); !errors.Is(err, ErrImage) {
		t.Errorf("relative: %v", err)
	}
	if _, err := WriteArgs("8", 8); !errors.Is(err, ErrImage) {
		t.Errorf("a bare 8 would be a drive: %v", err)
	}
	d, _ := DetectArgs(8)
	if strings.Join(d, " ") != "detect 8 8" {
		t.Errorf("detect args %v", d)
	}
}

func TestCheckImage(t *testing.T) {
	dir := t.TempDir()
	mk := func(name string, n int) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := CheckImage(mk("a.d64", 174848)); err != nil {
		t.Error(err)
	}
	if err := CheckImage(mk("b.D64", 175531)); err != nil {
		t.Error(err)
	}
	for _, p := range []string{mk("c.d64", 100), mk("d.prg", 174848), mk("-e.d64", 174848), dir, "rel.d64"} {
		if err := CheckImage(p); err == nil {
			t.Errorf("%s accepted", p)
		}
	}
}

func TestParseDetect(t *testing.T) {
	out := " 8: 1541 (XP1541)\n 9: 1571 \njunk\n99: x\n 10:\n"
	ds := ParseDetect(out)
	if len(ds) != 2 || ds[0].Number != 8 || ds[0].Type != "1541 (XP1541)" || ds[1].Number != 9 || ds[1].Type != "1571" {
		t.Errorf("%+v", ds)
	}
	if got := ParseDetect("\x00\x01 garbage\n:::\n"); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestParseProgress(t *testing.T) {
	p, ok := ParseProgress(" 5: ....**..             14%    52/683")
	if !ok || p.Track != 5 || p.Percent != 14 || p.Done != 52 || p.Total != 683 {
		t.Errorf("%+v %v", p, ok)
	}
	for _, bad := range []string{"", "%", "ab% 1/2", " 5: x 14%  900/683", " 5: x 14%  52", " 5: x 140%  52/683", "5: x 14%  a/b"} {
		if _, ok := ParseProgress(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, ok := ParseProgress(strings.Repeat("9", 100000) + "%1/2"); ok {
		t.Error("huge line accepted")
	}
}

func TestOutcome(t *testing.T) {
	ok := ParseOutput([]string{" 1: ..  1%  1/683", "", "683 blocks copied."})
	if ok.Err() != nil || ok.Blocks != 683 {
		t.Errorf("%+v %v", ok, ok.Err())
	}
	f := ParseOutput([]string{"[Fatal] could not write block", "683 blocks copied."})
	if f.Err() == nil || !strings.Contains(f.Err().Error(), "could not write") {
		t.Errorf("%v", f.Err())
	}
	if ParseOutput([]string{"0 blocks copied."}).Err() == nil || ParseOutput(nil).Err() == nil {
		t.Error("a copy without blocks is not a success")
	}
	w := ParseOutput([]string{"[Warning] retry on track 18", "100 blocks copied."})
	if w.Err() != nil || len(w.Warnings) != 1 {
		t.Errorf("%+v", w)
	}
}

// fake writes a shell script that stands for a tool.
func fake(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake tools are shell scripts")
	}
	p := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func image(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "disk.d64")
	if err := os.WriteFile(p, make([]byte, 174848), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWriteWithFakeTool(t *testing.T) {
	img := image(t)
	log := filepath.Join(t.TempDir(), "args")
	tool := fake(t, `echo "$@" > `+log+`
printf '\r 1: .               0%%     1/683'
printf '\r 1: *              50%%   341/683'
printf '\r35: *             100%%   683/683'
printf '\n683 blocks copied.\n'
`)
	var got []Progress
	r, err := Write(context.Background(), Tools{D64Copy: tool}, img, 8, func(p Progress) { got = append(got, p) })
	if err != nil || r.Blocks != 683 {
		t.Fatalf("%+v %v", r, err)
	}
	if len(got) != 3 || got[2].Percent != 100 {
		t.Errorf("progress %+v", got)
	}
	if b, _ := os.ReadFile(log); strings.TrimSpace(string(b)) != img+" 8" {
		t.Errorf("args %q", b)
	}
}

func TestWriteFailureWithExitZero(t *testing.T) {
	tool := fake(t, `echo "[Fatal] cannot write to drive" >&2; exit 0`)
	_, err := Write(context.Background(), Tools{D64Copy: tool}, image(t), 8, nil)
	if !errors.Is(err, ErrFailed) || !strings.Contains(err.Error(), "cannot write") {
		t.Errorf("%v", err)
	}
	tool = fake(t, `echo "no usable adapter" >&2; exit 1`)
	_, err = Write(context.Background(), Tools{D64Copy: tool}, image(t), 8, nil)
	if !errors.Is(err, ErrFailed) || !strings.Contains(err.Error(), "no usable adapter") {
		t.Errorf("%v", err)
	}
	tool = fake(t, `exit 0`)
	if _, err := Write(context.Background(), Tools{D64Copy: tool}, image(t), 8, nil); !errors.Is(err, ErrFailed) {
		t.Errorf("silent success accepted: %v", err)
	}
}

func TestWriteHugeOutputIsBounded(t *testing.T) {
	tool := fake(t, `i=0; while [ $i -lt 3000 ]; do echo "[Warning] xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"; i=$((i+1)); done
echo "5 blocks copied."`)
	r, err := Write(context.Background(), Tools{D64Copy: tool}, image(t), 8, nil)
	if err != nil || r.Blocks != 5 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestWriteCancel(t *testing.T) {
	dir := t.TempDir()
	marker, ready := filepath.Join(dir, "int"), filepath.Join(dir, "ready")
	// The fake signals readiness only after it installed its trap; the test
	// cancels once it sees that, so the timing of a loaded machine is moot.
	tool := fake(t, `trap 'echo got > `+marker+`; exit 1' INT
echo ok > `+ready+`
while true; do sleep 0.05; done
`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if _, err := os.Stat(ready); err == nil {
				break
			}
		}
		cancel()
	}()
	start := time.Now()
	_, err := Write(ctx, Tools{D64Copy: tool}, image(t), 8, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
	if time.Since(start) > 4*time.Second {
		t.Error("cancel was slow")
	}
	if b, _ := os.ReadFile(marker); !strings.Contains(string(b), "got") {
		t.Error("the tool was not interrupted with SIGINT")
	}
}

func TestWriteRefusals(t *testing.T) {
	if _, err := Write(context.Background(), Tools{}, image(t), 8, nil); !errors.Is(err, ErrNoTool) {
		t.Error(err)
	}
	if _, err := Write(context.Background(), Tools{D64Copy: "x"}, image(t), 5, nil); !errors.Is(err, ErrDrive) {
		t.Error(err)
	}
	if _, err := Write(context.Background(), Tools{D64Copy: "x"}, "rel.d64", 8, nil); !errors.Is(err, ErrImage) {
		t.Error(err)
	}
	if _, err := Write(context.Background(), Tools{D64Copy: filepath.Join(t.TempDir(), "nope")}, image(t), 8, nil); err == nil {
		t.Error("missing tool accepted")
	}
}

func TestDetect(t *testing.T) {
	tool := fake(t, `echo " 8: 1541 (XP1541)"`)
	d, err := Detect(context.Background(), Tools{CbmCtrl: tool}, 8)
	if err != nil || d.Number != 8 || !strings.HasPrefix(d.Type, "1541") {
		t.Errorf("%+v %v", d, err)
	}
	tool = fake(t, `echo " 9: 1541"; exit 0`)
	if _, err := Detect(context.Background(), Tools{CbmCtrl: tool}, 8); !errors.Is(err, ErrNoDrive) {
		t.Errorf("wrong drive: %v", err)
	}
	tool = fake(t, `echo "cbm_driver_open() failed" >&2; exit 1`)
	_, err = Detect(context.Background(), Tools{CbmCtrl: tool}, 8)
	if !errors.Is(err, ErrNoDrive) || !strings.Contains(err.Error(), "driver_open") {
		t.Errorf("%v", err)
	}
	if _, err := Detect(context.Background(), Tools{}, 8); !errors.Is(err, ErrNoTool) {
		t.Error(err)
	}
}
