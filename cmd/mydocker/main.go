package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

const HELP_MSG = "사용법: mydocker run [-d] <명령> [인자...]"

type Opts struct {
	Detached bool
}

func main() {
	args := os.Args

	checkArgs(args)
	opts, args := parseOpts(args)
	cmd := getCmd(args)

	detached := opts.Detached

	var err error
	if detached {
		err = cmd.Start()
	} else {
		err = cmd.Run()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "mydocker:", err)

		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}

		os.Exit(1)
	}
}

func checkArgs(args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "mydocker 명령어의 인자가 필요합니다.")
		fmt.Fprintln(os.Stderr, HELP_MSG)
		os.Exit(1)
	}

	if args[1] != "run" {
		fmt.Fprintf(os.Stderr, "%s는 mydocker가 지원하지 않는 명령어입니다.\n", os.Args[1])
		fmt.Fprintln(os.Stderr, HELP_MSG)
		os.Exit(1)
	}

	if len(args) == 2 {
		fmt.Fprintln(os.Stderr, HELP_MSG)
		os.Exit(1)
	}
}

func parseOpts(args []string) (Opts, []string) {
	if args[2] == "-d" {
		if len(args) == 3 {
			fmt.Fprintln(os.Stderr, HELP_MSG)
			os.Exit(1)
		}

		return Opts{Detached: true}, args[3:]
	}

	return Opts{Detached: false}, args[2:]
}

func getCmd(args []string) *exec.Cmd {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	return cmd
}
