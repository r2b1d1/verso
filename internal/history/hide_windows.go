//go:build windows

package history

import (
	"os/exec"
	"syscall"
)

// hide keeps a console window from flashing up when mdtap was started by a double click.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
