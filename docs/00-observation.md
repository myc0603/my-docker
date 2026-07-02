# 컨테이너에 대해서

## 배경

"컨테이너 = 작은 VM" 이라는 흔한 오해를 깨고, 실제로 뭔지 관찰하기 위해.

## 배운 점

컨테이너 = 그냥 일반 프로세스 + namespace + cgroup

- namespace
    - 다른 프로세스와 격리
    - 어떤 종류의 "시스템 자원"을 바라보는 독립적인 view
    - pid, net, mnt, uts 등등
    - pid namespace 계층적
      - 같은 프로세스가 컨테이너 안에서는 PID 1, VM에선 큰 번호. 부모(VM)는 자식을 보지만, 자식(컨테이너)는 부모를 못 봄
      - 커널이 namespace 별로 pid 부여

- cgroup
    - 자원 제한

### 도커의 구조

- 기본적으로 linux가 제공하는 namespace, cgroup 기능을 사용하기 때문에 linux 환경 또는 linux VM 위에서 실행될 수 있음
  - dockerd라는 데몬이 실행되는 곳이 linux 환경이어야 함 -> docker CLI를 통해서 명령어를 보내면 그걸 수행하는 데몬, docker context는 어느 데몬에게 명령어 보낼지 설정

- dockerd는 linux 환경에서 실행됨. 그래서 맥에서는 VM 안에서 돌아감
  - docker-desktop을 통해 도커를 사용할 때 쓰이는 기본 vm이 있음 (desktop-linux)
  - 이번 프로젝트에서 colima를 씀. colima vm 내부에서 돌아가는 dockerd 프로세스가 따로 생김

- docker CLI는 맥에 있을 수도 있고, vm에 있을 수도 있음
  - 어느 CLI를 쓰든 같은 dockerd 데몬 사용

- 명령의 흐름
    > docker CLI -> dockerd -> containerd -> containerd-shim -> runc -> 실제 프로세스

- pstree
    > systemd -> containerd-shim -> 컨테이너
    - shim이 systemd에 reparent됨으로써 dockerd가 죽어도 컨테이너는 살릴 수 있는 구조가 됨
    - `LiveRestore` 옵션으로 설정 가능 (기본값은 false)

## 실험

1. 컨테이너는 그냥 linux 프로세스 일뿐
    ```bash
    # 호스트에서 컨테이너의 프로세스 ID 확인
    docker inspect --format '... {{.State.Pid}} ...'

    # 호스트 VM에서 ps 명령어로 확인
    ## colima vm shell 진입
    colima ssh

    ## PID 확인
    ps aux | grep sleep

    # 컨테이너의 Namespace 확인
    ls -l /proc/<PID>/ns
    ```

    호스트 VM 입장에서는 컨테이너는 그냥 일반적인 프로세스일 뿐 - VM과 다른 개념
    다만 namespace가 일반 프로세스와 다르다는 것을 확인할 수 있음

    ```bash
    colima ssh

    # 컨테이너의 net namespace
    ls -l /proc/<PID>/ns/net

    # VM shell 자신의 net namespace
    ls -l /proc/self/ns/net

    # VM의 1번 프로세스의 net namespace
    ls -l /proc/1/ns/net
    ```

    컨테이너만 다른 것을 확인할 수 있음

2. 도커의 런타임 계층

    ```bash
    # ① 관련 프로세스들 확인
    ps -ef | grep -E "dockerd|containerd|shim|sleep" | grep -v grep

    # ② 계보(부모-자식)를 트리로 보기
    sudo pstree -sp $(pgrep -x sleep)
    ```

## 남은 의문

- cgroup에 대해서는 확인 아직 안 함
- runc가 어떻게 namespace/cgroup 호출?
- 컨테이너의 이미지란??