package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

const stopHelpMsg = "사용법: mydocker stop <컨테이너 ID 또는 이름>"

const defaultWaitSec = 10
const pollingIntervalMs = 200

func stopCommand(args []string) {
	if len(args) == 0 {
		printErrMsg("stop의 인자가 필요합니다", stopHelpMsg)
		os.Exit(1)
	}

	// id or name
	arg := args[0]

	cfg, err := findContainer(arg)
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	err = stopProcess(cfg.Pid)
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	// 성공하면 id 또는 name 출력
	fmt.Println(arg)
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
	if !sentSigterm || isAlive(pid) {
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
