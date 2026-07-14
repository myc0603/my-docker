package main

// 통합 테스트: 빌드된 mydocker 바이너리를 실제로 실행해서 행동을 검증한다.
//
// 핵심 아이디어 — 격리(hermetic):
//   mydocker는 모든 상태를 $HOME/.mydocker 밑에 두므로, 각 테스트마다
//   HOME을 t.TempDir()로 바꿔치기하면 실제 홈 디렉토리를 전혀 건드리지 않는
//   독립된 세계에서 테스트할 수 있다. 테스트끼리도 서로 간섭하지 않으므로
//   t.Parallel()로 동시 실행이 가능하다.
//
// 실행 방법:
//   go test ./...                  # 전체 (SIGKILL 승격 테스트 포함, ~10초 소요)
//   go test -short ./...           # 느린 테스트 생략
//   go test -run TestRm ./...      # 특정 테스트만
//
// Phase 2부터 namespace 테스트는 Linux + root가 필요하다 (아니면 skip):
//   colima ssh -- sudo go test -C /Users/chnn/IdeaProjects/my-docker ./...
//
// Phase 3부터 rootfs 테스트는 추가로 실물 rootfs 디렉토리가 필요하다 (아니면 skip):
//   colima ssh -- sudo MYDOCKER_TEST_ROOTFS=/home/<user>/alpine-rootfs go test -C /Users/chnn/IdeaProjects/my-docker ./...
//
// 합의됐지만 구현 전인 설계는 실패하는 테스트로 먼저 넣는다 (red→green).
// 그런 테스트에는 [red] 주석을 붙이고, 구현이 끝나면 주석을 뗀다.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain: 패키지의 모든 테스트 실행 전에 한 번만 호출된다.
// 여기서 바이너리를 빌드해두고, 각 테스트는 이 바이너리를 subprocess로 실행한다.
// (커맨드 함수를 직접 호출하지 않는 이유: os.Exit이 테스트 프로세스를 죽이기 때문)
var binPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "mydocker-itest")
	if err != nil {
		fmt.Fprintln(os.Stderr, "임시 디렉토리 생성 실패:", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmp)

	binPath = filepath.Join(tmp, "mydocker")
	out, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "바이너리 빌드 실패: %v\n%s", err, out)
		os.Exit(1)
	}

	if runtime.GOOS == "linux" && os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "경고: Linux에서 namespace 생성에는 root가 필요합니다 — sudo 없이는 run 계열 테스트가 전부 실패합니다 (sudo go test ./...)")
	}

	os.Exit(m.Run())
}

// result: mydocker 실행 결과 한 벌
type result struct {
	stdout string
	stderr string
	code   int
}

// mydocker: 주어진 HOME으로 mydocker를 실행하고 결과를 돌려준다.
func mydocker(t *testing.T, home string, args ...string) result {
	t.Helper()

	cmd := exec.Command(binPath, args...)
	// os/exec은 중복 키가 있으면 마지막 값을 쓴다(Go 1.19+ 문서 보장).
	cmd.Env = append(os.Environ(), "HOME="+home)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("mydocker 실행 자체가 실패: %v", err)
		}
		code = exitErr.ExitCode()
	}
	return result{stdout.String(), stderr.String(), code}
}

// newHome: 테스트 전용 HOME을 만들고, 테스트 종료 시 그 안의
// 컨테이너 프로세스가 남아있으면 SIGKILL로 정리하는 cleanup을 등록한다.
func newHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()

	t.Cleanup(func() {
		configs, _ := filepath.Glob(filepath.Join(home, ".mydocker", "containers", "*", "config.json"))
		for _, path := range configs {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			var cfg struct {
				Pid int `json:"pid"`
			}
			if json.Unmarshal(data, &cfg) == nil && cfg.Pid > 1 {
				syscall.Kill(cfg.Pid, syscall.SIGKILL)
			}
		}
	})
	return home
}

