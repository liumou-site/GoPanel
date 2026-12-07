#!/usr/bin/env bash
# ============================================================
#  管理端前端依赖安装（独立计时步骤：dev 二进制线的「前端依赖安装」）
#
#  只为**独立计时**而存在：把 build-binaries.sh 里原先与编译糅在一起的
#  `pnpm install` 单独跑成一步，流水线日志里就能看到「装依赖」和「编译」各自多久
#  （ISSUE #3 用户诉求：拆分明细步骤看耗时，便于针对性优化）。
#
#  ── 跳过条件（与编译脚本的前端口径完全一致）────────────────
#  依赖已是最新时**不做任何事直接返回 0**：
#    · frontend/management/node_modules 存在，
#    · 且 node_modules/.lock-hash 等于 pnpm-lock.yaml 的 sha256。
#  这样「依赖没变的日常 push」不会白等数分钟 pnpm install（原逻辑就有的优化，
#  拆分时保留；编译步骤则靠 BINARY_SKIP_FRONTEND=1 直接吃已有产物）。
#
#  ── 两个前端目录都要装（ISSUE #188）─────────────────────────
#  管理端（frontend/management）与统计站（frontend/statistics）是两套独立的
#  vite 工程、各自一份 pnpm-lock.yaml；两处产物都被 go:embed 嵌入二进制
#  （frontend/embed.go），所以依赖安装必须两边都做，否则后端编译会因为
#  找不到 statistics/dist 的产物而嵌入空目录（统计端打开就是 404）。
#  跳过条件按目录各自判断：谁的锁清单没变就跳过谁。
#
#  ── 可用环境变量 ────────────────────────────────────────────
#    FRONTEND_DIR          管理端目录（默认 frontend/management）
#    FRONTEND_DIRS         需要安装依赖的全部前端目录（默认上面这个 +
#                          frontend/statistics；用空格分隔）
#    BINARY_INSTALL_MODE   host | docker（同 build-binaries.sh 的 BINARY_MODE）
#    NODE_IMAGE            容器模式下借用的 node 镜像
#                          （默认同 .cnb/env.yml 的 NODE_IMAGE）
#    NPM_REGISTRY          依赖源（默认 registry.npmmirror.com）
#  ⚠️ 与 build-binaries.sh 的 MODE 判定保持一致：宿主机只有同时具备
#     go 与 node 才算「就地执行」，否则借节点 docker 跑工具链容器。
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

# 国内镜像加速（npm；脚本内会再次 source 兜底）
if [ -f "$ROOT_DIR/scripts/cnb/mirror-env.sh" ]; then
	CNB_MIRROR_QUIET=1
	export CNB_MIRROR_QUIET
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/mirror-env.sh"
fi
if [ -f "$ROOT_DIR/scripts/cnb/image-env.sh" ]; then
	CNB_IMAGE_QUIET=1
	export CNB_IMAGE_QUIET
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/image-env.sh"
fi
# 工具链镜像的「显式拉取 + 有限重试」（ISSUE #174：docker run 隐式拉取失败
# 时只报平台侧 ERR_BAD_RESPONSE，日志里看不出是哪面镜像在拉）
# shellcheck source=scripts/cnb/toolchain-image.sh
. "$ROOT_DIR/scripts/cnb/toolchain-image.sh"

FRONTEND_DIR="${FRONTEND_DIR:-frontend/management}"
# 需要装依赖的目录清单：管理端 + 统计站（两处产物都进 go:embed）
FRONTEND_DIRS="${FRONTEND_DIRS:-$FRONTEND_DIR frontend/statistics}"
# 前端只借 node 镜像（各司其职）：go 归 GOLANG_IMAGE、上传归 ATTACHMENTS_IMAGE，
# 装前端依赖不该顺带换掉另外两件事的镜像口径。
NODE_IMAGE="${NODE_IMAGE:-docker.cnb.cool/liumou_site/docker/node:latest}"
NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}"

log() { printf '\033[32m[cnb-frontend-install]\033[0m %s\n' "$*"; }
die() {
	printf '\033[31m[cnb-frontend-install]\033[0m %s\n' "$*" >&2
	exit 1
}

# ------------------------------------------------------------
# 1. 依赖是否已最新 → 逐个目录判断，全部最新才整体跳过
# ------------------------------------------------------------
_pending=""
for _dir in $FRONTEND_DIRS; do
	[ -f "$_dir/pnpm-lock.yaml" ] || die "缺少 $_dir/pnpm-lock.yaml（pnpm install 必需）"
	_hash="$(sha256sum "$_dir/pnpm-lock.yaml" | cut -d' ' -f1)"
	_mark="$_dir/node_modules/.lock-hash"
	if [ -d "$_dir/node_modules" ] && [ -f "$_mark" ] \
		&& [ "$(cat "$_mark" 2>/dev/null)" = "$_hash" ]; then
		log "$_dir 依赖未变化（pnpm-lock 哈希一致），跳过"
		continue
	fi
	_pending="$_pending $_dir"
done
if [ -z "$_pending" ]; then
	log "全部前端依赖均为最新，跳过 pnpm install"
	exit 0
fi
log "待安装依赖的目录：$_pending"

