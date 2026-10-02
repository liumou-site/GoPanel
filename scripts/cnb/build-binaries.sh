#!/usr/bin/env bash
# ============================================================
#  三架构 Linux 二进制构建（原生交叉编译，**不用 buildx / QEMU**）
#
#  被两条线共用：
#    · dev 线（master push）→ scripts/cnb/dev-binary-build.sh
#    · tag 发布线           → .cnb/release-stages.yml 的 build-binaries stage
#
#  ── 为什么不用 buildx 多平台（ISSUE #238，用户拍板）─────────
#  Go 自带交叉编译：`GOOS` / `GOARCH` / `GOARM` 三个环境变量即可产出**任意架构**
#  的二进制，与本机架构无关。本仓库编译时 `CGO_ENABLED=0`（纯静态、无 libc 依赖），
#  一次本机 `go build` 就能同时出 amd64 / arm64 / arm/v7 三个产物。
#  因此**不需要** buildx 的 `--platform` 多平台，更不需要 QEMU 模拟：
#    · 旧写法 `docker buildx build --platform linux/amd64,linux/arm64,linux/arm/v7`
#      要求一个 docker-container（或 remote）驱动的 builder，在节点上拉起
#      buildkitd 容器 + 经 QEMU 模拟别家架构跑 `go build` —— 慢、吃盘，
#      还常因节点拉不到 buildkit 镜像 / builder 残留而整条判红
#      （ISSUE #244：`Multi-platform build is not supported for the docker driver.`）。
#    · 新写法：前端构建只做一次（产物与架构无关），再跑三次 `go build`
#      （每次只改 GOARCH / GOARM），产物落到 dist/。
#      一台原生 arm64 的构建机就能把这三种架构全出完。
#
#  ── 执行形态（两条线各自适配）───────────────────────────────
#  本脚本只做「探测工具链 → 构建」，工具链来源按可用性自适应：
#    1. 宿主机自带 go / node（PATH 命中）→ **就地执行**（最快，零容器开销）；
#    2. 否则用 docker（dev 线 = 自托管节点自带的 docker；release 线 = 平台注入的 dind）
#       跑 `golang:1.26-alpine` / `node:22-alpine` 容器借工具链。
#  ⚠️ 容器只用来提供 go / node，**不做任何跨架构模拟**：
#     容器跑本机架构，三个架构的二进制都是 go 的交叉编译产物。
#
#  ── 产物 ────────────────────────────────────────────────────
#    dist/GoPanel-linux-amd64
#    dist/GoPanel-linux-arm64
#    dist/GoPanel-linux-arm-softfloat   （GOARCH=arm GOARM=7）
#  文件名与 scripts/install.sh 的架构拼接一致，直接作为 Release 附件使用。
#
#  ── 压缩打包（2026-09-30，ISSUE #238 用户要求）──────────────
#  静态 Go 二进制体积大（单架构 ~50MB 量级），三个架构直传 Release 既慢又费流量，
#  故构建完**就地打成一个 .tar.gz**：gzip 对未压缩的可执行段压缩率很高，
#  三个附件合并成**一个**发布附件（name = 归档名），下载与上传都只走一份。
#  打包细节见脚本末尾「4. 压缩打包」，口径：
#    · 归档名 GoPanel-linux-<arch>.tar.gz，包内是**同名裸二进制**（tar 顶层即文件，
#      不带目录前缀）——用户 `tar -xzf` 后直接 `./GoPanel-linux-<arch>` 即可；
#    · 用 `tar -czf`（GNU/BSD/busybox 通吃），不用 xz/zstd —— 兼容优先，
#      Release 附件的消费方包含最小化系统的部署脚本；
#    · 同时产出 SHA256SUMS，供下载后校验。
#
#  ── 可覆盖的环境变量 ────────────────────────────────────────
#    BUILD_VERSION        写入二进制的版本号（dev 线=dev，release 线=tag 名）
#    BUILD_CHANNEL        版本类型 / 更新通道（dev 线=dev，release 线=stable；
#                         缺省按 BUILD_VERSION 推导），决定面板内置默认更新通道
#    BUILD_DATE           构建时间（ISO8601，缺省取当前 UTC）
#    GIT_COMMIT           提交哈希（缺省取 CNB_COMMIT / git rev-parse）
#    BINARY_DIST          产物目录（默认 dist/）
#    GO_BUILD_TAGS        编译 tag（默认 db_sqlite）
#    BINARY_MODE          强制工具链模式：host | docker（缺省自动判定）
#
#  ── 拆步开关（ISSUE #3：让「依赖安装 / 编译」在流水线里各自计时）────
#  本脚本默认一步到位（本地直接跑、release 线、以及任何未拆分的调用方都不受影响）；
#  dev 线把它拆成 3 次调用，每次只干一段，于是每段的耗时在构建页面上独立可见：
#    · BINARY_SKIP_FRONTEND=1  只跳过**前端那一段**（不装依赖、不编译前端），
#                              直接吃已产出的 frontend/management/dist。
#                              ⚠️ 它**不跳过 Go 编译**：Go 段照常执行（前端产物是
#                              go:embed 的嵌入目标，所以「跳过前端」=「复用已有页面」，
#                              后端该编还是得编）。dev 线第 ② 步要的是「只编前端」，
#                              靠的是下面的 BINARY_SKIP_BACKEND，不要用这个开关去凑。
#    · BINARY_SKIP_DEPS=1      跳过 Go 依赖下载（依赖已由前一步下好）
#    · BINARY_SKIP_BACKEND=1   只做前端那一段，**不碰 Go**（不下载、不编译、不清 dist/）。
#                              dev 线第 ② 步（前端编译）用；
#    · BINARY_SKIP_COMPILE=1   只下 Go 依赖、不编译、不产出 dist/（＝「后端依赖安装」）。
#                              注意命名现状：它管的是 Go 段（本脚本历史命名），
#                              是「只装依赖」而不是「跳过编译」。
#  约束（改拆步组合前先读）：
#    · ②的前端产物是 go:embed 的嵌入目标，跨 stage 靠**同一 job 的工作区**传递；
#    · ③（SKIP_COMPILE）不清 dist/，④（SKIP_DEPS）才清 —— 否则会误删上一步产物；
#    · 各开关只「少做已经做过的事」，**依赖是否真的可用**由 go 自己的
#      下载/编译流程兜底（缺了会去拉，不会静默产生坏产物）。
#
#  ── 其余可选变量 ────────────────────────────────────────────
#    BINARY_PACK=0        只出裸二进制、不做压缩打包（仅排障用，缺省打包）
#    BINARY_KEEP_RAW=1    打包后保留裸二进制（缺省删除，只留 .tar.gz）
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

