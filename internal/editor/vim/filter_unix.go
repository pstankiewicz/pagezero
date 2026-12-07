//go:build !windows

package vim

import (
	"context"
	"os/exec"
)

// shellCommand returns "sh -c text".
func shellCommand(ctx context.Context, text string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", text)
}
