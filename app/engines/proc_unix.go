//go:build unix

package engines

import (
	"os/exec"
	"syscall"
)

// Engines start their own tools (ansible-lint, helm, git, nmap...). A process group
// lets a cancel stop all of them, not only the Python parent.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
