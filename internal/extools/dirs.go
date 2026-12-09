package extools

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ToolsDir is the folder PageZero installs downloaded tools into, inside
// the user's own folders (no administrator rights):
//
//	macOS:   ~/Library/Application Support/pagezero/tools
//	Windows: %LOCALAPPDATA%\pagezero\tools
//	Linux:   $XDG_DATA_HOME/pagezero/tools (default ~/.local/share/pagezero/tools)
func ToolsDir() (string, error) {
	return toolsDir(runtime.GOOS, os.Getenv, os.UserConfigDir, os.UserHomeDir)
}

func toolsDir(goos string, getenv func(string) string, config, home func() (string, error)) (string, error) {
	var base string
	switch goos {
	case "windows":
		base = getenv("LOCALAPPDATA")
	case "darwin":
		d, err := config()
		if err != nil {
			return "", err
		}
		base = d
	default:
		base = getenv("XDG_DATA_HOME")
		if base == "" || !filepath.IsAbs(base) {
			h, err := home()
			if err != nil {
				return "", err
			}
			base = filepath.Join(h, ".local", "share")
		}
	}
	if base == "" || !filepath.IsAbs(base) {
		return "", errors.New("no folder for installed tools")
	}
	return filepath.Join(base, "pagezero", "tools"), nil
}

// CheckURL accepts only an https address with a host and no user name.
func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(raw) > 2048 || strings.ContainsAny(raw, " \"'\x00\r\n") {
		return ErrNotHTTPS
	}
	return nil
}

// OpenURL opens an https address in the user's browser with the OS's own
// opener, given as one argument (no shell).
func OpenURL(raw string) error {
	if err := CheckURL(raw); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("/usr/bin/open", raw)
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", raw)
	default:
		cmd = exec.Command("xdg-open", raw)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
