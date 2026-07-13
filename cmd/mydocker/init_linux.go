package main

import (
	"os"
	"os/exec"
	"syscall"
)

// CLONE_NEWPID | CLONE_NEWNS 로 생성된 프로세스에서 실행됨
func initCommand(args []string) {
	if len(args) == 0 {
		printErrMsg("실행할 명령이 없습니다", "")
		os.Exit(1)
	}

	// 1. 전파 차단
	err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, "")
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	// 2. /proc 교체
	err = syscall.Mount("proc", "/proc", "proc", 0, "")
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	// 3. 사용자 명령 실행
	path, err := exec.LookPath(args[0])
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	err = syscall.Exec(path, args, os.Environ())
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}
}
