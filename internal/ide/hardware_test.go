package ide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/opencbm"
	"pagezero/internal/project"
	"pagezero/internal/teensyrom"
)

func (r *rig) startHW(k HWKind, folder string) {
	r.t.Helper()
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Hardware: k, HWFolder: folder}); err != nil {
		r.t.Fatal(err)
	}
}

func hwDone(r *rig, what string) HWStatus {
	r.t.Helper()
	st := r.wait(what, idle)
	if st.Kind != KindHardware {
		r.t.Fatalf("%s: status %+v", what, st)
	}
	return st.HW
}

func TestHardwareTeensySends(t *testing.T) {
	r, _ := ultRig(t)
	r.set.Hardware.TeensyROMPort = "/dev/ttyACM0"
	var got teensyrom.SendRequest
	var port string
	r.ctl.deps.Hardware.TeensySend = func(ctx context.Context, p string, req teensyrom.SendRequest, pr teensyrom.Progress) error {
		got, port = req, p
		pr(len(req.Data), len(req.Data))
		return nil
	}
	r.startHW(HWTeensyROM, "")
	h := hwDone(r, "sent")
	if h.Stage != HWDone || port != "/dev/ttyACM0" || got.Storage != teensyrom.StorageSD || got.Path != "/PageZero/main.prg" || len(got.Data) < 5 {
		t.Fatalf("%+v %q %+v", h, port, got)
	}
	r.set.Hardware.TeensyROMStorage = "usb"
	r.startHW(HWTeensyROM, "")
	hwDone(r, "usb")
	if got.Storage != teensyrom.StorageUSB {
		t.Errorf("storage %v", got.Storage)
	}
}

func TestHardwareTeensyRefusals(t *testing.T) {
	r, _ := ultRig(t)
	called := false
	r.ctl.deps.Hardware.TeensySend = func(context.Context, string, teensyrom.SendRequest, teensyrom.Progress) error {
		called = true
		return nil
	}
	r.startHW(HWTeensyROM, "")
	if h := hwDone(r, "no port"); h.Stage != HWNotSet || h.NotSet != HWSetPort {
		t.Errorf("%+v", h)
	}
	r.set.Hardware.TeensyROMPort = "/dev/ttyACM0"
	r.ctl.deps.Hardware.TeensySend = func(context.Context, string, teensyrom.SendRequest, teensyrom.Progress) error {
		return &teensyrom.DeviceError{Text: "Busy"}
	}
	r.startHW(HWTeensyROM, "")
	h := hwDone(r, "device error")
	var de *teensyrom.DeviceError
	if h.Stage != HWFailed || !errors.As(h.Err, &de) {
		t.Errorf("%+v", h)
	}
	if called {
		t.Error("sent without a port")
	}
}

func TestHardwareDiskWrongKind(t *testing.T) {
	r, _ := ultRig(t) // builds a .prg
	r.startHW(HWDisk1541, "")
	h := hwDone(r, "kind")
	if h.Stage != HWWrongKind || h.Detail != ".prg" {
		t.Errorf("%+v", h)
	}
	r.startHW(HWSDCard, "")
	if h := hwDone(r, "no folder"); h.Stage != HWNotSet || h.NotSet != HWSetFolder {
		t.Errorf("%+v", h)
	}
}

