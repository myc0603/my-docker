package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const initHelpMsg = "init <rootfs> <명령> [인자...]"

// CLONE_NEWPID | CLONE_NEWNS 로 생성된 프로세스에서 실행됨
func initCommand(args []string) {
	// args: [<rootfs>, <명령>, 인자...]
	if len(args) < 2 {
		printErrMsg("필수 인자 개수가 부족합니다", initHelpMsg)
		os.Exit(1)
	}

	rootfs := args[0]

	// 1. 전파 차단
	err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, "")
	if err != nil {
		printErrMsg(fmt.Errorf("mount: %w", err), "")
		os.Exit(1)
	}

	if rootfs != "" {
		// 2. rootfs self bind
		err = syscall.Mount(rootfs, rootfs, "", syscall.MS_BIND, "")
		if err != nil {
			printErrMsg(fmt.Errorf("bind mount: %w", err), "")
			os.Exit(1)
		}

		// 3. mkdir oldroot
		oldroot := "oldroot"
		oldrootDir := filepath.Join(rootfs, oldroot)
		err = os.MkdirAll(oldrootDir, 0755)
		if err != nil {
			printErrMsg(fmt.Errorf("mkdir: %w", err), "")
			os.Exit(1)
		}

		// 4. pivot_root
		err = syscall.PivotRoot(rootfs, oldrootDir)
		if err != nil {
			printErrMsg(fmt.Errorf("pivot root: %w", err), "")
			os.Exit(1)
		}
		oldrootDir = filepath.Join("/", oldroot)

		// 5. cd /
		err = os.Chdir("/")
		if err != nil {
			printErrMsg(fmt.Errorf("chdir: %w", err), "")
			os.Exit(1)
		}

		// 6. umount oldroot
		// oldroot filepath가 바뀌었으니 다르게 써야됨
		err = syscall.Unmount(oldrootDir, syscall.MNT_DETACH)
		if err != nil {
			printErrMsg(fmt.Errorf("unmount: %w", err), "")
			os.Exit(1)
		}

		// 7. rm oldroot
		// unmount된 oldroot는 빈 디렉토리가 되므로 os.RemoveAll() 하지 않아도 됨
		err = os.Remove(oldrootDir)
		if err != nil {
			printErrMsg(fmt.Errorf("remove: %w", err), "")
			os.Exit(1)
		}
	}

	// 8. /proc 교체
	err = syscall.Mount("proc", "/proc", "proc", 0, "")
	if err != nil {
		printErrMsg(fmt.Errorf("proc mount: %w", err), "")
		os.Exit(1)
	}

	// 9. 사용자 명령 실행
	path, err := exec.LookPath(args[1])
	if err != nil {
		printErrMsg(fmt.Errorf("look path: %w", err), "")
		os.Exit(1)
	}

	err = syscall.Exec(path, args[1:], os.Environ())
	if err != nil {
		printErrMsg(fmt.Errorf("exec: %w", err), "")
		os.Exit(1)
	}
}
