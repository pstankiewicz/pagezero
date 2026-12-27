package gametest

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaxFramesKey(t *testing.T) {
	long := "max_frames = 120000\n[[assert]]\nframe = 91765\nmem = \"$02\"\neq = \"1\"\n"
	tst, err := Parse([]byte(long))
	if err != nil {
		t.Fatal(err)
	}
	if tst.frameLimit() != 120000 {
		t.Fatalf("limit %d", tst.frameLimit())
	}
	// Without the key the error names it.
	_, err = Parse([]byte("[[assert]]\nframe = 91765\nmem = \"$02\"\neq = \"1\"\n"))
	if err == nil || !strings.Contains(err.Error(), "frame 91765 is beyond the limit 60000") || !strings.Contains(err.Error(), "max_frames") {
		t.Fatalf("error %v", err)
	}
	// Range of the key.
	for src, ok := range map[string]bool{
		"max_frames = 216000\n":   true,
		"max_frames = 216001\n":   false,
		"max_frames = -1\n":       false,
		"max_frames = 1.5\n":      false,
		"max_frames = \"1000\"\n": false,
	} {
		if _, err := Parse([]byte(src)); (err == nil) != ok {
			t.Errorf("%q: %v", src, err)
		}
	}
	if _, err := Parse([]byte("max_frames = 216001\n")); err == nil || !strings.Contains(err.Error(), "max_frames 216001 must be between 1 and 216000") {
		t.Errorf("range text: %v", err)
	}
	// Past the key's own limit.
	if _, err := Parse([]byte("max_frames = 100\nframes = 101\n")); err == nil || !strings.Contains(err.Error(), "beyond the limit 100") {
		t.Errorf("own limit: %v", err)
	}
}

func TestPlayLimitWithKey(t *testing.T) {
	tst := &Test{MaxFrames: 90000, Frames: 70000}
	if err := tst.Validate(); err != nil {
		t.Fatal(err)
	}
	// The default settings cap (60000) does not lower a test that opted in.
	if r := Play(context.Background(), &fake{}, tst, DefaultMaxFrames); r.Err != nil || r.Frames != 70000 {
		t.Fatalf("%+v", r)
	}
	// A cap the user set lower does.
	r := Play(context.Background(), &fake{}, tst, 1000)
	if r.Err == nil || !strings.Contains(r.Err.Error(), "limit 1000") {
		t.Fatalf("%+v", r)
	}
	// Without the key the error names it.
	r = Play(context.Background(), &fake{}, &Test{Frames: 100}, 50)
	if r.Err == nil || !strings.Contains(r.Err.Error(), "settings") {
		t.Fatalf("%+v", r)
	}
}

func TestShotParse(t *testing.T) {
	good := "[[screenshot]]\nframe = 5\npath = \"build/shots/a.png\"\n[[screenshot]]\nframe = 5\n[[screenshot]]\nframe = 9\npath = 'build\\shots\\B.PNG'\n"
	tst, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if len(tst.Shots) != 3 || tst.LastFrame() != 9 {
		t.Fatalf("%+v", tst)
	}
	out, err := tst.Write()
	if err != nil || !strings.Contains(string(out), "[[screenshot]]") {
		t.Fatalf("%v %s", err, out)
	}
	for name, path := range map[string]string{
		"dotdot":       "build/../x.png",
		"dotdot2":      "build/a/../../x.png",
		"absolute":     "/tmp/x.png",
		"drive":        "C:/x/build/a.png",
		"drive2":       `C:\build\a.png`,
		"unc":          `\\host\share\build\a.png`,
		"outside":      "src/a.png",
		"build itself": "build/",
		"not png":      "build/a.txt",
		"reserved":     "build/nul.png",
		"long":         "build/" + strings.Repeat("a", 300) + ".png",
	} {
		src := "[[screenshot]]\nframe = 1\npath = '" + path + "'\n"
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: %q accepted", name, path)
		}
	}
	for name, src := range map[string]string{
		"order": "[[screenshot]]\nframe = 5\n[[screenshot]]\nframe = 2\n",
		"twice": "[[screenshot]]\nframe = 5\npath = \"build/a.png\"\n[[screenshot]]\nframe = 6\npath = \"build/A.png\"\n",
		"same":  "[[screenshot]]\nframe = 5\n[[screenshot]]\nframe = 5\n",
		"key":   "[[screenshot]]\nframe = 5\nfile = \"build/a.png\"\n",
	} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

type shotFake struct {
	fake
	pic Picture
}

func (s *shotFake) Screenshot(context.Context) (Picture, error) { return s.pic, nil }

func TestShotWritten(t *testing.T) {
	root := t.TempDir()
	tst, err := Parse([]byte("[[screenshot]]\nframe = 2\npath = \"build/s/a.png\"\n[[screenshot]]\nframe = 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	tst.ShotRoot, tst.ShotName = root, "soak"
	pix := make([]byte, 8*4)
	for i := range pix {
		pix[i] = byte(i % 16)
	}
	r := Play(context.Background(), &shotFake{pic: Picture{Pix: pix, W: 8, H: 4}}, tst, 0)
	if !r.OK() || len(r.Shots) != 2 {
		t.Fatalf("%+v", r)
	}
	if r.Shots[0].Path != "build/s/a.png" || r.Shots[1].Path != "build/gametest/soak-f3.png" {
		t.Fatalf("%+v", r.Shots)
	}
	for _, s := range r.Shots {
		f, err := os.Open(filepath.Join(root, filepath.FromSlash(s.Path)))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil || img.Bounds().Dx() != 8 || img.Bounds().Dy() != 4 {
			t.Fatalf("%v %v", err, img)
		}
	}
}

func TestShotEscapes(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "build", "link")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	tst, err := Parse([]byte("[[screenshot]]\nframe = 0\npath = \"build/link/x.png\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	tst.ShotRoot = root
	r := Play(context.Background(), &shotFake{pic: Picture{Pix: make([]byte, 4), W: 2, H: 2}}, tst, 0)
	if r.Err == nil || !strings.Contains(r.Err.Error(), "outside") {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(outside, "x.png")); err == nil {
		t.Fatal("file written outside the project")
	}
	// A machine that cannot grab the screen, and no root, are errors.
	tst.Shots[0].Path = "build/x.png"
	if r := Play(context.Background(), &fake{}, tst, 0); r.Err == nil {
		t.Error("no Screenshotter accepted")
	}
	tst.ShotRoot = ""
	if r := Play(context.Background(), &shotFake{pic: Picture{Pix: make([]byte, 4), W: 2, H: 2}}, tst, 0); r.Err == nil {
		t.Error("no root accepted")
	}
}

// A screenshot step saves the display of a real VICE (PAGEZERO_VICE_TESTS=1).
func TestRealScreenshot(t *testing.T) {
	d, done := realSession(t)
	defer done()
	root := t.TempDir()
	tst, err := Parse([]byte("[[screenshot]]\nframe = 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	tst.ShotRoot, tst.ShotName = root, "real"
	r := Play(context.Background(), d, tst, 0)
	if !r.OK() || len(r.Shots) != 1 {
		t.Fatalf("%+v", r)
	}
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(r.Shots[0].Path)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() < 320 || b.Dy() < 200 {
		t.Fatalf("picture %v", b)
	}
}
