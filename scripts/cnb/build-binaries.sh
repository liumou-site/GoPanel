#!/usr/bin/env bash
# ============================================================
#  多架构 Linux 二进制构建（原生交叉编译，**不用 buildx / QEMU**）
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
#       借 go / node 的镜像跑容器。
#  ⚠️ 容器只用来提供 go / node，**不做任何跨架构模拟**：
#     容器跑本机架构，三个架构的二进制都是 go 的交叉编译产物。
#
#  ── 镜像各司其职（2026-10-27，用户拍板）─────────────────────────
#    后端 / 交叉编译 → GOLANG_IMAGE（go 镜像）
#    前端 vite 构建  → NODE_IMAGE  （node 镜像）
#    Release 上传    → ATTACHMENTS_IMAGE（只归 release-upload-assets.sh 用）
#  为什么不让构建也借 attachments：那面镜像的「内容」由上游同步决定，
#  升级它是为了「上传要的 curl / cnb CLI 就绪」，不该顺带把编译用的
#  go / node 版本一起换掉 —— 构建与上传的关注点不同，镜像也各管各的。
#  ⚠️ 容器内**不装任何东西**：工具链全由镜像提供，缺了就点名报错，不静默降级。
#
#  ── 产物 ────────────────────────────────────────────────────
#    dist/GoPanel-linux-amd64              # 面板（仓库根 main.go）
#    dist/GoPanel-linux-arm64
#    dist/GoPanel-statistics-linux-amd64   # 统计端（cmd/statistics，独立入口）
#    dist/GoPanel-statistics-linux-arm64
#  面板文件名与 scripts/install.sh 的架构拼接一致，直接作为 Release 附件使用；
#  统计端二进制**只用于镜像 COPY**（统计端不产出二进制发布），
#  通过 BINARY_TARGET=statistics 按需单独构建。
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
#    BUILD_DATE           构建时间（ISO8601，缺省按大陆时区 Asia/Shanghai 生成）
#    GIT_COMMIT           提交哈希（缺省取 CNB_COMMIT / git rev-parse）
#    BINARY_DIST          产物目录（默认 dist/）
#    GO_BUILD_TAGS        编译 tag（**默认空**：全仓无 `//go:build db_sqlite`，
#                         该 tag 是历史遗留的空开关；见变量处注释）
#    TARGET_PLATFORMS     交叉编译目标平台（默认 "amd64 arm64"，
#                         依赖预取与编译**同源**，改一处即两侧同步）
#    BINARY_TARGET        构建目标：panel / statistics / both（默认 both）。
#                         Docker 线各自只编自己那个入口（arm64），
#                         二进制发布线只编 panel（统计端不发布二进制）
#    GOMODCACHE_DIR       两种模式统一的模块缓存目录（默认 <缓存根>/paths/pkg/mod，
#                         与 scripts/cnb/gvt-hook-check.sh 的挂载口径同源）
#    BINARY_MODE          强制工具链模式：host | docker（缺省自动判定）
#
#  ── 拆步开关（ISSUE #3：让「依赖安装 / 编译」在流水线里各自计时）────
#  本脚本默认一步到位（本地直接跑、release 线、以及任何未拆分的调用方都不受影响）；
#  dev 线把它拆成 3 次调用，每次只干一段，于是每段的耗时在构建页面上独立可见：
#    · BINARY_SKIP_FRONTEND=1  只跳过**前端那一段**（不装依赖、不编译前端），
#                              直接吃已产出的前端产物
#                              （frontend/management/dist 与 frontend/statistics/dist）。
#                              ⚠️ 它**不跳过 Go 编译**：Go 段照常执行（前端产物是
#                              go:embed 的嵌入目标，所以「跳过前端」=「复用已有页面」，
#                              后端该编还是得编）。dev 线第 ② 步要的是「只编前端」，
#                              靠的是下面的 BINARY_SKIP_BACKEND，不要用这个开关去凑。
#    · BINARY_SKIP_DEPS=1      跳过 Go 依赖下载（依赖已由前一步**按同一口径**
#                              —— 同样的 TARGET_PLATFORMS × GO_BUILD_TAGS —— 下好）。
#                              ⚠️ 这条的成立前提是两侧作用域一致：预取按目标平台逐套
#                              GOOS/GOARCH 铺过、tag 也一致。若只裸跑一次
#                              `go mod download`，编译阶段仍会补下载（ISSUE #3 二轮）。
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
#    GO_CACHE_ROOT        缓存根目录（缺省自动选：优先节点共享目录，
#                         仓外兜底。唯一计算处见 scripts/cnb/cache-root.sh，
#                         ISSUE #156；工作区带构建号、跨构建本就不持久）
#    GO_BUILD_JOBS        Go 编译并发（GOMAXPROCS，缺省 8；0/空=不限制，
#                         即回到「按节点核数拉满」的旧行为，ISSUE #156）
#    GOGC_LIMIT           go 的 GOGC 上限（缺省 50；越大峰值内存越高）
#    GOMEMLIMIT_LIMIT     go 的 GOMEMLIMIT（缺省 4GiB）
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
# 依赖缓存根（唯一计算处，与缓存镜像线 / 规范检查线同源）
# shellcheck source=scripts/cnb/cache-root.sh
. "$ROOT_DIR/scripts/cnb/cache-root.sh"
# 工具链镜像的「强制拉取 + 有限重试」（ISSUE #174：docker run 隐式拉取失败 =
# 平台侧 ERR_BAD_RESPONSE，日志里看不出是哪面镜像在拉；这里显式 pull 并重试）
# shellcheck source=scripts/cnb/toolchain-image.sh
. "$ROOT_DIR/scripts/cnb/toolchain-image.sh"

# 容器模式借用的工具链镜像：go 段用 go 镜像、前端段用 node 镜像，
# 与 .cnb/env.yml / image-env.sh 同源（要改就三处一起改）。
NODE_IMAGE="${NODE_IMAGE:-docker.cnb.cool/liumou_site/docker/node:latest}"
GOLANG_IMAGE="${GOLANG_IMAGE:-docker.cnb.cool/liumou_site/gvt/check-go:latest}"

