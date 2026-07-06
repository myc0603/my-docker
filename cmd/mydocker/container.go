package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

var ErrContainerNotFound = errors.New("컨테이너를 찾을 수 없습니다")
var ErrUnreadableConfig = errors.New("컨테이너의 config를 읽을 수 없습니다")

func isAlive(pid int) bool {
	proc, _ := os.FindProcess(pid)
	err := proc.Signal(syscall.Signal(0))

	return err == nil
}

// error: os.UserHomeDir()에서 발생
func containersDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	dir := filepath.Join(home, ".mydocker", "containers")
	return dir, nil
}

// arg와 같은 id를 갖거나 같은 name을 갖는 컨테이너를 찾는다
// ErrUnreadableConfig와 함께 반환되는 cfg는 ID 필드만 유효
func findContainer(arg string) (*ContainerConfig, error) {
	dir, err := containersDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		// 디렉토리가 없는 경우
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrContainerNotFound
		}

		// 권한이 없거나 경로 중간이 파일인 경우
		return nil, err
	}

	for _, e := range entries {
		id := e.Name()

		configPath := filepath.Join(dir, id, "config.json")

		// read config file
		data, err := os.ReadFile(configPath)
		if err != nil {
			if id == arg {
				return &ContainerConfig{ID: id}, ErrUnreadableConfig
			}

			continue
		}

		var cfg ContainerConfig
		err = json.Unmarshal(data, &cfg)
		if err != nil {
			if id == arg {
				return &ContainerConfig{ID: id}, ErrUnreadableConfig
			}

			continue
		}

		name := cfg.Name
		if arg == id || arg == name {
			return &cfg, nil
		}
	}

	return nil, ErrContainerNotFound
}
