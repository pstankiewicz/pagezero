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
	// Without the key the settings decide (Play); the error names the key.
	short, err := Parse([]byte("[[assert]]\nframe = 91765\nmem = \"$02\"\neq = \"1\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Play(context.Background(), &fake{}, short, 0); r.Err == nil || !strings.Contains(r.Err.Error(), "frame 91765 is beyond the limit 60000") || !strings.Contains(r.Err.Error(), "max_frames") {
		t.Fatalf("error %v", r.Err)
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

func TestPlayLimitRule(t *testing.T) {
	ctx := context.Background()
	// A file's max_frames is used as given: no setting lowers or raises it.
	tst := &Test{MaxFrames: 90000, Frames: 70000}
	if err := tst.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, setting := range []int{0, 1000, DefaultMaxFrames, 216000} {
		if r := Play(ctx, &fake{}, tst, setting); r.Err != nil || r.Frames != 70000 {
			t.Fatalf("setting %d: %+v", setting, r)
		}
	}
	// Without the key the limit is the setting (default 60000), at most 216000.
	long := &Test{Frames: 100000}
	if err := long.Validate(); err != nil {
		t.Fatal(err)
	}
	if r := Play(ctx, &fake{}, long, 0); r.Err == nil || !strings.Contains(r.Err.Error(), "limit 60000") || !strings.Contains(r.Err.Error(), "max_frames = 100000") {
		t.Fatalf("default: %+v", r)
	}
	r := Play(ctx, &fake{}, long, 1000)
	if r.Err == nil || !strings.Contains(r.Err.Error(), "limit 1000 of the settings") {
		t.Fatalf("lower: %+v", r)
	}
	if r := Play(ctx, &fake{}, long, 120000); r.Err != nil || r.Frames != 100000 {
		t.Fatalf("raised: %+v", r)
	}
	if r := Play(ctx, &fake{}, long, 5_000_000); r.Err != nil {
		t.Fatalf("clamped: %+v", r)
	}
	over := &Test{Frames: 216001}
	if r := Play(ctx, &fake{}, over, 5_000_000); r.Err == nil || !strings.Contains(r.Err.Error(), "216000") {
		t.Fatalf("hard limit: %+v", r)
	}
	if _, err := Parse([]byte("frames = 216001\n")); err == nil || !strings.Contains(err.Error(), "216000") {
		t.Fatalf("parse: %v", err)
	}
	if _, err := Parse([]byte("frames = 100000\n")); err != nil {
		t.Fatalf("a long file without the key parses, the settings decide: %v", err)
	}
}

func TestValidateWording(t *testing.T) {
	_, err := Parse([]byte("max_frames = -1\n"))
	if err == nil || !strings.Contains(err.Error(), "between 1 and 216000") || !strings.Contains(err.Error(), "leave the key out") {
		t.Fatalf("%v", err)
	}
	if _, err := Parse([]byte("max_frames = 0\n")); err != nil {
		t.Fatalf("0 is the default: %v", err)
	}
	for name, src := range map[string]string{
		"input":      "[[input]]\nframe = -3\njoy2 = \"up\"\n",
		"poke":       "[[poke]]\nframe = -3\nmem = \"$02\"\nbytes = [1]\n",
		"assert":     "[[assert]]\nframe = -3\nmem = \"$02\"\neq = \"1\"\n",
		"screenshot": "[[screenshot]]\nframe = -3\n",
	} {
		_, err := Parse([]byte(src))
		if err == nil || !strings.Contains(err.Error(), "frame -3 is not a valid frame number") || strings.Contains(err.Error(), "order") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Parse([]byte("[[screenshot]]\nframe = 5\n[[screenshot]]\nframe = 2\n")); err == nil || !strings.Contains(err.Error(), "out of order") {
		t.Errorf("order: %v", err)
	}
}

func TestShotDuplicateResolved(t *testing.T) {
	// An explicit path equal to another step's default name passes the parse
	// (the name is not known) and is refused before the replay.
	src := "[[screenshot]]\nframe = 5\npath = \"build/gametest/lives-f5.png\"\n[[screenshot]]\nframe = 5\n"
	tst, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	tst.ShotRoot, tst.ShotName = root, "lives"
	f := &shotFake{pic: Picture{Pix: make([]byte, 4), W: 2, H: 2}}
	r := Play(context.Background(), f, tst, 0)
	if r.Err == nil || !strings.Contains(r.Err.Error(), "written twice") || len(r.Shots) != 0 || f.frame != 0 {
		t.Fatalf("%+v frame %d", r, f.frame)
	}
	if _, err := os.Stat(filepath.Join(root, "build")); err == nil {
		t.Error("a file was written")
	}
	// Another name: no clash.
	tst.ShotName = "other"
	if r := Play(context.Background(), f, tst, 0); r.Err != nil || len(r.Shots) != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestShotNameOf(t *testing.T) {
	a, b := ShotNameOf("tests/a/lives.gametest.toml"), ShotNameOf("tests/b/lives.gametest.toml")
	if a == b || a != "tests--a--lives" {
		t.Errorf("%q %q", a, b)
	}
	if got := ShotNameOf("lives.gametest.toml"); got != "lives" {
		t.Errorf("%q", got)
	}
	if got := ShotNameOf(`x\my game!.gametest.toml`); got != "x--my_game_" {
		t.Errorf("%q", got)
	}
	if got := ShotNameOf(strings.Repeat("d/", 100) + "z.gametest.toml"); len(got) != 100 || !strings.HasSuffix(got, "z") {
		t.Errorf("%d %q", len(got), got)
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