// waitFor: 조건이 참이 될 때까지 폴링한다. 고정 sleep보다 빠르고 덜 취약하다.
func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s: %v 안에 조건이 충족되지 않음", what, timeout)
}

// runDetached: detached 컨테이너를 띄우고 id를 돌려준다.
func runDetached(t *testing.T, home string, args ...string) string {
	t.Helper()
	res := mydocker(t, home, append([]string{"run", "-d"}, args...)...)
	if res.code != 0 {
		t.Fatalf("run -d 실패 (exit %d): %s", res.code, res.stderr)
	}
	id := strings.TrimSpace(res.stdout)
	if !regexp.MustCompile(`^[0-9a-f]{12}$`).MatchString(id) {
		t.Fatalf("detached run이 12자리 hex id를 출력하지 않음: %q", res.stdout)
	}
	return id
}

// pidOf: 컨테이너 config에서 pid를 읽는다.
func pidOf(t *testing.T, home, id string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, ".mydocker", "containers", id, "config.json"))
	if err != nil {
		t.Fatalf("config 읽기 실패: %v", err)
	}
	var cfg struct {
		Pid int `json:"pid"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("config 파싱 실패: %v", err)
	}
	return cfg.Pid
}

// processGone: kill(pid, 0)으로 프로세스 소멸 여부 확인 (ps.go의 isAlive와 같은 관용구)
func processGone(pid int) bool {
	return syscall.Kill(pid, 0) != nil
}

// mkBrokenContainer: 깨진 config를 가진 컨테이너 디렉토리를 심는다.
func mkBrokenContainer(t *testing.T, home, id string) {
	t.Helper()
	dir := filepath.Join(home, ".mydocker", "containers", id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{invalid"), 0644); err != nil {
		t.Fatal(err)
	}
}

// ---------------------------------------------------------------- run

func TestRun(t *testing.T) {
	t.Parallel()

	t.Run("포그라운드 실행은 출력을 그대로 전달한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "run", "echo", "hello")
		if res.code != 0 || res.stdout != "hello\n" {
			t.Errorf("got exit=%d stdout=%q, want exit=0 stdout=\"hello\\n\"", res.code, res.stdout)
		}
	})

	t.Run("종료코드를 전파한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "run", "sh", "-c", "exit 7")
		if res.code != 7 {
			t.Errorf("exit = %d, want 7", res.code)
		}
	})

	t.Run("detached는 id만 출력하고 즉시 반환한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		id := runDetached(t, home, "sleep", "60")
		// 회귀 방지(ensureContainerDir 사건): 파일이 컨테이너 디렉토리 안에 있어야 한다
		for _, f := range []string{"config.json", "log"} {
			if _, err := os.Stat(filepath.Join(home, ".mydocker", "containers", id, f)); err != nil {
				t.Errorf("containers/%s/%s 가 없음: %v", id, f, err)
			}
		}
		for _, f := range []string{"config.json", "log"} {
			if _, err := os.Stat(filepath.Join(home, ".mydocker", "containers", f)); err == nil {
				t.Errorf("containers 루트에 잔해 파일 %s 가 생김", f)
			}
		}
	})

	t.Run("명령 없이 실행하면 사용법과 함께 거부한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		for _, args := range [][]string{{"run"}, {"run", "-d"}, {"run", "--badopt", "echo", "hi"}} {
			res := mydocker(t, home, args...)
			if res.code != 1 || !strings.Contains(res.stderr, "사용법") {
				t.Errorf("%v: exit=%d stderr=%q — exit 1 + 사용법 기대", args, res.code, res.stderr)
			}
		}
	})

	t.Run("살아있는 컨테이너와 같은 name은 거부한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		runDetached(t, home, "--name", "dup", "sleep", "60")
		res := mydocker(t, home, "run", "-d", "--name", "dup", "echo", "hi")
		if res.code != 1 || !strings.Contains(res.stderr, "이미") {
			t.Errorf("exit=%d stderr=%q — 중복 거부 기대", res.code, res.stderr)
		}
	})

	t.Run("다른 컨테이너의 id와 겹치는 name도 거부한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)

		// findContainer가 id와 name을 한 공간에서 검색하므로,
		// name이 남의 id와 겹치면 stop/logs/rm의 대상이 모호해진다.
		id := runDetached(t, home, "echo", "hi") // 죽은 컨테이너의 id도 점유 대상
		res := mydocker(t, home, "run", "-d", "--name", id, "sleep", "60")
		if res.code != 1 || !strings.Contains(res.stderr, "이미 존재하는") || !strings.Contains(res.stderr, "ID") {
			t.Errorf("exit=%d stderr=%q — id 충돌 거부 기대", res.code, res.stderr)
		}

		// id 체크는 config 파싱 전에 이루어지므로 깨진 컨테이너의 id도 보호된다
		mkBrokenContainer(t, home, "zz-broken")
		res = mydocker(t, home, "run", "-d", "--name", "zz-broken", "sleep", "60")
		if res.code != 1 {
			t.Errorf("exit=%d stderr=%q — 깨진 컨테이너의 id와 겹치는 name도 거부 기대", res.code, res.stderr)
		}
	})
}

// ---------------------------------------------------------------- ps

func TestPs(t *testing.T) {
	t.Parallel()

	t.Run("컨테이너가 없으면 헤더만 출력한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "ps")
		if res.code != 0 || !strings.HasPrefix(res.stdout, "CONTAINER ID") {
			t.Errorf("exit=%d stdout=%q", res.code, res.stdout)
		}
		if strings.Count(res.stdout, "\n") != 1 {
			t.Errorf("헤더 한 줄만 기대했는데: %q", res.stdout)
		}
	})

	t.Run("Up과 Exited를 구분한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		up := runDetached(t, home, "sleep", "60")
		dead := runDetached(t, home, "echo", "bye")
		waitFor(t, 2*time.Second, "echo 컨테이너 종료", func() bool {
			return processGone(pidOf(t, home, dead))
		})

		res := mydocker(t, home, "ps")
		for _, line := range strings.Split(res.stdout, "\n") {
			if strings.HasPrefix(line, up) && !strings.Contains(line, "Up") {
				t.Errorf("살아있는 컨테이너가 Up이 아님: %q", line)
			}
			if strings.HasPrefix(line, dead) && !strings.Contains(line, "Exited") {
				t.Errorf("죽은 컨테이너가 Exited가 아님: %q", line)
			}
		}
	})

	t.Run("깨진 config는 stderr 경고 후 표에서 제외한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		mkBrokenContainer(t, home, "zz-broken")
		res := mydocker(t, home, "ps")
		if res.code != 0 {
			t.Errorf("exit = %d, want 0", res.code)
		}
		if !strings.Contains(res.stderr, "zz-broken") {
			t.Errorf("stderr에 깨진 컨테이너 경고가 없음: %q", res.stderr)
		}
		if strings.Contains(res.stdout, "zz-broken") {
			t.Errorf("깨진 컨테이너가 표(stdout)에 나옴: %q", res.stdout)
		}
	})

	t.Run("인자를 주면 거부한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "ps", "-a")
		if res.code != 1 {
			t.Errorf("exit = %d, want 1", res.code)
		}
	})
}

// ---------------------------------------------------------------- stop

func TestStop(t *testing.T) {
	t.Parallel()

	// PID namespace 도입 후 주의: 컨테이너 프로세스는 자기 ns의 PID 1이라,
	// 핸들러를 설치하지 않은 시그널은 커널이 배달하지 않는다 (SIGKILL/SIGSTOP 제외).
	// 그래서 "순응"은 sleep처럼 기본 동작에 기대서는 안 되고 TERM 핸들러가 필요하다.
	// (sleep 60은 stop이 실패해도 테스트가 60초 안에 자연 정리되게 하는 안전망이고,
	//  `& wait`인 이유: 셸은 포그라운드 명령 중에는 trap 실행을 미루지만
	//  wait 빌트인 중에는 즉시 실행한다)
	t.Run("SIGTERM에 순응하는 프로세스는 빠르게 멈춘다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		// ready 파일 = "trap 설치 완료" 신호. 이게 없으면 컨테이너가 아직
		// trap을 설치하기 전(init 실행 중이거나 sh 파싱 중)에 SIGTERM이 도착할
		// 수 있고, 핸들러 없는 PID 1은 TERM을 배달받지 못하므로 유예+SIGKILL까지
		// 흘러가 테스트가 플레이크한다 (Phase 3 중 콜드 스타트에서 실증).
		// 실제 docker stop도 시작 중인 컨테이너에는 같은 이유로 유예를 다 쓴다.
		id := runDetached(t, home, "--name", "polite", "sh", "-c", `trap "exit 0" TERM; : > "$HOME/ready"; sleep 60 & wait`)
		pid := pidOf(t, home, id)
		waitFor(t, 2*time.Second, "trap 설치 신호(ready 파일)", func() bool {
			_, err := os.Stat(filepath.Join(home, "ready"))
			return err == nil
		})

		start := time.Now()
		res := mydocker(t, home, "stop", "polite") // name으로 지정
		if res.code != 0 || strings.TrimSpace(res.stdout) != "polite" {
			t.Errorf("exit=%d stdout=%q — exit 0 + 받은 인자 echo 기대", res.code, res.stdout)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("순응 프로세스 stop에 %v 소요 — 유예를 다 기다린 것 같음", elapsed)
		}
		if !processGone(pid) {
			t.Error("stop 후에도 프로세스가 살아있음")
		}
	})

	t.Run("SIGTERM을 무시하면 유예 후 SIGKILL로 승격한다", func(t *testing.T) {
		if testing.Short() {
			t.Skip("유예 10초를 실제로 기다리는 테스트 (-short로 생략)")
		}
		t.Parallel()
		home := newHome(t)
		// sh만 컨테이너 프로세스고 sleep은 그 자식이다. Phase 1에서는 SIGKILL이
		// sh만 죽여 sleep이 orphan으로 살아남는 한계가 있었지만, PID namespace에서는
		// PID 1(sh)이 죽으면 커널이 ns의 모든 프로세스를 죽이므로 sleep도 함께 죽는다.
		// (mac은 ns가 없어 여전히 orphan 생존 — 자식 사망 확인은 linux+root에서만)
		id := runDetached(t, home, "sh", "-c", `trap "" TERM; sleep 613`)
		pid := pidOf(t, home, id)

		start := time.Now()
		res := mydocker(t, home, "stop", id)
		elapsed := time.Since(start)

		if res.code != 0 {
			t.Errorf("exit = %d, want 0", res.code)
		}
		if elapsed < 9*time.Second {
			t.Errorf("유예 없이 %v 만에 반환 — SIGTERM 무시 프로세스인데?", elapsed)
		}
		// SIGKILL 직후에는 reaper가 거둬가기 전까지 좀비로 남아
		// kill(pid, 0)이 성공할 수 있으므로 폴링으로 확인한다 (Linux에서 실증)
		waitFor(t, 2*time.Second, "SIGKILL 승격 후 프로세스 소멸", func() bool {
			return processGone(pid)
		})

		// Phase 2의 보상: PID 1이 죽으면 ns 전체가 죽는다 — orphan 한계 해소 확인
		if runtime.GOOS == "linux" && os.Geteuid() == 0 {
			waitFor(t, 2*time.Second, "자식 sleep도 함께 사망 (PID ns 효과)", func() bool {
				return exec.Command("pgrep", "-f", "sleep 613").Run() != nil
			})
		}
	})

	t.Run("이미 죽은 컨테이너 stop은 성공이다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		id := runDetached(t, home, "echo", "bye")
		waitFor(t, 2*time.Second, "컨테이너 종료", func() bool {
			return processGone(pidOf(t, home, id))
		})
		res := mydocker(t, home, "stop", id)
		if res.code != 0 {
			t.Errorf("exit = %d, want 0 (목표 상태는 이미 달성됨)", res.code)
		}
	})

	t.Run("없는 컨테이너는 에러다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "stop", "ghost")
		if res.code != 1 || !strings.Contains(res.stderr, "찾을 수 없습니다") {
			t.Errorf("exit=%d stderr=%q", res.code, res.stderr)
		}
	})

	// findContainer가 깨진 config를 ErrUnreadableConfig로 보고하므로
	// stop은 "찾을 수 없습니다" 대신 config 문제를 정확히 알려준다.
	t.Run("깨진 config는 못 찾음이 아니라 config 문제로 알려준다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		mkBrokenContainer(t, home, "zz-broken")
		res := mydocker(t, home, "stop", "zz-broken")
		if res.code != 1 || !strings.Contains(res.stderr, "config") {
			t.Errorf("exit=%d stderr=%q — config 언급 기대", res.code, res.stderr)
		}
	})
}

// ---------------------------------------------------------------- logs

func TestLogs(t *testing.T) {
	t.Parallel()

	t.Run("stdout과 stderr를 순서대로 수집한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		id := runDetached(t, home, "sh", "-c", "echo out1; echo err1 >&2; echo out2")
		want := "out1\nerr1\nout2\n"
		waitFor(t, 2*time.Second, "로그 기록", func() bool {
			return mydocker(t, home, "logs", id).stdout == want
		})
	})

	t.Run("포그라운드 컨테이너는 조용히 성공한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		mydocker(t, home, "run", "--name", "fg", "echo", "hi")
		res := mydocker(t, home, "logs", "fg")
		if res.code != 0 || res.stdout != "" {
			t.Errorf("exit=%d stdout=%q — 빈 stdout + exit 0 기대 (파이프 오염 금지)", res.code, res.stdout)
		}
	})

	t.Run("없는 컨테이너는 에러다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "logs", "ghost")
		if res.code != 1 {
			t.Errorf("exit = %d, want 1", res.code)
		}
	})
}

// ---------------------------------------------------------------- rm

func TestRm(t *testing.T) {
	t.Parallel()

	t.Run("죽은 컨테이너를 삭제하면 name도 재사용 가능하다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		id := runDetached(t, home, "--name", "once", "echo", "hi")
		waitFor(t, 2*time.Second, "컨테이너 종료", func() bool {
			return processGone(pidOf(t, home, id))
		})

		res := mydocker(t, home, "rm", "once")
		if res.code != 0 {
			t.Fatalf("rm 실패 (exit %d): %s", res.code, res.stderr)
		}
		if _, err := os.Stat(filepath.Join(home, ".mydocker", "containers", id)); err == nil {
			t.Error("rm 후에도 컨테이너 디렉토리가 남아있음")
		}
		// name 재사용 — rm의 존재 이유
		res = mydocker(t, home, "run", "-d", "--name", "once", "sleep", "60")
		if res.code != 0 {
			t.Errorf("rm 후 name 재사용 실패: %s", res.stderr)
		}
	})

	t.Run("실행 중인 컨테이너는 -f 없이 거부한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		runDetached(t, home, "--name", "runner", "sleep", "60")
		res := mydocker(t, home, "rm", "runner")
		if res.code != 1 || !strings.Contains(res.stderr, "실행 중") {
			t.Errorf("exit=%d stderr=%q", res.code, res.stderr)
		}
	})

	t.Run("-f는 실행 중인 컨테이너를 죽이고 삭제한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		id := runDetached(t, home, "--name", "victim", "sleep", "60")
		pid := pidOf(t, home, id)

		res := mydocker(t, home, "rm", "-f", "victim")
		if res.code != 0 {
			t.Fatalf("rm -f 실패 (exit %d): %s", res.code, res.stderr)
		}
		//?
		// rm -f는 SIGKILL을 보내고 바로 리턴한다. 프로세스는 reaper가
		// 거둬가기 전까지 좀비로 남으므로 폴링으로 확인한다 (Linux에서 실증)
		waitFor(t, 2*time.Second, "rm -f 후 프로세스 소멸", func() bool {
			return processGone(pid)
		})
		if _, err := os.Stat(filepath.Join(home, ".mydocker", "containers", id)); err == nil {
			t.Error("rm -f 후에도 디렉토리가 남아있음")
		}
	})

	// 회귀 방지: 한때 -f 단독 인자에서 index out of range panic(exit 2)이 났다
	t.Run("-f 뒤에 인자가 없으면 panic 없이 거부한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "rm", "-f")
		if res.code != 1 || strings.Contains(res.stderr, "panic") {
			t.Errorf("exit=%d stderr=%.120q — panic 없이 exit 1 기대", res.code, res.stderr)
		}
	})

	// rm은 깨진 config 컨테이너도 지울 수 있어야 한다
	// (안 그러면 깨진 컨테이너는 영원히 못 지우는 자기모순)
	t.Run("깨진 config 컨테이너도 id로 삭제할 수 있다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		mkBrokenContainer(t, home, "zz-broken")
		res := mydocker(t, home, "rm", "zz-broken")
		if res.code != 0 {
			t.Errorf("exit=%d stderr=%q — 삭제 성공 기대", res.code, res.stderr)
		}
		if _, err := os.Stat(filepath.Join(home, ".mydocker", "containers", "zz-broken")); err == nil {
			t.Error("깨진 컨테이너 디렉토리가 남아있음")
		}
	})

	t.Run("없는 컨테이너는 에러다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "rm", "ghost")
		if res.code != 1 {
			t.Errorf("exit = %d, want 1", res.code)
		}
	})
}

// ---------------------------------------------------------------- Phase 2: PID namespace

// needNamespace: namespace 생성은 Linux 커널 기능이고 CAP_SYS_ADMIN(root)이 필요하다.
// 조건이 안 되면 skip — mac이나 일반 유저 실행에서는 이 섹션이 조용히 빠진다.
func needNamespace(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("PID namespace는 Linux 전용 (VM에서 실행)")
	}
	if os.Geteuid() != 0 {
		t.Skip("namespace 생성에는 root 필요 (sudo go test)")
	}
}

func TestPidNamespace(t *testing.T) {
	t.Parallel()

	// ROADMAP Phase 2 deliverable: 컨테이너 프로세스는
	// 새 PID namespace의 첫 주민으로 태어나 자신을 PID 1로 본다.
	t.Run("컨테이너 안에서 자신의 pid는 1이다", func(t *testing.T) {
		t.Parallel()
		needNamespace(t)
		home := newHome(t)
		res := mydocker(t, home, "run", "sh", "-c", "echo $$")
		if res.code != 0 || strings.TrimSpace(res.stdout) != "1" {
			t.Errorf("exit=%d stdout=%q — exit 0 + pid 1 기대", res.code, res.stdout)
		}
	})
}

func TestMountNamespace(t *testing.T) {
	t.Parallel()

	// namespace 소속 확인의 표준 방법: /proc/<pid>/ns/ 밑의 심볼릭 링크가
	// 가리키는 mnt:[번호](inode)가 같으면 같은 namespace다. 모든 ns 종류에 통한다.

	// 컨테이너는 새 mount namespace를 받는다 (CLONE_NEWNS)
	t.Run("컨테이너의 mount ns는 호스트와 다르다", func(t *testing.T) {
		t.Parallel()
		needNamespace(t)
		home := newHome(t)

		hostMnt, err := os.Readlink("/proc/self/ns/mnt")
		if err != nil {
			t.Fatalf("호스트 mnt ns 확인 실패: %v", err)
		}
		res := mydocker(t, home, "run", "readlink", "/proc/self/ns/mnt")
		containerMnt := strings.TrimSpace(res.stdout)
		if res.code != 0 || containerMnt == "" {
			t.Fatalf("컨테이너 readlink 실패 (exit %d): %s", res.code, res.stderr)
		}
		if containerMnt == hostMnt {
			t.Errorf("컨테이너와 호스트가 같은 mount ns(%s)를 공유", hostMnt)
		}
	})

	// 새 mount ns 안에서 /proc을 다시 마운트하므로
	// 컨테이너의 ps는 자기 세계만 본다 (호스트 세계라면 systemd가 반드시 보인다)
	t.Run("컨테이너 안 ps에는 컨테이너의 프로세스만 보인다", func(t *testing.T) {
		t.Parallel()
		needNamespace(t)
		home := newHome(t)
		res := mydocker(t, home, "run", "sh", "-c", "ps -e")
		if res.code != 0 {
			t.Fatalf("ps 실행 실패 (exit %d): %s", res.code, res.stderr)
		}
		if strings.Contains(res.stdout, "systemd") {
			t.Errorf("컨테이너 안 ps에 호스트 프로세스(systemd)가 보임:\n%s", res.stdout)
		}
	})

	// 안전망 (구현 전인 지금도 green이어야 한다): 컨테이너의 /proc 재마운트가
	// mount propagation으로 호스트에 전파되면 호스트 /proc이 오염된다.
	// 이 테스트가 red가 되면 구현이 함정을 밟은 것 — colima restart로 복구된다.
	t.Run("컨테이너 실행이 호스트 /proc을 오염시키지 않는다", func(t *testing.T) {
		t.Parallel()
		needNamespace(t)
		home := newHome(t)
		mydocker(t, home, "run", "true")
		if _, err := os.Stat(fmt.Sprintf("/proc/%d/status", os.Getpid())); err != nil {
			t.Errorf("호스트 /proc에서 테스트 프로세스 자신이 안 보임 — /proc 오염 의심: %v", err)
		}
	})
}

// ---------------------------------------------------------------- Phase 3: Root Filesystem Isolation

// needRootfs: rootfs 테스트는 namespace 조건에 더해 실물 rootfs 디렉토리가 필요하다.
// 준비: docker create alpine → docker export → VM 네이티브 디스크에 sudo tar -xf
// (공유 마운트(/Users) 위는 소유권·디바이스 파일 문제로 부적합)
func needRootfs(t *testing.T) string {
	t.Helper()
	needNamespace(t)
	rootfs := os.Getenv("MYDOCKER_TEST_ROOTFS")
	if rootfs == "" {
		t.Skip("MYDOCKER_TEST_ROOTFS 미설정 — alpine rootfs 경로를 지정해야 실행")
	}
	return rootfs
}

func TestRootfs(t *testing.T) {
	t.Parallel()

	// ROADMAP Phase 3 deliverable: mydocker run --rootfs <dir> /bin/sh
	// pivot_root로 컨테이너 mount tree의 루트 자체를 교체한다.
	//
	// 주의: rootfs 디렉토리는 테스트 간 공유되는 실물 픽스처다. 컨테이너들이
	// 같은 디렉토리 위에서 put_old 생성·삭제를 동시에 하면 서로를 밟을 수
	// 있으므로, 픽스처를 쓰는 subtest는 t.Parallel() 없이 순차 실행한다.

	t.Run("컨테이너는 --rootfs로 준 디렉토리를 루트로 본다", func(t *testing.T) {
		rootfs := needRootfs(t)
		home := newHome(t)
		res := mydocker(t, home, "run", "--rootfs", rootfs, "/bin/sh", "-c", "cat /etc/os-release")
		if res.code != 0 {
			t.Fatalf("run --rootfs 실패 (exit %d): %s", res.code, res.stderr)
		}
		if !strings.Contains(res.stdout, "Alpine") {
			t.Errorf("os-release가 Alpine이 아님 — 루트가 교체되지 않은 듯:\n%s", res.stdout)
		}
	})

	// pivot_root 후 put_old를 umount까지 해야 격리 완성이다. 흔적이 남으면
	// 컨테이너가 그 경로로 호스트 전체에 접근할 수 있다 (손실험 관찰: ls /oldroot).
	// put_old의 이름은 구현 세부사항이므로 이름에 의존하지 않고,
	// "mount point는 /와 /proc 둘뿐"이라는 불변식으로 검증한다.
	t.Run("old root는 컨테이너의 mount table에서 사라진다", func(t *testing.T) {
		rootfs := needRootfs(t)
		home := newHome(t)
		res := mydocker(t, home, "run", "--rootfs", rootfs, "/bin/sh", "-c", "cat /proc/mounts")
		if res.code != 0 {
			t.Fatalf("cat /proc/mounts 실패 (exit %d): %s", res.code, res.stderr)
		}
		// /proc/mounts 형식: <소스> <mount point> <fs 종류> <옵션> ... (공백 구분)
		for _, line := range strings.Split(strings.TrimSpace(res.stdout), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			if mp := fields[1]; mp != "/" && mp != "/proc" {
				t.Errorf("예상 밖의 mount point %q — old root 흔적 의심:\n%s", mp, res.stdout)
			}
		}
	})

	t.Run("새 루트에도 /proc이 마운트되어 ps가 자기 세계만 본다", func(t *testing.T) {
		rootfs := needRootfs(t)
		home := newHome(t)
		// "ps; exit 0"인 이유: sh는 -c의 마지막 단일 명령을 fork 없이 exec해버려서
		// (`sh -c "ps"`면 ps 자신이 PID 1이 되고 sh는 사라진다),
		// sh를 PID 1로 관찰하려면 뒤에 남은 일을 만들어 fork를 강제해야 한다.
		res := mydocker(t, home, "run", "--rootfs", rootfs, "/bin/sh", "-c", "ps; exit 0")
		if res.code != 0 {
			t.Fatalf("ps 실행 실패 (exit %d): %s", res.code, res.stderr)
		}
		// busybox ps는 /proc을 읽어 행을 만든다. 새 루트의 /proc이 비어있으면
		// PID 1(sh 자신)조차 안 보인다.
		if !strings.Contains(res.stdout, "PID") || !strings.Contains(res.stdout, "sh") {
			t.Errorf("ps에 PID 1(sh)이 안 보임 — 새 루트에 /proc이 안 마운트된 듯:\n%s", res.stdout)
		}
		if strings.Contains(res.stdout, "systemd") {
			t.Errorf("ps에 호스트 프로세스(systemd)가 보임:\n%s", res.stdout)
		}
	})

	// init 안에서 터지면 사용자가 원인을 알기 어렵다 — 검증은 부모(run)에서 일찍.
	// (rootfs 픽스처 불필요: 존재하지 않는 경로면 충분)
	t.Run("존재하지 않는 rootfs는 부모에서 즉시 거부한다", func(t *testing.T) {
		t.Parallel()
		needNamespace(t)
		home := newHome(t)
		res := mydocker(t, home, "run", "--rootfs", "/no/such/rootfs", "echo", "hi")
		if res.code != 1 || !strings.Contains(res.stderr, "/no/such/rootfs") {
			t.Errorf("exit=%d stderr=%q — exit 1 + 문제 경로가 담긴 에러 기대", res.code, res.stderr)
		}
	})

	// --name과 같은 패턴의 인자 검증 (지금도 green: 미지원 옵션 거부에 걸린다)
	t.Run("--rootfs 뒤에 인자가 없으면 거부한다", func(t *testing.T) {
		t.Parallel()
		home := newHome(t)
		res := mydocker(t, home, "run", "--rootfs")
		if res.code != 1 || !strings.Contains(res.stderr, "사용법") {
			t.Errorf("exit=%d stderr=%q — exit 1 + 사용법 기대", res.code, res.stderr)
		}
	})
}
