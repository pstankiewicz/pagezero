//go:build linux || darwin

package teensyrom

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"
)

// A real pseudo terminal stands for the USB serial port: Open sets raw mode
// by termios and the fake cartridge answers on the master side, so the real
// unix port code reads and writes for real. Binary bytes that a cooked
// terminal would mangle (CR, NL, 0x03, 0x11, 0x13, 0x00) are in the data.
func TestRealPortOnPTY(t *testing.T) {
	master, slave := openPTY(t)
	f := newFakeOn(t, master)
	t.Cleanup(func() { master.Close(); <-f.done })

	p, err := Open(slave)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	c := New(p, Config{Step: 2 * time.Second, Settle: 60 * time.Millisecond, BootWait: 5 * time.Second, BootPoll: 20 * time.Millisecond})

	info, err := c.Version(context.Background())
	if err != nil || info.Version != "v0.7.2" {
		t.Fatalf("version: %+v %v", info, err)
	}
	data := make([]byte, 6000)
	for i := range data {
		data[i] = byte(i * 7)
	}
	copy(data, []byte{0x01, 0x08, '\r', '\n', 0x03, 0x11, 0x13, 0x00, 0x04, 0x1a, 0x7f})
	err = c.Send(context.Background(), SendRequest{Storage: StorageSD, Path: "/PageZero/pty.prg", Data: data}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.files["/PageZero/pty.prg"], data) {
		t.Error("the file did not arrive intact through the terminal")
	}
	if len(f.launched) != 1 {
		t.Errorf("launched %v", f.launched)
	}
}

func TestOpenRefusesNonSerial(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := Open(f.Name()); err == nil {
		t.Error("a regular file opened as a port")
	}
	if _, err := Open("/etc/passwd"); err == nil {
		t.Error("a path outside /dev opened")
	}
}
