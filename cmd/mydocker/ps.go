package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const psHelpMsg = "사용법: mydocker ps"

type ContainerStatus struct {
	ID      string
	Command []string
	Created time.Time
	Status  string
	Name    string
	Pid     int
}

func psCommand(args []string) {
	// -a 옵션 추후 추가
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "ps 명령어는 인자나 옵션을 받지 않습니다")
		fmt.Fprintln(os.Stderr, psHelpMsg)
		os.Exit(1)
	}

	// 모든 컨테이너의 config.json을 읽고 pid를 확인해서 현재 상태 확인 후 출력
	home, err := os.UserHomeDir()
	if err != nil {
		// $HOME 환경변수가 없을 때
		fmt.Fprintln(os.Stderr, "HOME 디렉토리가 확인되지 않습니다")
		os.Exit(1)
	}

	dir := filepath.Join(home, ".mydocker", "containers")
	entries, err := os.ReadDir(dir)
	if err != nil {
		// 커널의 open + getdents syscall이 실패하는 경우
		// EACCES - 읽기/실행 권한 없음 - exit 1
		// ENOTDIR - 경로 중간이 파일임 - exit 1
		if !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "mydocker:", err)
			os.Exit(1)
		}
		// ENOENT - 디렉토리가 없음 - 정상 처리
	}

	var css []ContainerStatus

	for _, entry := range entries {
		id := entry.Name()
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

		// process 현재 상태 확인
		// cf. 기존 프로세스가 죽은 이후에 같은 pid를 배정받은 다른 프로세스가 생기면 잘못 판단하게 됨
		proc, _ := os.FindProcess(cfg.Pid)
		err = proc.Signal(syscall.Signal(0))
		up := err == nil

		// 출력할 container status 구조체 생성
		var cs ContainerStatus
		cs.ID = cfg.ID
		cs.Command = cfg.Command
		cs.Created = cfg.Created
		cs.Name = cfg.Name
		cs.Pid = cfg.Pid
		if up {
			cs.Status = "Up"
		} else {
			cs.Status = "Exited"
		}

		css = append(css, cs)
	}

	// 출력
	// header
	format := "%-15s %-15s %-20s %-10s %-10s\n"
	fmt.Printf(format, "CONTAINER ID", "COMMAND", "CREATED", "STATUS", "NAME")

	// cs 배열 출력
	for _, s := range css {
		fmt.Printf(format, s.ID, strings.Join(s.Command, " "), s.Created.Format("2006-01-02 15:04:05"), s.Status, s.Name)
	}
}
