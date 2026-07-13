# 네임스페이스

## 배경

Phase 1의 orphan 한계 + "컨테이너는 격리된 프로세스" 검증이 목적

## 실험

### unshare를 이용한 namespace 격리 확인 (사전 실험 — Step 1·2 예고편)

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

--mount-proc: 1. 새 mount ns 생성(호스트의 /proc을 망치지 않고 갈아끼우기 위한 보호막) 2. 그 안에서 `mount -t proc proc /proc` 으로 다시 마운트 - 이 새 procfs는 새 PID ns 기준으로 만들어짐

### /proc/<pid>/ns/ 링크의 inode 비교 (Step 1 → Step 2 변화 확인)

호스트와 컨테이너의 ns 비교

```bash
readlink /proc/self/ns/mnt /proc/self/ns/pid                 # 호스트
# mnt:[4026531841]
# pid:[4026531836]
sudo ./mydocker run readlink /proc/self/ns/mnt /proc/self/ns/pid   # 컨테이너
# mnt:[4026532377]
# pid:[4026532378]
```

=> 이걸 활용해서 테스트

### 쌓이는 마운트 확인 (Step 2 검증)

```bash
# IN
echo "=== 호스트 ===" ; colima ssh -- cat /proc/self/mountinfo | grep " /proc " ; echo "=== 컨테이너 ===" ; colima ssh -- sudo /Users/chnn/IdeaProjects/my-docker/mydocker run cat /proc/self/mountinfo | grep " /proc "

# OUT
=== 호스트 ===
28 26 0:24 / /proc rw,nosuid,nodev,noexec,relatime shared:5 - proc proc rw
=== 컨테이너 ===
208 202 0:24 / /proc rw,nosuid,nodev,noexec,relatime - proc proc rw # 사본
277 208 0:42 / /proc rw,relatime - proc proc rw # 새로 마운트 한거 - parent id = 사본의 id
```

0:24, 0:42 - 마운트가 가리키는 파일시스템 인스턴스의 장치 번호
컨테이너는 하나가 더 있음 - 사본으로 물려받은 옛 항목(0:24) 위에 새 것(0:42)이 쌓임

### 마운트를 이용해 파일 격리 (Step 2 응용 실험)

```bash
# [호스트] 이미지 준비 — 양쪽 세계가 /를 공유하니 어디서 만들든 둘 다 보여요
sudo dd if=/dev/zero of=/root/tmp.img bs=1M count=10   # 10MB 빈 파일
sudo mkfs.ext4 /root/tmp.img                            # ext4 포맷

# [컨테이너] 인터랙티브로 들어가서 마운트 — 처음으로 컨테이너 안에서 셸을 살아있게 써봅니다
sudo ./mydocker run sh
  mount -o loop /root/tmp.img /tmp        # -o loop: loop 장치 어댑터 자동 장착
  findmnt /tmp                             # ← 컨테이너 대응표에 새 항목: /tmp → ext4, source=/dev/loop0
  touch /tmp/inside-container
  ls /tmp                                  # inside-container, lost+found
  # 이 셸 열어둔 채로...

# [호스트, 다른 터미널에서]
ls /tmp                                    # inside-container 없음!
findmnt /tmp                               # 호스트 대응표는 그대로
```

마운트 테이블을 따로 가지고 있으니까 컨테이너에서 새로운 파일시스템이나 소스를 마운트하면 호스트에서의 마운트 테이블과 마운트 정보가 달라지니까, 즉 해당 디렉토리가 연결되는 소스와 파일시스템이 달라지니까 호스트에서는 컨테이너에서 해당 디렉토리를 보는 것과 다른 것을 보게 됨

## 구현

### SysProcAttr (Step 1)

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
> PID namespace의 init(PID 1) 에게는 핸들러를 설치하지 않은 시그널은 배달하지 않음
> 부모 ns에서 오는 SIGKILL/SIGSTOP만 강제 배달
>
> `sleep`이 PID 1이 되면서 SIGTERM이 배달되지 않아서 10초 유예 이후 SIGKILL로 죽음
> 
> 기존 테스트에서 stop 후에도 프로세스가 살아있지 않음 -> SIGKILL은 정상적으로 배달됨

=> Phase 1 에서 orphan은 SIGKILL을 통해서 죽이지 못했던 한계 해결 - PID 1이 죽으면 커널이 ns 전체를 몰살시켜서 해결됨

### mydocker init (Step 2)

Step1까지는 pid namespace만 새로 만들어줌.

이제 mount namespace도 새로 만들어줘야 함

근데 CLONE_NEWNS 옵션을 통해 새로운 mount namespace를 만들어줘도 그것만으로는 부족

- 예를 들어 ps 명령어는 실제 커널에 프로세스 상태를 확인하는게 아닌 /proc 하위의 파일을 읽는 거기 때문에 컨테이너는 자기 자신의 pid를 1로 보더라도, ps 결과에서는 자기 자신의 pid가 1로 나오지 않고 호스트에서와 동일하게 나온다.
- 그래서 /proc (가상파일시스템) 자체를 다시 마운트해야한다. 

마운트 한 다음에 입력된 사용자 명령을 실행하면 된다.

그렇다면 마운트 시점은?

