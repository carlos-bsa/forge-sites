//go:build unix

package gitstat

import (
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"syscall"
)

// asOwner makes cmd run as the owner of dir when ForgeSites runs as root.
func asOwner(cmd *exec.Cmd, dir string) {
	if os.Geteuid() != 0 {
		return
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Uid == 0 {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: st.Uid, Gid: st.Gid}}
	if u, err := user.LookupId(strconv.Itoa(int(st.Uid))); err == nil {
		// Their own git config (user, safe.directory) and no root HOME.
		cmd.Env = append(cmd.Env, "HOME="+u.HomeDir, "USER="+u.Username)
	}
}
