package binmon

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
)

func TestEncodeRequestGolden(t *testing.T) {
	// Ping, request id 1, no body.
	got, err := EncodeRequest(1, CmdPing, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x02, 0x02, 0, 0, 0, 0, 1, 0, 0, 0, 0x81}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}

	// Autostart "a b.prg", run, file index 0, request id 0x01020304.
	body, err := AutostartBody("a b.prg", true, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err = EncodeRequest(0x01020304, CmdAutostart, body)
	if err != nil {
		t.Fatal(err)
	}
	want = append([]byte{0x02, 0x02, 11, 0, 0, 0, 4, 3, 2, 1, 0xDD, 1, 0, 0, 7}, "a b.prg"...)
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}
}

func TestEncodeRequestTooBig(t *testing.T) {
	if _, err := EncodeRequest(1, CmdMemorySet, make([]byte, MaxBody+1)); !errors.Is(err, ErrBodyTooBig) {
		t.Fatalf("got %v", err)
	}
}

func TestAutostartBodyBounds(t *testing.T) {
	if _, err := AutostartBody("", true, 0); err == nil {
		t.Error("empty path accepted")
	}
	long := string(bytes.Repeat([]byte("x"), 256))
	if _, err := AutostartBody(long, true, 0); err == nil {
		t.Error("256-byte path accepted")
	}
}

// A captured response to Ping (type 0x81, no error, id 5, empty body) and a
// stopped event (type 0x62, PC $080d) as VICE 3.10 sends them.
var (
	capturedPing    = []byte{0x02, 0x02, 0, 0, 0, 0, 0x81, 0x00, 5, 0, 0, 0}
	capturedStopped = []byte{0x02, 0x02, 2, 0, 0, 0, 0x62, 0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0x0D, 0x08}
)

func TestReadMessageCaptured(t *testing.T) {
	r := bytes.NewReader(append(append([]byte{}, capturedPing...), capturedStopped...))
	m, err := ReadMessage(r)
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != uint8(CmdPing) || m.Error != 0 || m.RequestID != 5 || len(m.Body) != 0 || m.IsEvent() {
		t.Fatalf("ping: %+v", m)
	}
	m, err = ReadMessage(r)
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != EvStopped || !m.IsEvent() {
		t.Fatalf("stopped: %+v", m)
	}
	pc, err := ParseStop(m.Body)
	if err != nil || pc != 0x080D {
		t.Fatalf("pc %#x, %v", pc, err)
	}
	if _, err := ReadMessage(r); err != io.EOF {
		t.Fatalf("at end: %v", err)
	}
}

func TestReadMessageOneByteAtATime(t *testing.T) {
	m, err := ReadMessage(iotest.OneByteReader(bytes.NewReader(capturedStopped)))
	if err != nil || m.Type != EvStopped || len(m.Body) != 2 {
		t.Fatalf("%+v, %v", m, err)
	}
}

func TestReadMessageUnknownTypeTolerated(t *testing.T) {
	frame := []byte{0x02, 0x02, 1, 0, 0, 0, 0xEE, 0x00, 9, 0, 0, 0, 0x42}
	m, err := ReadMessage(bytes.NewReader(frame))
	if err != nil || m.Type != 0xEE || !bytes.Equal(m.Body, []byte{0x42}) {
		t.Fatalf("%+v, %v", m, err)
	}
}

func TestReadMessageErrors(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want error
	}{
		{"empty", nil, io.EOF},
		{"short header", capturedPing[:5], io.ErrUnexpectedEOF},
		{"bad start", append([]byte{0x03}, capturedPing[1:]...), ErrBadStart},
		{"bad version", []byte{0x02, 0x01, 0, 0, 0, 0, 0x81, 0, 5, 0, 0, 0}, ErrBadVersion},
		{"huge length", []byte{0x02, 0x02, 0xFF, 0xFF, 0xFF, 0xFF, 0x81, 0, 5, 0, 0, 0}, ErrBodyTooBig},
		{"just over the limit", []byte{0x02, 0x02, 1, 0, 0x10, 0, 0x81, 0, 5, 0, 0, 0}, ErrBodyTooBig},
		{"body cut", capturedStopped[:13], io.ErrUnexpectedEOF},
		{"announced body missing", []byte{0x02, 0x02, 0, 4, 0, 0, 0x81, 0, 5, 0, 0, 0, 1}, io.ErrUnexpectedEOF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ReadMessage(bytes.NewReader(tt.in))
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestParseStopShort(t *testing.T) {
	if _, err := ParseStop([]byte{1}); err == nil {
		t.Fatal("accepted one byte")
	}
}

func FuzzReadMessage(f *testing.F) {
	f.Add(capturedPing)
	f.Add(capturedStopped)
	f.Add([]byte{0x02, 0x02, 0xFF, 0xFF, 0xFF, 0xFF, 0x81, 0, 5, 0, 0, 0})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		r := bytes.NewReader(data)
		consumed := 0
		for {
			m, err := ReadMessage(r)
			if err != nil {
				return
			}
			if len(m.Body) > MaxBody {
				t.Fatalf("body of %d bytes", len(m.Body))
			}
			now := len(data) - r.Len()
			if now-consumed != responseHeaderLen+len(m.Body) {
				t.Fatalf("consumed %d bytes for a body of %d", now-consumed, len(m.Body))
			}
			consumed = now
			if m.Type == EvStopped {
				_, _ = ParseStop(m.Body)
			}
		}
	})
}