log() { printf '\033[32m[cnb-build-binaries]\033[0m %s\n' "$*"; }
die() {
	printf '\033[31m[cnb-build-binaries]\033[0m %s\n' "$*" >&2
	exit 1
}

# 国内镜像加速（npm / Go / apk；脚本内会再次 source 兜底）
if [ -f "$ROOT_DIR/scripts/cnb/mirror-env.sh" ]; then
	CNB_MIRROR_QUIET=1
	export CNB_MIRROR_QUIET
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/mirror-env.sh"
fi
# 基础镜像地址（唯一取值来源见 .cnb/env.yml 的 .images-cn.build）
if [ -f "$ROOT_DIR/scripts/cnb/image-env.sh" ]; then
	CNB_IMAGE_QUIET=1
	export CNB_IMAGE_QUIET
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/image-env.sh"
fi

NODE_IMAGE="${NODE_IMAGE:-node:22-alpine}"
GOLANG_IMAGE="${GOLANG_IMAGE:-golang:1.26-alpine}"

# 构建信息
BUILD_DATE="${BUILD_DATE:-$(date -u +'%Y-%m-%dT%H:%M:%SZ')}"
GIT_COMMIT="${GIT_COMMIT:-${CNB_COMMIT:-$(git rev-parse HEAD 2>/dev/null || echo unknown)}}"
BUILD_VERSION="${BUILD_VERSION:-${CNB_BRANCH:-dev}}"
BINARY_DIST="${BINARY_DIST:-dist}"

