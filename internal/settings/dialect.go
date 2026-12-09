package settings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MaxDialectImage bounds the size of a BASIC extension image: Simons' BASIC
// is 16 KiB, the TSB cartridge about 64 KiB.
const MaxDialectImage = 4 << 20

// Dialect image errors. The user's message names the dialect and the
// setting; see DialectImageError.
var (
	// ErrDialectImageNotSet means no image is configured for the dialect.
	ErrDialectImageNotSet = errors.New("settings: no image is set for the BASIC dialect")
	// ErrDialectImageBad means the configured image is not usable.
	ErrDialectImageBad = errors.New("settings: the BASIC dialect image is not usable")
)

// DialectImageKey is the settings key of a dialect's image ("dialects.simons").
func DialectImageKey(id string) string { return "dialects." + id }

// Reasons a dialect image is bad (DialectImageError.Why).
const (
	DialectWhyRelative   = "relative"
	DialectWhyUnreadable = "unreadable"
	DialectWhyNotFile    = "not-file"
	DialectWhyTooBig     = "too-big"
	DialectWhyEmpty      = "empty"
)

var dialectWhyText = map[string]string{
	DialectWhyRelative:   "the path is not absolute",
	DialectWhyUnreadable: "the file cannot be read",
	DialectWhyNotFile:    "not a file",
	DialectWhyTooBig:     "larger than 4 MB",
	DialectWhyEmpty:      "the file is empty",
}

// DialectImageError is what DialectImage returns.
type DialectImageError struct {
	Dialect string // dialect ID
	Path    string // configured path, "" when not set
	Err     error  // ErrDialectImageNotSet or ErrDialectImageBad
	Why     string // for ErrDialectImageBad: one of the DialectWhy codes
}

func (e *DialectImageError) Error() string {
	if e.Err == ErrDialectImageNotSet {
		return fmt.Sprintf("settings: set %s to the image of the %s extension", DialectImageKey(e.Dialect), e.Dialect)
	}
	return fmt.Sprintf("settings: %s = %q: %s", DialectImageKey(e.Dialect), e.Path, dialectWhyText[e.Why])
}

// Unwrap lets errors.Is find ErrDialectImageNotSet and ErrDialectImageBad.
func (e *DialectImageError) Unwrap() error { return e.Err }

// DialectImage returns the path of the image of a BASIC dialect's extension
// (a cartridge file the user supplies; PageZero never ships one). The path
// must be absolute, an existing regular file of at most MaxDialectImage bytes.
func (s Settings) DialectImage(id string) (string, error) {
	return checkImagePath(id, s.Dialects[id])
}

// ImageFile returns the image of a language that runs inside the emulator
// (images.<id>: durexforth, comal80, ...), checked like a dialect image: the
// error is a *DialectImageError naming the ID.
func (s Settings) ImageFile(id string) (string, error) {
	return checkImagePath(id, s.Images[id])
}

func checkImagePath(id, p string) (string, error) {
	if p == "" {
		return "", &DialectImageError{Dialect: id, Err: ErrDialectImageNotSet}
	}
	bad := func(why string) (string, error) {
		return "", &DialectImageError{Dialect: id, Path: p, Err: ErrDialectImageBad, Why: why}
	}
	if !filepath.IsAbs(p) {
		return bad(DialectWhyRelative)
	}
	st, err := os.Stat(p)
	switch {
	case err != nil:
		return bad(DialectWhyUnreadable)
	case !st.Mode().IsRegular():
		return bad(DialectWhyNotFile)
	case st.Size() > MaxDialectImage:
		return bad(DialectWhyTooBig)
	case st.Size() == 0:
		return bad(DialectWhyEmpty)
	}
	return p, nil
}

func (s Settings) validateDialects() error {
	for id, v := range s.Dialects {
		if id != strings.ToLower(id) || id == "" || id == "v2" {
			return fmt.Errorf("settings: dialects.%s: not a dialect with an extension (simons, tsb, tsbneo)", id)
		}
		if err := checkValue(v); err != nil {
			return fmt.Errorf("settings: dialects.%s: %w", id, err)
		}
	}
	return nil
}
