#!/usr/bin/env bash
# ============================================================
#  构建环境自检（dev 线，纯诊断、不改行为）
#
#  为什么需要：dev 线反复碎在「执行环境里到底有什么」这个假设上
#  （#130 useDocker / #132 dind 白名单 / #134 docker→podman / #138 引擎探测 /
#    #142 自托管节点无引擎 / #144 容器内装引擎起不来 / #151 nsenter 借宿主机），
#  每次都靠失败日志反推，代价是一轮构建。
#  本脚本把**事实**一次性打印出来，让下一次诊断不用再猜。
#
#  ── DEV 线的官方形态（2026-09-19 起：节点直连）──────────────
#  CNB 官方文档《构建节点》「限制」原文：
#    「自定义 Runner 默认不开启 Docker 能力，**构建脚本直接运行在宿主机上**，
#      因此：runner.cpus 配置无效（资源限额由 Docker cgroups 实现）；
#      不能使用基于 Docker 镜像的构建环境（pipeline.docker.image 等不会生效）；
#      OverlayFS 不可用，秒级克隆会自动降级为普通 git clone。」
#  即：dev job **不声明** `services` / `docker.image`，docker 命令就是
#  **节点自己的 docker**（scripts/cnb/build-binaries.sh 的 MODE=docker 分支
#  负责探测 + 探活 + 明确报错；门禁侧由 scripts/cnb/host-engine.sh 解析）。
#  ⚠️ 两条被删除的旧路径（不要回退）：
#    · nsenter 借宿主机命名空间（scripts/cnb/host-docker-env.sh）：该方案要求平台把
#      宿主机根目录挂进任务容器，实测不存在 /host，必然失败；脚本已删除；
#    · 缺引擎就用包管理器装：宿主机直跑时装包等于**污染构建节点**，且装出的 dockerd
#      起不来（无 NET_ADMIN / overlay 权限，ISSUE #144 实测）；逻辑已删除。
#
#  ── 本脚本打印哪几类事实 ────────────────────────────────────
#    · **脚本跑在宿主机还是容器里**（/.dockerenv、/proc/1/cgroup、hostname）——
#      这是判断「docker 该不该直接可用」的关键前提；
#    · docker CLI / dockerd 版本与 `docker info` 摘要；
#    · /var/run/docker.sock 的存在性与**可写性**，以及当前用户与所属组；
#    · 其它引擎 CLI（podman / nerdctl / buildah / ctr / skopeo）与常见安装路径；
#    · go / node / pnpm 工具链事实（门禁/构建都用容器跑，这里只记录）；
#    · 包管理器（apk / apt-get / dnf / yum）事实（**仅记录**：本仓库已移除
#      任何自动装包逻辑，不再根据它做任何动作）。
#
#  ⚠️ 本脚本只做探测：**任何一项缺失都不失败**（exit 0），
#     生产性校验由后续构建 stage（build-binaries.sh / host-engine.sh）负责。
# ============================================================
set -u

log() { printf '[prepare-diag] %s\n' "$*"; }

# ------------------------------------------------------------
# 0. 宿主 / 容器判定（官方形态的关键前提）
# ------------------------------------------------------------
log "---- 宿主 / 容器判定（决定 docker 是否应直接可用）----"
log "系统：$(uname -srm)"
log "hostname：$(hostname 2>/dev/null || echo '<未知>')"
log "当前用户：uid=$(id -u 2>/dev/null || echo '?') user=$(id -un 2>/dev/null || echo '?') 组=$(id -nG 2>/dev/null || echo '?')"
if [ -f /.dockerenv ]; then
	log "容器标志：/.dockerenv 存在 → 当前很可能运行在容器里"
else
	log "容器标志：/.dockerenv 不存在"
fi
if [ -r /proc/1/cgroup ]; then
	log "PID 1 cgroup（前 3 行）：$(head -3 /proc/1/cgroup 2>/dev/null | tr '\n' ' ')"
else
	log "PID 1 cgroup：不可读"
fi
if [ -r /proc/1/comm ]; then
	log "PID 1 进程：$(head -1 /proc/1/comm 2>/dev/null)"
fi
log "官方口径（CNB 文档《构建节点》）：自定义 Runner 的构建脚本直接运行在宿主机上、"
log "  平台不注入 Docker 环境；因此本机若 dockerd 在运行，docker 命令就应当直接可用。"

