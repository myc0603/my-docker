package main

import (
	"os"
	"path/filepath"
	"syscall"
)

func isAlive(pid int) bool {
	proc, _ := os.FindProcess(pid)
	err := proc.Signal(syscall.Signal(0))

	return err == nil
}

// error: os.UserHomeDir()에서 발생
func containersDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	dir := filepath.Join(home, ".mydocker", "containers")
	return dir, nil
}
