package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const HELP_MSG = "사용법: mydocker run [-d] <명령> [인자...]"

func main() {
	runCfg, parseErr := parseArgs(os.Args)

	if parseErr != nil {
		fmt.Fprintln(os.Stderr, "mydocker:", parseErr)
		fmt.Fprintln(os.Stderr, HELP_MSG)
		os.Exit(1)
	}

	containerCfg := buildContainerConfig(runCfg)

	cmd := buildCmd(runCfg, containerCfg)

	var execErr error
	if runCfg.Detached {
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

func buildCmd(runCfg RunConfig, containerCfg ContainerConfig) *exec.Cmd {
	cmd := exec.Command(runCfg.Command, runCfg.Args...)

	// detached 여부에 따라 바뀔 예정
	if runCfg.Detached {
		// log 파일 만들어서 stdout, stderr 설정
		// log 파일 위치 - ~/.mydocker/containers/<id>/log
		dir := ensureContainerDir(containerCfg)

		logPath := filepath.Join(dir, "log")
		logFile, err := os.Create(logPath)

		if err != nil {
			// todo - 에러처리
		}

		cmd.Stdout = logFile
		cmd.Stderr = logFile

		// stdin은 몰겟음
		// cmd.Stdin = os.Stdin
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
	}

	return cmd
}

func ensureContainerDir(containerCfg ContainerConfig) string {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".mydocker", "containers", containerCfg.ID)
	os.MkdirAll(dir, 0755)

	return dir
}

func newId() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

type ContainerConfig struct {
	ID      string
	Command string
	Created time.Time
	Name    string
}

func buildContainerConfig(runCfg RunConfig) ContainerConfig {
	id := newId()
	command := runCfg.Command
	created := time.Now()
	// --name 옵션 추가 시 수정
	name := id

	return ContainerConfig{
		ID:      id,
		Command: command,
		Created: created,
		Name:    name,
	}
}
