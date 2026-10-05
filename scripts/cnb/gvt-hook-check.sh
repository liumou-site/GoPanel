#!/usr/bin/env bash
# ============================================================
#  gvt 规范检查（**直接调用 gvt 本体**，按变更选模块跑 `gvt hook -m`）
#
#  诉求（ISSUE #14，2026-10-05 用户订正）：
#    「要直接调用 gvt 且使用 -m 语义，如果前端变更就检查前端，
#      如果后端变动就检查后端」。
#
#  ── 与上一版（PR #15）的区别：不再「按配置逐项重放」──────────
#  上一版把 .gvt 配置读进 shell、用 grep/go 逐项重放了一遍检查。
#  那样做等于**在 CI 里维护第二套门禁实现**：gvt 升级、检查项语义变化
#  （如 auto_fix、bound_hooks、后缀规则）都得同步跟，迟早漂移。
#  现在改为：**装 gvt，跑 `gvt hook -m <模块>`**，口径 100% 由 gvt 本体决定，
#  本脚本只负责「装工具 + 按变更挑模块 + 借工具链容器」。
#
#  ── 为什么是 `-m` 而不是默认 / `-t` / `-a` ──────────────────
#    · `gvt hook`（无参）＝按 **git 状态**（暂存+工作区+未跟踪）挑文件。
#      流水线的工作区是平台克隆的，没有「本次推送的暂存区」这个输入，
#      直接跑要么空过（假绿）要么把整仓当改动（假红）。
#    · `gvt hook -t` ＝只看暂存区，同上，在 CI 里没有意义。
#    · `gvt hook -a` ＝全项目扫描，但**不区分模块**，等于前后端一起扫，
#      与「前端变更就查前端、后端变更就查后端」不符。
#    · `gvt hook -m <模块>` ＝**对指定模块全量检查**（不依赖 git 状态），
#      正是诉求要的语义：模块由调用方按变更挑，检查范围由 gvt 按模块定。
#
#  ── 模块标识：必须是**与检出目录名无关**的稳定写法 ──────────
#  gvt 的模块标识由 ResolveModuleTOMLPath（v0.29.0）按三条规则解析：
#    ① 内置名：`backend` → `backend/backend.toml`、`portal` → `frontend/portal.toml`…
#    ② 模块目录：`id == 该模块配置里的 dir`
#    ③ 配置文件名：`id == .gvt/hook/<子目录>/<文件名>.toml`（或去后缀）
#  本仓库两个模块，选的都是**不随检出目录变**的标识：
#    · 后端 `backend`              → .gvt/hook/backend/backend.toml（dir="."），走①
#    · 前端 `frontend/management`  → .gvt/hook/frontend/frontend-management.toml，走②
#
#  ⚠️ 后端模块为什么把配置改名为 `backend.toml`（2026-10-05 实测教训）：
#     后端 dir="."，gvt 派生出的模块名是**仓库根目录的基名** —— CI 克隆到
#     `workspace/` 就叫 workspace，本地克隆到 `GoPanel/` 就叫 GoPanel。
#     而③那条规则要求「文件名 == 派生名」，于是 `GoPanel.toml` 在 CI 里解析不到
#     （要找的是 `workspace.toml`）。更坑的是失败方式：ResolveModuleTOMLPath
#     返回 error → gvt 只打一行「✗ 部分检查失败」并 exit 1，**不说模块没找到**，
#     看起来和「检查没过」一模一样。改名 `backend.toml` 命中①内置分支后，
#     标识恒为 `backend`，CI 与本地彻底一致。
#  ⚠️ 同理不要用 `-m workspace` / `-m GoPanel` / `-m .`：前两个随检出目录变，
#     第三个在本版本解析不到。
#
#  ── gvt 从哪来：`go install`，版本号由 .gvt 配置决定 ────────
#  gvt 是 Go 工具（cmd/gvt，模块路径 cnb.cool/liumou_site/gvt）。
#  版本**不在这里硬编码**，而是读 `.gvt/hook/**/*.toml` 的 `gvt_version`
#  —— 那是配置文件的生成版本，也是唯一与配置匹配的版本（单一事实来源）。
#  用 GOBIN 装到 $GVT_TOOL_DIR（默认在**仓库之外**的 $GVT_HOOK_CACHE_BASE 下，
#  自托管节点上跨构建持久，装一次复用；⚠️ 不能放仓内，原因见下方缓存说明）。
#  ⚠️ 装出来的二进制必须**静态**（CGO_ENABLED=0）：它要在 golang 与 node
#     两种 alpine 容器里共用同一个文件，动态链接必然翻车。
#
#  ── 检查工具：与 gvt **同一个目录**（ISSUE #29）────────────────
#  gvt 的 golangci_lint / goimports / gosec / govulncheck 四项靠 PATH 找工具，
#  找不到就打印「跳过：xx 未安装」（开关是开的，跳过等于不检查）。本脚本在
#  跑检查前调 scripts/cnb/gvt-tools.sh 把它们装进 $GVT_TOOL_DIR —— 与 gvt
#  同一个目录、同一份 PATH，于是「装了 gvt」就等于「检查工具也齐了」。
#  ⚠️ 因此**不能**再单独改 gvt 的安装目录：两者路径一旦分叉，工具就在 PATH 外，
#     四项又会静默退回跳过。
#
#  ── 检查范围：模块级全量（`-m` 的固有语义）─────────────────
#  `gvt hook -m` 会扫描**模块目录下的全部代码文件**，与本地 `gvt hook -a`
#  对单模块的效果一致。这是诉求明说的语义，不再按「本次改动文件」裁剪。
#  ⇒ 若仓库存量代码本身不达标，门禁会首日即红。本脚本**不为此做兜底**
#    （不静默降级、不裁剪范围）：范围该多大由 `.gvt` 配置说了算 ——
#    需要豁免的目录请在对应检查项的 `exclude_dirs` 里声明，而不是在 CI 里
#    偷偷缩小扫描面（那会造出「本地红、CI 绿」的反向漂移）。
#
#  ── 执行形态：与 build-binaries.sh 同一套自适应 ──────────────
#    · host 模式：job 自带 go / node → 就地跑 gvt（最快，零容器开销）；
#    · docker 模式：自托管节点直跑宿主机（官方形态）→ 用节点自带的 docker
#      跑 GOLANG_IMAGE 装 gvt，再按模块用 GOLANG_IMAGE / NODE_IMAGE 执行。
#    引擎探测复用门禁侧既有的 scripts/cnb/host-engine.sh（cnb_resolve_engine），
#    不另造一套：探不到引擎时**明确报错**，绝不静默跳过、不产假绿。
#
#  ── 前端模块先装依赖（ISSUE #29）────────────────────────────
#    前端检查项（prettier / oxlint / tsc / vite）都从**模块目录的 node_modules**
#    取工具，而本流水线是独立平行任务、与 dev-binary 的「前端依赖安装」stage
#    不共享工作区。故跑 `gvt hook -m frontend/*` 前先 `npm ci`（按 package-lock，
#    依赖未变时按 .lock-hash 跳过）。不装就会以「格式化检查失败」的形式报错，
#    看着像代码问题、实则是环境缺依赖。
#
#  ── 可覆盖的环境变量 ────────────────────────────────────────
#    GVT_CHECK_MODE          强制工具链模式：host | docker（缺省自动判定）
#    GVT_CHECK_DRY_RUN=1     只打印将执行的命令，不真跑（本地排障）
#    GVT_CHECK_MODULES       显式指定模块（逗号分隔，跳过变更检测；排障用）
#    GVT_VERSION             覆盖 gvt 版本（缺省读 .gvt 配置的 gvt_version）
#    GVT_HOOK_CACHE_BASE    缓存根目录（默认 ${TMPDIR:-/tmp}/gvt-hook-cache）
#                           ⚠️ 必须在**仓库之外**：后端模块 dir="."，`-m` 会走遍
#                              全仓且不认 .gitignore —— 缓存落在仓内会被当成源码扫描
#                           docker 模式下该目录会**整体挂进容器**（见 engines_run），
#                           否则容器内写出的 gvt 二进制随 --rm 一起消失
#    GVT_TOOL_DIR           gvt 与各检查工具共用的安装目录
#                           （默认 $GVT_HOOK_CACHE_BASE/tools）
#    GO_TMP_DIR / GO_CACHE_DIR / GO_PATH_DIR / GOMODCACHE_DIR
#                           可单独覆盖（默认都在 $GVT_HOOK_CACHE_BASE 下）
#
#  ⚠️ 不要加「失败就跳过」的兜底：这是门禁。拿不到 gvt / 工具链 → 明确报错。
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

