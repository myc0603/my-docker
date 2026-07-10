# 프로세스

## 배경

도커는 컨테이너를 실행하고 관리하는 건데 phase 0 에서 컨테이너가 프로세스 + namespace + cgroup 이라는  것을 확인했으니 프로세스 실행 자체에 대한 학습 진행

## 실험

```go
go run ./cmd/mydocker run echo hello    # -> hello

go build -o mydocker ./cmd/mydocker
./mydocker run sh -c "exit 5"; echo $?  # -> 5 (종료코드 전파)
```

`go run`은 실패 시 종료코드를 1로 덮어씀 -> 종료코드 확인은 빌드한 바이너리로 직접 실행해서

### SIGKILL이 자식까지 죽이지는 않는다

```bash
# 1. 부모(sh) 밑에 자식(sleep)이 있는 트리 만들기
sh -c 'sleep 300; echo done' &
SH_PID=$!                        # $! = 방금 백그라운드로 보낸 프로세스의 pid

# 2. 트리 관찰 — sleep의 PPID가 sh인 것 확인
CHILD=$(pgrep -P $SH_PID)        # -P: 부모가 SH_PID인 프로세스 검색
ps -o pid,ppid,command -p $SH_PID,$CHILD

# 3. 부모만 SIGKILL
kill -9 $SH_PID

# 4. 자식 생사 확인 — 살아있고 PPID가 1로 바뀌어 있음 (orphan → launchd 입양)
ps -o pid,ppid,command -p $CHILD

kill $CHILD                      # 정리
```

## 구현

### exec.Cmd 생성 및 실행

```go
cmd := exec.Command(os.Args[2], os.Args[3:]...)
cmd.Stdout = os.Stdout // cmd 기본 stdout이 /dev/null 이라 설정 필요
cmd.Stderr = os.Stderr
cmd.Stdin = os.Stdin

err := cmd.Run() // Start() + Wati()
```

### ps.go

- 에러 처리
  - os.UserHomeDir()
    - HOME 환경변수가 없을 때 에러
    - exit 1
  - os.ReadDir(dir)
    - containers 디렉토리가 없거나 - 정상 처리
      - mkdir -p 로 디렉토리를 생성해도 되지만 읽기 명령인 ps 명령에서 파일시스템 변경 로직이 들어가는 것은 적절치 않다
    - 권한이 없거나 - exit 1
    - 경로 중간이 디렉토리가 아닌 파일일 때 - exit 1
  - os.readFile(configPath)
    - config.json이 없거나 못 읽을 때
    - continue
    - 에러 표시는 필요
  - json.Unmarshal(data, &cfg)
    - data가 json으로 파싱되지 않을 때
    - continue
    - 에러 표시 필요

### 함수 분리

`checkArgs(args)`, `parseOpts(args)`, `getCmd(args)` 로 분리했지만 각 함수의 args 파라미터의 정체가 불분명한 문제 + parseOpts(), getCmd() 사이의 순서가 지켜져야 한다는 숨겨진 규칙이 존재하는 문제가 있었음'

-> 한 번에 파싱하면서 인자 검증까지하고 파싱 결과를 구조체로

### --name 중복 처리 구현

- run.go - checkNameDup(name)
  - config.json을 읽고 Json 파싱할 때 터지는 에러는 continue
  - ps.go에서는 config.json 내용을 읽어서 보여주는게 목적이었기 때문에 config.json을 읽지 못하는 것 자체가 문제이므로 이에 대한 내용을 stderr로 출력할 필요가 있음
  - 하지만 중복되는 이름의 컨테이너가 있는지 확인하는 과정에서는 말그대로 중복 여부만 관심있으므로 관심있는 에러가 아니므로 stderr에 출력하지 않음
  - stop.go, logs.go에서도 stderr에 출력 없이 continue
  - id, name을 찾는 과정에서 발생한 에러기 때문에 찾고자 하는 id, name이 아니거나 확인이 안 되면 그냥 스킵

- **중복 체크 후 run (TOCTOU) - 체크 시점과 run 시점 사이에 같은 이름의 컨테이너가 생성될 수 있음**

### stop.go

- sigterm -> 10초 폴링하면서 확인 -> sigkill
- 폴링하는 이유
  - wait()는 부모만 호출 가능 stop 프로세스는 컨테이너와 완전 별개라서 (부모가 아니라서) 살아있는지 확인하는 폴링이 필요

### logs.go

- 현재는 os.readFile(logPath)로 읽어서 바로 출력
- 하지만 이 함수는 파일 전체를 메모리에 올림. 오래 돌아간 컨테이너라서 로그의 수가 수 GB이면 메모리 부담이 심해짐
- 로그처럼 읽어서 그대로 stdout에 흘리는 방식 사용할 수 있음
  ```go
  f, err := os.Open(logPath)
  defer f.Close()
  io.Copy(os.Stdout, f)
  ```

