//go:build windows

package secret

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// osStore is the Windows Credential Manager (generic credentials of the
// current user, kept on this machine only). It uses advapi32 directly, so
// there is no module dependency.
type osStore struct{}

const (
	credTypeGeneric       = 1
	credPersistLocalMachn = 2
	errorNotFound         = 1168
)

var (
	advapi32   = syscall.NewLazyDLL("advapi32.dll")
	procWrite  = advapi32.NewProc("CredWriteW")
	procRead   = advapi32.NewProc("CredReadW")
	procDelete = advapi32.NewProc("CredDeleteW")
	procFree   = advapi32.NewProc("CredFree")
)

// credential is CREDENTIALW.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func target(service, account string) (*uint16, error) {
	if err := checkName(service); err != nil {
		return nil, err
	}
	if err := checkName(account); err != nil {
		return nil, err
	}
	return syscall.UTF16PtrFromString(service + "/" + account)
}

func callErr(op string, e error) error {
	// Only the error number: never the secret or the names.
	var no syscall.Errno
	if errors.As(e, &no) {
		return fmt.Errorf("secret: credential manager %s failed (error %d)", op, uintptr(no))
	}
	return fmt.Errorf("secret: credential manager %s failed", op)
}

func (osStore) Get(service, account string) (string, error) {
	t, err := target(service, account)
	if err != nil {
		return "", err
	}
	var p *credential
	r, _, e := procRead.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&p)))
	if r == 0 {
		if no, ok := e.(syscall.Errno); ok && no == errorNotFound {
			return "", ErrNotFound
		}
		return "", callErr("read", e)
	}
	defer procFree.Call(uintptr(unsafe.Pointer(p)))
	n := p.CredentialBlobSize
	if n == 0 || n > MaxLen || p.CredentialBlob == nil {
		return "", ErrInvalid
	}
	v := string(unsafe.Slice(p.CredentialBlob, n))
	if err := checkSecret(v); err != nil {
		return "", err
	}
	return v, nil
}

func (osStore) Set(service, account, secret string) error {
	t, err := target(service, account)
	if err != nil {
		return err
	}
	if err := checkSecret(secret); err != nil {
		return err
	}
	user, err := syscall.UTF16PtrFromString(account)
	if err != nil {
		return ErrInvalid
	}
	blob := []byte(secret)
	c := credential{
		Type:               credTypeGeneric,
		TargetName:         t,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     &blob[0],
		Persist:            credPersistLocalMachn,
		UserName:           user,
	}
	r, _, e := procWrite.Call(uintptr(unsafe.Pointer(&c)), 0)
	if r == 0 {
		return callErr("write", e)
	}
	return nil
}

func (osStore) Delete(service, account string) error {
	t, err := target(service, account)
	if err != nil {
		return err
	}
	r, _, e := procDelete.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0)
	if r == 0 {
		if no, ok := e.(syscall.Errno); ok && no == errorNotFound {
			return nil
		}
		return callErr("delete", e)
	}
	return nil
}