# 版本类型（更新通道）：dev 线（BUILD_VERSION=dev）注入 dev，tag 发布线注入 stable。
# 面板以它为内置默认更新通道（dev 构建自动跟开发通道，面板内手动切换仍优先）；
# 显式传入 BUILD_CHANNEL 可覆盖推导。
# ⚠️ 必须在 BUILD_VERSION 默认值确定之后推导（直接跑本脚本时 BUILD_VERSION
#    尚未定义会触发 set -u 报错，2026-10-02）。
BUILD_CHANNEL="${BUILD_CHANNEL:-}"
if [ -z "$BUILD_CHANNEL" ]; then
	case "$BUILD_VERSION" in
		dev) BUILD_CHANNEL="dev" ;;
		*) BUILD_CHANNEL="stable" ;;
	esac
fi
GO_BUILD_TAGS="${GO_BUILD_TAGS:-db_sqlite}"

MODULE="cnb.cool/liumou.site/GoPanel"
# ldflags：版本 / 提交 / 时间 / 构建日期 / 发行包（与镜像内编译同口径）。
# ⚠️ 注入目标必须是 bootstrap 包级字符串变量（buildVersion 等）：
#    -X 对 struct 字段无效会被静默忽略，见 internal/bootstrap/bootstrap.go 注释
LDFLAGS="-s -w -X ${MODULE}/internal/bootstrap.buildTime=${BUILD_DATE} -X ${MODULE}/internal/bootstrap.buildDate=${BUILD_DATE} -X ${MODULE}/internal/bootstrap.buildCommit=${GIT_COMMIT} -X ${MODULE}/internal/bootstrap.buildVersion=${BUILD_VERSION} -X ${MODULE}/internal/bootstrap.buildChannel=${BUILD_CHANNEL} -X ${MODULE}/internal/bootstrap.buildPackage=free"

log "版本=${BUILD_VERSION} 类型=${BUILD_CHANNEL} 提交=${GIT_COMMIT} 时间=${BUILD_DATE}（本地 $(date '+%F %T %Z')）"

# ------------------------------------------------------------
# 1. 工具链来源判定：宿主机自带 → 就地执行；否则用 docker 借容器
# ------------------------------------------------------------
HAVE_HOST_GO=0
command -v go >/dev/null 2>&1 && HAVE_HOST_GO=1
HAVE_HOST_NODE=0
if command -v node >/dev/null 2>&1 && command -v npm >/dev/null 2>&1; then HAVE_HOST_NODE=1; fi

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

MODE="${BINARY_MODE:-}"
if [ -z "$MODE" ]; then
	if [ "$HAVE_HOST_GO" = "1" ] && [ "$HAVE_HOST_NODE" = "1" ]; then
		MODE="host"
	elif [ "$DOCKER_READY" = "1" ]; then
		MODE="docker"
	else
		MODE="host" # 让它走到下面缺工具链的明确报错
	fi
fi

log "工具链模式：$MODE（宿主机 go=$HAVE_HOST_GO node=$HAVE_HOST_NODE docker=$DOCKER_READY）"

