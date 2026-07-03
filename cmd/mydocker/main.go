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
	runCfg, err := parseArgs(os.Args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mydocker:", err)
		fmt.Fprintln(os.Stderr, helpMsg)
		os.Exit(1)
	}

	containerCfg := newContainerConfig(runCfg)

	cmd, err := buildCmd(runCfg, containerCfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mydocker:", err)
		os.Exit(1)
	}

	err = cmd.Start()
	if err != nil {
		fmt.Fprintln(os.Stderr, "mydocker:", err)
		os.Exit(1)
	}

	containerCfg.Pid = cmd.Process.Pid

	// save config file after cmd.Start()
	err = saveConfigFile(containerCfg)
	if err != nil {
		// fail to save config file -> kill process
		// 관리되지 않는 프로세스는 죽임
		fmt.Fprintln(os.Stderr, "mydocker:", err)
		cmd.Process.Kill()
		os.Exit(1)
	}

	// detach - print container id
	if runCfg.Detached {
		fmt.Println(containerCfg.ID)
	} else {
		// not detach - wait(), check exit code
		err = cmd.Wait()
		if err != nil {
			fmt.Fprintln(os.Stderr, "mydocker:", err)

			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				os.Exit(exitErr.ExitCode())
			}

			os.Exit(1)
		}
	}
}

func parseArgs(argv []string) (*RunConfig, error) {
	// mydocker 하고 끝
	if len(argv) < 2 {
		return nil, errors.New("명령어가 필요합니다")
	}

	// mydocker foo ...
	if argv[1] != "run" {
		return nil, fmt.Errorf("지원하지 않는 명령어: %q", argv[1])
	}

	// mydocker run 하고 끝
	if len(argv) == 2 {
		return nil, errors.New("실행할 명령어를 필요합니다")
	}

	// mydocker run option check
	detached := argv[2] == "-d"
	if detached && len(argv) == 3 {
		return nil, errors.New("실행할 명령어를 필요합니다")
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
		dir, err := ensureContainerDir(containerCfg)
		if err != nil {
			return nil, err
		}

		logPath := filepath.Join(dir, "log")
		logFile, err := os.Create(logPath)
		if err != nil {
			return nil, fmt.Errorf("로그 파일 생성: %w", err)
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
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	dir := filepath.Join(home, ".mydocker", "containers", containerCfg.ID)
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("컨테이너 디렉토리 생성: %w", err)
	}

	return dir, nil
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func newContainerConfig(runCfg *RunConfig) *ContainerConfig {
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

func saveConfigFile(cfg *ContainerConfig) error {
	dir, err := ensureContainerDir(cfg)
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("config 직렬화: %w", err)
	}

	configPath := filepath.Join(dir, "config.json")
	err = os.WriteFile(configPath, data, 0644)
	if err != nil {
		return fmt.Errorf("config 파일 저장: %w", err)
	}

	return nil
}
