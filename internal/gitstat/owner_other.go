//go:build !unix

package gitstat

import "os/exec"

func asOwner(*exec.Cmd, string) {}
