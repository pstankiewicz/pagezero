package settings

import (
	"errors"
	"fmt"

	"pagezero/internal/secret"
)

// PasswordState says where the Ultimate password is kept after
// ResolveUltimatePassword.
type PasswordState int

// The states.
const (
	// PasswordNone: there is no password.
	PasswordNone PasswordState = iota
	// PasswordInStore: it is in the system credential store.
	PasswordInStore
	// PasswordMigrated: it was in the settings file, was moved to the store
	// and was removed from the file just now.
	PasswordMigrated
	// PasswordInFile: it is in the settings file because the system has no
	// credential store (or the store failed); the file is the storage.
	PasswordInFile
)

// ResolveUltimatePassword makes s.Ultimate.Config() carry the password.
//
// A password written in the settings file (ultimate.password) is moved into
// the credential store st and removed from the file at path (only that line: the rest of the file is kept byte for byte): this is both the
// one-time migration and the way to change the password (write the new one in
// the file; the next use moves it). Otherwise the password is read from the
// store. Where st is nil or has no store (secret.ErrUnsupported) the file
// stays the storage and the state is PasswordInFile.
//
// The password goes to s.Ultimate.Secret, which is never written to the
// settings file. The error, when not nil, is about the store or about
// rewriting the file; it never contains the password, and s still works with
// the password that was found.
func (s *Settings) ResolveUltimatePassword(path string, st secret.Store) (PasswordState, error) {
	u := &s.Ultimate
	if st == nil || !secret.Supported(st) {
		if u.Password != "" {
			return PasswordInFile, nil
		}
		return PasswordNone, nil
	}
	if u.Password != "" {
		pw := u.Password
		if err := st.Set(secret.Service, secret.AccountUltimate, pw); err != nil {
			// Keep working with the file password; try again next time.
			return PasswordInFile, fmt.Errorf("settings: the password could not be moved to the credential store: %w", err)
		}
		u.Secret, u.Password = pw, ""
		if path == "" {
			return PasswordMigrated, nil
		}
		// Remove only that line; every other byte of the file stays.
		removed, err := removeUltimatePassword(path)
		if err == nil && !removed {
			err = errors.New("settings: the password line could not be removed from the settings file; remove it by hand")
		}
		return PasswordMigrated, err
	}
	pw, err := st.Get(secret.Service, secret.AccountUltimate)
	switch {
	case errors.Is(err, secret.ErrNotFound):
		return PasswordNone, nil
	case err != nil:
		return PasswordNone, fmt.Errorf("settings: the password could not be read from the credential store: %w", err)
	}
	u.Secret = pw
	return PasswordInStore, nil
}
