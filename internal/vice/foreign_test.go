package vice

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
)

// foreignMonitor serves the binary monitor of "another VICE": it answers
// every command with an empty body (a resource read too, so the nonce never
// matches) and records the commands it got.
func foreignMonitor(t *testing.T) (port int, cmds func() []byte) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []byte
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				for {
					var h [11]byte
					if _, err := io.ReadFull(conn, h[:]); err != nil {
						return
					}
					if _, err := io.CopyN(io.Discard, conn, int64(binary.LittleEndian.Uint32(h[2:6]))); err != nil {
						return
					}
					mu.Lock()
					got = append(got, h[10])
					mu.Unlock()
					f := make([]byte, 12)
					f[0], f[1], f[6] = 0x02, 0x02, h[10]
					copy(f[8:], h[6:10])
					if _, err := conn.Write(f); err != nil {
						return
					}
				}
			}()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return ln.Addr().(*net.TCPAddr).Port, func() []byte {
		mu.Lock()
		defer mu.Unlock()
		return append([]byte(nil), got...)
	}
}

// Another VICE answers on the port: it is told apart by the nonce and gets
// nothing but the read of it.
func TestLaunchRefusesAForeignMonitor(t *testing.T) {
	port, cmds := foreignMonitor(t)
	calls := pickerOf(t, port, port, port, port)
	cfg := fakeConfig(t, "silent") // alive, never listens: the dial reaches the foreign monitor
	_, err := Launch(context.Background(), cfg, Program{})
	if err == nil || !errors.Is(err, errPortTaken) {
		t.Fatalf("got %v", err)
	}
	if *calls != maxLaunchAttempts {
		t.Fatalf("picked %d ports, want %d", *calls, maxLaunchAttempts)
	}
	for _, c := range cmds() {
		if c != 0x51 {
			t.Fatalf("the foreign monitor got command %#x", c)
		}
	}
	if len(cmds()) != maxLaunchAttempts {
		t.Fatalf("commands %v", cmds())
	}
}