# 构建信息
# 缺省按大陆时区生成；构建机若缺 tzdata（TZ=Asia/Shanghai 会静默退回 UTC），
# 改用不依赖 zoneinfo 的 POSIX 时区串 CST-8（UTC+8），保证时间与 +08:00 后缀一致。
if [ -z "${BUILD_DATE:-}" ]; then
  _cnb_build_tz=Asia/Shanghai
  [ "$(TZ=$_cnb_build_tz date +%z 2>/dev/null)" = '+0800' ] || _cnb_build_tz=CST-8
  BUILD_DATE="$(TZ=$_cnb_build_tz date +'%Y-%m-%dT%H:%M:%S+08:00')"
  unset _cnb_build_tz
fi
GIT_COMMIT="${GIT_COMMIT:-${CNB_COMMIT:-$(git rev-parse HEAD 2>/dev/null || echo unknown)}}"
BUILD_VERSION="${BUILD_VERSION:-${CNB_BRANCH:-dev}}"
BINARY_DIST="${BINARY_DIST:-dist}"

# 版本类型（更新通道）：按版本号形态推导——发布标签（1.2.3 / v1.2.3，
# 数字或 v+数字开头）注入 stable；分支名（master / dev / feature/*）一律
# 注入 dev。此前按「BUILD_VERSION 精确等于 dev」判断，而流水线传入的是
# 分支名（master），导致开发分支构建被误标为 stable（2026-10-06 修正）。
# 面板以它为内置默认更新通道（dev 构建自动跟开发通道，面板内手动切换仍优先）；
# 显式传入 BUILD_CHANNEL 可覆盖推导。
# ⚠️ 必须在 BUILD_VERSION 默认值确定之后推导（直接跑本脚本时 BUILD_VERSION
#    尚未定义会触发 set -u 报错，2026-10-02）。
BUILD_CHANNEL="${BUILD_CHANNEL:-}"
if [ -z "$BUILD_CHANNEL" ]; then
	case "$BUILD_VERSION" in
		[0-9]*|v[0-9]*) BUILD_CHANNEL="stable" ;;
		*) BUILD_CHANNEL="dev" ;;
	esac
fi
# 编译 tag（ISSUE #3）：**缺省为空** —— 全仓 grep 不到任何 `//go:build db_sqlite`，
# 这个 tag 换不来任何构建差异（历史遗留的空开关）。留着它只有一个副作用：
# 「依赖预取」与「编译」的 tag 不一致会让两侧的模块图不同 → 编译时再去补下载。
# 需要历史口径时显式传：`GO_BUILD_TAGS=db_sqlite bash scripts/cnb/build-binaries.sh`。
GO_BUILD_TAGS="${GO_BUILD_TAGS:-}"

# 交叉编译的目标平台（ISSUE #3）：**唯一定义**，依赖预取与编译都从这里取。
# ⚠️ 两处必须同源：预取的模块图 = 编译要用的模块图，否则「后端依赖安装」白做，
#    编译阶段会再走一次网络（ISSUE #3 用户观察到的「又下了一遍」根因）。
# 格式：<GOARCH>[:<GOARM>]，与 build_one 的调用一一对应。
# 本机原生平台只是**附加**项，不放进这里 —— 见 ensure_go_mod_deps 的说明。
TARGET_PLATFORMS="${TARGET_PLATFORMS:-amd64 arm64}"

# 构建目标（2026-11-17）：panel（面板）/ statistics（统计端）/ both（默认）。
#   · 二进制发布线只打面板（统计端不产出二进制发布）；
#   · 统计端 Docker 线只编 statistics；客户端不构建 Docker 镜像。
BINARY_TARGET="${BINARY_TARGET:-both}"
case "$BINARY_TARGET" in
	panel) BUILD_PANEL=1; BUILD_STATISTICS=0 ;;
	statistics) BUILD_PANEL=0; BUILD_STATISTICS=1 ;;
	both) BUILD_PANEL=1; BUILD_STATISTICS=1 ;;
	*) die "BINARY_TARGET 只支持 panel / statistics / both，收到: $BINARY_TARGET" ;;
esac
log "构建目标=$BINARY_TARGET（面板=$BUILD_PANEL 统计端=$BUILD_STATISTICS）"

# 依赖源（容器模式显式注入：容器不会继承宿主机的 .npmrc）
NPM_REGISTRY="${NPM_REGISTRY:-${npm_config_registry:-https://registry.npmmirror.com}}"

MODULE="cnb.cool/liumou178/GoPanel"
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
# 前端一律走 pnpm：node 且（pnpm 或 corepack 托管）都就位才算「就地执行」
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
	die "宿主机缺少 go 或 node，且没有可用的 docker 引擎——无法构建多架构二进制。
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
# 构建缓存目录：放**工作区之外**的稳定目录（自托管 runner 跨构建持久）。
# 此前放 /tmp：节点重启 / 临时目录清理后 GOMODCACHE 丢失，每次构建全量
# 重新拉取依赖（即使走 goproxy 镜像也要数分钟）。
#  ── 缓存落点（2026-10-13 ISSUE #156 / 2026-10-14 ISSUE #165）──
#  两条理由都要求它**在工作区之外**：
#    · 工作区路径带构建号（/data/orange-ci/runner/<id>/<SN>-001~f37/workspace），
#      **每次构建都是新目录** ⇒ 放在工作区里的缓存下一次构建根本不存在，
#      「跨构建持久」不成立。现场证据：同一份依赖在「后端依赖安装」刚下完 1m14s，
#      紧接着的「后端编译」又 `go: downloading …` 了 **253 个模块**（00:02:40 起）；
#    · 工作区里的缓存会被 **gvt 的全仓扫描**（后端模块 dir="."，且不读 .gitignore）
#      当成源码，见下面那段。
#  可用 GO_CACHE_ROOT 显式覆盖。
#  ⚠️ 兜底**不退回工作区**（2026-10-14，构建 cnb-709-1k4s01fdm）：缓存落进
#     工作区会被后端 gvt（dir="."）当源码扫，详见 scripts/cnb/cache-root.sh 头部。
#     cnb_cache_root 保证给出仓外路径（连 /tmp 都写不进时它也照给，
#     只是后续 mkdir 会失败 —— 那样 go 用默认的 $HOME/go，不持久但不出错项）。
if [ -z "${GO_CACHE_ROOT:-}" ]; then
	GO_CACHE_ROOT="$(cnb_cache_root "$ROOT_DIR")" || GO_CACHE_ROOT=""
	[ -n "$GO_CACHE_ROOT" ] || GO_CACHE_ROOT="${TMPDIR:-/tmp}/gopanel-build-cache"
