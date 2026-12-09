// Package zdata holds the helpers for large embedded text that is stored
// deflated (compress/flate) in the binary and inflated on first use.
//
// A compressed file sits next to its source: data/x.txt is the text that is
// edited, data/x.txt.z is what is embedded. Only the .z file is embedded, so
// the text is not in the binary twice. After editing a source, run
//
//	go run ./tools/zdata
//
// which rewrites every .z file under internal/ from its source. A test fails
// when a .z file does not inflate to its source.
package zdata

import (
	"bytes"
	"compress/flate"
	"errors"
	"io"
)

// MaxSize bounds what Inflate returns, so a bad file cannot use unbounded memory.
const MaxSize = 8 << 20

// Deflate compresses b at the best level.
func Deflate(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(b); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Inflate decompresses the output of Deflate.
func Inflate(z []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(z))
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxSize {
		return nil, errors.New("zdata: data is too large")
	}
	return b, nil
}

// String inflates z. The data is embedded and a test checks it, so a failure
// is a bug; it then yields the empty string.
func String(z []byte) string {
	b, err := Inflate(z)
	if err != nil {
		return ""
	}
	return string(b)
}