if [ "$MODE" = "host" ] && { [ "$HAVE_HOST_GO" != "1" ] || [ "$HAVE_HOST_NODE" != "1" ]; }; then
	die "宿主机缺少 go 或 node，且没有可用的 docker 引擎——无法构建三架构二进制。
      · go：$([ "$HAVE_HOST_GO" = 1 ] && echo 有 || echo 缺)；node：$([ "$HAVE_HOST_NODE" = 1 ] && echo 有 || echo 缺)
      · docker：${DOCKER_BIN:-未找到}
      两条线的正常形态：
        · dev 线（自托管节点）：节点自带 docker 即可，本脚本用容器借 go / node；
        · release 线（平台构建机）：job 自带 go，且声明 services: [docker]。
      环境侧问题由运维处理。"
fi
if [ "$MODE" = "docker" ] && [ "$DOCKER_READY" != "1" ]; then
	die "选择的 docker 模式但引擎不可用（docker info 失败）：${DOCKER_BIN:-未找到}
      自托管节点请用 prepare-diag stage 打印的节点事实排查 dockerd / socket 权限。
      若要就地执行，请先在本机装好 go 与 node。"
fi

# docker 模式：把 docker 调用参数集中起来（容器内以当前用户构建，产物属主正确）
CONTAINER_UID="$(id -u 2>/dev/null || echo 0)"
CONTAINER_GID="$(id -g 2>/dev/null || echo 0)"

# 容器内 go 的临时目录 / 缓存目录（**必须存在**，见下方警告）。
#   ⚠️ GOTMPDIR 指向的目录**不会**被 go 自动创建：go 只在启动时去 stat 它，
#      目录不存在就直接退出：
#        go: creating work dir: stat /tmp/.gotmp: no such file or directory
#      （构建 cnb-5kv-1k3o8e04a 的 build-and-publish-binary 即因此判红）。
#      Dockerfile 里的 GOTMPDIR 都配了 `RUN mkdir -p`，容器这条路也必须补上；
#      GOCACHE / GOPATH 会被 go 自行创建，但一并建出来更直观、也省去首编译开销。
# 构建缓存目录：放工作区内（自托管 runner 跨构建持久）。
# 此前放 /tmp：节点重启 / 临时目录清理后 GOMODCACHE 丢失，每次构建全量
# 重新拉取依赖（即使走 goproxy 镜像也要数分钟）。
GO_TMP_DIR="${GO_TMP_DIR:-$ROOT_DIR/.build-cache/gotmp}"
GO_CACHE_DIR="${GO_CACHE_DIR:-$ROOT_DIR/.build-cache/gocache}"
GO_PATH_DIR="${GO_PATH_DIR:-$ROOT_DIR/.build-cache/gopath}"

# 统一的容器入口：docker_env <image> <workdir-in-container> <cmd...>
# 通过 sh -c 组合（容器内 alpine sh），环境变量在此注入（国内源）。
docker_env() {
	docker_env_image="$1"
	docker_env_wd="$2"
	shift 2
	"$DOCKER_BIN" run --rm \
		-u "$CONTAINER_UID:$CONTAINER_GID" \
		-e HOME=/tmp \
		-e GOCACHE="$GO_CACHE_DIR" \
		-e GOPATH="$GO_PATH_DIR" \
		-e GOTMPDIR="$GO_TMP_DIR" \
		-e GOPROXY="${GOPROXY:-${GOPROXY_MIRROR:-https://goproxy.cn,direct}}" \
		-e GOSUMDB="${GOSUMDB:-${GOSUMDB_MIRROR:-sum.golang.google.cn}}" \
		-e GOTOOLCHAIN=local \
		-e GOTELEMETRY=off \
		-e GOFLAGS="${GOFLAGS:-}" \
		-e NPM_CONFIG_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}" \
		-e ALPINE_MIRROR="${ALPINE_MIRROR:-mirrors.ustc.edu.cn}" \
		-v "$ROOT_DIR:/src" \
		-w "$docker_env_wd" \
		"$docker_env_image" "$@"
}

