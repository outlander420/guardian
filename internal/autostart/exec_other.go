//go:build !windows

package autostart

import "os/exec"

func hideCmdWindow(*exec.Cmd) {}