# ------------------------------------------------------------
# 1. docker 直连事实（核心）
# ------------------------------------------------------------
log "---- docker 直连事实 ----"
log "ENV 探测：DOCKER_HOST=${DOCKER_HOST:-<空>} DOCKER_BUILDKIT=${DOCKER_BUILDKIT:-<空>}"
if [ -S /var/run/docker.sock ]; then
	log "socket：/var/run/docker.sock 存在（-S）"
	if [ -w /var/run/docker.sock ]; then
		log "socket：/var/run/docker.sock **可写**（-w）→ 当前用户应能直接调用 docker"
	else
		log "socket：/var/run/docker.sock **不可写**（-w 失败）→ 当前用户可能不在 docker 组，docker info 会失败"
	fi
else
	log "socket：未发现 /var/run/docker.sock → docker CLI 必然不可用（dockerd 未运行或 socket 路径不同）"
fi
for sock in /run/docker.sock /var/run/docker.sock.raw; do
	[ -S "$sock" ] && log "socket（其它路径）：$sock 存在"
done

DOCKER_BIN="/usr/bin/docker"
log "硬编码基准：$DOCKER_BIN 存在：$([ -e "$DOCKER_BIN" ] && echo yes || echo no)；可执行：$([ -x "$DOCKER_BIN" ] && echo yes || echo no)"
for candidate in /usr/bin/docker /usr/local/bin/docker /snap/bin/docker; do
	[ -e "$candidate" ] && log "docker CLI 路径：$candidate（可执行：$([ -x "$candidate" ] && echo yes || echo no)）"
done
if command -v docker >/dev/null 2>&1; then
	log "docker CLI（PATH）：$(command -v docker) → $(docker --version 2>/dev/null || echo '版本读取失败')"
else
	log "docker CLI（PATH）：未找到"
fi
if command -v pgrep >/dev/null 2>&1 && pgrep -x dockerd >/dev/null 2>&1; then
	log "dockerd 进程：正在运行"
else
	log "dockerd 进程：未检测到（pgrep -x dockerd 未命中，或系统没有 pgrep）"
fi

# docker version / info：直连可用性的最终判据（失败只记录，不影响本脚本退出码）
_DOCKER_FOR_PROBE=""
if [ -x "$DOCKER_BIN" ]; then
	_DOCKER_FOR_PROBE="$DOCKER_BIN"
elif command -v docker >/dev/null 2>&1; then
	_DOCKER_FOR_PROBE="$(command -v docker)"
fi
if [ -n "$_DOCKER_FOR_PROBE" ]; then
	_sv="$("$_DOCKER_FOR_PROBE" version --format '{{.Server.Version}}' 2>/dev/null | head -1 | tr -d '[:space:]')"
	if [ -n "$_sv" ]; then
		log "docker version：Server 版本 = $_sv（✅ 节点 docker 可用）"
	else
		log "docker version：读不到 Server 版本（❌ 构建 stage 会在探活处明确报错，见下方 info 输出）"
	fi
	log "docker info 摘要（前 25 行）："
	"$_DOCKER_FOR_PROBE" info 2>&1 | sed -n '1,25p' | sed 's/^/  /' || true
else
	log "docker version/info：跳过（本机没有任何 docker CLI）"
fi

# ------------------------------------------------------------
# 1.5 磁盘事实（ISSUE #199）
#
#  为什么单列一节：节点盘满时线上表现**完全不像磁盘问题** ——
#  日志里是一堆 Go 编译错误，
#    `compile: writing output: write $WORK/bNNN/_pkg_.a: no space left on device`
#  盘满这件事本身反而藏在一堆报错里。构建前把下面三项打出来，
#  下次一眼就能判断「是不是盘的问题」：
#    · 根分区 / 各挂载点可用空间（df -h，重点看 / 与 docker 数据目录所在分区）；
#    · docker 数据目录（docker info 的 Docker Root Dir）及其分区余量；
#    · `docker system df` —— 镜像 / 容器 / 构建缓存各占多少，缓存是不是元凶。
#  ⚠️ 仅记录事实，不清理任何东西（prune 属破坏性操作，由运维决定）。
# ------------------------------------------------------------
log "---- 磁盘事实（节点盘满的线上表现是 Go 编译报 no space left on device）----"
if command -v df >/dev/null 2>&1; then
	log "df -h（根分区与常见挂载点）："
	df -h 2>/dev/null | sed -n '1,12p' | sed 's/^/  /' || true
	_root_avail="$(df -Pm / 2>/dev/null | awk 'NR==2 {print $4}')"
	if [ -n "$_root_avail" ]; then
		log "根分区可用：${_root_avail}MB"
		if [ "$_root_avail" -lt 2048 ] 2>/dev/null; then
			log "⚠️ 根分区可用不足 2GB —— 多阶段镜像内编译（go build）极易 no space left on device"
		fi
	fi
