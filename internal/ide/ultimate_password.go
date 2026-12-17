package ide

import (
	"errors"
	"strings"

	"pagezero/internal/secret"
)

// ErrNoCredentialStore means this system has no keychain the password can go
// to; the password is then not saved (it is never written to the settings
// file by the UI).
var ErrNoCredentialStore = errors.New("ide: no credential store on this system")

// UltimatePasswordStored reports whether the credential store holds a
// password for the Ultimate. supported is false where the system has no store.
// It may talk to the system store, so call it off the UI thread.
func (c *Controller) UltimatePasswordStored() (stored, supported bool) {
	if !secret.Supported(c.deps.Secrets) {
		return false, false
	}
	_, err := c.deps.Secrets.Get(secret.Service, secret.AccountUltimate)
	return err == nil, true
}

// SetUltimatePassword saves the password straight to the credential store.
// It never touches the settings file. The error never holds the password.
func (c *Controller) SetUltimatePassword(pw string) error {
	if !secret.Supported(c.deps.Secrets) {
		return ErrNoCredentialStore
	}
	if pw == "" || len(pw) > secret.MaxLen || strings.ContainsAny(pw, "\x00\r\n") {
		return secret.ErrInvalid
	}
	return c.deps.Secrets.Set(secret.Service, secret.AccountUltimate, pw)
}

// ClearUltimatePassword removes the password from the credential store.
func (c *Controller) ClearUltimatePassword() error {
	if !secret.Supported(c.deps.Secrets) {
		return ErrNoCredentialStore
	}
	return c.deps.Secrets.Delete(secret.Service, secret.AccountUltimate)
}