# 确保上面那几个 go 目录在容器里存在（幂等）。
# 用法：容器内命令前拼 `$ensure_go_dirs_cmd; <真正的命令>`。
ensure_go_dirs_cmd="mkdir -p '$GO_TMP_DIR' '$GO_CACHE_DIR' '$GO_PATH_DIR'"

# 容器内的 apk 源替换（幂等；只对 alpine 系镜像有意义）
apk_mirror_cmd='if [ -n "${ALPINE_MIRROR:-}" ] && [ -f /etc/apk/repositories ]; then sed -i "s|dl-cdn.alpinelinux.org|${ALPINE_MIRROR}|g" /etc/apk/repositories; fi'

# ------------------------------------------------------------
# Go 模块依赖下载（**独立一步**：ISSUE #3 要求「后端依赖安装」单独可见）
#   · **必须放在清理 dist/ 之前**：它与「编译」是同一 stage 里的两件事，
#     而且 dev 线第 ④ 步（BINARY_SKIP_DEPS=1）进来时绝不能把上一步的 dist/ 清掉；
#   · **部署口径下这一步是「可观测性优先」而非「性能必需」**：host 模式（本地 /
#     节点自带 go）下 GOMODCACHE 由 mirror-env.sh 设到 \$HOME/go/pkg/mod，这一遍
#     下载与随后的编译**共用同一缓存**，是实打实的提速；容器模式下编译在
#     golang 容器里自己下载（GOPATH=工作区内 .build-cache/gopath，容器间持久，
#     见 docker_env 的 -e），故本步更多是「让依赖安装的耗时/失败单独可见」；
#   · **不要给 `go mod download` 加 `-mod`**：`-mod` 是 build/list 系的 flag，
#     Go 1.26 的 `go mod download` 不认它（实测 `flag provided but not defined: -mod`，
#     返回码 2）—— 依赖缺项时返回码非 0，由 set -e 如实暴露即可。
# ------------------------------------------------------------
ensure_go_mod_deps() {
	if [ "${BINARY_SKIP_DEPS:-0}" = "1" ]; then
		log "跳过 Go 依赖下载（BINARY_SKIP_DEPS=1，依赖已由前一步装好）"
		return 0
	fi
	log "下载 Go 依赖（go mod download → .build-cache/gopath）"
	if [ "$MODE" = "host" ]; then
		go mod download
	else
		docker_env "$GOLANG_IMAGE" /src \
			sh -c "$apk_mirror_cmd; $ensure_go_dirs_cmd; go mod download"
	fi
}

# ------------------------------------------------------------
# 2. 前端构建（架构无关，只做一次）
#    产物 frontend/management/dist 即 go:embed 的嵌入目标
# ------------------------------------------------------------
# ⚠️ 依赖安装与编译**分开存放于两处**（ISSUE #3：方便分别计时）：
#    · dev 线先跑 scripts/cnb/frontend-install.sh（npm ci，独立 stage 计时），
#      再以 BINARY_SKIP_BACKEND=1 进本脚本（只做前端段）—— 前端产物
#      frontend/management/dist 是 go:embed 的嵌入目标，**同一 job 内跨 stage 传递**；
#    · 本地直接跑本脚本 / release 线仍走下面的「兜底安装 + 编译」，
#      用于兼容「没按 dev 线拆分入口」的调用方（不拆也能构建成功）。
if [ "${BINARY_SKIP_FRONTEND:-0}" = "1" ]; then
	log "跳过前端构建（BINARY_SKIP_FRONTEND=1，复用已有 frontend/management/dist）"
