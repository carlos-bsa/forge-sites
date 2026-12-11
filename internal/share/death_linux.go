package share

import (
	"os/exec"
	"syscall"
)

// setDeathSignal ends cloudflared if the daemon dies without stopping it.
func setDeathSignal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
