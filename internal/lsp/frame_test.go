package lsp

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
)

func frame(body string) string {
	return "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
}

func TestReadFrameOK(t *testing.T) {
	in := frame(`{"a":1}`) + "content-length: 2\r\ncontent-type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n{}" + "Content-Length: 3\n\nabc"
	r := NewReader(strings.NewReader(in))
	for _, want := range []string{`{"a":1}`, `{}`, "abc"} {
		got, err := ReadFrame(r)
		if err != nil || string(got) != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
	if _, err := ReadFrame(r); err != io.EOF {
		t.Fatalf("at the boundary: %v, want io.EOF", err)
	}
}

func TestReadFrameErrors(t *testing.T) {
	long := "X-Pad: " + strings.Repeat("a", MaxHeaderBytes+10) + "\r\n"
	many := strings.Repeat("X-A: b\r\n", MaxHeaderBytes/8+5)
	cases := []struct {
		name, in string
		is       error
	}{
		{"no length", "X: y\r\n\r\n{}", ErrFrame},
		{"letters", "Content-Length: 12a\r\n\r\n", ErrFrame},
		{"negative", "Content-Length: -1\r\n\r\n", ErrFrame},
		{"empty", "Content-Length:\r\n\r\n", ErrFrame},
		{"too many digits", "Content-Length: 123456789012\r\n\r\n", ErrFrame},
		{"too large", "Content-Length: 99999999\r\n\r\n", ErrTooLarge},
		{"just over the cap", "Content-Length: 16777217\r\n\r\n", ErrTooLarge},
		{"two lengths", "Content-Length: 2\r\nContent-Length: 3\r\n\r\nabc", ErrFrame},
		{"no colon", "Content-Length 2\r\n\r\n", ErrFrame},
		{"header line too long", long + "\r\n", ErrFrame},
		{"header too long in total", many + "\r\n", ErrFrame},
		{"truncated body", "Content-Length: 10\r\n\r\nabc", io.ErrUnexpectedEOF},
		{"truncated header", "Content-Length: 1", io.ErrUnexpectedEOF},
	}
	for _, c := range cases {
		_, err := ReadFrame(NewReader(strings.NewReader(c.in)))
		if !errors.Is(err, c.is) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.is)
		}
	}
}

// A huge length claim with no data behind it must not allocate the claimed
// size up front.
func TestReadFrameClaimWithoutData(t *testing.T) {
	_, err := ReadFrame(NewReader(strings.NewReader("Content-Length: 16000000\r\n\r\nabc")))
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("got %v", err)
	}
}

func TestWriteFrameRoundTrip(t *testing.T) {
	var b bytes.Buffer
	body := []byte(`{"jsonrpc":"2.0","method":"x","params":"żółć 😀"}`)
	if err := WriteFrame(&b, body); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFrame(NewReader(&b))
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := WriteFrame(io.Discard, make([]byte, MaxMessage+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized write: %v", err)
	}
}

func TestParseMessage(t *testing.T) {
	deep := strings.Repeat("[", 100) + strings.Repeat("]", 100)
	ok := []struct {
		in   string
		kind MsgKind
	}{
		{`{"jsonrpc":"2.0","id":1,"method":"m","params":{}}`, KindRequest},
		{`{"jsonrpc":"2.0","id":"abc","method":"m"}`, KindRequest},
		{`{"jsonrpc":"2.0","method":"m","params":[1]}`, KindNotification},
		{`{"jsonrpc":"2.0","id":3,"result":null}`, KindResponse},
		{`{"jsonrpc":"2.0","id":3,"result":{"x":"[[[["}}`, KindResponse},
		{`{"jsonrpc":"2.0","id":3,"error":{"code":-1,"message":"no"}}`, KindResponse},
	}
	for _, c := range ok {
		m, err := ParseMessage([]byte(c.in))
		if err != nil || m.Kind() != c.kind {
			t.Errorf("%s: %v kind %v", c.in, err, m)
		}
	}
	bad := []string{
		``, `[]`, `{`, `null`, `"x"`,
		`{"id":1,"method":"m"}`,
		`{"jsonrpc":"1.0","id":1,"method":"m"}`,
		`{"jsonrpc":"2.0"}`,
		`{"jsonrpc":"2.0","id":1}`,
		`{"jsonrpc":"2.0","id":1,"result":1,"error":{"code":1,"message":"x"}}`,
		`{"jsonrpc":"2.0","id":1.5,"result":1}`,
		`{"jsonrpc":"2.0","id":true,"result":1}`,
		`{"jsonrpc":"2.0","id":"` + strings.Repeat("a", 200) + `","method":"m"}`,
		`{"jsonrpc":"2.0","id":123456789012345678901,"result":1}`,
		`{"jsonrpc":"2.0","method":"a\u0001b"}`,
		`{"jsonrpc":"2.0","method":"` + strings.Repeat("m", 300) + `"}`,
		`{"jsonrpc":"2.0","method":"m","result":1}`,
		`{"jsonrpc":"2.0","method":"m","params":` + deep + `}`,
	}
	for _, in := range bad {
		if m, err := ParseMessage([]byte(in)); err == nil {
			t.Errorf("accepted %.60q as %+v", in, m)
		}
	}
}