- stdout, stderr를 모두 log 파일로 설정 -> 쓰는 순서대로 파일에 쌓임
  - 이 사실이 자명하지는 않음. 구현 형태에 따라 달라질 수 있음
  - 파일은 두 번 따로 열어서 하나씩 줄수도 있고, 파이프 2개 + 고루틴으로 복사할 수도 있음 (파이프 두개가 하나의 파일 디스크립터를 가리킨다는 의미인 듯)

- 포그라운드로 실행할 때 프로세스의 로그 내용을 로그 파일로 남기려면, 즉 터미널에도 보여지고 로그파일로도 프로세스 로그 내용이 출력되도록 하기 위해서는 프로세스의 stdout이 mydocker의 pipe와 연결되고 pipe에 들어온 내용을 읽어서 터미널 출력(tty 장치 파일에 쓰기)도 하고 로그파일에 쓰기도 해야됨

### rm.go

- !force 일 때 프로세스가 실행 중이면 에러 출력하고 exit 1로 종료하지만
- 확인할 때는 죽어있던 프로세스가 그 다음에 다시 살아난 상태일 수 있음
- 이 경우 다른 주체에 의해 생긴 프로세스이므로 다른 컨테이너 또는 아예 mydocker와 관계없는 프로세스
- 종료시키면 안되지만 이 부분까지 커버하기는 어려워보임

- findContainer() 사용 불가
  - 이 함수는 *ContainerConfig 를 리턴하기 위해서 무조건 config 파일을 읽어야 하고 읽지 못하면 skip 함
  - ~~rm에서 원하는 것은 config 파일을 읽지 못하더라도 id(디렉토리 이름)가 arg와 같다면 그 id가 있으면 됨~~
  - => rm에서도 cfg가 있긴 해야됨 그래야 Pid를 가지고 프로세스 종료시킬 수 있음
  - => ~~클로드가 말한것처럼 findContainer() 사용 후 확인하는 방식 사용~~
  - 하지만 findContainer()는 id만 찾고 return 할 수 있는 구조가 아님
  - 기존에 이 함수를 사용하는 곳
    - stop은 pid가 필요하기 때문에 cfg가 꼭 필요
    - logs는 id만 있으면 그 하위에 logs 파일을 읽으면 되지만 config 파일이 잘못되었다는 것은 관리되지 않는 컨테이너란 뜻이기 때문에 skip
  - **=> sentinel 에러 ErrUnreadableConfig 를 정의하고 이 에러가 반환될 때는 cfg의 id 필드만 유효하도록 변경**

- kill 할 때 ErrProcessDone은 정상 처리!!

- -f 옵션은 sigterm 없이 바로 sigkill (강제의 의미)

- SIGTERM 받아들이고 무시하는 기준
  - 프로세스가 정함
    - signal(SIGTERM, SIG_DFL);   // 기본 동작 (종료)
    - signal(SIGTERM, SIG_IGN);   // 무시 - 커널이 배달 자체를 안 함
    - signal(SIGTERM, handler);   // 핸들러 실행
  - `sleep 60` => 아무 설정 안 하니까 기본 동작 -> 바로 종료
  - `sh -c 'trap "" TERM; sleep 60'` -> 여기서 trap "" TERM 이 SIGTERM 무시 (signal(SIGTERM, SIG_IGN) 호출) (**쉘 자신**이 시그널 무시한다는 뜻)
    - trap은 쉘에서 시그널을 받았을 때 어떻게 행동할지 등록하는 명령어 (trap "명령어" 시그널)
    - "": 아무것도 하지 말라는 뜻
  - 참고로 SIG_IGN는 fork/exec을 넘어 상속됨
  
- SIGKILL부터 완전 소멸까지
  1. kill(pid, SIGKILL) 직후 - 프로세스는 아직 실행중일 수 있음 - kill(pid, 0)은 성공(0)
  2. 커널이 시그널 처리 -> 종료 - 프로세스는 좀비 상태 - kill(pid, 0)이 여기서도 성공(0) 이라는 점이 문제
  3. 부모가 wait4() 호출 - 프로세스 테이블에서 제거, pid 소멸 - 여기서 kill(pid, 0)이 실패(-1, ESRCH)
  - SIGKILL이 처리되면 주소공간, 파일 디스크립터 등 실체는 즉시 해제되지만, 프로세스 테이블 항목는 남는다
    - pid, 종료 사유, 리소스 사용량을 담은 채로
  - 부모가 wait()를 호출해야 항목이 지워짐
  - 좀비란 죽었는데 아직 테이블 항목에 남은 상태
  - kill(pid, 0)의 의미는 그 pid가 존재하는가
  - SIGKILL을 받은 프로세스의 부모가 SIGCHLD를 받고 wait해주기까지 밀리초 단위의 비동기 창이 존재

