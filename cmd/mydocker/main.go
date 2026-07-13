package main

import (
	"fmt"
	"os"
)

const availCmdMsg = "가능한 명령어: run, ps, stop, logs, rm"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "mydocker: 명령어가 필요합니다")
		fmt.Fprintln(os.Stderr, availCmdMsg)
		os.Exit(1)
	}

	switch os.Args[1] {
	case "run":
		runCommand(os.Args[2:])
	case "ps":
		psCommand(os.Args[2:])
	case "stop":
		stopCommand(os.Args[2:])
	case "logs":
		logsCommand(os.Args[2:])
	case "rm":
		rmCommand(os.Args[2:])
	case "init":
		initCommand(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "mydocker: 지원하지 않는 명령어: %q\n", os.Args[1])
		fmt.Fprintln(os.Stderr, availCmdMsg)
		os.Exit(1)
	}
}

func printErrMsg(errMsg any, helpMsg string) {
	fmt.Fprintln(os.Stderr, "mydocker:", errMsg)
	if helpMsg != "" {
		fmt.Fprintln(os.Stderr, helpMsg)
	}
}
