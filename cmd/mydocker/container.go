package main

import (
	"os"
	"syscall"
)

func isAlive(pid int) bool {
	proc, _ := os.FindProcess(pid)
	err := proc.Signal(syscall.Signal(0))

	return err == nil
}
