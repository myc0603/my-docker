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

## 구현

### exec.Cmd 생성 및 실행

```go
cmd := exec.Command(os.Args[2], os.Args[3:]...)
cmd.Stdout = os.Stdout // cmd 기본 stdout이 /dev/null 이라 설정 필요
cmd.Stderr = os.Stderr
cmd.Stdin = os.Stdin

err := cmd.Run() // Start() + Wati()
```

### 함수 분리

`checkArgs(args)`, `parseOpts(args)`, `getCmd(args)` 로 분리했지만 각 함수의 args 파라미터의 정체가 불분명한 문제 + parseOpts(), getCmd() 사이의 순서가 지켜져야 한다는 숨겨진 규칙이 존재하는 문제가 있었음'

-> 한 번에 파싱하면서 인자 검증까지하고 파싱 결과를 구조체로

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

## 테스트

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