fi
mkdir -p "$GO_CACHE_ROOT" 2>/dev/null || true
GO_TMP_DIR="${GO_TMP_DIR:-$GO_CACHE_ROOT/gotmp}"
GO_CACHE_DIR="${GO_CACHE_DIR:-$GO_CACHE_ROOT/gocache}"
# ⚠️ 目录名是 `paths` 而不是 `gopath`（2026-10-13）：缓存根会被挂进工具链容器，
#    叫 `gopath` 时容器里的 go 会把 `/src/gopath` 当成「宿主机的 GOPATH」再次解释，
#    语义打架；叫 `paths` 则两边都只是「一个普通的缓存目录」。
#    名字本身不重要，重要的是**与规范检查线的挂载口径逐字一致**
#    （gvt-hook-check.sh 的 deps_cache_mount_args；两处同源由 check-dev-multistage 断言）。
GO_PATH_DIR="${GO_PATH_DIR:-$GO_CACHE_ROOT/paths}"
# 模块缓存（ISSUE #3：host 与 docker 两种模式**必须同一个位置**）。
#   · 历史：docker_env 只透传 GOPATH，而 mirror-env.sh 在宿主机 shell 里把
#     GOMODCACHE 设成 \$HOME/go/pkg/mod。容器模式下两边恰好都落到
#     \$GOPATH/pkg/mod（因为容器里没传 GOMODCACHE），所以「看着没事」；
#     但 host 模式（本地 / 节点自带 go）用的是 \$HOME/go/pkg/mod，
#     于是**本地跑的缓存与节点跑的缓存永远是两份**，
#     「本地先下好、节点复用」这件事从来没发生过。
#   · 现在两个模式统一取同一个值：默认落在 <缓存根>/paths/pkg/mod（缓存根优先
#     节点共享目录，仓外兜底 —— 唯一计算处见 scripts/cnb/cache-root.sh），
#     自托管节点上跨构建持久（与 GOCACHE 同源思路），
#     本地与节点只要工作区路径一致就能互相复用。
#  ⚠️ 容器里必须**显式 -e GOMODCACHE**：容器 POSIX 下 \$HOME 是 /tmp，
#     不传就等于把缓存放回容器内临时层，构建完即丢。
GOMODCACHE_DIR="${GOMODCACHE_DIR:-$GO_PATH_DIR/pkg/mod}"
# ⚠️ 无条件覆盖：mirror-env.sh 已在宿主机 shell 里把 GOMODCACHE 设成
#    $HOME/go/pkg/mod（见其「Go」段），若不覆盖，host 模式就会绕过上面
#    这个统一目录 —— 于是「依赖安装」阶段的下载落到 A 处、编译阶段读 B 处，
#    又是一次全量重下（ISSUE #156 的 253 个模块）。
export GOMODCACHE="$GOMODCACHE_DIR"

# 统一的容器入口：docker_env <image> <workdir-in-container> <cmd...>
# 通过 sh -c 组合（容器内 alpine sh），环境变量在此注入（国内源）。
#
#  ── Go 编译并发与内存（2026-10-13 ISSUE #156 根因修复）────────────
#  `go build` 的编译并发度 = GOMAXPROCS（默认取容器可见的 CPU 数）。本仓库
#  跑在 96 核自托管节点上，容器默认能看到全部 96 核 → go 同时拉起近百个
#  编译子进程，每个都是 cmd/compile + 自己的 GC 堆。实测因此触发
#  `SIGBUS: bus error`（PC 落在 runtime.scanObjectSmall，GC 扫描时踩到
#  映射失效/瞬时缺页的页），编译器进程当场挂掉，整条二进制线判红：
#    构建 cnb-q7j-1k4qs6su9-001「后端编译」：
#    # github.com/caddyserver/caddy/v2/modules/caddytls
#    SIGBUS: bus error  PC=0x493d4 m=17 sigcode=4 addr=0x0
#  这不是代码 bug，是**构建机资源被超配**：并发度按节点核数拉满，而
#  内存/页缓存没跟上。收敛并发即可（编译总时长基本不变，因为瓶颈在
#  单个大包 caddytls 的编译，而不是包数量）。
#  可用 GO_BUILD_JOBS 覆盖；设为 0/空 表示不限制（回到旧行为）。
GO_BUILD_JOBS="${GO_BUILD_JOBS:-8}"
# host 模式传给 go 的取值：0/空表示「交给 go 自己决定」（即回到旧行为）
if [ -n "$GO_BUILD_JOBS" ] && [ "$GO_BUILD_JOBS" != "0" ]; then
	GO_BUILD_JOBS_EFFECTIVE="$GO_BUILD_JOBS"
else
	GO_BUILD_JOBS_EFFECTIVE="$(go env GOMAXPROCS 2>/dev/null || nproc 2>/dev/null || echo 4)"
fi

