//go:build !linux

package main

import "os"

func initCommand(args []string) {
	printErrMsg("init 명령어는 linux 환경에서만 실행됩니다", "")
	os.Exit(1)
}