log() { printf '[gvt-hook] %s\n' "$*"; }
warn() { printf '[gvt-hook] ⚠️  %s\n' "$*" >&2; }
die() {
	printf '[gvt-hook] ❌ %s\n' "$*" >&2
	exit 1
}

# 国内镜像加速（npm / Go；脚本内会再次 source 兜底）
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

GOLANG_IMAGE="${GOLANG_IMAGE:-golang:1.26-alpine}"
NODE_IMAGE="${NODE_IMAGE:-node:22-alpine}"

# ------------------------------------------------------------
# 模块清单：`gvt hook -m` 的标识 + 各自「什么变更该查它」的路径判定
#
#  标识用**相对根的 toml 路径**（不是模块名）：模块名随文件名走，
#  而 toml 路径是 .gvt/hook/ 里的客观事实，改名/改名歧义都不会误伤。
#  ⚠️ 新增/重命名 .gvt/hook/ 下的模块配置时，必须同步改这里，
#     否则新模块的变更不会被检查（假绿）。
#  ⚠️ 改后端/前端目录时（.gvt 里的 dir）也要同步改这两行标识。
# ------------------------------------------------------------
#  ⚠️ 后端标识必须写 `backend`（对应 .gvt/hook/backend/backend.toml），
#     **不能**写 `backend/GoPanel.toml` 或 `workspace`：
#     后端模块的 dir="."，gvt 派生的模块名是**仓库根目录的基名**（CI 里叫
#     workspace、本地可能叫 GoPanel），而解析用的是 `.gvt/hook/<subdir>/<名>.toml`。
#     一旦文件名与派生名不一致，ResolveModuleTOMLPath 直接返回错误，
#     gvt 只打一行「检查失败」并以 1 退出，**看不出是模块没找到**
#     （本地与 probe 仓均已复现，极易误判为「检查没过」）。
#     把文件命名为 `backend.toml` 即命中 gvt 的内置模块分支（恒为
#     `backend/backend.toml`），标识从此与检出目录名无关，CI/本地一致。
BACKEND_ID="backend"
BACKEND_TOML=".gvt/hook/backend/backend.toml"
#  前端模块 dir="frontend/management"，是自定义模块，标识按**目录路径**解析
#  （ResolveModuleTOMLPath 的 `id == strings.ToLower(m.Dir)` 分支），
#  同样与检出目录名无关。
FRONTEND_ID="frontend/management"
FRONTEND_TOML=".gvt/hook/frontend/frontend-management.toml"

