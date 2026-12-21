package extools

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

// sandbox makes a folder with an empty "out" and the archive in "in", and
// after the unpack checks that nothing appeared beside them.
func fuzzUnpack(t *testing.T, data []byte, unpack func(src, dir string) error) {
	root := t.TempDir()
	src := filepath.Join(root, "in")
	out := filepath.Join(root, "out")
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(out, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = unpack(src, out)
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 2 {
		t.Fatalf("something was made beside the target: %v", ents)
	}
	_ = filepath.Walk(out, func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode()&(os.ModeSymlink|os.ModeDevice|os.ModeNamedPipe) != 0 {
			t.Errorf("special file unpacked: %s", p)
		}
		return nil
	})
}

func FuzzUnzip(f *testing.F) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, n := range []string{"bin/x64sc", "../evil", "a:b", "CON", "dir/"} {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte("data"))
	}
	_ = zw.Close()
	f.Add(b.Bytes())
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzUnpack(t, data, Unzip) })
}

func FuzzUntarGz(f *testing.F) {
	var b bytes.Buffer
	gw := gzip.NewWriter(&b)
	tw := tar.NewWriter(gw)
	for _, n := range []string{"bin/x64sc", "../evil", "a:b", "/abs", "nul.txt"} {
		_ = tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: 4, Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte("data"))
	}
	_ = tw.WriteHeader(&tar.Header{Name: "ln", Typeflag: tar.TypeSymlink, Linkname: "/etc"})
	_ = tw.Close()
	_ = gw.Close()
	f.Add(b.Bytes())
	f.Add([]byte("\x1f\x8b"))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzUnpack(t, data, UntarGz) })
}