# 确保工具链镜像在本地：进容器之前显式 pull（带有限重试）。
#
#  ── 为什么必须显式拉（ISSUE #174 现场）───────────────────────
#  `docker run <镜像>` 对「本地没有该镜像」是**隐式拉取**，拉取失败时
#  调用方拿到的只是一个引擎级错误 —— 现场（构建 cnb-b9j-1k4t2s2g6-002）
#  表现为「前端编译」stage 193ms 判红，错误信息是平台侧的
#  `ERR_BAD_RESPONSE`，日志里**没有一行**说明是哪面镜像、拉取失败在第几层，
#  读起来完全不像环境问题。显式 pull 让拉取有独立的输出与退出码，
#  失败还能重试（registry 的 502 / 连接重置多为瞬时故障）。
#  ⚠️ 只在「本地确实没有」时才拉：命中本地镜像时跳过，日常构建零额外开销。
#
#  返回 0 = 镜像可用；非 0 = 拉取重试后仍失败（调用方须明确报错，不静默降级）。
ensure_toolchain_image() {
	_eti_image="$1"
	case "$_eti_image" in
	*:latest|*:latest-alpine|*:latest-debian|*:latest-*|*:1.27|*:1.26)
		# 滚动 tag 的本地缓存可能是旧版本（image inspect 命中≠内容最新）：
		# go:latest 在节点缓存成 1.27.3 的现场（cnb-q6b-1k75snesk-001）说明
		# 「命中就不拉」对滚动 tag 不成立 —— 强制刷新，让工具链只有一个答案。
		cnb_pull_image "$DOCKER_BIN" "$_eti_image"
		return 0
		;;
	esac
	"$DOCKER_BIN" image inspect "$_eti_image" >/dev/null 2>&1 && return 0
	cnb_pull_image "$DOCKER_BIN" "$_eti_image"
}

docker_env() {
	docker_env_image="$1"
	docker_env_wd="$2"
	shift 2
	# 并发收敛只在编译/链接链路生效；GOGC/GOMEMLIMIT 让编译器 GC 更积极，
	# 降低峰值内存（配合并发收敛一起把超配掐掉）。
	_docker_go_limits=""
	if [ -n "$GO_BUILD_JOBS" ] && [ "$GO_BUILD_JOBS" != "0" ]; then
		_docker_go_limits="-e GOMAXPROCS=$GO_BUILD_JOBS -e GOGC=${GOGC_LIMIT:-50} -e GOMEMLIMIT=${GOMEMLIMIT_LIMIT:-4GiB}"
	fi
	# 进容器之前先确保镜像在本地（显式 pull + 有限重试，ISSUE #174）：
	# 隐式拉取失败时调用方只看到引擎级 ERR_BAD_RESPONSE，排障时无从下手。
	ensure_toolchain_image "$docker_env_image" ||
		die "工具链镜像不可用（拉取重试后仍失败）：$docker_env_image
      · 这是**拉镜像**这一步失败（registry 502 / 连接重置），不是代码问题；
      · 明细见上方 [toolchain-image] 的输出（镜像名 / 引擎 / 每次的退出码）；
      · 需要临时放大重试次数时设 CNB_IMAGE_PULL_RETRY（默认 3）。"
	# shellcheck disable=SC2086
	"$DOCKER_BIN" run --rm \
		--entrypoint sh \
		--shm-size=1g \
		-u "$CONTAINER_UID:$CONTAINER_GID" \
		-e HOME=/tmp \
		-e GOCACHE="$GO_CACHE_DIR" \
		-e GOPATH="$GO_PATH_DIR" \
		-e GOMODCACHE="$GOMODCACHE" \
		-e GOTMPDIR="$GO_TMP_DIR" \
		-e GOTOOLCHAIN="${GOTOOLCHAIN:-auto}" \
		-e GOTELEMETRY=off \
		-e GOFLAGS="${GOFLAGS:-}" \
		$_docker_go_limits \
		-v "$ROOT_DIR:/src" \
		-w "$docker_env_wd" \
		"$docker_env_image" "$@"
}

# 确保上面那几个 go 目录在容器里存在（幂等）。
# 用法：容器内命令前拼 `$ensure_go_dirs_cmd; <真正的命令>`。
ensure_go_dirs_cmd="mkdir -p '$GO_TMP_DIR' '$GO_CACHE_DIR' '$GO_PATH_DIR' '$GOMODCACHE'"

# 容器入口：显式拉镜像后，把一串命令交给**同一个容器**跑完。
#   docker_run <镜像> <workdir> <命令串>
#
# ── 为什么「多条命令一次 docker run」而不是每条起一次 ──
#  预取 / 多架构交叉编译本来就是「同一条命令换 GOOS/GOARCH」，逐条起容器
#  只是白付几次 `docker run` 的启动 + 挂载开销（缓存命中时每次 1~2s）。
#  拼成一个 sh 脚本一次跑完：日志仍在同一处、失败立刻退出（set -e），
#  外层 stime 照样能定位到是哪一段红的。
#  ⚠️ 命令串里需要**容器内展开**的 $ 一律写成 \$，否则会被宿主机 shell 提前吃掉。
#  ⚠️ 镜像由调用方**显式传入**：go 段用 GOLANG_IMAGE、前端段用 NODE_IMAGE，
#     两者不互相顶替（详见文件头的「镜像各司其职」）。
docker_run() {
	_dr_image="$1"
	_dr_wd="$2"
	shift 2
	ensure_toolchain_image "$_dr_image" ||
		die "构建镜像不可用（拉取重试后仍失败）：$_dr_image
      · 这是**拉镜像**这一步失败（registry 502 / 连接重置 / 无权限），不是代码问题；
      · 明细见上方 [toolchain-image] 的输出（镜像名 / 引擎 / 每次的退出码）；
      · 需要临时放大重试次数时设 CNB_IMAGE_PULL_RETRY（默认 3）。"
	# shellcheck disable=SC2086
	# docker_env 已统一 --entrypoint sh：参数从 -c 开始（再写一个 sh 会变成
	# `sh sh -c …`，报「cannot open sh」—— cnb-ti9-1k75ttu1o-001 现场）。
	docker_env "$_dr_image" "$_dr_wd" -c "$*"
}


