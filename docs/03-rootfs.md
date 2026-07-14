# rootfs

## 배경

Phase 2까지 pid/mount ns는 격리했지만 컨테이너가 호스트 파일을 다 보고 쓸 수 있었다 → 컨테이너만의 /가 필요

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
mount --make-rprivate /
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

이제 호스트로 가는 경로가 아예 사라짐 -> 진짜 격리됨

#### 5. 호스트 무결성 확인

```bash
# 다른 터미널에서
mount | grep alpine     # 아무것도 없으면 정상
```

unshare 안에서 한 mount는 호스트와 다른 mount namespace에서 한거기 때문에 호스트 VM에서는 안 떠야 됨

> 이전 chroot 잔재 확인됨
>
> unshare 안에서 한거였다면 mount --bind 한것도 나왔어야 했는데 .../proc 하나만 나옴

#### 6. 퇴장

원래 터미널에서 exit 하면 pid 1(bash)이 죽으면서 namespace 전체가 소멸하고, 그 안의 mount들도 커널이 알아서 회수.

#### pivot_root 손 실험 중 사고

1. bash hash 캐시: pivot 직후 ls 했더니 `bash: /usr/bin/ls: No such file or directory.`. bash가 pivot 전에 외워둔 경로로 exec을 시도해서 실패 -> `hash -r`로 해결
2. busybox umount: busybox의 umount가 바로 umount 시스템콜 호출하지 않고 /proc 으로 마운트 정보를 확인하고 시스템콜 호출 - /proc가 마운트 전이라면 오류 발생

### 구현 이후 마지막 직접 확인

```bash
sudo ./mydocker run --rootfs /home/chnn.guest/alpine-rootfs /bin/sh

ls /
ps
cat /etc/os-release
```

## 구현

--rootfs <경로>에서 경로 조건

- 커널에서 강제
  - 존재하는 디렉토리여야 함 - 파일이면 bind 실패
  - put_old를 만들어야 하니 쓰기 가능한 파일시스템이어야 함 - put_old는 기존(old) root 마운트가 밀려날 자리
  - / 자체는 안 됨
  - put_old는 new_root 하위여야 함
  - mount point 여야 하지만 mydocker 프로그램에서 해주는 거라 사용자가 지켜야 할 부분은 아님
- 성공은 하지만 이걸 지켜야 컨테이너로서 의미가 있는 것들
  - 실행할 명령의 바이너리 + 그 라이브러리가 안에 있어야 함 - /bin/sh 같은게 없으면 sh 를 못 찾아서 실패
  - 빈 /proc 디렉토리가 있을 것 - 우리 init이 proc을 마운트하기 위해서 필요
  - 한 마디로 **"부팅 가능한 미니 리눅스 세계처럼 생긴 디렉토리"**여야 함 (이게 이미지로 연결되는 듯?)

-	mkdir -p /proc 하는게 낫지 않나?
  - 인자로 들어온 rootfs에 /proc이 있어야 한다는 조건을 덮어버림
  - rootfs에 쓰기 부작용이 있음

- init \<rootfs\> : 고정 위치 인자로 rootfs 옵션 전달
  - 사용자가 전달하는 명령어가 아니라서 mydocker run 과 같은 다른 사용자 명령 옵션과의 일관성이 굳이 필요하지 않고
  - initCommand()에서 파싱하기 편함

- initCommand()
  1. 전파 차단 - pivot_root 시스템콜의 조건, Phase 2 에서도 한 거
  2. rootfs self bind
  3. mkdir oldroot
  4. pivot_root
  5. cd / - oldroot의 경로를 바뀐 root 기준으로 변경해야 함
  6. umount oldroot
  7. rm oldroot
  8. /proc 교체

- absRootfs()에서 rootfs가 "" 일 때 현재 워킹 디렉토리를 리턴하는 문제가 있었음
  - 빈 문자열을 리턴해서 init 프로세스에도 "" 그대로 전달되도록 함

## 테스트

- 컨테이너에서 /etc/os-release 확인 - Alpine이어야 함
- /proc/mounts 확인 - mount point는 / 와 /proc 둘 뿐임을 확인
- ps 확인 - 호스트 프로세스(systemd)가 안 보이는 지, PID 1 은 보이는지(/proc이 마운트 되어있어야 보임) 확인
- 존재하지 않는 rootfs 경로 또는 주어지지 않는 rootfs 인자 확인

굳이 /bin/sh 프로세스를 거쳐서 cat, ps 하는 이유..?

