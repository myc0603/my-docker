# rootfs

## 배경

## 실험

### rootfs 실물 준비 + chroot 체험

#### 0. alpine rootfs 실물 뽑기

```bash
cd ~
docker create alpine
# 컨테이너 id 출력

docker export <ID> -o alpine.tar
docker rm <ID>      # 이제 필요 없는 컨테이너 삭제

tar -tf alpine.tar | head -30
```

```
.dockerenv
bin/
bin/arch
bin/ash
bin/base64
bin/bbconfig
bin/busybox
bin/cat
bin/chattr
bin/chgrp
bin/chmod
bin/chown
bin/cp
bin/date
bin/dd
bin/df
...
```

가 출력됨 -> 그냥 리눅스 디렉토리 트리.

이미지의 정체가 그냥 "파일 묶음" 일 뿐

#### 1. VM 네이티브 디스크에 풀기 (VM 진입)

```bash
colima ssh

# VM 안에서:
mkdir -p ~/alpine-rootfs
sudo tar -xf /Users/chnn/alpine.tar -C ~/alpine-rootfs
ls ~/alpine-rootfs
```

#### 2. chroot 진입 (터미널 A, VM 안)

```bash
sudo chroot ~/alpine-rootfs /bin/sh

# 프롬프트가 바뀌면 안에서 하나씩:

ls /
# alpine-rootfs 자체가 root가 되어버린 것처럼 보임

cat /etc/os-release
# Alpine Linux가 뜸. 절대 경로 해석 기준이 바뀌었다는 직접 증거

echo $$
# 1이 아님. chroot는 root 포인터만 바꿈. PID namespace는 그대로

ps
# 비어있음. 새 rootfs에 /proc이 마운트 되어있지 않아서
```

위의 echo $$ 의 결과 (프로세스 ID) 를 가지고 다음을 확인해 볼 수 있음

```bash
sudo readlink /proc/5646/root
# /home/chnn.guest/alpine-rootfs
readlink /proc/self/root
# /
```

#### 3. chroot의 민낯: mount 격리 없음

```bash
# chroot 안에서
mount -t proc proc /proc
ps
```

ps 결과에 호스트 프로세스가 전부 보임 => chroot는 파일 경로만 가렸고, 프로세스 격리는 전혀 없다.

```bash
# 이제 다른 터미널 열고 colima ssh로 VM 들어가서
mount | grep alpine
# proc on /home/chnn.guest/alpine-rootfs/proc type proc (rw,relatime)
```

방금 chroot 안에서 한 마운트 확인 가능 -> mount table을 그대로 공유

```bash
# 기존 터미널, chroot 안에서
touch /hello-from-jail
```

다른 터미널 (colima VM)에서 ~/alpine-rootfs/hello-from-jail 파일 확인 가능

호스트 입장에서 그냥 평범한 디렉토리

#### 4. 정리

```bash
# chroot 빠져나오기
exit

sudo umount ~/alpine-rootfs/proc
mount | grep alpine # 아무것도 안 나오면 깨끗한 것
```

### pivot_root 셸에서 직접 해보기

> colima VM에서 진행

#### 1. 새 mount + pid namespace에서 셸 열기

```bash
sudo unshare --mount --pid --fork /bin/bash

echo $$ # -> 1 확인
```

#### 2. pivot_root 준비

```bash
mount --make-rprivate
mount --bind <ROOTFS> <ROOTFS>
cd <ROOTFS>
mkdir -p oldroot
```

- 1. Phase 2에서의 propagation 차단 - pivot_root는 root가 shared면 EINVAL이라 어차피 해야됨
- 2. pivot_root에서 new_root는 mount point 여야 하는 조건 충족을 위해서
- 3. old root가 밀려날 자리

#### 3. pivot_root - root 수술

```bash
pivot_root . oldroot
cd /

# 성공했으면
ls /            # alpine 트리 + oldroot
ls /oldroot     # 호스트의 루트가 보임
```

#### 4. old root를 지도(마운트 테이블)에서 삭제

```bash
mount -t proc proc /proc    # busybox umount가 /proc/mounts를 먼저 읽어서, proc을 먼저
ps                          # chroot와 달리 bash랑 ps뿐
umount -l /oldroot
ls /oldroot                 # 텅 빔
mount                       # 내용이 많이 없음
```

이제 호스트로 가능 경로가 아예 사라짐 -> 진짜 격리됨

#### 5. 호스트 무결성 확인

```bash
# 다른 터미널에서
mount | grep alpine     # 아무것도 없으면 정상
```

unshare 안에서 한 mount는 호스트와 다른 mount namespace에허 한거기 때문에 호스트 VM에서는 안 떠야 됨

> 이전 chroot 잔재 확인됨
>
> unshare 안에서 한거였다면 mount --bind 한것도 나왔어야 했는데 .../proc 하나만 나옴

#### 6. 퇴쟝

원래 터미널에서 exit 하면 pid 1(bash)이 죽으면서 namespace 전체가 소멸하고, 그 안의 mount들도 커널이 알아서 회수.

## 구현

--rootfs <경로>에서 경로 조건

- 커널에서 강제
  - 존재하는 디렉토리여야 함 - 파일이면 bind 실패
  - put_old를 만들어야 하니 쓰기 가능한 파일시스템이어야 함 - put_old는 pivot_root의 root를 둘 곳
  - / 자체는 안 됨
  - mount point 여야 하지만 mydocker 프로그램에서 해주는 거라 사용자가 지켜야 할 부분은 아님
