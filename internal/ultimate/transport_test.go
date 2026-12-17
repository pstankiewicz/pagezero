package ultimate

import (
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
)

func TestTransportErrKinds(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	if err := transportErr(refused); !errors.Is(err, ErrRefused) {
		t.Errorf("refused: %v", err)
	}
	if err := transportErr(&net.DNSError{Err: "no such host", Name: "x.invalid"}); !errors.Is(err, ErrNoHost) {
		t.Errorf("host: %v", err)
	}
	if err := transportErr(ErrNotLocal); !errors.Is(err, ErrNotLocal) {
		t.Errorf("not local: %v", err)
	}
	if err := transportErr(errors.New("boom")); !errors.Is(err, ErrNetwork) {
		t.Errorf("other: %v", err)
	}
}