# ------------------------------------------------------------
# Go 模块依赖下载（**独立一步**：ISSUE #3 要求「后端依赖安装」单独可见）
#
#  ── 为什么要按「目标平台 × 构建 tag」预取（ISSUE #3 二轮修复）────
#  用户观察：③「后端依赖安装」已经单独下了依赖，④「后端编译」的日志里
#  又出现一轮下载。根因**不是**有人把 go mod download 跑了两遍，而是
#  **两侧的模块图口径不一致**：
#    · Go 按「构建配置」解析模块图。裸跑 `go mod download` 默认用**本机**
#      GOOS/GOARCH（节点是 linux/arm64），而编译用 GOOS=linux GOARCH=amd64 /
#      arm64 / arm —— amd64 与 arm/v7 这两套配置从没被喂过；
#    · 带 `-tags` 编译、预取不带 tags 时，被 tag 关掉的包的依赖不在预取
#      的模块集里。
#  本仓库 `modernc.org/sqlite` / `github.com/mattn/go-sqlite3` 这类依赖含大量
#  per-arch 文件，换 arch 就要补下载 —— 于是 ④ 里出现「又下了一遍」。
#  修法（推荐方案，ISSUE #3）：**让 ③ 的作用域覆盖 ④ 的全部构建配置**，
#  用与编译**同源的** TARGET_PLATFORMS 逐平台预取：
#    · `GOOS=… GOARCH=… GOARM=… go mod download`，三平台各一次，
#      模块图与编译完全同源（比 `go mod download all` 精准，不多拉无关模块）；
#    · tag 由同一个 GO_BUILD_TAGS 提供，两侧不可能漂移。
#  ⚠️ 本机原生平台也跑一遍：`go build` 的构建列表里含**本机**目标（toolchain
#     自身、go:embed 相关的宿主平台解析），漏掉它会留下一小撮「编译时才下」。
#
#  其他口径（别改）：
#   · **必须放在清理 dist/ 之前**：dev 线第 ④ 步（BINARY_SKIP_DEPS=1）进来时
#     绝不能把上一步的 dist/ 清掉；
#   · **不要给 `go mod download` 加 `-mod`**：`-mod` 是 build/list 系的 flag，
#     Go 1.26 的 `go mod download` 不认它（实测 `flag provided but not defined: -mod`，
#     返回码 2）—— 依赖缺项时返回码非 0，由 set -e 如实暴露即可。
# ------------------------------------------------------------

# 把 TARGET_PLATFORMS（"amd64 arm64"）转成 `GOOS/GOARCH[/GOARM]` 列表。
# 末尾**追加本机原生平台**（去重）：编译的构建列表包含宿主平台，预取必须覆盖。
#
# ⚠️ 原生平台 = **真正执行 go 的那台机的** GOOS/GOARCH（ISSUE #196）。
#    host 模式取自宿主机 go；docker 模式取自容器里的 go —— 两者通常都是
#    linux/<节点架构>，但**不能靠假设**：镜像换底座、节点换架构都会变，
#    而"预取漏了一个平台"的症状是「依赖安装白跑，编译期又下载一遍」，
#    排查成本远高于这里多问一句。调用方通过 CNB_NATIVE_PLATFORM 传入。
prefetch_platforms() {
	_pf_native="${CNB_NATIVE_PLATFORM:-$(go env GOOS 2>/dev/null || echo linux)/$(go env GOARCH 2>/dev/null || echo arm64)}"
	_pf_out=""
	for _pf in $TARGET_PLATFORMS; do
		_pf_arch="${_pf%%:*}"
		_pf_arm=""
		case "$_pf" in *:*) _pf_arm="${_pf#*:}" ;; esac
		_pf_item="linux/$_pf_arch"
		[ -n "$_pf_arm" ] && _pf_item="$_pf_item/$_pf_arm"
		case " $_pf_out " in *" $_pf_item "*) ;; *) _pf_out="${_pf_out:+$_pf_out }$_pf_item" ;; esac
	done
	case " $_pf_out " in *" $_pf_native "*) ;; *) _pf_out="${_pf_out:+$_pf_out }$_pf_native" ;; esac
	printf '%s\n' "$_pf_out"
}

# `go mod download` 的可选 flag（-tags 只影响模块图裁剪，不会改变产物）
mod_download_flags() {
	# shellcheck disable=SC2086
	printf '%s' "${GO_BUILD_TAGS:+-tags=$GO_BUILD_TAGS}"
}

# 容器内的预取命令：逐平台 GOOS/GOARCH[/GOARM] 跑 go mod download
prefetch_cmd_container() {
	_pc_cmd=""
	for _pc_pf in $1; do
		_pc_os="${_pc_pf%%/*}"
		_pc_rest="${_pc_pf#*/}"
		_pc_arch="${_pc_rest%%/*}"
		_pc_arm=""
		case "$_pc_rest" in */*) _pc_arm="${_pc_rest#*/}" ;; esac
		_pc_cmd="$_pc_cmd GOOS='$_pc_os' GOARCH='$_pc_arch' GOARM='$_pc_arm' go mod download $2;"
	done
	printf '%s' "$_pc_cmd"
}

ensure_go_mod_deps() {
	if [ "${BINARY_SKIP_DEPS:-0}" = "1" ]; then
		log "跳过 Go 依赖下载（BINARY_SKIP_DEPS=1，依赖已由前一步按同一口径装好）"
		return 0
	fi
	_ed_platforms="$(prefetch_platforms)"
	_ed_flags="$(mod_download_flags)"
	log "下载 Go 依赖（覆盖编译的全部构建配置：平台 [$_ed_platforms] tag [${GO_BUILD_TAGS:-无}]）"
	if [ "$MODE" = "host" ]; then
		for _ed_pf in $_ed_platforms; do
			_ed_os="${_ed_pf%%/*}"
			_ed_rest="${_ed_pf#*/}"
			_ed_arch="${_ed_rest%%/*}"
			_ed_arm=""
			case "$_ed_rest" in */*) _ed_arm="${_ed_rest#*/}" ;; esac
			# shellcheck disable=SC2086
			CGO_ENABLED=0 GOOS="$_ed_os" GOARCH="$_ed_arch" GOARM="$_ed_arm" \
				go mod download $_ed_flags
		done
	else
		# 原生平台由**容器里的 go** 自己报（同一次 docker run 内解析并直接使用），
		# 宿主机侧不猜、也不用宿主机的 go —— 容器模式可能根本没有宿主机 go。
		docker_run "$GOLANG_IMAGE" /src "$ensure_go_dirs_cmd
