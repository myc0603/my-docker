package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const rmHelpMsg = "사용법: mydocker rm [-f 또는 --force] <컨테이너 ID 또는 이름>"

func rmCommand(args []string) {
	if len(args) == 0 {
		printErrMsg("rm의 인자가 필요합니다", rmHelpMsg)
		os.Exit(1)
	}

	arg := args[0]
	force := false
	if strings.HasPrefix(args[0], "-") {
		if args[0] == "-f" || args[0] == "--force" {
			if len(args) == 1 {
				printErrMsg("rm의 인자가 필요합니다", rmHelpMsg)
				os.Exit(1)
			}

			force = true
			arg = args[1]
		} else {
			printErrMsg(fmt.Errorf("지원하지 않는 옵션: %q", args[0]), "")
			os.Exit(1)
		}
	}

	cdir, err := containersDir()
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	cfg, err := findContainer(arg)
	if err != nil {
		if !errors.Is(err, ErrUnreadableConfig) {
			printErrMsg(err, "")
			os.Exit(1)
		}

		dir := filepath.Join(cdir, cfg.ID)
		rmErr := os.RemoveAll(dir)
		if rmErr != nil {
			printErrMsg(rmErr, "")
			os.Exit(1)
		}

		return
	}

	dir := filepath.Join(cdir, cfg.ID)

	// 실행 중인지 확인
	if !force && isAlive(cfg.Pid) {
		printErrMsg(fmt.Errorf("%s 컨테이너가 실행 중입니다. 먼저 stop하거나 -f 옵션을 사용하세요", arg), "")
		os.Exit(1)
	}

	// 실행 중일 수도 있기 때문에 프로세스 종료
	// 원래는 force 이거나 !force이면 죽어있는 상태여야 함
	// 위의 확인할 때는 실행중이 아니었는데 여기서는 실행중일 수 있음
	// sigkill - stop과 다르게 sigterm 없이 바로 sigkill
	proc, _ := os.FindProcess(cfg.Pid)
	err = proc.Kill()
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		printErrMsg(fmt.Errorf("컨테이너 %s 를 종료시키는데 실패했습니다", arg), "")
		os.Exit(1)
	}

	err = os.RemoveAll(dir)
	if err != nil {
		printErrMsg(err, "")
		os.Exit(1)
	}

	fmt.Println(arg)
}
