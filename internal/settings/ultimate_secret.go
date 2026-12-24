package settings

import (
	"errors"
	"fmt"
	"os"
	"strings"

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

// PasswordFileMode is the mode of a settings file that holds the Ultimate
// password: readable by the user account only.
const PasswordFileMode os.FileMode = 0o600

// SetUltimatePasswordFile writes ultimate.password into the settings file at
// path, for a system with no credential store, after the user agreed. Only
// that line changes. The file gets the mode 0600 (where the system has file
// modes). The error never contains the password.
func SetUltimatePasswordFile(path, pw string) error {
	if pw == "" || len(pw) > secret.MaxLen || strings.ContainsAny(pw, "\x00\r\n") {
		return secret.ErrInvalid
	}
	err := editSettingsText(path, func(text string) (string, error) {
		out, err := setTableKey(text, "ultimate", "password", tomlString(pw))
		if err != nil {
			return "", errors.New("settings: the settings file could not take the password; write it by hand")
		}
		if _, _, err := Parse([]byte(out)); err != nil {
			return "", errors.New("settings: the settings file could not take the password; write it by hand")
		}
		return out, nil
	})
	if err != nil {
		return err
	}
	return enforcePasswordMode(path)
}

// RemoveUltimatePasswordFile removes the password line from the settings
// file at path (the file keeps its other content) and makes sure the mode is
// 0600.
func RemoveUltimatePasswordFile(path string) error {
	removed, err := removeUltimatePassword(path)
	if err != nil {
		return err
	}
	if !removed {
		return errors.New("settings: the password line could not be removed from the settings file; remove it by hand")
	}
	return enforcePasswordMode(path)
}

// enforcePasswordMode sets the file mode to 0600 when it is wider.
func enforcePasswordMode(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if fi.Mode().Perm() == PasswordFileMode {
		return nil
	}
	if err := os.Chmod(path, PasswordFileMode); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}