_native_pf=\"\$(go env GOOS)/\$(go env GOARCH)\"
echo \"[cnb-build-binaries] 容器内原生平台：\$_native_pf\"
$(prefetch_cmd_container "$_ed_platforms" "$_ed_flags") GOOS=\"\${_native_pf%%/*}\" GOARCH=\"\${_native_pf#*/}\" go mod download $_ed_flags;"
	fi
}

# ------------------------------------------------------------
# 2. 前端构建（架构无关，只做一次）
#    两处产物都是 go:embed 的嵌入目标（见 frontend/embed.go）：
#      · frontend/management/dist  管理端 SPA（面板形态）
#      · frontend/statistics/dist  统计站 SPA（统计端形态的公共统计页）
#    统计站是 ISSUE #188 新增的第二套 vite 工程：漏构建它不会让编译失败
#    （embed 的是空目录），而是统计端打开后整页 404 —— 所以这里必须两处都建。
# ------------------------------------------------------------
# ⚠️ 依赖安装与编译**分开存放于两处**（ISSUE #3：方便分别计时）：
#    · dev 线先跑 scripts/cnb/frontend-install.sh（pnpm install，独立 stage 计时），
#      再以 BINARY_SKIP_BACKEND=1 进本脚本（只做前端段）—— 两套前端产物
#      （frontend/{management,statistics}/dist）是 go:embed 的嵌入目标，
#      **同一 job 内跨 stage 传递**；
#    · 本地直接跑本脚本 / release 线仍走下面的「兜底安装 + 编译」，
#      用于兼容「没按 dev 线拆分入口」的调用方（不拆也能构建成功）。
# 需要构建的前端工程（目录名 → 产物目录），顺序即构建顺序。
# 可被调用方覆盖：统计端镜像线只建 statistics，客户端二进制发布线只建
# management（统计端不发布二进制；客户端不构建 Docker）。
FRONTEND_APPS="${FRONTEND_APPS:-frontend/management frontend/statistics}"

if [ "${BINARY_SKIP_FRONTEND:-0}" = "1" ]; then
	log "跳过前端构建（BINARY_SKIP_FRONTEND=1，复用已有前端产物）"
else
	log "构建前端（Vite → frontend/*/dist）"
	# 宿主机可能只有 corepack 托管的 pnpm；容器里则统一先用 corepack 激活 packageManager 指定的版本。
	_FA_PNPM="pnpm"
	if [ "$MODE" = "host" ] && ! command -v pnpm >/dev/null 2>&1; then _FA_PNPM="corepack pnpm"; fi
	# 逐个前端工程：先在**宿主机侧**判断依赖是否最新（省掉不必要的 pnpm install），
	# 再在 host / 容器里跑 vite build。两个工程的 lock 哈希与标记各算各的。
	for _fa_dir in $FRONTEND_APPS; do
		[ -f "$_fa_dir/pnpm-lock.yaml" ] || die "缺少 $_fa_dir/pnpm-lock.yaml（pnpm install 必需）"
		# 依赖安装提速：pnpm-lock 未变化且 node_modules 完好时跳过 pnpm install
		# （pnpm 不做全量删除重装，但依赖没变的日常 push 也没必要再跑一遍）。
		# dev 线的正常入口是 frontend-install.sh（独立计时），走到这里说明依赖
		# 还没装（本地直接跑本脚本 / release 线），故这里保留兜底安装。
		_fa_lock_hash="$(sha256sum "$_fa_dir/pnpm-lock.yaml" | cut -d' ' -f1)"
		_fa_lock_mark="$_fa_dir/node_modules/.lock-hash"
		_fa_need_install=1
		if [ -d "$_fa_dir/node_modules" ] && [ -f "$_fa_lock_mark" ] \
			&& [ "$(cat "$_fa_lock_mark" 2>/dev/null)" = "$_fa_lock_hash" ]; then
			_fa_need_install=0
			log "$_fa_dir 依赖未变化（pnpm-lock 哈希一致），跳过 pnpm install"
		fi
		_fa_install_snippet=""
		if [ "$_fa_need_install" = "1" ]; then
			_fa_install_snippet="$_FA_PNPM install --frozen-lockfile --config.confirmModulesPurge=false --fetch-timeout=600000 --config.fetch-retries=5 && printf '%s' $_fa_lock_hash > node_modules/.lock-hash && "
		fi
		# 依赖来自缓存镜像时 node_modules 已经在位，只是标记缺失/落后 —— 补上即可，
		# 不必为一个标记重跑几分钟的 pnpm install（缓存镜像 use 模式下就是这个形态）。
		if [ "$_fa_need_install" = "1" ] && [ -d "$_fa_dir/node_modules" ] \
			&& [ -n "$(ls -A "$_fa_dir/node_modules" 2>/dev/null)" ]; then
			printf '%s' "$_fa_lock_hash" > "$_fa_lock_mark" 2>/dev/null || true
			_fa_need_install=0
			log "$_fa_dir 依赖已在位（缓存镜像取出），补写 lock 标记后跳过 pnpm install"
		fi
		log "构建 $_fa_dir（pnpm run build）"
		if [ "$MODE" = "host" ]; then
			(
				cd "$_fa_dir"
				$_fa_install_snippet $_FA_PNPM run build
			)
		else
			# 前端归 node 镜像（各司其职）：不借 go 镜像、也不借上传镜像。
			# ⚠️ 依赖源显式传参：容器里（HOME=/tmp）不会有宿主机的 .npmrc，
			#    镜像自带的是官方源 —— 国内节点上那是几分钟的超时而不是加速。
			docker_run "$NODE_IMAGE" "/src/$_fa_dir" "corepack enable >/dev/null 2>&1 || true; npm_config_registry='$NPM_REGISTRY' NPM_CONFIG_REGISTRY='$NPM_REGISTRY' $_fa_install_snippet pnpm run build"
		fi
	done
	for _fa_dir in $FRONTEND_APPS; do
		[ -d "$_fa_dir/dist" ] || die "$_fa_dir 未产出 dist——go:embed 将嵌入空目录"
	done
