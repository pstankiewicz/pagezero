package ide

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Reveal shows a file or folder in the OS file manager (Finder, Explorer, or
// the folder in the default file manager on Linux). The program is started
// without a shell and is not waited for.
func Reveal(path string) error {
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		cmd = exec.Command("explorer.exe", "/select,"+path)
	default:
		dir := path
		if !st.IsDir() {
			dir = filepath.Dir(path)
		}
		cmd = exec.Command("xdg-open", dir)
	}
	if cmd == nil {
		return errors.New("not supported")
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // reap the process
	return nil
}
