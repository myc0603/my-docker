package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

const HELP_MSG = "사용법: mydocker run [-d] <명령> [인자...]"

func main() {
	cfg, parseErr := parseArgs(os.Args)

	if parseErr != nil {
		fmt.Fprintln(os.Stderr, "mydocker:", parseErr)
		fmt.Fprintln(os.Stderr, HELP_MSG)
		os.Exit(1)
	}

	cmd := exec.Command(cfg.Command, cfg.Args...)
	// detached 여부에 따라 바뀔 예정
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	var execErr error
	if cfg.Detached {
		execErr = cmd.Start()
	} else {
		execErr = cmd.Run()
	}

	if execErr != nil {
		fmt.Fprintln(os.Stderr, "mydocker:", execErr)

		var exitErr *exec.ExitError
		if errors.As(execErr, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}

		os.Exit(1)
	}
}

type RunConfig struct {
	Detached bool
	Command  string
	Args     []string
}

func parseArgs(argv []string) (RunConfig, error) {
	// mydocker 하고 끝
	if len(argv) < 2 {
		return RunConfig{}, errors.New("mydocker 명령어의 인자가 필요합니다.")
	}

	// mydocker foo ...
	if argv[1] != "run" {
		return RunConfig{}, fmt.Errorf("지원하지 않는 명령어입니다: %q", argv[1])
	}

	// mydocker run 하고 끝
	if len(argv) == 2 {
		return RunConfig{}, errors.New("실행할 명령어를 입력해주세요.")
	}

	// mydocker run option check
	detached := argv[2] == "-d"
	if detached && len(argv) == 3 {
		return RunConfig{}, errors.New("실행할 명령어를 입력해주세요.")
	}

	var command string
	var args []string
	if detached {
		command = argv[3]
		args = argv[4:]
	} else {
		command = argv[2]
		args = argv[3:]
	}

	return RunConfig{
		Detached: detached,
		Command:  command,
		Args:     args,
	}, nil
}