fi

# ------------------------------------------------------------
# 2.5 前端段结束：dev 线「前端编译」stage 到此为止
#
#  `BINARY_SKIP_BACKEND=1` ⇒ 本轮只负责把两套前端产物（management / statistics）
#  编出来（都是 go:embed 的嵌入目标，交给后面的 stage），**完全不碰 Go**：
#    · 不停留 dist/、不清 dist/、不下载 Go 依赖 —— 后端三步由 ③④ 负责；
#    · 这样「前端编译」这一步的耗时就是纯前端耗时，
#      不会被 Go 依赖下载（几分钟）或多架构编译混进来（ISSUE #3 的初衷）。
#  ⚠️ 这里**不能**用 BINARY_SKIP_FRONTEND 表达同一件事：那个开关只跳前端，
#     Go 段照跑（实测会把整条二进制线干完，耗时全糊在「前端编译」名下）。
# ------------------------------------------------------------
if [ "${BINARY_SKIP_BACKEND:-0}" = "1" ]; then
	log "BINARY_SKIP_BACKEND=1：只做前端段，跳过 Go 依赖下载与交叉编译"
	# 两处产物都要落地：go:embed 嵌入两套 SPA，缺一套就是「编译成功、页面 404」
	for _fb_dir in $FRONTEND_APPS; do
		[ -d "$_fb_dir/dist" ] || die "$_fb_dir 未产出 dist——go:embed 将嵌入空目录"
		log "  · $_fb_dir/dist 共 $(find "$_fb_dir/dist" -type f | wc -l | tr -d ' ') 个文件"
	done
	log "前端段完成"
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
#    产物名与 install.sh 的架构拼接一致：GoPanel-linux-<arch>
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

# 实际版本号随产物发布（dist/BUILD_BASE_VERSION → Release 附件）：开发通道的
# 发布标签恒为 dev，但面板「升级预览」需要展示构建对应的真实版本号（gvt 版本
# 集合锚点，非 ldflags 注入的 dev）。这里从锚点源码直接读，避免再起一次 go 进程。
BASE_VERSION="$(awk -F'"' '/^[[:space:]]*Version:[[:space:]]*"/{print $2; exit}' internal/bootstrap/bootstrap.go)"
case "$BASE_VERSION" in
'' | *[!0-9A-Za-z._+-]*)
	log "警告：未能从 internal/bootstrap/bootstrap.go 解析出版本锚点，不发布 BUILD_BASE_VERSION"
	;;
*)
	printf '%s\n' "$BASE_VERSION" > "$BINARY_DIST/BUILD_BASE_VERSION"
	;;
esac

build_one() { # build_one <goarch> <goarm> <suffix>
	_goarch="$1"
	_goarm="$2"
	_suffix="$3"
	_out="$BINARY_DIST/GoPanel-linux-${_goarch}${_suffix}"
	_stats_out="$BINARY_DIST/GoPanel-statistics-linux-${_goarch}${_suffix}"
	_container_cmd=""

	if [ "$BUILD_PANEL" = "1" ]; then
		log "交叉编译 → $(basename "$_out")（GOOS=linux GOARCH=${_goarch}${_goarm:+ GOARM=$_goarm}）"
	fi
	if [ "$BUILD_STATISTICS" = "1" ]; then
		log "交叉编译 → $(basename "$_stats_out")（统计端独立入口 ./cmd/statistics）"
	fi

	# ⚠️ `-ldflags` 必须**整体作为一个参数**传给 go（go 的 flag 解析只吃下一个
	#    参数；拆成多个会被当成未知 flag）。故用引号把 $LDFLAGS 包成一个词。
	if [ "$MODE" = "host" ]; then
		# 并发与内存同样收敛（见 docker_env 上方 ISSUE #156 的根因说明）：
		# 宿主机直跑时 go 直接吃满节点核数，症状与容器模式一模一样。
		if [ "$BUILD_PANEL" = "1" ]; then
			CGO_ENABLED=0 GOOS=linux GOARCH="$_goarch" GOARM="$_goarm" \
				GOMAXPROCS="$GO_BUILD_JOBS_EFFECTIVE" GOGC="${GOGC_LIMIT:-50}" \
				GOMEMLIMIT="${GOMEMLIMIT_LIMIT:-4GiB}" \
				go build -tags "$GO_BUILD_TAGS" -trimpath -ldflags "$LDFLAGS" -o "$_out" .
		fi
		if [ "$BUILD_STATISTICS" = "1" ]; then
			CGO_ENABLED=0 GOOS=linux GOARCH="$_goarch" GOARM="$_goarm" \
				GOMAXPROCS="$GO_BUILD_JOBS_EFFECTIVE" GOGC="${GOGC_LIMIT:-50}" \
				GOMEMLIMIT="${GOMEMLIMIT_LIMIT:-4GiB}" \
				go build -tags "$GO_BUILD_TAGS" -trimpath -ldflags "$LDFLAGS" -o "$_stats_out" ./cmd/statistics
		fi
	else
		# 容器内交叉编译：CGO_ENABLED=0 下无需任何目标架构工具链 / QEMU，
		# 容器跑本机架构，go 自己交叉出目标架构。
		_container_cmd="$ensure_go_dirs_cmd
export CGO_ENABLED=0 GOOS=linux GOARCH='$_goarch' GOARM='$_goarm'
"
		if [ "$BUILD_PANEL" = "1" ]; then
			_container_cmd="${_container_cmd}go build -tags '$GO_BUILD_TAGS' -trimpath -ldflags \"$LDFLAGS\" -o '$_out' .
"
		fi
		if [ "$BUILD_STATISTICS" = "1" ]; then
			_container_cmd="${_container_cmd}go build -tags '$GO_BUILD_TAGS' -trimpath -ldflags \"$LDFLAGS\" -o '$_stats_out' ./cmd/statistics
"
		fi
		docker_run "$GOLANG_IMAGE" /src "$_container_cmd"
	fi

	if [ "$BUILD_PANEL" = "1" ] && [ ! -f "$_out" ]; then
		die "未产出 $_out"
	fi
	if [ "$BUILD_STATISTICS" = "1" ] && [ ! -f "$_stats_out" ]; then
		die "未产出 $_stats_out（统计端独立入口）"
	fi
}