## 배운 점

- 파일 디스크립터 (fd)
  - fd는 열린 파일을 가리키는 번호표
  - 프로세스 별로 fd table이 있음
  - fd table에서 0: stdin, 1: stdout, 2: stderr
  - 프로세스 별로 열린 파일을 관리한다는 의미

- 프로그램의 실행 과정
  - fork() -> execve() -> wait()
  - fork()에서 부모 프로세스를 복제해서 자식 프로세스 생성
  - execve()에서 다른 프로그램으로 갈아끼움
  - 부모에서 호출한 wait()는 자식 프로세스가 종료될 때까지 기다림
    - 자식이 종료되어 종료 상태가 되면 커널의 프로세스 테이블에서 제거하고 정리
    - 부모가 wait 하지 않으면 좀비 프로세스가 됨. PID 1이 대신 정리

- 부모 프로세스가 자식 프로세스보다 먼저 종료되면? - orphan 프로세스가 됨
  - 자식 프로세스의 부모를 다른 프로세스로 정함. 보통 PID 1 프로세스

- kill(pid_t pid, int sig) 에서 sig=0 이면 시그널 전달 없이 존재 + 권한만 검사
  - Go에서는 os.FindProcess + proc.Signal(syscall.Signal(0)) (뒤에가 실제 검사)
  - 죽은 뒤 같은 Pid를 재사용한 프로세스가 있는 경우 기존의 죽은 프로세스를 up으로 잘못 판단하게 됨
    - 진짜 docker는 shim이 프로세스를 직접 지켜봐서 이 문제가 없음

- pid 0 의 특수 의미 - kill(0, sig) 는 pid 0인 프로세스가 아니라 호출자의 프로세스 그룹 전체 대상

- 표(데이터)는 stdout, 경고는 stderr (파이프를 사용할 때 경고에 오염되지 않음)

- TOCTOU (time-of-check to time-of-use)
  - 확인하고 나서 행동하는 코드는 확인과 행동 사이의 틈 때문에 확인이 무의미해지는 패턴
  - 확인 없이 행동하고 결과(에러)를 해석

- SIGTERM vs SIGKILL
  - SIGTERM은 종료 시그널 보낼 뿐 강제 x. 프로세스는 종료 시그널 핸들러 실행하면서 자원 정리 등 정리 작업
  - SIGKILL은 그냥 강제로 종료

- 리팩토링 회귀
  - ensureContainerDir의 ID join 소실
  - stopProcess의 `|| isAlive` 소실
  - => 통합테스트 토입

## 테스트

- 통합테스트 도입
  - 테스트 작성은 클로드에게 맡김
  - 작성된 테스트 코드 확인

- 정상 실행 + 출력
  - ./mydocker run echo hello

- 종료코드 전파
  - ./mydocker run sh -c "exit 7"; echo $?

- detached 즉시 종료
  - ./mydocker run -d sleep 5

- detached 자식 생존
  - 위 직후 `ps -o pid,ppid,command $(pgrep -x sleep)`

- stdin 연결
  - `./mydocker run cat` 치고 아무거나 입력

- 에러: 명령 없음
  - ./mydocker run, ./mydocker run -d

- 에러: 미지원 서브 커맨드
  - ./mydocker foo

- 에러: 없는 명령
  - ./mydocker run nope

## 남은 의문

- pid 재사용 오판 (shim/pidfd가 답이라고 함) → Phase 4에서 cgroup 멤버십으로 부분 해결 가능, 완전한 해결은 Phase 8(데몬, 후보)
- name 중복 체크의 TOCTOU (파일 락 or 데몬 직렬화) → Phase 8(데몬, 후보)에서 해결 예정
- 포그라운드 컨테이너의 로그 캡처 (데몬이 출력을 가로채야) → Phase 8(데몬, 후보)에서 해결 예정
- SIGKILL이 자식을 못 죽임 (pid namespace - Phase 2에서 해결 예정) - 이것도 도커의 책임인가? -> 도커의 책임임.
- 에러를 400/500류로 나눌 것인가? - "에러 소비자가 없어서 보류, exit code 세분화가 필요해지면 재검토"

## TODO

- run - name 중복 처리
- stop - -t 옵션으로 기다리는 시간 설정
- sentinel error 많아지면 파일 분리
- run.go의 옵션 파싱하는 함수를 일반화해서 분리

