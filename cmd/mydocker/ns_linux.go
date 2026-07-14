package main

import (
	"os/exec"
	"syscall"
)

func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWPID | syscall.CLONE_NEWNS,
	}
}

func newContainerCmd(rc *RunConfig) *exec.Cmd {
	initArgs := append([]string{"init", rc.Opts.Rootfs, rc.Command}, rc.Args...)
	return exec.Command("/proc/self/exe", initArgs...)
}