else
	log "构建前端（Vite → frontend/management/dist）"
	[ -f frontend/management/package-lock.json ] || die "缺少 frontend/management/package-lock.json（npm ci 必需）"
	# 依赖安装提速：package-lock 未变化且 node_modules 完好时跳过 npm ci
	# （npm ci 按设计全量删除重装，依赖没变的日常 push 白等数分钟）。
	# dev 线的正常入口是 frontend-install.sh（独立计时），走到这里说明依赖
	# 还没装（本地直接跑本脚本 / release 线），故这里保留兜底安装。
	_lock_hash="$(sha256sum frontend/management/package-lock.json | cut -d' ' -f1)"
	_lock_mark="frontend/management/node_modules/.lock-hash"
	_need_install=1
	if [ -d frontend/management/node_modules ] && [ -f "$_lock_mark" ] \
		&& [ "$(cat "$_lock_mark" 2>/dev/null)" = "$_lock_hash" ]; then
		_need_install=0
		log "前端依赖未变化（package-lock 哈希一致），跳过 npm ci"
	fi
	_install_snippet=""
	if [ "$_need_install" = "1" ]; then
		_install_snippet="npm ci --no-audit --no-fund --fetch-timeout=600000 --fetch-retries=5 && printf '%s' $_lock_hash > node_modules/.lock-hash && "
	fi
	if [ "$MODE" = "host" ]; then
		(
			cd frontend/management
			$_install_snippet npm run build
		)
	else
		docker_env "$NODE_IMAGE" /src/frontend/management sh -c "$apk_mirror_cmd; $_install_snippet npm run build"
	fi
	[ -d frontend/management/dist ] || die "前端构建未产出 frontend/management/dist——go:embed 将嵌入空目录"
fi

# ------------------------------------------------------------
# 2.5 前端段结束：dev 线「前端编译」stage 到此为止
#
#  `BINARY_SKIP_BACKEND=1` ⇒ 本轮只负责把 frontend/management/dist 编出来
#  （它是 go:embed 的嵌入目标，交给后面的 stage），**完全不碰 Go**：
#    · 不停留 dist/、不清 dist/、不下载 Go 依赖 —— 后端三步由 ③④ 负责；
#    · 这样「前端编译」这一步的耗时就是纯前端耗时，
#      不会被 Go 依赖下载（几分钟）或三架构编译混进来（ISSUE #3 的初衷）。
#  ⚠️ 这里**不能**用 BINARY_SKIP_FRONTEND 表达同一件事：那个开关只跳前端，
#     Go 段照跑（实测会把整条二进制线干完，耗时全糊在「前端编译」名下）。
# ------------------------------------------------------------
if [ "${BINARY_SKIP_BACKEND:-0}" = "1" ]; then
	log "BINARY_SKIP_BACKEND=1：只做前端段，跳过 Go 依赖下载与交叉编译"
	[ -d frontend/management/dist ] || die "前端编译未产出 frontend/management/dist——go:embed 将嵌入空目录"
	log "前端段完成（产物 frontend/management/dist，共 $(find frontend/management/dist -type f | wc -l | tr -d ' ') 个文件）"
	exit 0
fi

# ------------------------------------------------------------
# 3. Go 依赖下载（**独立分支**：dev 线「后端依赖安装」stage 只跑这一段）
#
#  为什么单列：用户要看到「后端依赖安装」自己的耗时，而不是和编译糊在一起。
#  口径与编译共用（见 ensure_go_mod_deps 注释），故这一遍下载对编译**有效**。
#  `BINARY_SKIP_COMPILE=1` ⇒ 下完依赖即返回，本轮**不产出 dist/**：
#    · 该模式的唯一消费者是 dev 线的「后端依赖安装」stage；
#    · 其后紧跟的「后端编译」stage 会以 BINARY_SKIP_DEPS=1 进来，
#      因此这里**不能**清理 dist/（也正因如此，这段写在清理动作之前）。
# ------------------------------------------------------------
if [ "${BINARY_SKIP_COMPILE:-0}" = "1" ]; then
	ensure_go_mod_deps
	log "BINARY_SKIP_COMPILE=1：仅下载依赖，本轮不编译、不产出 $BINARY_DIST/"
	log "完成（依赖已就绪；编译请另起一轮并带 BINARY_SKIP_DEPS=1）"
	exit 0
