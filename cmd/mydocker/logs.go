package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const logsHelpMsg = "사용법: mydocker logs <컨테이너 ID 또는 이름>"

func logsCommand(args []string) {
	if len(args) == 0 {
		printErrMsg("logs 명령어의 인자가 필요합니다", logsHelpMsg)
		os.Exit(1)
	}

	if strings.HasPrefix(args[0], "-") {
		printErrMsg("logs 명령어는 옵션을 받지 않습니다", logsHelpMsg)
		os.Exit(1)
	}

	cfg, err := findContainer(args[0])
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	dir, err := containersDir()
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	logPath := filepath.Join(dir, cfg.ID, "log")

	err = printLogs(logPath)
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}
}

func printLogs(logPath string) error {
	data, err := os.ReadFile(logPath)
	if err != nil {
		// 파일이 없을 때에도 정상 처리 그 외는 에러 처리
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	fmt.Print(string(data))
	return nil
}
