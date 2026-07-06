package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const stopHelpMsg = "사용법: mydocker stop <컨테이너 ID 또는 이름>"
const defaultWaitSec = 10
const pollingIntervalMs = 200

var ErrContainerNotFound = errors.New("컨테이너를 찾을 수 없습니다")

func stopCommand(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "mydocker: stop의 인자가 필요합니다")
		fmt.Fprintln(os.Stderr, stopHelpMsg)
		os.Exit(1)
	}

	// id or name
	arg := args[0]

	home, err := os.UserHomeDir()
	if err != nil {
		// $HOME 환경변수가 없을 때
		fmt.Fprintln(os.Stderr, "HOME 디렉토리가 확인되지 않습니다")
		os.Exit(1)
	}

	dir := filepath.Join(home, ".mydocker", "containers")
	entries, err := os.ReadDir(dir)
	if err != nil {
		// 디렉토리가 없는 경우
		// 해당하는 컨테이너가 없다는 에러 출력 및 exit 1
		if errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "mydocker:", ErrContainerNotFound)
			os.Exit(1)
		}

		// 권한이 없거나 경로 중간이 파일인 경우
		fmt.Fprintln(os.Stderr, "mydocker:", err)
		os.Exit(1)
	}

	for _, e := range entries {
		id := e.Name()

		configPath := filepath.Join(dir, id, "config.json")

		// read config file
		data, err := os.ReadFile(configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "컨테이너 %s의 config를 읽을 수 없어 건너뜁니다\n", id)
			continue
		}

		var cfg ContainerConfig
		err = json.Unmarshal(data, &cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "컨테이너 %s의 config를 읽을 수 없어 건너뜁니다\n", id)
			continue
		}

		name := cfg.Name
		if arg == id || arg == name {
			err = stopProcess(cfg.Pid)
			if err != nil {
				fmt.Fprintln(os.Stderr, "mydocker:", err)
				os.Exit(1)
			}

			// 성공하면 id 또는 name 출력
			fmt.Println(arg)
			return
		}
	}

	fmt.Fprintln(os.Stderr, "mydocker:", ErrContainerNotFound)
	os.Exit(1)
}

func stopProcess(pid int) error {
	// SIGTERM
	proc, _ := os.FindProcess(pid)
	err := proc.Signal(syscall.SIGTERM)
	// 프로세스가 이미 죽은 상태면 ErrProcessDone 에러
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	sentSigterm := err == nil

	// 일정 시간 동안 죽는지 폴링으로 확인
	if sentSigterm {
		end := time.Now().Add(defaultWaitSec * time.Second)
		for {
			// 죽었는지 확인
			if !isAlive(pid) {
				return nil
			}

			time.Sleep(pollingIntervalMs * time.Millisecond)
			if end.Before(time.Now()) {
				break
			}
		}
	}

	// SIGTERM 보냈는데 오류나거나 일정시간 지나도 안 죽으면?
	if !sentSigterm {
		err = proc.Kill()
		if err != nil {
			if errors.Is(err, os.ErrProcessDone) {
				return nil
			}

			return errors.New("컨테이너 종료에 실패했습니다")
		}
	}

	// SIGKILL 성공
	return nil
}
