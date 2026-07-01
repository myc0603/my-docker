# Container Lab

## Project Purpose

This project is not about building a Docker clone as quickly as possible.

The primary goal is to deeply understand Linux container technologies by implementing them step by step.

The final implementation is only a learning tool.

Success is defined by being able to explain:

- What a container is
- How Docker works internally
- How namespaces work
- How cgroups work
- How container runtimes work
- How container networking works
- How OCI images work

---

## Development Philosophy

Understanding is more important than implementation.

Always follow:

Theory
→ Experiment
→ Implementation
→ Documentation

Implementation should never come before understanding.

---

## AI Assistant Rules

When assisting this project:

1. Explain Linux internals before showing code.
2. Prefer system call explanations over Docker abstractions.
3. Explain why something exists before explaining how it works.
4. Suggest experiments before implementation.
5. Review designs rather than generating entire solutions.
6. Encourage incremental development.
7. Prioritize kernel behavior and runtime behavior.
8. Use official Linux documentation and OCI specifications whenever possible.

Avoid:

- Generating complete project implementations
- Providing large unexplained code dumps
- Skipping theory and jumping directly to code

---

## Project Roadmap

The project progresses in the following order.

### Phase 0

Docker Observation

Goal:

Observe and analyze:

- docker run
- docker exec
- docker stop
- docker logs
- docker inspect

No implementation.

---

### Phase 1

Process Manager

Goal:

Implement:

- run
- stop
- ps
- logs

Focus:

- process lifecycle
- signals
- stdout/stderr
- pid management

---

### Phase 2

PID Namespace

Goal:

Understand process isolation.

Focus:

- clone()
- unshare()
- procfs

---

### Phase 3

Root Filesystem Isolation

Goal:

Provide an isolated root filesystem.

Focus:

- mount namespace
- chroot
- pivot_root
- procfs

---

### Phase 4

Resource Isolation

Goal:

Limit CPU, memory and process count.

Focus:

- cgroup v2
- memory.max
- cpu.max
- pids.max

---

### Phase 5

Network Namespace

Goal:

Provide isolated networking.

Focus:

- veth pair
- bridge
- routing
- NAT
- iptables

---

### Phase 6

OverlayFS

Goal:

Understand image layers.

Focus:

- union filesystem
- copy-on-write
- overlayfs

---

### Phase 7

OCI Image

Goal:

Understand image format and registry communication.

Focus:

- OCI image specification
- manifest
- layers
- registry API

---

## Technology Choice

Language:

Go

Reasons:

- Docker ecosystem uses Go
- containerd is written in Go
- Good balance between low-level access and productivity
- Useful backend and infrastructure experience

---

## Documentation Requirement

Every completed phase must include documentation.

Documentation should contain:

- Background
- Theory
- Experiment
- Implementation
- Lessons Learned
- Open Questions

Documentation is considered part of the implementation.