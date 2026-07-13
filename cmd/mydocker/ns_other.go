//go:build !linux

package main

import (
	"os/exec"
	"syscall"
)

func sysProcAttr() *syscall.SysProcAttr {
	return nil
}

func cmd(rc *RunConfig) *exec.Cmd {
	return exec.Command(rc.Command, rc.Args...)
}
