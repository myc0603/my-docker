package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const helpMsg = "사용법: mydocker run [-d] <명령> [인자...]"

type RunConfig struct {
	Detached bool
	Command  string
	Args     []string
}

type ContainerConfig struct {
	ID      string    `json:"id"`
	Command []string  `json:"command"`
	Created time.Time `json:"created"`
	Name    string    `json:"name"`
	Pid     int       `json:"pid"`
}

func main() {
	runCfg, parseErr := parseArgs(os.Args)
	if parseErr != nil {
		fmt.Fprintln(os.Stderr, parseErr)
		fmt.Fprintln(os.Stderr, helpMsg)
		os.Exit(1)
	}

	containerCfg := buildContainerConfig(runCfg)

	cmd, buildCmdErr := buildCmd(runCfg, containerCfg)
	if buildCmdErr != nil {
		fmt.Fprintln(os.Stderr, buildCmdErr)
		os.Exit(1)
	}

	startErr := cmd.Start()
	if startErr != nil {
		fmt.Fprintln(os.Stderr, startErr)
		os.Exit(1)
	}

	containerCfg.Pid = cmd.Process.Pid

	// save config file after cmd.Start()
	configFileErr := createConfigFile(containerCfg)
	if configFileErr != nil {
		// fail to save config file -> kill process
		// 관리되지 않는 프로세스는 죽임
		fmt.Fprintln(os.Stderr, configFileErr)
		cmd.Process.Kill()
		os.Exit(1)
	}

	// detach - print container id
	if runCfg.Detached {
		fmt.Println(containerCfg.ID)
	} else {
		// not detach - wait(), check exit code
		waitErr := cmd.Wait()
		if waitErr != nil {
			fmt.Fprintln(os.Stderr, waitErr)

			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				os.Exit(exitErr.ExitCode())
			}

			os.Exit(1)
		}
	}
}

func parseArgs(argv []string) (*RunConfig, error) {
	// mydocker 하고 끝
	if len(argv) < 2 {
		return nil, errors.New("mydocker 명령어의 인자가 필요합니다.")
	}

	// mydocker foo ...
	if argv[1] != "run" {
		return nil, fmt.Errorf("지원하지 않는 명령어입니다: %q", argv[1])
	}

	// mydocker run 하고 끝
	if len(argv) == 2 {
		return nil, errors.New("실행할 명령어를 입력해주세요.")
	}

	// mydocker run option check
	detached := argv[2] == "-d"
	if detached && len(argv) == 3 {
		return nil, errors.New("실행할 명령어를 입력해주세요.")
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

	return &RunConfig{
		Detached: detached,
		Command:  command,
		Args:     args,
	}, nil
}

func buildCmd(runCfg *RunConfig, containerCfg *ContainerConfig) (*exec.Cmd, error) {
	cmd := exec.Command(runCfg.Command, runCfg.Args...)

	// detached 여부에 따라 stdout, stdin, stderr 다르게 설정
	if runCfg.Detached {
		// log 파일 만들어서 stdout, stderr 설정
		// log 파일 위치 - ~/.mydocker/containers/<id>/log
		dir, dirErr := ensureContainerDir(containerCfg)
		if dirErr != nil {
			return nil, dirErr
		}

		logPath := filepath.Join(dir, "log")
		logFile, logFileErr := os.Create(logPath)

		if logFileErr != nil {
			return nil, logFileErr
		}

		cmd.Stdout = logFile
		cmd.Stderr = logFile
		// stdin은 /dev/null
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
	}

	return cmd, nil
}

func ensureContainerDir(containerCfg *ContainerConfig) (string, error) {
	home, homeErr := os.UserHomeDir()
	if homeErr != nil {
		return "", homeErr
	}

	dir := filepath.Join(home, ".mydocker", "containers", containerCfg.ID)
	dirErr := os.MkdirAll(dir, 0755)
	if dirErr != nil {
		return "", dirErr
	}

	return dir, nil
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func buildContainerConfig(runCfg *RunConfig) *ContainerConfig {
	id := newID()
	command := append([]string{runCfg.Command}, runCfg.Args...)
	created := time.Now()
	// --name 옵션 추가 시 수정
	name := id

	return &ContainerConfig{
		ID:      id,
		Command: command,
		Created: created,
		Name:    name,
	}
}

func createConfigFile(cfg *ContainerConfig) error {
	dir, dirErr := ensureContainerDir(cfg)
	if dirErr != nil {
		return dirErr
	}

	data, jsonErr := json.MarshalIndent(cfg, "", "  ")
	if jsonErr != nil {
		return jsonErr
	}

	configPath := filepath.Join(dir, "config.json")
	writeErr := os.WriteFile(configPath, data, 0644)
	if writeErr != nil {
		return writeErr
	}

	return nil
}