# ------------------------------------------------------------
# 检查范围：本次 push 改动的文件（**只用来决定「跑哪些模块」**）
#
#  ⚠️ 注意职责边界：范围不做文件裁剪（那是 `-m` 的事，全模块扫描），
#     只回答「这次改动可能影响哪些模块」。判定的依据是**模块目录**：
#     改了 frontend/management/** → 跑前端模块；改了 Go/依赖清单 → 跑后端。
#
#  基线取法：git diff --name-only <base> HEAD。base 依次尝试
#  CNB_BUILD_BEFORE_SHA / CNB_BEFORE_SHA / CNB_PUSH_BEFORE（平台注入，
#  上一次构建的提交），拿不到时退化到 HEAD~1；单提交仓库退化为「本次提交的
#  文件」（用 `git show --name-only`），绝不用 `git ls-files`（那会变成全仓）。
# ------------------------------------------------------------
changed_files() {
	_base=""
	for _c in "${CNB_BUILD_BEFORE_SHA:-}" "${CNB_BEFORE_SHA:-}" "${CNB_PUSH_BEFORE:-}"; do
		[ -n "$_c" ] && _base="$_c" && break
	done
	if [ -z "$_base" ]; then
		_base="$(git rev-parse -q --verify HEAD~1 2>/dev/null || true)"
	fi
	if [ -n "$_base" ] && git cat-file -e "$_base^{commit}" 2>/dev/null; then
		log "变更基线：$_base..HEAD（相对上一次构建）"
		git diff --name-only --no-renames "$_base" HEAD 2>/dev/null || true
		return 0
	fi
	# 首次构建 / 单提交仓库：退化为「本次提交涉及的文件」
	log "变更基线：本次提交（拿不到构建基线，已退化为 HEAD 提交）"
	git show --pretty=format: --name-only --no-renames HEAD 2>/dev/null | sed '/^$/d' || true
}

# 判定某次变更是否命中模块
HIT_BACKEND=0
HIT_FRONTEND=0
detect_modules() {
	for _f in $(changed_files); do
		case "$_f" in
		frontend/management/*) HIT_FRONTEND=1 ;;
		esac
		case "$_f" in
		*.go | go.mod | go.sum | go.work | go.work.sum) HIT_BACKEND=1 ;;
		esac
		# 规则本身 / 钩子安装配置 / 本脚本与流水线变了：两侧都要重跑
		case "$_f" in
		.gvt/* | .githooks/* | .pre-commit-config.yaml | scripts/cnb/gvt-hook-check.sh)
			HIT_BACKEND=1
			HIT_FRONTEND=1
			;;
		esac
	done
}

MODULES=""
if [ -n "${GVT_CHECK_MODULES:-}" ]; then
	# 显式指定（排障）：直接采用，跳过变更检测
	MODULES="$(printf '%s' "$GVT_CHECK_MODULES" | tr ',' ' ')"
	log "GVT_CHECK_MODULES 已指定模块：$MODULES"
else
	detect_modules
	[ "$HIT_BACKEND" = "1" ] && MODULES="$MODULES $BACKEND_ID"
	[ "$HIT_FRONTEND" = "1" ] && MODULES="$MODULES $FRONTEND_ID"
	MODULES="$(printf '%s' "$MODULES" | sed 's/^ *//')"
	log "本次变更命中模块：${MODULES:-<无>}（后端=$HIT_BACKEND 前端=$HIT_FRONTEND）"
fi

if [ -z "$MODULES" ]; then
	log "本次变更未命中任何 gvt 模块（改的是文档 / 无关目录）—— 无需检查"
	exit 0
fi

# 模块配置必须真实存在（路径写错要在这里响亮地失败，而不是到 gvt 里静默失败
# —— gvt 找不到模块时只打一行失败、不说是模块没找到，见上方 BACKEND_ID 注释）
[ -f "$BACKEND_TOML" ] || die "后端钩子配置不存在：$BACKEND_TOML（后端标识 $BACKEND_ID 依赖这个文件名）"
[ -f "$FRONTEND_TOML" ] || die "前端钩子配置不存在：$FRONTEND_TOML（前端标识 $FRONTEND_ID 依赖这个文件）"

# ------------------------------------------------------------
# gvt 版本：读 .gvt 配置里的 gvt_version（单一事实来源）
# ------------------------------------------------------------
GVT_VERSION="${GVT_VERSION:-}"
if [ -z "$GVT_VERSION" ]; then
	for _c in "$BACKEND_TOML" "$FRONTEND_TOML"; do
		[ -f "$_c" ] || continue
		_v="$(sed -n 's/^[[:space:]]*gvt_version[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$_c" | head -1)"
		[ -n "$_v" ] && GVT_VERSION="$_v" && break
	done