# 步骤级计时（ISSUE #3）：即使整脚本由外层 stage-time 计时，
# 这里也把「每个架构」与「打包」各自的耗时打出来 ——
# 「总时长 8 分钟」对优化没用，知道是各架构平分还是某个架构特别慢才有用。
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

# 一次容器内编完全部目标架构（ISSUE #196 的成本优化，不改镜像口径）：
# 多架构本来就是「同一条 go build 换 GOOS/GOARCH」，一次 docker run 跑完即可。
build_all_container() {
	# 每架构一行（与 TARGET_PLATFORMS 同源：产物名 = GoPanel-linux-<arch>，口径唯一）
	_cmd="$ensure_go_dirs_cmd
export CGO_ENABLED=0
export GOGC='${GOGC_LIMIT:-50}' GOMEMLIMIT='${GOMEMLIMIT_LIMIT:-4GiB}'
"
	if [ -n "$GO_BUILD_JOBS" ] && [ "$GO_BUILD_JOBS" != "0" ]; then
		_cmd="$_cmd export GOMAXPROCS='$GO_BUILD_JOBS'
"
	fi
	for _pf in $TARGET_PLATFORMS; do
		_pf_arch="${_pf%%:*}"
		_pf_arm=""
		case "$_pf" in *:*) _pf_arm="${_pf#*:}" ;; esac
		_out="$BINARY_DIST/GoPanel-linux-${_pf_arch}"
		_stats_out="$BINARY_DIST/GoPanel-statistics-linux-${_pf_arch}"
		if [ "$BUILD_PANEL" = "1" ]; then
			_cmd="$_cmd echo '[cnb-build-binaries] 交叉编译 → $(basename "$_out")（GOOS=linux GOARCH=${_pf_arch}${_pf_arm:+ GOARM=$_pf_arm}）'
GOOS=linux GOARCH='$_pf_arch' GOARM='$_pf_arm' go build -tags '$GO_BUILD_TAGS' -trimpath -ldflags \"$LDFLAGS\" -o '$_out' .
"
		fi
		if [ "$BUILD_STATISTICS" = "1" ]; then
			_cmd="$_cmd echo '[cnb-build-binaries] 交叉编译 → $(basename "$_stats_out")（统计端独立入口 ./cmd/statistics）'
GOOS=linux GOARCH='$_pf_arch' GOARM='$_pf_arm' go build -tags '$GO_BUILD_TAGS' -trimpath -ldflags \"$LDFLAGS\" -o '$_stats_out' ./cmd/statistics
"
		fi
	done
	stime "交叉编译（全部目标，单容器）" docker_run "$GOLANG_IMAGE" /src "$_cmd"
}

if [ "$MODE" = "host" ]; then
	for _bh_pf in $TARGET_PLATFORMS; do
		_bh_arch="${_bh_pf%%:*}"
		_bh_arm=""
		case "$_bh_pf" in *:*) _bh_arm="${_bh_pf#*:}" ;; esac
		stime "交叉编译 $_bh_pf" build_one "$_bh_arch" "$_bh_arm" ""
	done
else
	build_all_container
fi

# ------------------------------------------------------------
# 5. 压缩打包（ISSUE #238：先压缩再上传发布）
#    · 每个裸二进制 → dist/GoPanel-linux-<arch>.tar.gz（包内同名裸文件）
#    · 汇总 dist/SHA256SUMS（下载后可校验）
#    · 默认删掉裸二进制，dist/ 只剩归档 + 校验和 ⇒ 上传脚本天然只传压缩包
#    ⚠️ 打包用 tar/gzip（不做条件分支）：debian/alpine/busybox 基础镜像都自带，
#       比额外拉 xz/zstd 容器更省事，也少一条可能判红的依赖路径。
# ------------------------------------------------------------
if [ "${BINARY_PACK:-1}" = "1" ]; then
	# 打包耗时（ISSUE #3）：gzip 全部架构 ~150MB，慢的时候和一次交叉编译同量级
	_pack_t0="$(date +%s 2>/dev/null || echo 0)"
	log "压缩打包（gzip，产出 .tar.gz + SHA256SUMS）"
	for raw in "$BINARY_DIST"/GoPanel-linux-* "$BINARY_DIST"/GoPanel-statistics-linux-*; do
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
		for raw in "$BINARY_DIST"/GoPanel-linux-* "$BINARY_DIST"/GoPanel-statistics-linux-*; do
			case "$raw" in *.tar.gz | *.sha256) continue ;; esac
			[ -f "$raw" ] && rm -f "$raw"
		done
		log "已删除裸二进制（BINARY_KEEP_RAW=1 可保留）"
	fi
	# 校验和：对**归档**算，供下载后 `sha256sum -c` 使用
	# ⚠️ 文件名写进 SHA256SUMS 时用裸文件名（不带 dist/ 前缀）——
	#    用户下载后与归档同目录，`sha256sum -c SHA256SUMS` 才能直接命中。
	: > "$BINARY_DIST/SHA256SUMS"
	for arc in "$BINARY_DIST"/*.tar.gz; do
		[ -f "$arc" ] || continue
		( cd "$BINARY_DIST" && sha256sum "$(basename "$arc")" ) >> "$BINARY_DIST/SHA256SUMS"
	done
	log "校验和已写入 $BINARY_DIST/SHA256SUMS"
	log "压缩打包用时 $(( $(date +%s 2>/dev/null || echo 0) - _pack_t0 ))s"
fi

log "构建完成，产物如下："
find "$BINARY_DIST" -type f -exec ls -lh {} + | sed 's/^/  /'