else
	log "df：未找到（无法读取磁盘事实）"
fi
if [ -n "$_DOCKER_FOR_PROBE" ]; then
	_docker_root="$("$_DOCKER_FOR_PROBE" info --format '{{.DockerRootDir}}' 2>/dev/null | head -1 | tr -d '[:space:]')"
	if [ -n "$_docker_root" ]; then
		log "docker 数据目录（Docker Root Dir）：$_docker_root"
		if command -v df >/dev/null 2>&1; then
			_df_root="$(df -Pm "$_docker_root" 2>/dev/null | awk 'NR==2 {print $4}')"
			[ -n "$_df_root" ] && log "docker 数据目录所在分区可用：${_df_root}MB"
		fi
	fi
	log "docker 磁盘占用（docker system df）："
	"$_DOCKER_FOR_PROBE" system df 2>&1 | sed -n '1,10p' | sed 's/^/  /' || true
else
	log "docker system df：跳过（本机没有任何 docker CLI）"
fi

# ------------------------------------------------------------
# 2. 其它容器引擎 CLI 探测（PATH + 常见安装路径）
# ------------------------------------------------------------
log "PATH=$PATH"
found_any=0
for name in podman nerdctl buildah ctr skopeo img; do
	if command -v "$name" >/dev/null 2>&1; then
		log "引擎 CLI：$name → $(command -v "$name")"
		found_any=1
	else
		log "引擎 CLI：$name → 未找到（PATH）"
	fi
done
# 说明：/usr/bin/docker 已在上面「docker 直连事实」处单独判定，这里再连同其它
# 常见路径一起列出，便于判断「PATH 里没有但绝对路径有」的情形。
for candidate in \
	/usr/local/bin/docker /usr/bin/docker /snap/bin/docker \
	/usr/local/bin/podman /usr/bin/podman \
	/usr/local/bin/nerdctl /usr/bin/nerdctl /opt/cni/bin/nerdctl \
	/usr/local/bin/buildah /usr/bin/buildah
do
	[ -e "$candidate" ] && log "引擎路径：$candidate 存在（可执行：$([ -x "$candidate" ] && echo yes || echo no)）"
done
[ "$found_any" = "1" ] || log "结论：PATH 上没有任何其它容器引擎 CLI（绝对路径命中情况见上面各行）"

# ------------------------------------------------------------
# 2.5 包管理器探测（**仅记录事实**）
#     本仓库已移除「缺引擎就用包管理器安装」的逻辑：官方形态下脚本直跑宿主机，
#     装包等于污染构建节点，且装出的 dockerd 无 NET_ADMIN / overlay 权限、起不来
#     （ISSUE #144 实测）。这里保留打印只为排障对照（例如判断是否在精简容器里）。
# ------------------------------------------------------------
PKG_MANAGER=""
for name in apk apt-get dnf yum; do
	if command -v "$name" >/dev/null 2>&1; then
		[ -n "$PKG_MANAGER" ] || PKG_MANAGER="$name"
	fi
done
log "PKG_MANAGER=${PKG_MANAGER:-未找到（apk/apt-get/dnf/yum 全缺 → 多半在精简容器里；仅记录，不做任何安装动作）}"
for name in apk apt-get dnf yum timeout sudo; do
	if command -v "$name" >/dev/null 2>&1; then
		log "包管理器/工具：$name → $(command -v "$name")"
	else
		log "包管理器/工具：$name → 缺失"
	fi
done

# ------------------------------------------------------------
# 3. 工具链探测（门禁/构建脚本会用容器包一层，这里只记录事实）
# ------------------------------------------------------------
for name in go node npm pnpm; do
	if command -v "$name" >/dev/null 2>&1; then
		log "工具链：$name → $(command -v "$name")"
	else
		log "工具链：$name → 缺失"
	fi
done
log "系统：$(uname -a)"

log "自检结束（诊断用，不判定成败；docker 是否真能用见 build-binaries.sh 的探测结果）"
exit 0