fi

# ------------------------------------------------------------
# 4. Go 交叉编译（核心：改 GOARCH 即可，不需要任何模拟）
#    CGO_ENABLED=0 ⇒ 纯静态、无 libc 依赖 ⇒ 真·交叉编译
#    产物名与 install.sh 的架构拼接一致：arm/v7 → -arm-softfloat
# ------------------------------------------------------------
# 依赖：默认在本步内先确保依赖就绪（本地直接跑 / release 线不受拆步影响）；
# dev 线第 ④ 步会传 BINARY_SKIP_DEPS=1（依赖已由第 ③ 步下好）——
# 但**仍然会清 dist/**：它由 dev 线第 ④ 步负责，与旧行为（单 stage 一体化）一致。
ensure_go_mod_deps

log "清理旧的 $BINARY_DIST/ 目录"
rm -rf "$BINARY_DIST"
mkdir -p "$BINARY_DIST"

# 构建时间随产物发布（dist/BUILD_DATE → Release 附件）：面板开发通道用它拿
# 发布方的**真实构建时间**与本机构建时间比较 —— 附件的 updated_at 是上传完成
# 时刻，比构建时刻晚一个流水线时长（实测 amd64 可达 20~40 分钟），直接比较
# 会让升级到最新构建后仍被误判「有新构建」。
# ⚠️ 必须写在上面的 rm -rf 之后：此前放在脚本前部，写入即被本次清理删除，
#    附件与 Release 描述两条判据通道全部落空（2026-10-02 定位）。
printf '%s\n' "$BUILD_DATE" > "$BINARY_DIST/BUILD_DATE"

build_one() { # build_one <goarch> <goarm> <suffix>
	_goarch="$1"
	_goarm="$2"
	_suffix="$3"
	_out="$BINARY_DIST/GoPanel-linux-${_goarch}${_suffix}"
	log "交叉编译 → $(basename "$_out")（GOOS=linux GOARCH=${_goarch}${_goarm:+ GOARM=$_goarm}）"

	# ⚠️ `-ldflags` 必须**整体作为一个参数**传给 go（go 的 flag 解析只吃下一个
	#    参数；拆成多个会被当成未知 flag）。故用引号把 $LDFLAGS 包成一个词。
	if [ "$MODE" = "host" ]; then
		CGO_ENABLED=0 GOOS=linux GOARCH="$_goarch" GOARM="$_goarm" \
			go build -tags "$GO_BUILD_TAGS" -trimpath -ldflags "$LDFLAGS" -o "$_out" .
	else
		# 容器内交叉编译：CGO_ENABLED=0 下无需任何目标架构工具链 / QEMU，
		# 容器跑本机架构，go 自己交叉出目标架构。
		docker_env "$GOLANG_IMAGE" /src \
			sh -c "$apk_mirror_cmd; $ensure_go_dirs_cmd; export CGO_ENABLED=0 GOOS=linux GOARCH='$_goarch' GOARM='$_goarm'; go build -tags '$GO_BUILD_TAGS' -trimpath -ldflags \"$LDFLAGS\" -o '$_out' ."
	fi
	[ -f "$_out" ] || die "未产出 $_out"
}

# 步骤级计时（ISSUE #3）：即使整脚本由外层 stage-time 计时，
# 这里也把「每个架构」与「打包」各自的耗时打出来 ——
# 「总时长 8 分钟」对优化没用，知道是三架构平分还是某个架构特别慢才有用。
# ⚠️ 计时器只是打印，不改变任何语义；stime 不可用时退化为不打印（不影响构建）。
stime() { # stime <名称> <命令...>
	_st_name="$1"
	shift
	_st_b="$(date +%s 2>/dev/null || echo 0)"
	_st_rc=0
	"$@" || _st_rc=$?
	_st_e="$(date +%s 2>/dev/null || echo 0)"
	log "$_st_name 用时 $((_st_e - _st_b))s（退出码 $_st_rc）"
	return "$_st_rc"
}

