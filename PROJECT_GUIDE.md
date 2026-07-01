# MyDocker - 컨테이너 기술을 이해하기 위한 Docker 구현 프로젝트

## 프로젝트 목표

이 프로젝트의 목표는 Docker 클론을 빠르게 만드는 것이 아니다.

목표는 다음과 같다.

> Linux 프로세스, namespace, cgroup, 파일시스템, 네트워크를 직접 다루면서 컨테이너 기술을 깊이 이해하는 것

구현 결과물보다 다음 질문에 답할 수 있게 되는 것을 우선한다.

- 컨테이너란 무엇인가?
- Docker는 실제로 무엇을 하는가?
- Docker와 VM의 차이는 무엇인가?
- namespace는 왜 필요한가?
- cgroup은 무엇을 제한하는가?
- OverlayFS는 어떻게 이미지 레이어를 구현하는가?
- containerd와 runc는 어떤 역할을 하는가?
- Kubernetes와 ECS는 실제로 무엇을 관리하는가?

---

# 핵심 원칙

## 구현보다 이해 우선

코드를 먼저 작성하지 않는다.

항상 아래 순서를 따른다.

```text
이론
↓
실험
↓
구현
↓
정리
```

예시

```text
PID Namespace 학습

1. namespace 이론 학습
2. unshare 명령어 실험
3. Go 코드 구현
4. 학습 정리 문서 작성
```

---

## AI는 설명자 역할

AI는 구현 대행자가 아니다.

금지

- 전체 구현 요청
- 설명 없는 코드 복붙
- 프로젝트 전체 자동 생성

허용

- 설계 리뷰
- 커널 동작 설명
- 시스템콜 설명
- 코드 리뷰
- 디버깅
- 학습 방향 제안

---

## 실제 Linux 동작 기준

Docker 추상화보다 Linux 원리를 먼저 학습한다.

```text
Docker CLI
↓
dockerd
↓
containerd
↓
runc
↓
Linux Kernel
```

항상 가장 아래 계층까지 추적한다.

---

# 학습 목표

프로젝트 완료 후 아래 내용을 설명할 수 있어야 한다.

## 프로세스

- Process
- Thread
- PID
- Process Group
- Session
- fork()
- execve()
- wait()
- signal

---

## Namespace

- PID Namespace
- Mount Namespace
- UTS Namespace
- Network Namespace
- IPC Namespace
- User Namespace

---

## Filesystem

- Root Filesystem
- chroot
- pivot_root
- procfs
- sysfs
- tmpfs
- mount

---

## Resource Isolation

- cgroup v2
- memory.max
- cpu.max
- pids.max

---

## Container Runtime

- OCI Runtime
- runc
- containerd
- dockerd

---

## Image

- OCI Image
- Layer
- Manifest
- Registry API
- OverlayFS
- Copy-On-Write

---

## Network

- veth
- bridge
- NAT
- routing
- iptables
- network namespace

---

# 개발 언어

## Go 사용

선택 이유

```text
Docker 생태계가 Go 중심
containerd가 Go로 작성됨
시스템 프로그래밍 입문 난이도가 적절함
백엔드 및 인프라 학습에도 활용 가능
```

C 구현은 추후 선택 사항이다.

---

# 프로젝트 진행 방식

## Phase 0 - Docker 관찰

목표

```bash
docker run
docker exec
docker stop
docker logs
docker inspect
```

구현 없이 내부 동작 분석

### 학습 질문

- docker run은 실제로 무엇을 실행하는가?
- 프로세스는 어디서 생성되는가?
- PID는 누가 관리하는가?
- root filesystem은 어디서 오는가?
- 이미지 레이어는 어떻게 합쳐지는가?

---

## Phase 1 - Process Manager

목표

```bash
mydocker run echo hello
mydocker ps
mydocker stop
mydocker logs
```

### 학습

- os/exec
- signal
- stdout
- stderr
- pid
- goroutine
- channel

### 결과

프로세스 실행기 구현

---

## Phase 2 - PID Namespace

목표

```bash
mypid /bin/bash
```

컨테이너 내부에서

```bash
ps
```

실행 시

```text
PID 1
```

로 보이도록 구현

### 학습

- clone()
- unshare()
- namespace
- procfs

---

## Phase 3 - Root Filesystem 분리

목표

```bash
mydocker run \
  --rootfs alpine-rootfs \
  /bin/sh
```

### 학습

- mount namespace
- chroot
- pivot_root
- mount
- procfs

---

## Phase 4 - cgroup 적용

목표

```bash
mydocker run \
  --memory=128m \
  --cpu=1
```

### 학습

- cgroup v2
- memory.max
- cpu.max
- pids.max

---

## Phase 5 - Network Namespace

목표

컨테이너별 독립 네트워크 제공

### 학습

- veth pair
- Linux bridge
- NAT
- routing
- iptables

---

## Phase 6 - OverlayFS

목표

레이어 기반 파일시스템 구현

### 학습

- OverlayFS
- Copy-On-Write
- Union Filesystem

---

## Phase 7 - OCI Image

목표

```bash
mydocker pull
```

### 학습

- OCI Image Spec
- Manifest
- Layer
- Registry API

---

# 디렉토리 구조

```text
container-lab/

├── docs/
│   ├── 01-process.md
│   ├── 02-namespace.md
│   ├── 03-rootfs.md
│   ├── 04-cgroup.md
│   ├── 05-network.md
│   ├── 06-overlayfs.md
│   └── 07-image.md
│
├── cmd/
│
├── internal/
│   ├── process/
│   ├── namespace/
│   ├── rootfs/
│   ├── cgroup/
│   ├── network/
│   └── image/
│
├── experiments/
│   ├── namespace/
│   ├── cgroup/
│   └── network/
│
└── PROJECT_GUIDE.md
```

---

# 학습 문서 작성 규칙

각 Phase 완료 시 문서 작성

템플릿

```markdown
# 주제

## 배경

왜 필요한가

## 이론

핵심 개념

## 실험

실행 명령어

## 구현

구현 방법

## 배운 점

새롭게 이해한 내용

## 남은 의문

추가 탐구할 내용
```

---

# 추천 학습 자료

## Linux 기초

- OSTEP
- How Linux Works

## 컨테이너

- Docker Deep Dive

## Kernel 문서

- namespaces(7)
- cgroup-v2 documentation

## 실제 런타임

- runc
- containerd

---

# 최종 목표

최종 목표는 Docker Clone 제작 자체가 아니다.

다음 내용을 깊이 이해하는 것이다.

```text
프로세스
시스템콜
Namespace
Cgroup
Filesystem
Network
OverlayFS
OCI Runtime
Container Runtime
Docker Architecture
Kubernetes/ECS 내부 구조
```

구현 결과물은 학습을 위한 수단으로 사용한다.