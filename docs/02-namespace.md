# 네임스페이스

## 배경

## 실험

```bash
# colima ssh 진입 이후

sudo unshare --pid --fork sh
echo $$
ps

sudo unshare --pid sh
echo $$

sudo unshare --pid --fork --mount-proc sh
ps
```

--pid: unshare(CLONE_NEWPID) - 새 PID namespace를 만듦
--fork: namespace와 무관. 명령을 exec 하기 전에 fork() 한 번 하는 것뿐
--mount-proc: 새 mount namespace(CLONE_NEWNS) + 그 안에서 /proc을 다시 마운트

unshare(CLONE_NEWPID): 호출한 프로세스 자신은 새 namespace로 이동하지 않음. 새 namespace는 이후에 태어나는 자식들에게만 적용 - 프로세스가 살아있는 동안 PID는 절대 바뀔 수 없기 때문
=> fork()를 하면 자식이 sh를 exec, fork()된 프로세스는 새로운 namespace -> pid = 1

첫번째 경우, $$는 쉘이 시작할 때 getpid() 시스템콜로 받는 값이라 커널이 "새로운 namespace 기준"의 1을 주고 ps는 호스트가 마운트해둔 /proc을 읽으니 호스트 기준 답을 준다

--mount-proc: 1. 새 mount ns 생성(호스트의 /proc을 망치지 ㅇ낳고 갈아끼우기 위한 보호막) 2. 그 안에서 `mount -t proc proc /proc` 으로 다시 마운트 - 이 새 procfs는 새 PID ns 기준으로 만들어짐

## 구현

### SysProcAttr

**OS 전용 저수준 옵션 통로**

cmd.Start()가 내부에서 clone/exec을 호출할 때 이 구조체의 내용이 커널 호출에 그대로 전달.

내부에 namespace 플래그(Cloneflags), 프로세스 그룹(SetPgid), 실행 uid/gid(Credential), chroot 같은 것들이 있음

os마다 필드 구성이 다름

```go
cmd.SysProcAttr = &syscall.SysProcAttr{
    Cloneflags: syscall.CLONE_NEWPID,
}

```

clone() 시스템콜을 CLONE_NEWPID 옵션을 켜서 호출함으로써 프로세스 생성 -> 새로운 pid namespace 생성

> 기존 TestStop에서 테스트 실패 발생
>
> PID namespace의 init(PID 1) 에게는 핸들러르 설치하지 않은 시그널은 배달하지 않음
> 부모 ns에서 오는 SIGKILL/SIGSTOP만 강제 배달
>
> 기존 테스트에서 stop 후에도 프로세스가 살아있지 않음 -> SIGKILL은 정상적으로 배달됨

## 배운 점

## 남은 의문