fi
[ -n "$GVT_VERSION" ] || die "无法确定 gvt 版本：.gvt/hook/*/*.toml 里没有 gvt_version，可用 GVT_VERSION= 显式指定"
# 归一化：.gvt 配置里写的是「gvt 版本号」（0.29.0），而 go install 的模块版本
# 必须带 **v 前缀**（v0.29.0）。这里补前缀，并保留一个变量对外打印。
GVT_VERSION="${GVT_VERSION#v}"
GVT_MODULE_VERSION="v$GVT_VERSION"
log "gvt 版本：$GVT_MODULE_VERSION（取自 .gvt 配置的 gvt_version=$GVT_VERSION；可用 GVT_VERSION 覆盖）"

#  ⚠️⚠️ 缓存目录必须放在**仓库之外**（2026-10-05 实测踩坑）。
#  后端模块的 dir="."，`gvt hook -m` 会 filepath.Walk **整个仓库**，
#  且 getModuleFiles **只认 gvt 硬编码的 defaultSkipDirs**（.git/node_modules/
#  dist/vendor/.cache…），**不读 .gitignore、也不读 .gvt 的 extra_ignore**。
#  因此一旦把 GOMODCACHE / GOCACHE 放在仓库内（如 .build-cache/），
#  模块缓存里的几万个第三方 .go 文件就会被当成模块源码：
#    · `gofmt -l .` 直接列出 module cache 里的文件 → 格式化检查必红；
#    · line_count / todo_fixme 等文本检查把依赖源码也算进去 → 必红。
#  （本地已复现：`gofmt -l .` 列出 .build-cache/gopath/pkg/mod/... 一串。）
#  所以缓存落到系统临时目录（或显式用 GO_CACHE_DIR 等变量指到仓外）。
#  ⚠️ GOTMPDIR 指向的目录 go **不会**自动创建，缺失时 go 直接以
#     `go: creating work dir: stat ...: no such file or directory` 退出，
#     故每次执行前都 mkdir -p。
GVT_HOOK_CACHE_BASE="${GVT_HOOK_CACHE_BASE:-${TMPDIR:-/tmp}/gvt-hook-cache}"
#  工具安装目录：gvt 本体与 golangci-lint / goimports / gosec / govulncheck
#  共用一个目录，宿主机的 [gvt 安装] 与容器内的 go install 都落到这里。
#  ⚠️ 它必须同时在**容器 PATH 上**（engines_run 的 -e PATH）：容器内
#     `go install` 产物、以及 gvt 要调用的检查工具，都靠 PATH 找得到。
GVT_TOOL_DIR="${GVT_TOOL_DIR:-$GVT_HOOK_CACHE_BASE/tools}"
GO_TMP_DIR="${GO_TMP_DIR:-$GVT_HOOK_CACHE_BASE/gotmp}"
GO_CACHE_DIR="${GO_CACHE_DIR:-$GVT_HOOK_CACHE_BASE/gocache}"
GO_PATH_DIR="${GO_PATH_DIR:-$GVT_HOOK_CACHE_BASE/gopath}"
GOMODCACHE_DIR="${GOMODCACHE_DIR:-$GO_PATH_DIR/pkg/mod}"
export GOMODCACHE="$GOMODCACHE_DIR"

