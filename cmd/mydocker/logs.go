package main

import (
	"encoding/json"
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

	dir, err := containersDir()
	if err != nil {
		printErrMsg(err.Error(), "")
		os.Exit(1)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		// dir가 없거나
		if errors.Is(err, fs.ErrNotExist) {
			printErrMsg(ErrContainerNotFound, "")
			os.Exit(1)
		}

		// 권한이 없거나 경로 중간에 파일이 있거나
		printErrMsg(err, "")
		os.Exit(1)
	}

	// id or name
	arg := args[0]
	for _, e := range entries {
		id := e.Name()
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

		name := cfg.Name
		if arg == id || arg == name {
			logPath := filepath.Join(dir, id, "log")

			err = printLogs(logPath)
			if err != nil {
				printErrMsg(err, "")
				os.Exit(1)
			}

			return
		}
	}

	// 맞는 id, name 못 찾았을 때
	printErrMsg(ErrContainerNotFound, "")
	os.Exit(1)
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
