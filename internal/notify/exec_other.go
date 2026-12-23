//go:build !windows

package notify

import "os/exec"

func hideCmdWindow(cmd *exec.Cmd) {}