- 기존: mydocker run 프로세스에서 사용자 명령 프로세스를 생성 (exec.Command()로 exec.Cmd를 생성해서 Start, Wait)
- 새 버전: 사용자 명령이 실행되기 전에, 그리고 mydocker run 프로세스에서 생성한 새로운 프로세스, 즉 자신의 pid namespace, mount namespace가 호스트와 별개로 새로 생긴 프로세스에서 마운트 해야 함.

=> **사용자 명령이 실행되기 전에 mydocker가 컨트롤 하는 부분이 있어야 함**
=> **mydocker init 명령어를 만든다. -> mydocker run에서 mydocker init 프로세스를 실행하고 여기서 마운트 한 다음에 사용자 명령 프로그램으로 갈아끼운다.(여기서 fork()로 프로세스를 다시 생성 금지 -> pid가 2가 됨) (exec() 사용)**

- 주의할 점: 개별 마운트(마운트 테이블의 항목 하나하나)의 전파타입이 기본적으로 shared로 설정되어있어서 (systemd가 부팅할 때 그렇게 설정함) 호스트의 마운트 테이블을 복사해서 컨테이너에서 줘도 컨테이너에서 마운트한 정보가 호스트에도 영향을 미침 -> 사본의 모든 마운트를 private으로 바꿔 peer 그룹에서 탈퇴시킨다.
    ```go
	err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, "")
    ```
    여기서 Mount 는 마운트하는 게 아닌 target의 마운트 옵션 수정
    - MS_REC: recursive 하게 설정 -> "/" 하위의 경로들도 설정
    - MS_PRIVATE: shared 옵션을 끔
- 그 이후에 /proc 교체
    ```go
    err = syscall.Mount("proc", "/proc", "proc", 0, "")
    ```
- config 파일 저장은 mydocker run에서 해야됨
  - pid를 저장해야됨 -> mydocker init의 호스트에서의 pid를 알아야 stop 명령어에서 사용가능

기존의 코드에서 바뀌는 점은 buildCmd()에서 cmd 맨 처음 만드는 부분 -> cmd() 함수 리눅스 여부에 따라 다르게 구현

```go
// ns_linux.go
func cmd(rc *RunConfig) *exec.Cmd {
    initArgs := append([]string{"init", rc.Command}, rc.Args...)
    return exec.Command("/proc/self/exe", initArgs...)
}

// ns_other.go
func cmd(rc *RunConfig) *exec.Cmd {
    return exec.Command(rc.Command, rc.Args...)
}
```

**"`/proc/self/exe`"** - 읽는 프로세스 자신의 실행파일을 가리키는 매직 링크 - mydocker가 자기 자신을 다시 실행

## 배운 점

1. 마운트, 마운트 테이블, 마운트 네임스페이스
    - 마운트: **"이 디렉토리 아래는 이 파일시스템이 담당한다"**를 커널에 등록하는 행위
      - 여기서 이 디렉토리는 TARGET
      - 이 파일시스템은 FSTYPE
      - SOURCE는 실제 데이터가 저장된 장치, 이미지 파일, 원격 위치 또는 아예 없을 수 있음(proc, tmpfs 등)
    - 마운트 테이블: 그 등록들의 전체 목록. 커널이 모든 경로 해석 때 참조하는 경로 -> 파일 시스템 대응표
    - 마운트 네임스페이스: 이 대응표를 시스템 전역 하나가 아니라 세계별로 따로 갖게 하는 기능
      - 여기서 **"세계"**가 **"네임스페이스"** 자체를 뜻함
      - fork 하면 부모의 ns를 물려받고 CLONE_NEW를 켠 clone 또는 unshare 명령어로만 새 세계(네임스페이스)가 생긴다

2. 마운트는 쌓인다.
    - 어떤 디렉토리에 새로 마운트를 하면 기존 마운트 정보가 사라지는 것이 아님. 새로 마운트를 한 걸 unmount 하면 기존께 다시 나타남

3. peer 그룹
    - 마운트 사건을 서로 실시간 복제하는 마운트들의 모임
    - shared:5 - 5가 그룹 번호 - 같은 번호를 단 마운트들끼리 한 그룹
    - shared 상태인 마운트를 복사(새 mount ns 생성)하면 사본이 원본과 같은 그룹에 가입
    - 그룹원 아래에서 마운트/언마운트가 일어나면 커널이 다른 모든 그룹원 아래에 같은 사건을 재현
    - 존재 이유: 부팅 후에 usb나 디스크를 꽂았을 때 이미 존재하는 namespace들 안에서도 usb, 디스크가 보여야 함.
    - MS_PRIVATE = 그룹 탈퇴. MS_SLAVE = 호스트 -> 나는 ok 반대 방향은 안 보냄


## 남은 의문

- mydocker의 프로젝트 자체의 목적이 진짜 도커처럼 리눅스의 namespace, cgroup 기능을 쓰기 위한건데 굳이 맥에서도 문제없이 돌아가도록 코드를 짜는 의미가 있나? 리눅스 환경만 고려하면 안 되나? - 일단은 현재 유지. 리눅스용 코드가 많지 않고 코딩 자체를 맥에서 하기 때문에. 나중에 다시 고려 필요 

- 파일 격리는 아직 없음 - 컨테이너가 호스트 파일을 다 보고 쓸 수 있음