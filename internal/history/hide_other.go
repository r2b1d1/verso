//go:build !windows

package history

import "os/exec"

func hide(*exec.Cmd) {}