stime "交叉编译 amd64" build_one amd64 "" ""
stime "交叉编译 arm64" build_one arm64 "" ""
stime "交叉编译 arm/v7（软浮点）" build_one arm 7 "-softfloat"

# ------------------------------------------------------------
# 5. 压缩打包（ISSUE #238：先压缩再上传发布）
#    · 每个裸二进制 → dist/GoPanel-linux-<arch>.tar.gz（包内同名裸文件）
#    · 汇总 dist/SHA256SUMS（下载后可校验）
#    · 默认删掉裸二进制，dist/ 只剩归档 + 校验和 ⇒ 上传脚本天然只传压缩包
#    ⚠️ 打包用 tar/gzip（不做条件分支）：debian/alpine/busybox 基础镜像都自带，
#       比额外拉 xz/zstd 容器更省事，也少一条可能判红的依赖路径。
# ------------------------------------------------------------
if [ "${BINARY_PACK:-1}" = "1" ]; then
	# 打包耗时（ISSUE #3）：gzip 三架构 ~150MB，慢的时候和一次交叉编译同量级
	_pack_t0="$(date +%s 2>/dev/null || echo 0)"
	log "压缩打包（gzip，产出 .tar.gz + SHA256SUMS）"
	for raw in "$BINARY_DIST"/GoPanel-linux-*; do
		# 跳过已存在的归档（重复执行本段时幂等）与非普通文件
		case "$raw" in *.tar.gz | *.sha256) continue ;; esac
		[ -f "$raw" ] || continue
		_arc="${raw}.tar.gz"
		# 归档名 = 包内文件名，tar 顶层不带目录前缀
		# ⚠️ 必须 -C 进产物目录再 tar：否则包内会带上 dist/ 前缀，
		#    用户解压后拿到的路径就和文档里的 ./GoPanel-linux-<arch> 对不上。
		_arc_base="$(basename "$_arc")"
		tar -czf "$_arc" -C "$BINARY_DIST" "$(basename "$raw")"
		[ -f "$_arc" ] || die "未产出压缩包 $_arc"
		log "  $(basename "$raw") $(du -h "$raw" | cut -f1) → ${_arc_base} $(du -h "$_arc" | cut -f1)"
	done
	# 默认只留压缩包：逐个删掉裸二进制（只删原产物名，绝不碰 .tar.gz）
	if [ "${BINARY_KEEP_RAW:-0}" = "1" ]; then
		log "保留裸二进制（BINARY_KEEP_RAW=1）"
	else
		for raw in "$BINARY_DIST"/GoPanel-linux-*; do
			case "$raw" in *.tar.gz | *.sha256) continue ;; esac
			[ -f "$raw" ] && rm -f "$raw"
		done
		log "已删除裸二进制（BINARY_KEEP_RAW=1 可保留）"
	fi
	# 校验和：对**归档**算，供下载后 `sha256sum -c` 使用
	# ⚠️ 文件名写进 SHA256SUMS 时用裸文件名（不带 dist/ 前缀）——
	#    用户下载后与归档同目录，`sha256sum -c SHA256SUMS` 才能直接命中。
	: > "$BINARY_DIST/SHA256SUMS"
	for arc in "$BINARY_DIST"/GoPanel-linux-*.tar.gz; do
		[ -f "$arc" ] || continue
		( cd "$BINARY_DIST" && sha256sum "$(basename "$arc")" ) >> "$BINARY_DIST/SHA256SUMS"
	done
	log "校验和已写入 $BINARY_DIST/SHA256SUMS"
	log "压缩打包用时 $(( $(date +%s 2>/dev/null || echo 0) - _pack_t0 ))s"
fi

log "构建完成，产物如下："
find "$BINARY_DIST" -type f -exec ls -lh {} + | sed 's/^/  /'