1. ROADMAP에서 phase3 목표가 `mydocker run --rootfs alpine-rootfs /bin/sh`. sh가 컨테이너의 pid 1이 되는 형태 - 진짜 도커에서 이미지 기본 명령이 sh인 것과 같은 모양
2. 맨몸 cat은 init의 LookPath가 PATH에서 찾아야 하는데 PATH는 호스트에서 새어 들어온 환경변수

- sh -c "ps" 최적화로 인한 테스트 실패
  - sh 자체가 명령어 하나만 받으면 fork() 하지 않고 실행하는 최적화를 하는 경우가 있고 이 경우 ps의 결과로 pid 1이 sh가 아닌 ps가 뜨게 됨
  - "ps; exit 0"로 fork() 강제

- polite stop test에서 실패하는 경우가 있었음
  - pid 1인 프로세스는 따로 sigterm 핸들러를 등록하지 않으면 커널이 sigterm 배달 안 함
  - 그래서 trap 설치로 핸들러를 등록하는데 등록하기 전에 stop 명령으로 인해 시그널을 무시하고 10초 유예후에 sigkill로 죽게 되는 경우가 발생함
  - trap 설치가 완료되기를 기다렸다가 stop 명령어 실행 ($HOME/ready 파일 확인을 통해 확인)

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

프로세스에서 절대경로를 읽을 때 실제 시스템 전체의 루트부터 읽는게 아니라 프로세스별로 정해진 root부터 읽는다 - 격리는 아님

> chroot는 pwd를 안 바꿔서, 감옥 안에서 (chroot 안에서) 한 번 더 chroot 하면 pwd가 새 root 바깥이 되고 이 상태에서 cd .. 를 막을 수 없어서 첫 chroot에서의 root 바깥으로 이동 가능

위의 fs_struct는 fork 할 때 자식에 복사돼서 exec 후에도 유지

### 이미지 속 /proc

- 이미지는 파일인데 /proc은 파일이 아님. procfs는 실체가 없는 가상 파일시스템 -> 이미지에는 빈 디렉토리로 들어있을 수 밖에 없음
- 그렇다면 마운트 정보가 파일로 저장될 수 있나?
  - mount 자체는 커널 메모리의 런타임 상태(mount namespace별 mount table)라서 재부팅하면 증발
    - `/etc/fstab` - "부팅할 때 이걸 마운트해라" 라는 레시피 파일. systemd가 부팅 때 읽고 mount를 수행
    - `/proc/mounts` - 반대로 커널이 라이브 mount table을 파일처럼 노출해주는 것 (물론 procfs니까 실체는 없음)
  - 진짜 도커에서는 컨테이너 시작때마다 runc가 systemd 처럼 mount를 수행해주기 때문

### pivot_root

