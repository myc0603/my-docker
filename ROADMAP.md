# Container Lab Roadmap

> Linux 컨테이너 기술을 깊이 이해하기 위한 학습 및 구현 로드맵

---

# Current Status

## Current Phase

Phase 0 - Docker Observation

현재 구현은 시작하지 않는다.

우선 Docker와 컨테이너가 실제로 무엇인지 관찰하고 분석한다.

---

# Overall Progress

- [x] Phase 0 - Docker Observation
- [ ] Phase 1 - Process Manager
- [ ] Phase 2 - PID Namespace
- [ ] Phase 3 - Root Filesystem Isolation
- [ ] Phase 4 - Resource Isolation (cgroup)
- [ ] Phase 5 - Network Namespace
- [ ] Phase 6 - OverlayFS
- [ ] Phase 7 - OCI Image
- [ ] Phase 8 - Daemon (후보) — 상주 관리자. 01-process.md의 남은 의문(pid 재사용, name TOCTOU, 포그라운드 로그)이 여기서 풀림

---

# Phase 0 - Docker Observation

## Goal

Docker 사용법을 배우는 것이 아니라

Docker가 실제로 무엇을 하는지 관찰한다.

---

## Questions To Answer

### Container

- 컨테이너란 무엇인가?
- 컨테이너와 프로세스는 어떤 관계인가?
- 컨테이너와 가상머신은 어떻게 다른가?

### Docker

- docker run은 실제로 무엇을 실행하는가?
- dockerd는 어떤 역할을 하는가?
- containerd는 어떤 역할을 하는가?
- runc는 어떤 역할을 하는가?

### Filesystem

- 컨테이너 root filesystem은 어디서 오는가?
- Docker image는 어떻게 mount되는가?
- 이미지 레이어는 어떻게 합쳐지는가?

### Process

- 컨테이너 PID는 어디서 관리되는가?
- PID 1은 왜 특별한가?
- 컨테이너 종료는 어떻게 처리되는가?

---

## Experiments

### Basic

```bash
docker run ubuntu
docker exec
docker stop
docker logs
docker inspect
docker ps
```

### Process Inspection

```bash
docker top <container>
docker inspect <container>
```

### Filesystem Inspection

```bash
docker image inspect ubuntu
docker history ubuntu
```

---

## Expected Outcome

다음 문장을 스스로 설명할 수 있어야 한다.

> 컨테이너는 가상머신이 아니라 Linux 프로세스이며,
> namespace와 cgroup을 통해 격리된 실행 환경이다.

---

# Phase 1 - Process Manager

## Goal

프로세스 실행과 관리를 이해한다.

Docker 개념은 잠시 잊는다.

---

## Target Commands

```bash
mydocker run echo hello
mydocker ps
mydocker stop
mydocker logs
```

---

## Concepts

### Linux

- Process
- PID
- Process Group
- Session
- Signal

### Go

- os/exec
- goroutine
- channel
- context

---

## Deliverables

- 프로세스 실행
- 종료
- 로그 저장
- 상태 조회

---

# Phase 2 - PID Namespace

## Goal

프로세스 격리를 이해한다.

---

## Questions

- namespace란 무엇인가?
- PID namespace는 무엇을 분리하는가?
- 같은 프로세스가 왜 다른 PID로 보이는가?

---

## Experiments

```bash
unshare --pid
```

```bash
ps
```

```bash
cat /proc/self/status
```

---

## Deliverables

컨테이너 내부에서 PID 1 확인

---

# Phase 3 - Root Filesystem Isolation

## Goal

컨테이너만의 루트 파일시스템 제공

---

## Questions

- root filesystem은 무엇인가?
- chroot는 무엇인가?
- pivot_root는 왜 필요한가?
- mount namespace는 무엇인가?

---

## Experiments

```bash
chroot
mount
```

---

## Deliverables

```bash
mydocker run \
  --rootfs alpine-rootfs \
  /bin/sh
```

---

# Phase 4 - Resource Isolation

## Goal

CPU와 메모리 제한

---

## Questions

- cgroup은 무엇인가?
- namespace와 어떤 차이가 있는가?
- Docker memory limit은 어떻게 구현되는가?

---

## Experiments

```bash
cat /sys/fs/cgroup/*
```

---

## Deliverables

```bash
mydocker run \
  --memory=128m \
  --cpu=1
```

---

# Phase 5 - Network Namespace

## Goal

컨테이너별 독립 네트워크

---

## Questions

- 컨테이너 IP는 어디서 오는가?
- bridge는 무엇인가?
- NAT는 왜 필요한가?
- Docker 네트워크는 어떻게 동작하는가?

---

## Experiments

```bash
ip netns
ip link
ip route
```

---

## Deliverables

- 독립 네트워크 namespace
- veth pair
- bridge 연결

---

# Phase 6 - OverlayFS

## Goal

Docker 이미지 레이어 이해

---

## Questions

- Docker layer는 무엇인가?
- Copy-On-Write는 무엇인가?
- OverlayFS는 어떻게 동작하는가?

---

## Experiments

```bash
mount -t overlay
```

---

## Deliverables

레이어 파일시스템 구현

---

# Phase 7 - OCI Image

## Goal

이미지 포맷 이해

---

## Questions

- OCI Image는 무엇인가?
- Manifest는 무엇인가?
- Registry API는 어떻게 동작하는가?

---

## Deliverables

```bash
mydocker pull
```

---

# Open Questions

현재 해결되지 않은 질문

- 없음

---

# Learning Notes

중요한 깨달음이나 메모를 기록한다.

예시

- 컨테이너는 VM이 아니다.
- namespace는 리소스를 분리한다.
- cgroup은 리소스를 제한한다.
- PID 1은 특별한 signal 처리 규칙을 가진다.

---

# References

## Linux

- man 2 clone
- man 2 unshare
- man 7 namespaces

## Kernel Documentation

- cgroup v2
- procfs
- overlayfs

## OCI

- OCI Runtime Specification
- OCI Image Specification

## Books

- OSTEP
- How Linux Works
- Docker Deep Dive