# ------------------------------------------------------------
# 2. 工具链来源判定（口径同 build-binaries.sh）
# ------------------------------------------------------------
HAVE_HOST_GO=0
command -v go >/dev/null 2>&1 && HAVE_HOST_GO=1
HAVE_HOST_NODE=0
# 宿主机判定：node 且（pnpm 或 corepack 托管的 pnpm）都就位才算「就地执行」
if command -v node >/dev/null 2>&1 \
	&& { command -v pnpm >/dev/null 2>&1 || command -v corepack >/dev/null 2>&1; }; then
	HAVE_HOST_NODE=1
fi

DOCKER_BIN="${DOCKER:-}"
if [ -z "$DOCKER_BIN" ]; then
	if [ -x /usr/bin/docker ]; then
		DOCKER_BIN=/usr/bin/docker
	elif command -v docker >/dev/null 2>&1; then
		DOCKER_BIN="$(command -v docker)"
	fi
fi
DOCKER_READY=0
if [ -n "$DOCKER_BIN" ] && "$DOCKER_BIN" info >/dev/null 2>&1; then DOCKER_READY=1; fi

MODE="${BINARY_INSTALL_MODE:-}"
if [ -z "$MODE" ]; then
	if [ "$HAVE_HOST_GO" = "1" ] && [ "$HAVE_HOST_NODE" = "1" ]; then
		MODE="host"
	elif [ "$DOCKER_READY" = "1" ]; then
		MODE="docker"
	else
		MODE="host" # 让下面走到缺工具链的明确报错
	fi
fi
log "工具链模式：$MODE（宿主机 go=$HAVE_HOST_GO node=$HAVE_HOST_NODE docker=$DOCKER_READY）"

CONTAINER_UID="$(id -u 2>/dev/null || echo 0)"
CONTAINER_GID="$(id -g 2>/dev/null || echo 0)"

# pnpm install：与 build-binaries.sh 同一串参数（超时 / 重试 / 写 lock 标记）。
# 每个目录的 lock 哈希不同，故按目录生成命令（标记必须写「该目录自己的」哈希）。
# 只输出 install 之后的参数串，调用方负责在前面拼 pnpm（或 corepack pnpm）。
pnpm_install_args() {
	_dir="$1"
	_hash="$(sha256sum "$_dir/pnpm-lock.yaml" | cut -d' ' -f1)"
	printf "install --frozen-lockfile --config.confirmModulesPurge=false --fetch-timeout=600000 --config.fetch-retries=5 && printf '%%s' %s > node_modules/.lock-hash" "$_hash"
}

if [ "$MODE" = "host" ]; then
	if [ "$HAVE_HOST_NODE" != "1" ]; then
		die "宿主机缺少 node/pnpm，且没有可用的 docker 引擎 —— 无法安装前端依赖。
      · node：$([ "$HAVE_HOST_NODE" = 1 ] && echo 有 || echo 缺)
      · docker：${DOCKER_BIN:-未找到}
      dev 线（自托管节点）节点自带 docker 即可；release 线 job 自带 node。"
	fi
	PNPM_CMD="pnpm"
	command -v pnpm >/dev/null 2>&1 || PNPM_CMD="corepack pnpm"
	log "就地执行 pnpm install（$(node -v)）"
	for _dir in $_pending; do
		log "  · $_dir"
		(
			cd "$_dir"
			sh -c "$PNPM_CMD $(pnpm_install_args "$_dir")"
		)
	done
else
	[ "$DOCKER_READY" = "1" ] || die "选择的 docker 模式但引擎不可用（docker info 失败）：${DOCKER_BIN:-未找到}"
	log "借节点 docker 执行 pnpm install（镜像 $NODE_IMAGE）"
	# 进容器之前先确保镜像在本地（显式 pull + 有限重试，ISSUE #174）
	cnb_pull_image "$DOCKER_BIN" "$NODE_IMAGE" ||
		die "工具链镜像不可用（拉取重试后仍失败）：$NODE_IMAGE
      · 这是**拉镜像**这一步失败（registry 502 / 连接重置），不是代码问题；
      · 明细见上方 [toolchain-image] 的输出；
      · 需要临时放大重试次数时设 CNB_IMAGE_PULL_RETRY（默认 3）。"
	for _dir in $_pending; do
		log "  · $_dir"
		"$DOCKER_BIN" run --rm \
			-u "$CONTAINER_UID:$CONTAINER_GID" \
			-e HOME=/tmp \
			-e NPM_CONFIG_REGISTRY="$NPM_REGISTRY" \
			-v "$ROOT_DIR:/src" \
			-w "/src/$_dir" \
			"$NODE_IMAGE" sh -c "corepack enable >/dev/null 2>&1 || true; pnpm $(pnpm_install_args "$_dir")"
	done
fi

log "前端依赖安装完成：$_pending"

# ⚠️ 收尾必须把 lock 哈希写实的**当前值**：pnpm install 成功但 .lock-hash 落后一步时，
#    下一步（「前端编译」走的 build-binaries.sh 兜底安装）会以为依赖没装而再
#    pnpm install 一遍 —— 白等数分钟。依赖来自缓存镜像时这一点更要紧：
#    缓存是「按 pnpm-lock 的哈希」做的标记，标记对不上等于没缓存。
#    已是最新时上面的「跳过」分支已经 return，走到这里的都是真装过依赖的路径。
for _dir in $_pending; do
	[ -d "$_dir/node_modules" ] || continue
	printf '%s' "$(sha256sum "$_dir/pnpm-lock.yaml" | cut -d' ' -f1)" \
		>"$_dir/node_modules/.lock-hash" 2>/dev/null || true
done
