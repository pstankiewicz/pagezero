package ide

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"pagezero/internal/ultimate"
)

type sent struct {
	cfg  ultimate.Config
	name string
	data []byte
}

func ultRig(t *testing.T) (*rig, chan sent) {
	t.Helper()
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Ultimate.Host = "192.168.1.64"
	r.set.Ultimate.Password = "pw"
	ch := make(chan sent, 4)
	r.ctl.deps.UltimateRun = func(ctx context.Context, cfg ultimate.Config, name string, data []byte) (ultimate.Kind, error) {
		ch <- sent{cfg, name, data}
		return ultimate.KindPRG, nil
	}
	return r, ch
}

func (r *rig) startUltimate() {
	r.t.Helper()
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Ultimate: true}); err != nil {
		r.t.Fatal(err)
	}
}

func TestRunUltimateSendsBuild(t *testing.T) {
	r, ch := ultRig(t)
	r.startUltimate()
	st := r.wait("sent", idle)
	if st.Kind != KindSent || st.Sent != ultimate.KindPRG {
		t.Fatalf("status %+v", st)
	}
	s := <-ch
	if s.cfg.Host != "192.168.1.64" || s.cfg.Password != "pw" || filepath.Ext(s.name) != ".prg" || len(s.data) < 5 || s.data[0] != 1 || s.data[1] != 8 {
		t.Fatalf("sent %+v", s)
	}
	select {
	case <-r.launches:
		t.Fatal("VICE was launched")
	default:
	}
}

func TestRunUltimateNoHost(t *testing.T) {
	r, ch := ultRig(t)
	r.set.Ultimate.Host = ""
	r.startUltimate()
	st := r.wait("no host", idle)
	if st.Kind != KindNoUltimate || st.SettingsKey != "ultimate.host" || st.SettingsPath != "/cfg/settings.toml" {
		t.Fatalf("status %+v", st)
	}
	if len(ch) != 0 {
		t.Fatal("sent without a host")
	}
}

func TestRunUltimateFailure(t *testing.T) {
	r, _ := ultRig(t)
	r.ctl.deps.UltimateRun = func(context.Context, ultimate.Config, string, []byte) (ultimate.Kind, error) {
		return 0, errors.New("boom")
	}
	r.startUltimate()
	st := r.wait("failed", idle)
	if st.Kind != KindUltimateFailed || st.Err == nil {
		t.Fatalf("status %+v", st)
	}
}

func TestRunUltimateBuildFailureSendsNothing(t *testing.T) {
	r, ch := ultRig(t)
	r.buildFn = func(context.Context) error { return errors.New("no build") }
	r.startUltimate()
	st := r.wait("error", idle)
	if st.Kind != KindError || len(ch) != 0 {
		t.Fatalf("status %+v", st)
	}
}

func TestRunUltimateCancel(t *testing.T) {
	r, _ := ultRig(t)
	in := make(chan struct{})
	r.ctl.deps.UltimateRun = func(ctx context.Context, _ ultimate.Config, _ string, _ []byte) (ultimate.Kind, error) {
		close(in)
		<-ctx.Done()
		return 0, ctx.Err()
	}
	r.startUltimate()
	<-in
	if !r.ctl.Stop() {
		t.Fatal("nothing to stop")
	}
	st := r.wait("cancelled", idle)
	if st.Kind != KindCancelled {
		t.Fatalf("status %+v", st)
	}
}

func TestTestUltimate(t *testing.T) {
	r, _ := ultRig(t)
	r.ctl.deps.UltimateVersion = func(_ context.Context, cfg ultimate.Config) (string, error) {
		if cfg.Host != "192.168.1.64" {
			return "", errors.New("bad host")
		}
		return "0.1", nil
	}
	if err := r.ctl.TestUltimate(); err != nil {
		t.Fatal(err)
	}
	st := r.wait("ok", idle)
	if st.Kind != KindTestOK || st.Version != "0.1" {
		t.Fatalf("status %+v", st)
	}
	r.ctl.deps.UltimateVersion = func(context.Context, ultimate.Config) (string, error) { return "", errors.New("down") }
	_ = r.ctl.TestUltimate()
	if st := r.wait("failed", func(s Status) bool { return !s.Busy && s.Kind == KindUltimateFailed }); st.Err == nil {
		t.Fatalf("status %+v", st)
	}
	r.set.Ultimate.Host = ""
	_ = r.ctl.TestUltimate()
	r.wait("no host", func(s Status) bool { return !s.Busy && s.Kind == KindNoUltimate })
}
