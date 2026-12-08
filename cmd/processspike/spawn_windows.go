package main

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureSpawn(cmd *exec.Cmd, breakaway bool) {
	if !breakaway {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
}
