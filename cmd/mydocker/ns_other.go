//go:build !linux

package main

import (
	"os/exec"
	"syscall"
)

func sysProcAttr() *syscall.SysProcAttr {
	return nil
}

func newContainerCmd(rc *RunConfig) *exec.Cmd {
	return exec.Command(rc.Command, rc.Args...)
}
