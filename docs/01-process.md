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

```go
cmd := exec.Command(os.Args[2], os.Args[3:]...)
cmd.Stdout = os.Stdout // cmd 기본 stdout이 /dev/null 이라 설정 필요
cmd.Stderr = os.Stderr
cmd.Stdin = os.Stdin

err := cmd.Run() // Start() + Wati()
```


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

## 남은 의문