func TestHardwareSDCopyAndReplaceQuestion(t *testing.T) {
	r, _ := ultRig(t)
	card := t.TempDir()
	r.startHW(HWSDCard, card)
	h := hwDone(r, "copied")
	if h.Stage != HWDone || filepath.Dir(h.Path) != card || h.Replaced {
		t.Fatalf("%+v", h)
	}
	first, _ := os.ReadFile(h.Path)
	if len(first) == 0 {
		t.Fatal("empty copy")
	}
	// Again: the question, the card file is untouched.
	if err := os.WriteFile(h.Path, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.startHW(HWSDCard, card)
	q := hwDone(r, "question")
	if q.Stage != HWAskReplace || q.Path != h.Path || q.Source == "" {
		t.Fatalf("%+v", q)
	}
	if b, _ := os.ReadFile(h.Path); string(b) != "mine" {
		t.Fatal("replaced without asking")
	}
	// The answer yes.
	if err := r.ctl.CopyToCard(q.Source, q.Folder, true); err != nil {
		t.Fatal(err)
	}
	y := hwDone(r, "replaced")
	if y.Stage != HWDone || !y.Replaced {
		t.Errorf("%+v", y)
	}
	if b, _ := os.ReadFile(h.Path); string(b) != string(first) {
		t.Error("not replaced")
	}
}

func TestHardwareWriteDiskAndCancel(t *testing.T) {
	r, _ := ultRig(t)
	dir := t.TempDir()
	d64 := filepath.Join(dir, "d64copy")
	cbm := filepath.Join(dir, "cbmctrl")
	for _, p := range []string{d64, cbm} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.set.Tools.D64Copy, r.set.Tools.CbmCtrl = d64, cbm
	r.set.Hardware.Drive = 9
	img := filepath.Join(dir, "d.d64")
	if err := os.WriteFile(img, make([]byte, 174848), 0o644); err != nil {
		t.Fatal(err)
	}
	var detected, written int
	r.ctl.deps.Hardware.DiskDetect = func(_ context.Context, tl opencbm.Tools, drive int) (opencbm.Drive, error) {
		detected = drive
		return opencbm.Drive{Number: drive, Type: "1541"}, nil
	}
	r.ctl.deps.Hardware.DiskWrite = func(ctx context.Context, tl opencbm.Tools, image string, drive int, on func(opencbm.Progress)) (opencbm.Result, error) {
		written = drive
		on(opencbm.Progress{Done: 1, Total: 683})
		return opencbm.Result{Blocks: 683}, nil
	}
	if err := r.ctl.WriteDisk(img); err != nil {
		t.Fatal(err)
	}
	h := hwDone(r, "written")
	if h.Stage != HWDone || h.Drive != 9 || detected != 9 || written != 9 || h.Done != 683 {
		t.Errorf("%+v %d %d", h, detected, written)
	}
	// A cancelled write is neither a failure nor a plain "cancelled".
	started := make(chan struct{})
	r.ctl.deps.Hardware.DiskWrite = func(ctx context.Context, _ opencbm.Tools, _ string, _ int, _ func(opencbm.Progress)) (opencbm.Result, error) {
		close(started)
		<-ctx.Done()
		return opencbm.Result{}, ctx.Err()
	}
	if err := r.ctl.WriteDisk(img); err != nil {
		t.Fatal(err)
	}
	<-started
	r.ctl.Stop()
	// The disk may be half written: the status says so, it is not a plain
	// "cancelled".
	if h := hwDone(r, "interrupted"); h.Stage != HWInterrupted || h.Kind != HWDisk1541 || h.Drive != 9 || h.Err != nil {
		t.Errorf("status %+v", h)
	}
	// A drive that does not answer stops before d64copy runs.
	r.ctl.deps.Hardware.DiskDetect = func(context.Context, opencbm.Tools, int) (opencbm.Drive, error) {
		return opencbm.Drive{}, opencbm.ErrNoDrive
	}
	written = 0
	if err := r.ctl.WriteDisk(img); err != nil {
		t.Fatal(err)
	}
	if h := hwDone(r, "no drive"); h.Stage != HWFailed || !errors.Is(h.Err, opencbm.ErrNoDrive) || written != 0 {
		t.Errorf("%+v", h)
	}
}

func TestHardwareDiskJobAsksFirst(t *testing.T) {
	r, _ := ultRig(t)
	dir := t.TempDir()
	d64 := filepath.Join(dir, "d64copy")
	_ = os.WriteFile(d64, []byte("#!/bin/sh\n"), 0o755)
	r.set.Tools.D64Copy = d64
	img := filepath.Join(dir, "disk.d64")
	_ = os.WriteFile(img, make([]byte, 174848), 0o644)
	r.ctl.deps.Build = func(context.Context, *project.Project, string, build.Options) (*build.Result, error) {
		return &build.Result{OK: true, Output: img, Language: project.LangDisk}, nil
	}
	wrote := false
	r.ctl.deps.Hardware.DiskWrite = func(context.Context, opencbm.Tools, string, int, func(opencbm.Progress)) (opencbm.Result, error) {
		wrote = true
		return opencbm.Result{Blocks: 1}, nil
	}
	r.startHW(HWDisk1541, "")
	h := hwDone(r, "question")
	if h.Stage != HWConfirmDisk || h.Path != img || h.Drive != 8 || wrote {
		t.Fatalf("%+v wrote=%v", h, wrote)
	}
	// The tool missing is a setting problem, not a question.
	r.set.Tools.D64Copy = filepath.Join(dir, "missing")
	r.startHW(HWDisk1541, "")
	if h := hwDone(r, "no tool"); h.Stage != HWNotSet || h.NotSet != HWSetTool {
		t.Errorf("%+v", h)
	}
}

func TestHardwareTests(t *testing.T) {
	r, _ := ultRig(t)
	if err := r.ctl.TestTeensyROM(); err != nil {
		t.Fatal(err)
	}
	if h := hwDone(r, "no port"); h.Stage != HWNotSet {
		t.Errorf("%+v", h)
	}
	r.set.Hardware.TeensyROMPort = "COM5"
	r.ctl.deps.Hardware.TeensyVersion = func(context.Context, string) (teensyrom.Info, error) {
		return teensyrom.Info{Version: "v0.7.2"}, nil
	}
	_ = r.ctl.TestTeensyROM()
	if h := hwDone(r, "ok"); h.Stage != HWTestOK || h.Version != "v0.7.2" || h.Detail != "COM5" {
		t.Errorf("%+v", h)
	}
	r.ctl.deps.Hardware.TeensyVersion = func(context.Context, string) (teensyrom.Info, error) {
		return teensyrom.Info{Version: "v0.7.2", Minimal: true}, nil
	}
	_ = r.ctl.TestTeensyROM()
	if h := hwDone(r, "minimal"); h.Stage != HWFailed || !errors.Is(h.Err, teensyrom.ErrMinimal) {
		t.Errorf("%+v", h)
	}
}