참조: [pivot_root man 페이지](https://man7.org/linux/man-pages/man2/pivot_root.2.html)

```c
int syscall(SYS_pivot_root, const char *new_root, const char *put_old);
```

> c lib에 wrapper 없음

- chroot vs pivot_root
  - todo

- EINVAL 조건
  - new_root가 mount point 여야 함 - self bind
  - put_old는 new_root의 하위여야 함
  - 현재 root 마운트가 shared propagation이면 안 됨 - phase 2 에서 진행한 mount MS_PRIVATE

- 커널에서의 동작 원리
  ```c
  struct mount {                    // "지도"의 노드 하나 - mount 항목
    struct mount *mnt_parent;       // 부모 마운트 - 트리 구조
    struct dentry *mnt_mountpoint;  // 부모의 어느 디렉토리에 붙었는지
    struct vfsmount mnt;            // 공개 부분
    struct list_head mnt_mounts;    // 자식 마운트 목록
    struct mnt_namespace *mnt_ns;   // 소속 namespace
  }

  struct vfsmount {
    struct dentry *mnt_root;        // 이 마운트가 제공하는 서브트리의 "루트" dentry
    struct super_block *mnt_sb;     // 실물 파일시스템 (ext4 인스턴스, procfs 인스턴스)
  }
  ```
  - mount 명령의 한 줄 = `struct mount` 하나
  - `mnt_parent`, `mnt_mounts` -> 트리를 이루고 있음 (지도, 마운트 테이블, 마운트 트리)
  - `mnt_mountpoint` - mount point
  - `mount->mnt_mountpoint`랑 `vfsmount->mnt_root`의 차이?
    - 
  - 파일시스템 하나하나를 인스턴스라고 표현하는 것의 의미 - 생성할 때마다 생기는 suber_block을 의미?

  ```c
  SYSCALL_DEFINE2(pivot_root, new_root, put_old)
  {
      // 1. 경로 해석
      struct path new = path_lookup(new_root);
      struct path old = path_lookup(put_old);
      struct path root = current->fs->root;     // 호출자의 root

      // 2. 검증
      // new_root는 mount point 여야 함
      // new.dentry가 new의 mount 정보에서 mnt_root가 같아야 됨
      /**
       * 실제 커널 소스
       * 
      */
      if (new.dentry != new.mnt->mnt_root)
        return -EINVAL;
      
      // old가 new의 하위여야 함
      /**
       * 실제 커널 소스
       * make sure we can reach put_old from new_root
       * if (!is_path_reachable(old_mnt, old_mp.mp->m_dentry, new))
		   * return -EINVAL;
      */
      if (!is_path_reachable(old, &new))
        return -EINVAL;
      
      // make-rprivate가 선행조건인 이유
      // shared 마운트의 detach/attach는 peer들에게 전파해야 하는데,
      // root 교체 같은 수술을 전파하는 건 재앙이라 커널이 그냥 거부
      /**
       * 실제 커널 소스
       * if (IS_MNT_SHARED(old_mnt) ||
		   * IS_MNT_SHARED(ex_parent) ||
       * IS_MNT_SHARED(root_parent))
       * return -EINVAL;
      */
      if (IS_MNT_SHARED(root의 부모 || old || new의 부모))
        return -EINVAL;
      
      // 현재 루트를 pivot 금지인건가?
      /**
       * 실제 커널 소스
       * if (new_mnt == root_mnt || old_mnt == root_mnt)
		   * return -EBUSY; // loop, on the same file system
      */
      /**
       * if (!mnt_has_parent(new_mnt))
		   * return -EINVAL; // absolute root
       */
      if (new_mnt == root_mnt)
        return -EINVAL;
      
      // 호출자의 root가 어떤 마운트의 루트가 아니면, 즉 chroot 감옥 안?에서는 거부
      // chroot는 root가 어떤 마운트의 루트가 아님 마운트 안 하고 그냥 root 포인터를 바꿨을 뿐
      // -> chroot를 하고 마운트를 했다면...??
      /**
       * 실제 커널 소스
       * if (!path_mounted(&root))
       * return -EINVAL; // not a mountpoint 
       * if (!mnt_has_parent(root_mnt))
       * return -EINVAL; // absolute root 
      */
      if (root.dentry != root.mnt->mnt_root)
        return -EINVAL;

      // 3. 수술: mount tree에서 노드 두 개의 부모/부착점 포인터 재배선
      // new_root 노드를 원래 부모에서 분리
      detach(new_mnt);
      
      // 현재 root 노드를 트리 꼭대기에서 분리
      detach(root_mnt);

      // old root -> put_old 자리로
      attach(root_mnt, at old.dentry, under old_mnt);

      // new_root -> 꼭대기로
      attach(new_mnt, at 옛 root가 있던 자리);

      // 4. 마무리: 전 프로세스 순회
      chroot_fs_refs(&root, &new)
  }
  ```
  - `detach()`
    - `umount_mnt(root_mnt);`

  - `attach()`
    - `attach_mnt(new_mnt, root_parent, root_mnt->mnt_mp);`
    - `attach_mnt(root_mnt, old_mnt, old_mp.mp);`

  - `chroot_fs_refs(&root, &new)`
    - 커널은 시스템의 모든 프로세스를 순회하면서 `fs->root`나 `fs->pwd`가 정확히 옛 root를 가리키는 프로세스를 찾아 새 root로 바꿔줌
    - pivot 한 프로세스와 같은 마운트 네임스페이스를 공유하는 프로세스만 해야하는거 맞나?


### mount --bind, mount point

주어진 경로를 탐색하다고 어떤 디렉토리에 도착했는데 **현재 mount namespace**에서 그 자리에 마운트가 걸려 있으면, 커널은 원래 디렉토리 내용 대신 마운트된 파일시스템의 "루트"로 건너뛴다.

예를 들면 /proc은 빈 디렉토리인데 마운트가 걸리는 순간 빈 디렉토리는 가려지고 procfs가 보인다.

어떤 디렉토리에 마운트가 걸려있는지에 대한 여부는 namespace에 따라 다름

- mount point
  - 마운트는 "어떤 파일시스템이 어느 위치에 접붙인다"는 것
  - 여기서 "어느 위치"가 mount point (디렉토리 위치)

- mount --bind SOURCE TARGET - 새 파일시스템 없이 mount table에 항목 추가하기
  - TARGET에 SOURCE를 접붙인다. 새 파일시스템은 없음

- bind mount는 같은 inode 실물을 공유하는 참조 추가일 뿐이다 — 그리고 이게 docker -v /호스트/경로:/컨테이너/경로 볼륨 마운트의 정체다.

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