- 성공은 하지만 이걸 지켜야 컨테이너로서 의미가 있는 것들
  - 실행할 명령의 바이너리 + 그 라이브러리가 안에 있어야 함 - /bin/sh 같은게 없으면 sh 를 못 찾아서 실패
  - 빈 /proc 디렉토리가 있을 것 - 우리 init이 proc을 마운트하기 위해서 필요 -> 없으면 그냥 만들면 될 듯?
  - 한 마디로 **"한 마디로 부팅 가능한 미니 리눅스 세계처럼 생긴 디렉토리"**여야 함 (이게 이미지로 연결되는 듯?)

## 테스트

- 컨테이너에서 /etc/os-release 확인 - Alpine이어야 함
- /proc/mounts 확인 - mount point는 / 와 /proc 둘 뿐임을 확인
- ps 확인 - 호스트 프로세스(systemd)가 안 보이는 지, PID 1 은 보이는지(/proc이 마운트 되어있어야 보임) 확인
- 존재하지 않는 rootfs 경로 또는 주어지지 않는 rootfs 인자 확인

굳이 /bin/sh 프로세스를 거쳐서 cat, ps 하는 이유..?

1. ROADMAP에서 phase3 목표가 `mydocker run --rootfs alpine-rootfs /bin/sh`. sh가 컨테이너의 pid 1이 되는 형태 - 진짜 도커에서 이미지 기본 명령이 sh인 것과 같은 모양
2. 맨몸 cat은 init의 LookPath가 PATH에서 찾아야 하는데 PATH는 호스트에서 새어 들어온 환경변수

## 배운 점

### chroot 명령어

참조: [chroot man 페이지](https://man7.org/linux/man-pages/man2/chroot.2.html)

```c
int chroot(const char *path);
```

```c
// 커널 소스
struct task_struct {          // 프로세스 하나당 하나
    struct fs_struct *fs;     // 경로 해석 문맥
    struct nsproxy *nsproxy;  // 소속 namespace들 (mount ns 포함)
};

struct fs_struct {
    struct path root;         // 절대 경로("/...")의 시작점
    struct path pwd;          // 상대 경로의 시작점
};

struct path {
    struct vfsmount *mnt;     // 어느 마운트의
    struct dentry *dentry;    // 어느 디렉토리인지
};
```

`current->fs->root = 인자로 받은 path`

프로세스에서 절대경로를 읽을 때 실제 시스템 전체의 루트부터 읽는게 아니라 프로세스벼로 정해진 root부터 읽는다 - 격리는 아님

위의 fs_struct는 fork 할 때 자식에 복사돼서 exec 후에도 유지

### 이미지 속 /proc

- 이미지는 파일인데 /proc은 파일이 아님. procfs는 실체가 없는 가상 파일시스템 -> 이미지에는 빈 디렉토리로 들어있을 수 밖에 없음
- 그렇다면 마운트 정보가 파일로 저장될 수 있나?
  - mount 자체는 커널 메모리의 런타임 상태(mount namespace별 mount table)라서 재부팅하면 증발
    - `/etc/fstab` - "부팅할 때 이걸 마운트해라" 라는 레시피 파일. systemd가 부팅 때 읽고 mount를 수행
    - `/proc/mounts` - 반대로 커널이 라이브 mount table을 파일처럼 노출해주는 것 (물론 procfs니까 실체는 없음)
  - 진짜 도커에서는 컨테이너 시작때마다 runc가 systemd 처럼 mount를 수행해주기 때문

### mount --bind, mount point

주어진 경로를 탐색하다고 어떤 디렉토리에 도착했는데 **현재 mount namespace**에서 그 자리에 마운트가 걸려 있으면, 커널은 원래 디렉토리 내용 대신 마운트된 파일시스템의 "루트"로 건너뛴다.

예를 들면 /proc은 빈 디렉토리인데 마운트가 걸리는 순간 빈 디렉토리는 가려지고 procfs가 보인다.

어떤 디렉토리에 마운트가 걸려있는지에 대한 여부는 namespace에 따라 다름

- mount point
  - 마운트는 "어떤 파일시스템이 어느 위치에 접붙인다"는 것
  - 여기서 "어느 위치"가 mount point (디렉토리 위치)

- mount --bind SOURCE TARGET - 새 파일시스템 없이 mount table에 항목 추가하기
  - TARGET에 SOURCE를 접붙인다. 새 파일시스템은 없음

## 남은 의문

- 환경변수도 호스트와 독립적으로 정해져야 할 듯

- 왜 mydocker가 rootfs를 알아서 안 만들어주나?
  - 빈 디렉토리를 만들고 그 안에 "부팅 가능한 미니 리눅스 세계"라는 내용물이 들어있어야 함
  - 진짜 도커에서 docker run alpine 할 때 alpine이라는 이미지 인자가 mydocker의 현재 phase에서는 --rootfs.
  - 진짜 도커가 이미지를 받듯이 mydocker도 내용물이 들어가있는 디렉토리 위치를 받는 것일 뿐
- 현재 Phase 까진 호스트에서 컨테이너 데이터에 접근 가능
  - 컨테이너에서 rootfs를 셀프 바인드
  - 마운트할 때의 소스가 호스트에서 볼 수 있는 디렉토리이기 때문에 호스트에서도 컨테이너 루트에 그대로 접근 가능
  - 보는 것도 달라지게 하려면 새로 마운트해야 함 - overlayfs/image완 관련
    - 읽기는 공유된 이미지 레이어, 쓰기는 컨테이너 전용 레이어