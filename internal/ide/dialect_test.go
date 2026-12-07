package ide

import (
	"os"
	"path/filepath"
	"testing"
)

const simonsProject = "[[targets]]\nsources = [\"a.sbs\"]\n"

func TestDialectRunNeedsImage(t *testing.T) {
	r := newRig(t, map[string]string{"a.sbs": "10 hires 0,1\n"}, simonsProject)
	r.start(true)
	st := r.wait("no dialect", idle)
	if st.Kind != KindNoDialect || st.SettingsKey != "dialects.simons" || st.SettingsPath != "/cfg/settings.toml" ||
		st.DialectName != "Simons' BASIC" || st.DialectWhy != "" {
		t.Fatalf("status %+v", st)
	}
	if st.Result == nil || !st.Result.OK || st.Result.Dialect != "simons" {
		t.Fatal("the build result should be kept")
	}
	select {
	case <-r.launches:
		t.Fatal("VICE was launched without the extension")
	default:
	}
}

func TestDialectRunBadImage(t *testing.T) {
	r := newRig(t, map[string]string{"a.sbs": "10 hires 0,1\n"}, simonsProject)
	r.set.Dialects["simons"] = filepath.Join(t.TempDir(), "missing.crt")
	r.start(true)
	st := r.wait("bad image", idle)
	if st.Kind != KindNoDialect || st.DialectWhy != "unreadable" {
		t.Fatalf("status %+v", st)
	}
}

func TestDialectRunAttachesImage(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"crt", append([]byte("C64 CARTRIDGE   "), make([]byte, 32)...)},
		{"raw", make([]byte, 16384)},
	} {
		r := newRig(t, map[string]string{"a.sbs": "10 hires 0,1\n"}, simonsProject)
		img := filepath.Join(t.TempDir(), "sb.img")
		if err := os.WriteFile(img, c.data, 0o644); err != nil {
			t.Fatal(err)
		}
		r.set.Dialects["simons"] = img
		r.start(true)
		cfg := <-r.launches
		if cfg.Cartridge.Path != img {
			t.Fatalf("%s: cartridge %+v", c.name, cfg.Cartridge)
		}
		if cfg.Cartridge.RawOption != "-cartsimon" || cfg.Cartridge.RawSize != 16384 {
			t.Errorf("%s: raw option %+v", c.name, cfg.Cartridge)
		}
	}
}

func TestV2RunHasNoCartridge(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Dialects["simons"] = "/some/where.crt"
	r.start(true)
	if cfg := <-r.launches; cfg.Cartridge.Path != "" {
		t.Fatalf("cartridge %+v", cfg.Cartridge)
	}
}
