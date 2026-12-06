//go:build !unix && !windows

package gitrepo

import "os/exec"

func configure(*exec.Cmd) {}