# ⚠️ 缓存根不能落在仓库内 —— 两个后果都很难查：
#   1) 语义上：后端 dir="."，`gvt hook -m` 走遍全仓且不读 .gitignore，
#      会把 GOMODCACHE 里几万个第三方 .go 当成模块源码（gofmt / 行数 / TODO 必红）；
#   2) 挂载上：docker 模式会把缓存根**整块** bind 进容器，而仓库自身也已
#      `-v "$PWD:$PWD"` 挂进去 —— 两个挂载点嵌套，行为依实现而定，不该赌。
# 这里显式拦下（用 -- 前缀比较，避免把 /tmp/x 误判成 /tmp/x-repo 的前缀）。
case "$GVT_HOOK_CACHE_BASE/" in
	"$ROOT_DIR"/* | "$ROOT_DIR/"*) die "缓存根必须位于仓库之外：$GVT_HOOK_CACHE_BASE（仓库根 $ROOT_DIR）" ;;
esac

CONTAINER_UID="$(id -u 2>/dev/null || echo 0)"
CONTAINER_GID="$(id -g 2>/dev/null || echo 0)"

# ------------------------------------------------------------
# 工具链模式：host 优先，否则 docker（与 build-binaries.sh 同套判定）
# ------------------------------------------------------------
HAVE_HOST_GO=0
command -v go >/dev/null 2>&1 && HAVE_HOST_GO=1
HAVE_HOST_NODE=0
if command -v node >/dev/null 2>&1 && command -v npm >/dev/null 2>&1; then HAVE_HOST_NODE=1; fi

ENGINE_SET=""
if [ -f "$ROOT_DIR/scripts/cnb/host-engine.sh" ]; then
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/host-engine.sh" >/dev/null 2>&1 || true
	if command -v cnb_resolve_engine >/dev/null 2>&1; then
		cnb_resolve_engine >/dev/null 2>&1 && ENGINE_SET="${GATE_ENGINE_SET:-}" || ENGINE_SET=""
	fi
fi

MODE="${GVT_CHECK_MODE:-}"
if [ -z "$MODE" ]; then
	if [ "$HAVE_HOST_GO" = "1" ] && { [ "$HIT_FRONTEND" = "0" ] || [ "$HAVE_HOST_NODE" = "1" ]; }; then
		MODE="host"
	elif [ -n "$ENGINE_SET" ]; then
		MODE="docker"
	else
		die "本机没有 go/node，也没有可用容器引擎（供借工具链）。
      · 容器模式节点：检查节点 dockerd / socket 权限（节点事实见 scripts/cnb/prepare-diag.sh）；
      · 宿主机直跑节点：节点应自带 docker（官方形态），缺则由运维修节点。
      本门禁**不装工具链**，也不静默跳过。"
	fi
fi
if [ "$MODE" = "docker" ] && [ -z "$ENGINE_SET" ]; then
	die "GVT_CHECK_MODE=docker，但 host-engine.sh 未解析到可用引擎（docker info 失败）"
fi
log "工具链模式：$MODE（宿主机 go=$HAVE_HOST_GO node=$HAVE_HOST_NODE 引擎=$ENGINE_SET）"

# ------------------------------------------------------------
# 执行原语
#   run_go  <命令串>  → 在仓库根、带 go 工具链执行（host 就地 / docker 借 golang 镜像）
#   run_node <命令串> → 在仓库根、带 node 工具链执行（host 就地 / docker 借 node 镜像）
#   engines  是 docker 模式的引擎位参序列（通常就是单个可执行文件路径）
# ------------------------------------------------------------
engines_run() {
	_img="$1"
	_dir="$2"
	_cmd="$3"
	if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
		log "[dry-run][$MODE] ($_img) cd $_dir && sh -c <$_cmd>"
		return 0
	fi
	# 目录必须**在宿主机侧**先建好（host 模式就地写、docker 模式挂进容器写）。
	#  ⚠️ docker 模式下 $GVT_HOOK_CACHE_BASE 会整体挂进容器；若宿主机不存在该目录，
	#     docker 会以 root 自动创建它，随后容器以 -u $CONTAINER_UID 写入时可能
	#     因属主/权限不符而失败 —— 所以在这里以当前用户身份建，属主天然正确。
	mkdir -p "$GO_TMP_DIR" "$GO_CACHE_DIR" "$GO_PATH_DIR" "$GOMODCACHE" "$GVT_TOOL_DIR"
	if [ "$MODE" = "host" ]; then
		(
			cd "$ROOT_DIR/$_dir" || exit 1
			sh -c "$_cmd"
		)
		return $?
	fi
	# GATE_ENGINE_SET 是换行分隔的位参序列：还原成本层位置参数再调用
	_old_ifs="$IFS"
	IFS='
'
	# shellcheck disable=SC2086
	set -- $ENGINE_SET
	IFS="$_old_ifs"
	"$@" run --rm \
		-u "$CONTAINER_UID:$CONTAINER_GID" \
		-e HOME=/tmp \
		-e PATH="$GVT_TOOL_DIR:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" \
		-e GOCACHE="$GO_CACHE_DIR" \
		-e GOPATH="$GO_PATH_DIR" \
		-e GOMODCACHE="$GOMODCACHE" \
		-e GOTMPDIR="$GO_TMP_DIR" \
		-e GOFLAGS="${GOFLAGS:-}" \
		-e GOBIN="$GVT_TOOL_DIR" \
		-e GOPROXY="${GOPROXY:-${GOPROXY_MIRROR:-https://goproxy.cn,direct}}" \
		-e GOSUMDB="${GOSUMDB:-${GOSUMDB_MIRROR:-sum.golang.org https://goproxy.cn/sumdb/sum.golang.org}}" \
		-e GOTOOLCHAIN=local \
		-e GOTELEMETRY=off \
		-e CGO_ENABLED=0 \
		-e CI=true \
		-e NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}" \
		-e npm_config_registry="${npm_config_registry:-${NPM_REGISTRY:-https://registry.npmmirror.com}}" \
		-e ALPINE_MIRROR="${ALPINE_MIRROR:-mirrors.tuna.tsinghua.edu.cn}" \
		-v "$PWD:$PWD" \
		-v "$GVT_HOOK_CACHE_BASE:$GVT_HOOK_CACHE_BASE" \
		-w "$PWD/$_dir" \
		"$_img" sh -c "$_cmd"
}

# 容器内 apk 源替换（幂等；只对 alpine 系镜像有意义）
apk_mirror_cmd='if [ -n "${ALPINE_MIRROR:-}" ] && [ -f /etc/apk/repositories ]; then sed -i "s|dl-cdn.alpinelinux.org|${ALPINE_MIRROR}|g" /etc/apk/repositories; fi'

# ------------------------------------------------------------
# 1. 安装 / 复用 gvt
#
#  已装且版本一致 → 直接复用（自托管节点上跨构建持久，省一次编译）。
#  版本不一致 / 未装 → go install 到 $GVT_TOOL_DIR（CGO_ENABLED=0 → 静态）。
#  ⚠️ 用 `go install pkg@version`（不是 go get）：不碰本仓库 go.mod。
#  ⚠️ 容器侧**必须注入 PATH**（含 $GVT_TOOL_DIR）：golang:*-alpine 的默认 PATH
#     里没有 $GOBIN（镜像默认 GOPATH=/go → $GOPATH/bin），`go install` 在
#     GOBIN 解析后写到哪里取决于镜像内的环境，仅 `-e GOBIN=` 不足以保证
#     产物落在我们检查的位置。2026-10-05 构建 cnb-tn5-1k460rpp5-003 即因此
#     判红：日志停在「安装 gvt」与「未找到可执行文件」之间，go install 的
#     输出被 `|| die` 吞掉。注入 PATH 让「装」与「找」用同一个目录。
# ------------------------------------------------------------
GVT_BIN="$GVT_TOOL_DIR/gvt"
GVT_PKG="cnb.cool/liumou_site/gvt/cmd/gvt"
gvt_installed_version() {
	[ -x "$GVT_BIN" ] || return 0
	"$GVT_BIN" --version 2>/dev/null | grep -oE 'v?[0-9]+\.[0-9]+\.[0-9]+' | head -1
}

INSTALLED="$(gvt_installed_version || true)"
_inst_norm="${INSTALLED#v}"
if [ -n "$_inst_norm" ] && [ "$_inst_norm" = "$GVT_VERSION" ]; then
	log "复用已安装的 gvt（$INSTALLED）：$GVT_BIN"
else
	log "安装 gvt ${GVT_VERSION} → $GVT_BIN"
	# GOBIN 显式指定：docker 模式由 run 的 -e 注入，host 模式没有那一层，
	# 必须在命令里自己带上（否则 go install 会落进 $GOPATH/bin，找不到产物）。
	# 容器内**自带收尾断言**：go install 成功却把产物写到别处（GOBIN/PATH 未生效）
	#  历史上出现过，且表现是「宿主机一句『未找到』、拿不到任何线索」。
	#  这里在容器里就断言产物存在，失败时把 go env 一并打出来，一次定位。
	INSTALL_CMD="set -e
$apk_mirror_cmd
mkdir -p '$GO_TMP_DIR' '$GO_CACHE_DIR' '$GO_PATH_DIR' '$GOMODCACHE' '$GVT_TOOL_DIR'
GOBIN='$GVT_TOOL_DIR' CGO_ENABLED=0 go install '${GVT_PKG}@${GVT_MODULE_VERSION}'
if [ ! -x '${GVT_TOOL_DIR}/gvt' ]; then
	echo '[gvt-hook] ❌ 容器内 go install 后未找到产物' >&2
	go env GOBIN GOPATH GOCACHE >&2 || true
	ls -la '$GVT_TOOL_DIR' >&2 || true
	exit 1
fi"
	engines_run "$GOLANG_IMAGE" "." "$INSTALL_CMD" || die "gvt 安装失败（$GVT_PKG@$GVT_MODULE_VERSION）"
	if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
		log "[dry-run] 跳过 gvt 存在性检查（未真装）"
	else
		# 找不到产物时把「附近有什么」一并打出来：安装落到别处是历史上踩过的坑
		# （GOBIN 未生效），只报一句「未找到」会让人再花一轮去猜路径。
		if [ ! -x "$GVT_BIN" ]; then
			warn "目录 $GVT_TOOL_DIR 内容："
			ls -la "$GVT_TOOL_DIR" 2>&1 | sed 's/^/[gvt-hook]   /' >&2 || true
			die "gvt 安装后未在 $GVT_BIN 找到可执行文件"
		fi
	fi
	INSTALLED="$(gvt_installed_version || true)"
	[ -n "$INSTALLED" ] || warn "gvt 已安装但读取版本失败（继续执行）"
	log "gvt 就绪：$GVT_BIN（$INSTALLED）"
fi

# ------------------------------------------------------------
# 1.5 安装 gvt 的检查工具（ISSUE #29：把「跳过」变成「真跑」）
#
#  为什么必须装：.gvt/hook/backend/backend.toml 里 golangci_lint / goimports /
#  gosec / govulncheck 的 enabled 都是 true，但 gvt 找不到二进制时会**静默
#  跳过**并打印「跳过：xx 未安装」。于是流水线全绿、4 项检查从没跑过 ——
#  比红更难发现（对比 ISSUE #29 的构建日志：18 项「全部通过」里有 4 项是跳过的）。
#
#  「工具从哪来」在 gvt-tools.sh 里说清了（镜像自带优先，go install 兜底，
#  版本钉死）；这里只负责给它**同一个目录与同一份 PATH** —— 正是 gvt 找工具
#  的那一份，所以「gvt 装好了」就等于「检查工具也齐了」。
#
#  ⚠️ gvt 本体也在这个目录（$GVT_TOOL_DIR），运行期是 $GVT_BIN —— 两者不许分叉。
#  为什么独立成脚本而不是内联：它需要在有 go 的那一侧执行（host 就地 /
#  docker 借 golang 容器），逻辑与「谁提供 go」耦合，内联进 YAML 会把它
#  和流水线语法绑死；交给 engines_run 则天然复用同一套模式判定。
# ------------------------------------------------------------
if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
	log "[dry-run] 跳过检查工具安装（scripts/cnb/gvt-tools.sh）"
else
	log "---- 安装 gvt 检查工具（golangci-lint / goimports / gosec / govulncheck）----"
	# 容器侧断言：gvt-tools.sh 用 `command -v` 判定「装好了没」，
	# 而它自己也要在 PATH 上被找到，故两侧都靠这份 PATH 串起来。
	#
	#  ⚠️ 用 `sh` 而不是 `bash` 调用 gvt-tools.sh —— alpine 系镜像**不装 bash**
	#    （只有 busybox ash，`sh` 指向它）。2026-10-05 构建 cnb-k5r-1k46bt0dm-003
	#    即因此判红：gvt 本体装完，接着只打印一行
	#      sh: bash: not found
	#    就 die「检查工具安装失败」——报错里连脚本名都没有，像是「脚本坏了」，
	#    实际是解释器不存在。
	#    host 模式同理：宿主机是否装 bash 不由本门禁决定，而 gvt-tools.sh 自身
	#    是 POSIX sh 语法（受 check-posix-sh.sh 门禁约束，scripts/cnb/*.sh 全量
	#    过 `sh -n`），用 sh 跑与用 bash 跑等价且更少假设。
	#    上面 gvt 本体安装（INSTALL_CMD）同理不再经 sh -c 里的 bash。
	TOOLS_CMD="set -e
$apk_mirror_cmd
export PATH='$GVT_TOOL_DIR:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin'
export GVT_TOOL_DIR='$GVT_TOOL_DIR'
sh '$ROOT_DIR/scripts/cnb/gvt-tools.sh'"
	engines_run "$GOLANG_IMAGE" "." "$TOOLS_CMD" || die "检查工具安装失败（scripts/cnb/gvt-tools.sh）"
fi

# ------------------------------------------------------------
# 2. 逐模块执行 `gvt hook -m <模块>`
#
#  · 后端模块要 go 工具链（go_vet / go_build / go_test / go_mod_tidy）→ GOLANG_IMAGE；
#  · 前端模块要 node 工具链（lint / format / ts-types / build）→ NODE_IMAGE；
#  · 两者都是同一份静态 gvt 二进制（挂在仓库里，两个容器都能直接执行）。
#  检查项与阈值全部由 gvt 读 .gvt/hook/ 配置决定，本脚本不解释配置。
# ------------------------------------------------------------
FAIL_MODULES=""
OK_MODULES=""

# ------------------------------------------------------------
# 前端模块前置：装依赖（node_modules）
#
#  ⚠️ 为什么必须装（ISSUE #29）：
#    `gvt hook -m frontend/<x>` 的检查项要真实跑 npm 工具（prettier / oxlint /
#    tsc / vite），它们靠 `npx --no-install` 从**模块目录的 node_modules** 取。
#    本流水线是独立平行任务，与 dev-binary 的「前端依赖安装」stage **不共享
#    工作区**，因此这里不装依赖时，prettier 直接「no such package」失败——
#    表现为 `frontend/management - 格式化检查失败`，看起来像代码没格式化，
#    实则是环境缺依赖（实测 871ms 即失败，真·格式问题不会这么快）。
#    注意：即便 `gvt` 只读配置、check_order 里 format 排最后，gvt 仍会跑全部
#    检查项，缺依赖时第一个需要 node_modules 的项就红，整模块判失败。
#
#  装法与 dev 线同源：npm ci（按 package-lock）+ 写 .lock-hash 标记，
#  依赖未变（哈希一致）时跳过，避免每次 push 重复等几分钟。
# ------------------------------------------------------------
prepare_frontend_deps() {
	_id="$1"
	_toml="$2"
	_img="$3"
	# dir 从模块配置读（与 gvt 口径一致：前端模块的 dir 就是模块目录）
	_dir="$(sed -n 's/^[[:space:]]*dir[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$_toml" | head -1)"
	[ -n "$_dir" ] || die "无法从 $_toml 解析 dir（前端依赖安装需要模块目录）"
	_lock="$_dir/package-lock.json"
	[ -f "$_lock" ] || die "缺少 $_lock（前端依赖安装需要 package-lock.json）"
	_lock_hash="$(sha256sum "$_lock" | cut -d' ' -f1)"
	_mark="$_dir/node_modules/.lock-hash"
	if [ -d "$_dir/node_modules" ] && [ -f "$_mark" ] \
		&& [ "$(cat "$_mark" 2>/dev/null)" = "$_lock_hash" ]; then
		log "前端依赖未变化（package-lock 哈希一致），跳过 npm ci"
		return 0
	fi
	log "---- 安装前端依赖 $_dir（npm ci，$_img）----"
	_install_cmd="set -e
$apk_mirror_cmd
cd '$ROOT_DIR/$_dir'
npm ci --no-audit --no-fund --fetch-timeout=600000 --fetch-retries=5
printf '%s' '$_lock_hash' > node_modules/.lock-hash"
	engines_run "$_img" "." "$_install_cmd" || die "前端依赖安装失败（$_dir，npm ci）"
	log "✅ 前端依赖就绪（$_dir/node_modules）"
}

run_module() {
	_id="$1"
	_img="$2"
	log "---- gvt hook -m $_id（$_img）----"
	# gvt 从**当前目录向上**找 .gvt/ 或 .git 定位项目根（无 -C/--dir 这类
	# 「指定根目录」的全局开关），因此必须 cd 到仓库根再执行。
	_cmd="set -e
$apk_mirror_cmd
cd '$ROOT_DIR'
'$GVT_BIN' hook -m '$_id' -q"
	_rc=0
	engines_run "$_img" "." "$_cmd" || _rc=$?
	if [ "$_rc" = "0" ]; then
		OK_MODULES="$OK_MODULES $_id"
		log "✅ $_id 通过"
	else
		FAIL_MODULES="$FAIL_MODULES $_id"
		printf '[gvt-hook] ❌ %s 未通过（退出码 %s）\n' "$_id" "$_rc" >&2
		# gvt 把详细日志写 .gvtLog/（已 gitignore）。容器里也写在工作区内，
		# 故宿主机可直接读 —— 失败时把日志路径指出来，省一轮「日志在哪」。
		[ -f "$ROOT_DIR/.gvtLog/gvt-hook.log" ] &&
			printf '[gvt-hook]    详情：.gvtLog/gvt-hook.log（项级摘要） / .gvtLog/gvt-err.log（原始输出）\n' >&2
	fi
}

for _id in $MODULES; do
	case "$_id" in
	backend) run_module "$_id" "$GOLANG_IMAGE" ;;
	frontend/*)
		# 前端模块先装依赖：gvt 的 prettier/oxlint/tsc 都靠模块内 node_modules，
		# 不装必红且报错像「代码没格式化」（见 prepare_frontend_deps 注释）。
		prepare_frontend_deps "$_id" "$FRONTEND_TOML" "$NODE_IMAGE"
		run_module "$_id" "$NODE_IMAGE"
		;;
	*) die "未知模块类型：$_id（预期 backend 或 frontend/*，见 .gvt/hook/ 目录结构）" ;;
	esac
done

# ------------------------------------------------------------
# 3. 汇总
# ------------------------------------------------------------
printf '\n[gvt-hook] ================= 汇总 =================\n'
printf '[gvt-hook] 通过模块：%s\n' "${OK_MODULES# }"
if [ -n "$FAIL_MODULES" ]; then
	printf '[gvt-hook] ❌ 未通过模块：%s\n' "${FAIL_MODULES# }"
	printf '[gvt-hook] 本地复现（与 CI 同一条命令）：\n'
	for _id in $FAIL_MODULES; do
		printf '[gvt-hook]     gvt hook -m %s\n' "$_id"
	done
	exit 1
fi
printf '[gvt-hook] ✅ 规范检查全部通过（gvt %s，模块：%s）\n' "$GVT_MODULE_VERSION" "$(printf '%s' "$MODULES" | tr ' ' ',')"
