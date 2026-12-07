//go:build windows

package vim

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

// shellCommand returns "cmd /c text". The command line is handed over as
// typed: Go's own quoting would break the quotes of the user's command.
func shellCommand(ctx context.Context, text string) *exec.Cmd {
	sh := os.Getenv("ComSpec")
	if sh == "" {
		sh = "cmd.exe"
	}
	cmd := exec.CommandContext(ctx, sh)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:    `"` + sh + `" /d /s /c "` + text + `"`,
		HideWindow: true,
	}
	return cmd
}
