//go:build !windows

package discover

import "os/exec"

func hideCmdWindow(cmd *exec.Cmd) {}
