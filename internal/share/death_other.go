//go:build !linux

package share

import "os/exec"

func setDeathSignal(*exec.Cmd) {}
