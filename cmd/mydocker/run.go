package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const runHelpMsg = "사용법: mydocker run [-d 또는 --detach] [--name <컨테이너 이름>] <명령> [인자...]"

type RunOpts struct {
	Detached bool
	Name     string
	Rootfs   string
}

type RunConfig struct {
	Opts    RunOpts
	Command string
	Args    []string
}

type ContainerConfig struct {
	ID      string    `json:"id"`
	Command []string  `json:"command"`
	Created time.Time `json:"created"`
	Name    string    `json:"name"`
	Pid     int       `json:"pid"`
}

func runCommand(args []string) {
	runCfg, err := parseArgs(args)
	if err != nil {
		printErrMsg(err, runHelpMsg)
		os.Exit(1)
	}

	// 중복 체크 후 run (TOCTOU) - 체크 시점과 run 시점 사이에 같은 이름의 컨테이너가 생성될 수 있음
	err = checkNameDup(runCfg.Opts.Name)
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	rootfs, err := absRootfs(runCfg.Opts.Rootfs)
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}
	runCfg.Opts.Rootfs = rootfs

	err = run(runCfg)
	if err != nil {
		printErrMsg(err, "")

		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		os.Exit(1)
	}
}

func run(runCfg *RunConfig) error {
	containerCfg := newContainerConfig(runCfg)

	cmd, err := buildCmd(runCfg, containerCfg)
	if err != nil {
		return err
	}

	err = cmd.Start()
	if err != nil {
		return err
	}

	containerCfg.Pid = cmd.Process.Pid

	// save config file after cmd.Start()
	err = saveConfigFile(containerCfg)
	if err != nil {
		// fail to save config file -> kill process
		// 관리되지 않는 프로세스는 죽임
		cmd.Process.Kill()
		return err
	}

	// detach - print container id
	if runCfg.Opts.Detached {
		fmt.Println(containerCfg.ID)
	} else {
		// not detach - wait(), check exit code
		err = cmd.Wait()
		if err != nil {
			return err
		}
	}

	return nil
}

func parseArgs(argv []string) (*RunConfig, error) {
	// mydocker run 이후에 옵션, 명령이 안 나오는 경우
	if len(argv) == 0 {
		return nil, errors.New("실행할 명령어가 필요합니다")
	}

	// mydocker run option check
	var opts RunOpts
	var i int
	for i = 0; i < len(argv) && strings.HasPrefix(argv[i], "-"); i++ {
		switch argv[i] {
		case "-d", "--detach":
			opts.Detached = true
		case "--name":
			if len(argv) <= (i + 1) {
				return nil, errors.New("--name 옵션의 인자가 없습니다")
			}

			opts.Name = argv[i+1]
			i++
		case "--rootfs":
			if len(argv) <= (i + 1) {
				return nil, errors.New("--rootfs 옵션의 인자가 없습니다")
			}

			opts.Rootfs = argv[i+1]
			i++
		default:
			return nil, fmt.Errorf("지원하지 않는 옵션: %q", argv[i])
		}
	}

	// 옵션 이후 command가 없는 경우
	if i >= len(argv) {
		return nil, errors.New("실행할 명령어가 필요합니다")
	}

	command := argv[i]
	args := argv[i+1:]

	return &RunConfig{
		Opts:    opts,
		Command: command,
		Args:    args,
	}, nil
}

func checkNameDup(name string) error {
	dir, err := containersDir()
	if err != nil {
		return err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		// 아직 containers 디렉토리가 없을 때 - 정상 처리
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		// 읽기, 실행 권한이 없거나 경로 중간이 파일인 경우
		// "이름 중복" 확인 자체가 안 됨
		// 컨테이너를 안전하게 생성할 수 있는 상태가 아니므로 에러를 던지는 게 맞음
		return err
	}

	for _, e := range entries {
		id := e.Name()
		if id == name {
			return fmt.Errorf("%s는 이미 존재하는 컨테이너의 ID입니다", name)
		}

		configPath := filepath.Join(dir, id, "config.json")

		data, err := os.ReadFile(configPath)
		if err != nil {
			continue
		}

		var cfg ContainerConfig
		err = json.Unmarshal(data, &cfg)
		if err != nil {
			continue
		}

		if cfg.Name == name {
			return fmt.Errorf("%s는 이미 존재하는 %s 컨테이너의 이름입니다", name, cfg.ID)
		}
	}

	return nil
}

func absRootfs(rootfs string) (string, error) {
	if rootfs == "" {
		return "", nil
	}

	rootfsAbsPath, err := filepath.Abs(rootfs)
	if err != nil {
		return "", err
	}

	stat, err := os.Stat(rootfsAbsPath)
	if err != nil {
		return "", err
	}

	if !stat.IsDir() {
		return "", fmt.Errorf("%s는 디렉토리가 아닙니다", rootfsAbsPath)
	}

	return rootfsAbsPath, nil
}

func newContainerConfig(runCfg *RunConfig) *ContainerConfig {
	id := newID()
	command := append([]string{runCfg.Command}, runCfg.Args...)
	created := time.Now()

	name := id
	if runCfg.Opts.Name != "" {
		name = runCfg.Opts.Name
	}

	return &ContainerConfig{
		ID:      id,
		Command: command,
		Created: created,
		Name:    name,
	}
}

func buildCmd(runCfg *RunConfig, containerCfg *ContainerConfig) (*exec.Cmd, error) {
	cmd := newContainerCmd(runCfg)

	// detached 여부에 따라 stdout, stdin, stderr 다르게 설정
	if runCfg.Opts.Detached {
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

	cmd.SysProcAttr = sysProcAttr()

	return cmd, nil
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

func ensureContainerDir(cfg *ContainerConfig) (string, error) {
	cdir, err := containersDir()
	if err != nil {
		return "", err
	}

	dir := filepath.Join(cdir, cfg.ID)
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
