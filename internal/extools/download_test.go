package extools

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/extools/extoolstest"
)

type zipEntry struct {
	name string
	body string
	mode os.FileMode
}

func makeZip(t *testing.T, entries []zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		m := e.mode
		if m == 0 {
			m = 0o644
		}
		h.SetMode(m)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// server serves files over a local TLS server; "/redirect-http" sends the
// client to a plain http address.
func server(t *testing.T, files map[string][]byte) (*httptest.Server, Getter) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect-http":
			http.Redirect(w, r, "http://127.0.0.1:1/x.zip", http.StatusFound)
			return
		case "/redirect-https":
			http.Redirect(w, r, "/tool.zip", http.StatusFound)
			return
		}
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv, extoolstest.Getter(srv.Client())
}

func TestInstallZip(t *testing.T) {
	exe := "bin/tool"
	if runtime.GOOS == "windows" {
		exe = "bin/tool.exe"
	}
	z := makeZip(t, []zipEntry{{name: "bin/"}, {name: exe, body: "#!/bin/sh\necho tool 1.0\n", mode: 0o755}, {name: `doc\readme.txt`, body: "hi"}})
	srv, client := server(t, map[string][]byte{"/tool.zip": z})
	dir := t.TempDir()
	r := Recipe{Method: Download, URL: srv.URL + "/redirect-https", SHA256: sum(z), Size: int64(len(z)), Format: FormatZip, Dir: "tool-1.0", Binary: exe, Version: "1.0"}
	var log Log
	got, err := Install(context.Background(), client, r, dir, &log)
	if err != nil {
		t.Fatalf("install: %v\n%s", err, log.Text())
	}
	if want := filepath.Join(dir, "tool-1.0", filepath.FromSlash(exe)); got != want {
		t.Errorf("binary %s, want %s", got, want)
	}
	fi, err := os.Stat(got)
	if err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o755 {
		t.Errorf("binary %v %v", fi, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tool-1.0", "doc", "readme.txt")); err != nil {
		t.Errorf("backslash name not a folder: %v", err)
	}
	// Again: the marker says it is there, nothing is downloaded.
	srv.Close()
	if _, err := Install(context.Background(), client, r, dir, &log); err != nil {
		t.Errorf("second install: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("left over in the tools folder: %v", entries)
	}
}

func TestInstallRefusesHashMismatch(t *testing.T) {
	z := makeZip(t, []zipEntry{{name: "tool", body: "x"}})
	srv, client := server(t, map[string][]byte{"/tool.zip": z})
	dir := t.TempDir()
	r := Recipe{Method: Download, URL: srv.URL + "/tool.zip", SHA256: strings.Repeat("0", 64), Format: FormatZip, Dir: "t", Binary: "tool"}
	var log Log
	if _, err := Install(context.Background(), client, r, dir, &log); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("err %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("something was left: %v", entries)
	}
}

func TestInstallRefusesTraversalAndLinks(t *testing.T) {
	for name, entries := range map[string][]zipEntry{
		"dotdot":   {{name: "../evil", body: "x"}},
		"deep":     {{name: "a/../../evil", body: "x"}},
		"abs":      {{name: "/etc/evil", body: "x"}},
		"drive":    {{name: `C:\evil`, body: "x"}},
		"backdots": {{name: `a\..\..\evil`, body: "x"}},
		"symlink":  {{name: "link", body: "/etc/passwd", mode: os.ModeSymlink | 0o777}},
	} {
		z := makeZip(t, append(entries, zipEntry{name: "tool", body: "x"}))
		srv, client := server(t, map[string][]byte{"/t.zip": z})
		root := t.TempDir()
		dir := filepath.Join(root, "tools")
		r := Recipe{Method: Download, URL: srv.URL + "/t.zip", SHA256: sum(z), Format: FormatZip, Dir: "t", Binary: "tool"}
		var log Log
		_, err := Install(context.Background(), client, r, dir, &log)
		if !errors.Is(err, ErrUnsafePath) && !errors.Is(err, ErrLink) {
			t.Errorf("%s: err %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(root, "evil")); err == nil {
			t.Errorf("%s: wrote outside", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "t")); err == nil {
			t.Errorf("%s: installed anyway", name)
		}
	}
}

func TestUntarGzRefusesLinks(t *testing.T) {
	for _, h := range []*tar.Header{
		{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc"},
		{Name: "h", Typeflag: tar.TypeLink, Linkname: "/etc/passwd"},
		{Name: "../x", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644},
	} {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(h)
		if h.Size > 0 {
			tw.Write([]byte("x"))
		}
		tw.Close()
		gz.Close()
		src := filepath.Join(t.TempDir(), "a.tar.gz")
		os.WriteFile(src, buf.Bytes(), 0o644)
		out := t.TempDir()
		if err := UntarGz(src, out); err == nil {
			t.Errorf("%s accepted", h.Name)
		}
	}
	// A good one.
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755})
	tw.WriteHeader(&tar.Header{Name: "d/tool", Typeflag: tar.TypeReg, Size: 2, Mode: 0o4755})
	tw.Write([]byte("ok"))
	tw.Close()
	gz.Close()
	src := filepath.Join(t.TempDir(), "a.tar.gz")
	os.WriteFile(src, buf.Bytes(), 0o644)
	out := t.TempDir()
	if err := UntarGz(src, out); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(out, "d", "tool")); err != nil || runtime.GOOS != "windows" && fi.Mode()&os.ModeSetuid != 0 {
		t.Errorf("%v %v", fi, err)
	}
}

func TestFetchLimits(t *testing.T) {
	big := bytes.Repeat([]byte("a"), 4096)
	srv, client := server(t, map[string][]byte{"/big": big})
	dir := t.TempDir()
	ctx := context.Background()
	if err := Fetch(ctx, client, srv.URL+"/big", sum(big), 0, 1000, filepath.Join(dir, "a"), nil); !errors.Is(err, ErrTooLarge) {
		t.Errorf("size cap: %v", err)
	}
	if err := Fetch(ctx, client, srv.URL+"/big", sum(big), 100, 1<<20, filepath.Join(dir, "b"), nil); !errors.Is(err, ErrTooLarge) {
		t.Errorf("exact size: %v", err)
	}
	if err := Fetch(ctx, client, srv.URL+"/redirect-http", sum(big), 0, 1<<20, filepath.Join(dir, "c"), nil); !errors.Is(err, extoolstest.ErrNotHTTPS) {
		t.Errorf("redirect to http: %v", err)
	}
	if err := Fetch(ctx, client, "http://127.0.0.1:1/x", sum(big), 0, 1<<20, filepath.Join(dir, "d"), nil); !errors.Is(err, ErrNotHTTPS) {
		t.Errorf("http address: %v", err)
	}
	if err := Fetch(ctx, client, srv.URL+"/big", sum(big), int64(len(big)), 1<<20, filepath.Join(dir, "e"), nil); err != nil {
		t.Errorf("good fetch: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("failed fetches left files: %v", entries)
	}
}

func TestInstallSingleFileAndForeignFolder(t *testing.T) {
	crt := []byte("C64 CARTRIDGE   data")
	srv, client := server(t, map[string][]byte{"/x.crt": crt})
	dir := t.TempDir()
	r := Recipe{Method: Download, URL: srv.URL + "/x.crt", SHA256: sum(crt), Format: FormatFile, Dir: "forth", Binary: "x.crt"}
	// A folder of that name that PageZero did not make is left alone.
	os.MkdirAll(filepath.Join(dir, "forth"), 0o755)
	os.WriteFile(filepath.Join(dir, "forth", "mine"), []byte("x"), 0o644)
	var log Log
	if _, err := Install(context.Background(), client, r, dir, &log); err == nil {
		t.Error("replaced a folder PageZero did not make")
	}
	if _, err := os.Stat(filepath.Join(dir, "forth", "mine")); err != nil {
		t.Error("the user's file is gone")
	}
	os.RemoveAll(filepath.Join(dir, "forth"))
	p, err := Install(context.Background(), client, r, dir, &log)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, crt) {
		t.Error("wrong content")
	}
}

func TestInstallRefusesBadRecipe(t *testing.T) {
	var log Log
	for _, r := range []Recipe{
		{Method: Brew},
		{Method: Download, Dir: "../x", Binary: "a"},
		{Method: Download, Dir: "a/b", Binary: "a"},
		{Method: Download, Dir: "a", Binary: "../a"},
	} {
		if _, err := Install(context.Background(), nil, r, t.TempDir(), &log); err == nil {
			t.Errorf("%+v accepted", r)
		}
	}
	if _, err := Install(context.Background(), nil, Recipe{Method: Download, Dir: "a", Binary: "a"}, "relative", &log); err == nil {
		t.Error("relative tools folder accepted")
	}
}

func TestSafeNameWindowsTraps(t *testing.T) {
	for _, bad := range []string{
		"file.exe:evil", "a/b:stream", "C:x", "con", "CON.txt", "dir/nul", "Dir/NUL.tar.gz",
		"com1", "LPT9.log", "aux.", "x.", "dir/x ", "a./b", "conin$", "nul .txt",
	} {
		if _, err := safeName(bad); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, ok := range []string{"bin/x64sc", "console.txt", "com10", "com0", "a/b.c", "./x", "lpt", "dir/", "..0", "nullable"} {
		if _, err := safeName(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
}
