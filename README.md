# Container Lab

Linux 컨테이너 기술을 깊이 이해하기 위해 Docker를 단계적으로 구현하는 학습 프로젝트

---

## Project Goal

이 프로젝트의 목표는 Docker Clone을 빠르게 만드는 것이 아니다.

목표는 다음을 깊이 이해하는 것이다.

- Process
- System Call
- Namespace
- Cgroup
- Filesystem
- Networking
- OverlayFS
- OCI Runtime
- Container Runtime
- Docker Architecture

최종 구현은 학습을 위한 수단으로 사용한다.

---

## Philosophy

항상 다음 순서를 따른다.

```text
Theory
↓
Experiment
↓
Implementation
↓
Documentation
```

구현보다 이해를 우선한다.

---

## Roadmap

### Phase 0

Docker Observation

Docker가 실제로 무엇을 하는지 관찰하고 분석한다.

---

### Phase 1

Process Manager

프로세스 실행 및 관리 구현

---

### Phase 2

PID Namespace

프로세스 격리 이해

---

### Phase 3

Root Filesystem Isolation

독립적인 Root Filesystem 제공

---

### Phase 4

Resource Isolation

cgroup 기반 CPU/Memory 제한

---

### Phase 5

Network Namespace

독립적인 네트워크 환경 제공

---

### Phase 6

OverlayFS

Docker 이미지 레이어 구조 이해

---

### Phase 7

OCI Image

이미지 포맷 및 Registry 통신 이해

---

## Technology

Language

- Go

선택 이유

- Docker 생태계가 Go 중심
- containerd가 Go로 작성됨
- 시스템 프로그래밍과 생산성의 균형
- 백엔드 및 인프라 역량 향상

---

## Project Structure

```text
container-lab/

├── README.md
├── CLAUDE.md
├── PROJECT_GUIDE.md
├── ROADMAP.md
│
├── docs/
│
├── experiments/
│
├── cmd/
│
└── internal/
```

---

## Documents

### Project Guide

프로젝트 전체 목표와 학습 방향

```text
PROJECT_GUIDE.md
```

### Roadmap

현재 진행 상황과 다음 목표

```text
ROADMAP.md
```

### Learning Notes

학습 정리 문서

```text
docs/
```

---

## Success Criteria

프로젝트 종료 시 다음 질문에 답할 수 있어야 한다.

- 컨테이너란 무엇인가?
- Docker는 실제로 무엇을 하는가?
- namespace는 무엇인가?
- cgroup은 무엇인가?
- Docker 이미지 레이어는 어떻게 동작하는가?
- containerd와 runc는 어떤 역할을 하는가?
- Kubernetes와 ECS는 실제로 무엇을 관리하는가?

구현보다 설명할 수 있는 능력을 더 중요하게 생각한다.