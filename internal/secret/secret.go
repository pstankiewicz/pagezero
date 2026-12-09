// Package secret keeps small secrets (the Ultimate password) in the
// operating system's credential store instead of in a file: the macOS
// Keychain and the Windows Credential Manager. On other systems there is no
// store (Default returns one whose calls fail with ErrUnsupported) and the
// caller keeps its old storage.
//
// A secret is never logged and never part of an error text. Everything read
// back is checked: it is capped in length and must be printable text.
package secret

import (
	"errors"
	"strings"
	"sync"
)

// Names under which PageZero stores its secrets.
const (
	Service         = "PageZero"
	AccountUltimate = "ultimate"
)

// MaxLen is the longest secret that is stored or accepted back.
const MaxLen = 256

// Errors.
var (
	// ErrNotFound means there is no such secret.
	ErrNotFound = errors.New("secret: not found")
	// ErrUnsupported means this system has no credential store PageZero can
	// use.
	ErrUnsupported = errors.New("secret: no credential store on this system")
	// ErrInvalid means the secret or a name is empty, too long, or has a
	// control character.
	ErrInvalid = errors.New("secret: invalid value")
)

// Store is a credential store. Implementations are safe for concurrent use.
type Store interface {
	// Get returns the secret, or ErrNotFound.
	Get(service, account string) (string, error)
	// Set stores or replaces the secret.
	Set(service, account, secret string) error
	// Delete removes the secret; a missing one is not an error.
	Delete(service, account string) error
}

// Default returns the store of this operating system.
func Default() Store { return osStore{} }

// Supported reports whether s is a real store, not the stand-in of a system
// without one.
func Supported(s Store) bool {
	if s == nil {
		return false
	}
	_, none := s.(unsupported)
	return !none
}

type unsupported struct{}

func (unsupported) Get(string, string) (string, error) { return "", ErrUnsupported }
func (unsupported) Set(string, string, string) error   { return ErrUnsupported }
func (unsupported) Delete(string, string) error        { return ErrUnsupported }

// Unsupported returns a store that fails every call with ErrUnsupported.
func Unsupported() Store { return unsupported{} }

// checkName validates a service or account name.
func checkName(s string) error {
	if s == "" || len(s) > 128 || strings.ContainsAny(s, "\x00\r\n/") {
		return ErrInvalid
	}
	return nil
}

// checkSecret validates a secret to store or one read back.
func checkSecret(s string) error {
	if s == "" || len(s) > MaxLen || strings.ContainsAny(s, "\x00\r\n") {
		return ErrInvalid
	}
	return nil
}

// Fake is an in-memory Store for tests. The zero value is ready to use.
type Fake struct {
	mu sync.Mutex
	m  map[string]string
	// Err, when set, is returned by every call.
	Err error
}

// Get implements Store.
func (f *Fake) Get(service, account string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return "", f.Err
	}
	v, ok := f.m[service+"\x00"+account]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

// Set implements Store.
func (f *Fake) Set(service, account, secret string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	if err := checkName(service); err != nil {
		return err
	}
	if err := checkName(account); err != nil {
		return err
	}
	if err := checkSecret(secret); err != nil {
		return err
	}
	if f.m == nil {
		f.m = map[string]string{}
	}
	f.m[service+"\x00"+account] = secret
	return nil
}

// Delete implements Store.
func (f *Fake) Delete(service, account string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	delete(f.m, service+"\x00"+account)
	return nil
}
