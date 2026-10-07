#!/usr/bin/env bash
# ============================================================
#  gvt 规范检查 —— 直接用 gvt 官方的检查环境镜像
#
#  诉求（ISSUE #14 / #38）：push 要触发独立的规范检查，且**不改动构建发布**；
#  检查实现直接用 gvt 项目已发布的镜像，**不再在 CI 里重建一套工具链环境**。
#
#  ── 镜像是什么 ─────────────────────────────────────────────
#  gvt 项目（https://cnb.cool/liumou_site/gvt）把代码检查能力打包成两个
#  **多架构**（linux/amd64 + linux/arm64）镜像，推送到 CNB 制品库：
#    docker.cnb.cool/liumou_site/gvt/check-backend     Go 后端
#    docker.cnb.cool/liumou_site/gvt/check-frontend    Vue / React 前端
#  镜像内已装好 go / node 工具链、gvt 本体与各检查工具（goimports /
#  staticcheck / unparam / golangci-lint / oxlint / prettier…），入口脚本
#  会把参数透传给 `gvt`。挂源码、传模块即可，宿主机什么都不用装。
#  详见 https://docs.gvt.liumou.site/docker/check-images
#
#  ── 为什么改用它（ISSUE #38「简化环境判断」）────────────────
#  旧实现（本文件的历史版本）在 CI 里**自建了一套工具链环境**：
#    · 探测节点有没有 go / node / docker，按 host|docker 两态分叉；
#    · docker 模式下再接一层 host-engine.sh 解析引擎、探活 info；
#    · 用 golang 容器 `go install` 出 gvt，版本从 .gvt 配置里现读；
#    · 再用 gvt-tools.sh 把四项检查工具装进同一个目录、注入 PATH；
#    · 缓存放仓外、gocache/gomodcache/gotmp 逐个立变量、再整块挂进容器；
#    · 前端还得先 `npm ci` 才有 node_modules 给检查用。
#  这 600 行里绝大部分是「在没有工具链的环境里造工具链」——
#  而 gvt 官方镜像已经把这活干完了。所以现在只剩三件事：
#    1. 认准这次变更命中了哪些模块（决定跑哪个镜像）；
#    2. 把仓库挂到 /workspace，`docker run <check-镜像> hook -m <模块>`；
#    3. 汇总结果。
#  环境判断从「探测 + 拼装」退化为「镜像自带」，CI 侧不再有第二套工具链口径。
#
#  ── 模块标识（必须与检出目录名无关）────────────────────────
#  gvt 按 `.gvt/hook/<子目录>/<名>.toml` 解析模块，`-m` 取内置名或目录路径：
#    · 后端 `backend`             → .gvt/hook/backend/backend.toml（dir="."）
#    · 前端 `frontend/management` → .gvt/hook/frontend/frontend-management.toml
#  ⚠️ 后端 dir="."，gvt 派生的模块名是**检出目录基名**（CI 里叫 workspace），
#     所以配置文件必须叫 `backend.toml` 命中 gvt 的内置分支，标识恒为 backend。
#     否则 ResolveModuleTOMLPath 返回 error，gvt 只打一行「检查失败」并 exit 1，
#     看不出是模块没找到（历史实测教训，勿回退）。
#
#  ── 可覆盖的环境变量 ────────────────────────────────────────
#    GVT_CHECK_MODULES       显式指定模块（逗号分隔，跳过变更检测；排障用）
#    GVT_CHECK_IMAGE_BACKEND / GVT_CHECK_IMAGE_FRONTEND
#                            覆盖镜像地址（默认见 .cnb/env.yml 的 .images-cn.build）
#    GVT_CHECK_DRY_RUN=1     只打印将执行的命令，不真跑（本地排障）
#    GVT_CHECK_IMAGE_PULL=0  跳过强制拉取（改用节点已有镜像；排障用，日常别关）
#
#  ── 每次先强制拉取镜像（2026-10-06，ISSUE #51）──────────────
#  「gvt 镜像已经更新了」——而 docker run 默认只认**本地已有**的镜像：
#  镜像在远端更新后，不显式 pull 的节点会一直用旧层，检查结论与 gvt 当前版本脱节
#  （用户诉求原文：**gvt 检查要每次先强制拉取镜像**）。
#  因此每次检查前都 `pull` 一遍，并额外用 `--pull=always` 兜底 run：
#    · `pull` 显式执行 → 拉取过程有独立日志与失败退出码，排障时一眼可见，不用猜；
#    · `--pull=always`  → 即使有人把 run 换成别的形态，也不会回落到旧层；
#    · 失败即判红（**不降级用本地镜像**）：门禁宁可红，也不拿旧镜像给一个假绿。
#
#  ── 前端模块先装依赖（ISSUE #29 / 本次回归）─────────────────
#  前端检查项（prettier / oxlint / tsc / vite build）都要真实跑 npm 工具，
#  而 `npx --no-install` 是从**模块目录的 node_modules** 取工具的。
#  check-frontend 镜像自带的是**工具链本体**，不是本项目的依赖树 ——
#  干净检出下没有 frontend/management/node_modules，第一个用到依赖的检查项
#  就会红，表现为：
#      vite.config.ts (2:18) UNRESOLVED_IMPORT Could not resolve '@vitejs/plugin-react'
#      Error [ERR_MODULE_NOT_FOUND]: Cannot find package 'vite' imported from vite.config.ts
#      ✗ frontend/management - 构建检查失败
#  看着像代码/配置写错了，实则是环境缺依赖。
#  ⚠️ 本流水线是**独立平行任务**，与 dev-binary 的「前端依赖安装」stage
#     不共享工作区，所以依赖必须在这里自己装（ISSUE #29 的老结论；
#     65a376f 改用官方镜像时把这步一起删了，于是回归 —— 勿再删）。
#  装法与 dev 线同源：借节点 docker 跑 node 镜像做 `npm ci`，
#  package-lock 哈希一致（node_modules/.lock-hash）时跳过，避免重复等几分钟。
#
#  ── 不再挂载 gvt 工具链缓存（2026-10-06，ISSUE #51）──────────
#  历史做法是把 `${TMPDIR}/gvt-check-cache/gvtcache` 挂到镜像内 /root/.cache/gvt，
#  让镜像里的工具安装步骤跨构建复用。但镜像入口的逻辑是「工具装不上就报错」：
#     [gvt-check] 错误：gvt 未安装成功，可设置 GVT_TOOLS_FORCE=1 重试
#  挂进来的目录一旦与**新镜像**自带的工具布局不一致（版本升级换了路径 / 目录残留），
#  宿主机直跑节点上就直接判红（构建 cnb-g3b-1k4987997 现场）。
#  既然每次都拉最新镜像，镜像本身就自带工具，这层缓存只剩「和镜像抢目录」的风险：
#  改为**不挂缓存**，检查环境完全由镜像决定（少一层变量，失败也少一个怀疑对象）。
#  ⚠️ 只挂 /go（Go 模块缓存）：它是下载加速，且不参与镜像内的工具安装判定。
#
#  ── 前后端**并行**检查（2026-10-07，ISSUE #59）──────────────
#  用户诉求：「目前的 CICD 是逐一使用 gvt 的 -m 指定项目串行检查，需要改为
#  前后端并行检查，而不是在一个任务里 -m 依次指定项目串行实现」。
#
#  上一版（含本文件直到 #59 之前）是**单进程串行**：
#    for _id in $MODULES; do
#      # 前端先 npm ci，后端直接跑；然后 pull + docker run ... hook -m $_id
#    done
#  于是「后端 + 前端」两个模块**依次**跑：总墙钟 = 后端耗时 + 前端耗时。
#  实测这两块各自都要几分钟（后端 go vet / staticcheck / golangci-lint /
#  go_test，前端 npm ci + oxlint + tsc + vite build），串行的等待纯属浪费。
#
#  改成：**每个模块一个后台子进程，同时起跑，最后 wait 汇总**。
#  收益直接落在墙钟上：串行 T(后端)+T(前端) → 并行 max(T(后端), T(前端))。
#
#  落点与纪律（并行最容易踩的坑都在这里）：
#    · **日志不能交叉**：两个容器同时在跑，若都往 stdout 写，日志会交错成一团，
#      失败时根本看不出哪一行属于谁。因此每个模块把输出写进**自己的日志文件**
#      （${GVT_CHECK_LOG_DIR}/<模块>.log），主进程 wait 完后**按模块成块回放**，
#      顺序固定、可读性与串行时一致（日志体量小，回放代价可忽略）。
#    · **依赖安装只有前端需要**：npm ci 必须在**前端那条子进程内**、
#      且在它的 `docker run` **之前**完成（ISSUE #29）。后端不碰它，
#      两条线因此真正互不阻塞 —— 后端不必等前端的 npm ci。
#    · **同一批镜像各自 pull**：后端/前端镜像不同（check-backend /
#      check-frontend），在各自子进程里 pull，互不等待；pull_image 的
#      幂等去重集合此时每进程一份，各自拉一个镜像，语义不变。
#    · **退出码必须逐模块收齐**：后台进程的失败不会自动成为脚本的失败。
#      每个子进程把自己的退出码写进 ${GVT_CHECK_LOG_DIR}/<模块>.rc，
#      主进程 wait 后统一读 —— 任何一个模块红，整体就红（门禁不因为并行而漏判）。
#    · **一个模块红不牵连另一个**：不用 `wait -n` 提前返回，让另一个跑完，
#      这样一次 CI 就能看到全部结论（否则还要重跑一轮才知道前端红没红）。
#    · **单模块时不 fork**：MODULES 只有一个（只改后端 / 只改前端）时，
#      直接前台执行 —— 进程数不虚增，日志也不需要中转。
#
#  ⚠️ 不做「同模块内部再并行」：`gvt hook -m` 的检查项顺序由 .gvt 配置
#     决定（check_order），在 CI 里再拆一层等于绕过 gvt 自己的编排（本仓库
#     已因「在 CI 里养第二套口径」推翻过一版实现，见上）。并行只落在
#     「模块」这个粒度 —— 正是用户诉求里的「前后端并行」。
#
#  ⚠️ 不装工具链、不静默跳过：拿不到镜像/引擎就**明确报错**（门禁不产假绿）。
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

log() { printf '[gvt-hook] %s\n' "$*"; }
die() {
	printf '[gvt-hook] ❌ %s\n' "$*" >&2
	exit 1
}

# 国内镜像加速（npm / Go）：镜像内的下载动作也吃这套地址
if [ -f "$ROOT_DIR/scripts/cnb/mirror-env.sh" ]; then
	CNB_MIRROR_QUIET=1
	export CNB_MIRROR_QUIET
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/mirror-env.sh"
fi
# 检查镜像地址（唯一取值来源见 .cnb/env.yml 的 .images-cn.build）
if [ -f "$ROOT_DIR/scripts/cnb/image-env.sh" ]; then
	CNB_IMAGE_QUIET=1
	export CNB_IMAGE_QUIET
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/image-env.sh"
fi

BACKEND_IMAGE="${GVT_CHECK_IMAGE_BACKEND:-${GVT_CHECK_BACKEND_IMAGE:-docker.cnb.cool/liumou_site/gvt/check-backend:latest}}"
FRONTEND_IMAGE="${GVT_CHECK_IMAGE_FRONTEND:-${GVT_CHECK_FRONTEND_IMAGE:-docker.cnb.cool/liumou_site/gvt/check-frontend:latest}}"

# 模块标识 + 各自 toml（标识必须与检出目录名无关，见头部说明）
BACKEND_ID="backend"
BACKEND_TOML=".gvt/hook/backend/backend.toml"
FRONTEND_ID="frontend/management"
FRONTEND_TOML=".gvt/hook/frontend/frontend-management.toml"

# ------------------------------------------------------------
# 变更检测：只决定「跑哪些模块」，不裁剪文件范围
#  （检查范围由 `gvt hook -m` 按模块目录**全量**扫描决定）
#
#  基线取上一次构建的提交（平台注入），拿不到退化到 HEAD~1 / 本次提交。
#  ⚠️ 绝不用 `git ls-files`：那会把未改动的文件也算进来，等于每次都全跑。
# ------------------------------------------------------------
changed_files() {
	_base=""
	for _c in "${CNB_BUILD_BEFORE_SHA:-}" "${CNB_BEFORE_SHA:-}" "${CNB_PUSH_BEFORE:-}"; do
		[ -n "$_c" ] && _base="$_c" && break
	done
	[ -n "$_base" ] || _base="$(git rev-parse -q --verify HEAD~1 2>/dev/null || true)"
	if [ -n "$_base" ] && git cat-file -e "$_base^{commit}" 2>/dev/null; then
		log "变更基线：$_base..HEAD（相对上一次构建）"
		git diff --name-only --no-renames "$_base" HEAD 2>/dev/null || true
		return 0
	fi
	log "变更基线：本次提交（拿不到构建基线，已退化为 HEAD 提交）"
	git show --pretty=format: --name-only --no-renames HEAD 2>/dev/null | sed '/^$/d' || true
}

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
		# 规则本身 / 本脚本变了：两侧都要重跑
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

# 模块配置必须真实存在（路径写错要在这里响亮失败，而不是到 gvt 里静默失败）
[ -f "$BACKEND_TOML" ] || die "后端钩子配置不存在：$BACKEND_TOML（后端标识 $BACKEND_ID 依赖这个文件名）"
[ -f "$FRONTEND_TOML" ] || die "前端钩子配置不存在：$FRONTEND_TOML（前端标识 $FRONTEND_ID 依赖这个文件）"

# ------------------------------------------------------------
# 容器引擎：检查镜像是一个 docker 镜像，必须有能跑它的引擎。
#   · PR / release 走平台构建机（服务自带 dind）；
#   · dev 走自托管节点（官方形态：脚本直跑宿主机 → 用**节点自带的 docker**）。
#  解析交给共享的 host-engine.sh（硬编码路径优先 + `info` 真探活），
#  拿不到就**明确报错** —— 不静默跳过、不产假绿。
# ------------------------------------------------------------
. "$ROOT_DIR/scripts/cnb/host-engine.sh"
cnb_resolve_engine >/dev/null 2>&1 || die "无可用容器引擎（docker/podman/nerdctl 均不可用）—— 无法运行 gvt 检查镜像。
      · 容器模式节点：检查 dockerd / socket 权限（节点事实见 scripts/cnb/prepare-diag.sh）；
      · 宿主机直跑节点：节点应自带 docker（官方形态），缺则由运维修节点。
      门禁**不装工具链**、也不静默跳过。"
log "容器引擎：$GATE_ENGINE_DESC"

# 引擎是换行分隔的位参序列，展开与调用必须在**同一层**完成。
#
# ⚠️ 不要包成 `engine() { set -- ...; "$@"; }` 这种函数 —— `set --` 改的是
#    **当前函数的**位置参数，它会把调用方传进来的参数（`run --rm -v ...`）
#    整批覆盖掉，于是实际执行的是**裸 `docker`**：docker 打一屏 usage、返回 0，
#    脚本据此判「✅ 通过」—— 检查一项没跑，却给出全绿（ISSUE #38 现场：
#    gvt 规范检查 stage 从 62s 掉到 311ms，日志里两屏 docker --help）。
#    这与 scripts/cnb/sourced-guard.sh 警告的是同一个坑的另一面。
#
# 因此用**子 shell**：`set --` 只污染子 shell，调用方位置参数原封不动，
# 业务参数在 `"$@"` 之后追加（顺序：引擎前缀 → 应用参数）。
#
# 本文件里两处用到引擎，都按上面的姿势内联展开（不在函数里 `set --`）：
#   · 制品库登录（下方）—— 直接在同一层展开；
#   · run_module（下方）—— 包一层子 shell，隔离 `set --` 的影响范围。

# 登录 CNB 制品库（镜像在其上）：有 CNB_TOKEN 就登，没有则走公开拉取。
# 密码用 --password-stdin，避免 token 出现在进程列表 / 日志里。
if [ -n "${CNB_TOKEN:-}" ]; then
	log "登录 CNB 制品库 ${CNB_DOCKER_REGISTRY:-docker.cnb.cool}"
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		printf '%s' "$CNB_TOKEN" | "$@" login "${CNB_DOCKER_REGISTRY:-docker.cnb.cool}" \
			-u "${CNB_TOKEN_USER_NAME:-cnb}" --password-stdin
	) >/dev/null 2>&1 ||
		log "⚠️  制品库登录失败（继续尝试公开拉取）"
fi

# Go 模块缓存：跨构建复用镜像内下载的依赖（纯加速，不参与工具安装判定）。
#  ⚠️ 默认落在**仓库之外**（系统临时目录）：后端模块 dir="."，`gvt hook -m`
#     会走遍全仓且不读 .gitignore，缓存在仓内会被当成源码扫描（gofmt/行数必红）。
GVT_CHECK_CACHE_DIR="${GVT_CHECK_CACHE_DIR:-${TMPDIR:-/tmp}/gvt-check-cache}"
case "$GVT_CHECK_CACHE_DIR/" in
"$ROOT_DIR"/*) die "缓存目录必须位于仓库之外：$GVT_CHECK_CACHE_DIR（仓库根 $ROOT_DIR）" ;;
esac
mkdir -p "$GVT_CHECK_CACHE_DIR/go"

# ------------------------------------------------------------
# 每次检查前**强制拉取镜像**（ISSUE #51）
#
#  · 显式 `pull`（而不是只靠 run 时的隐式拉取）：拉取过程在日志里独立可见，
#    网络/制品库问题在这里就亮出来，不必等 gvt 的间接报错；
#  · 失败即 die：**不降级用节点上的旧镜像** —— 旧镜像的 gvt 与 .gvt 配置口径
#    可能已经错位，用它的检查结论等于假绿（门禁宁可红）；
#  · 同一模块只拉一次：多模块时避免重复拉取（去重集合见下）。
# ------------------------------------------------------------
PULLED_IMAGES=""
pull_image() {
	_img="$1"
	case " $PULLED_IMAGES " in
	*" $_img "*) return 0 ;;
	esac
	if [ "${GVT_CHECK_IMAGE_PULL:-1}" != "1" ]; then
		log "⚠️  跳过镜像拉取（GVT_CHECK_IMAGE_PULL=0，使用节点已有镜像）：$_img"
		PULLED_IMAGES="$PULLED_IMAGES $_img"
		return 0
	fi
	log "拉取检查镜像（强制刷新到远端最新）：$_img"
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		"$@" pull "$_img"
	) || die "拉取检查镜像失败：$_img
       · 制品库登录是否成功（见上方「登录 CNB 制品库」日志）；
       · 镜像地址是否存在 / 可访问（.cnb/env.yml 的 .images-cn.build）；
       · 网络与鉴权问题由运维处理 —— 门禁**不降级**用节点上的旧镜像，
         那会让检查结论与 gvt 当前版本脱节（ISSUE #51）。"
	PULLED_IMAGES="$PULLED_IMAGES $_img"
}

# ------------------------------------------------------------
# 跑一个模块：把仓库挂到 /workspace，参数透传给镜像内的 gvt
#
#  · 镜像 ENTRYPOINT 是 gvt-check：默认 `gvt hook --all`，我们显式传
#    `hook -m <模块>`，让 gvt 对该模块全量检查（不依赖 git 状态）；
#  · 挂载用 $PWD（不是硬编码 /workspace）：镜像的 WORKDIR 与挂载点一致，
#    避免 docker 忽略 -w 后保留镜像 CMD 把要跑的命令吞掉（历史踩坑）；
#  · 同时把 WORKSPACE 指到挂载点：镜像入口据此定位项目根（读 .gvt/check.env
#    的 gvt 版本、跑 gvt hook），否则它会去默认的 /workspace 找、落空；
#  · 只把 Go 模块缓存挂到镜像内的 /go（GOMODCACHE）加速依赖下载；
#    gvt 工具链**不挂缓存**，完全由镜像自带（ISSUE #51，见头部说明）。
# ------------------------------------------------------------
run_module() {
	_id="$1"
	_img="$2"
	log "---- gvt hook -m $_id（$_img）----"
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		# --pull=always：即使镜像层已在本地，也让引擎回去问一次远端
		#   （与上方 pull_image 双保险；pull_image 负责把失败显式暴露出来）
		"$@" run --rm --pull=always \
			-v "$PWD:$PWD" -w "$PWD" \
			-v "$GVT_CHECK_CACHE_DIR/go:/go" \
			-e WORKSPACE="$PWD" \
			-e CI=true \
			-e GOPROXY="${GOPROXY:-https://goproxy.cn,direct}" \
			-e GOSUMDB="${GOSUMDB:-sum.golang.org https://goproxy.cn/sumdb/sum.golang.org}" \
			-e NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}" \
			-e npm_config_registry="${npm_config_registry:-${NPM_REGISTRY:-https://registry.npmmirror.com}}" \
			-e ALPINE_MIRROR="${ALPINE_MIRROR:-mirrors.tuna.tsinghua.edu.cn}" \
			"$_img" \
			hook -m "$_id"
	)
}

# ------------------------------------------------------------
# 前端模块前置：装依赖（node_modules）
#
#  为什么必须装：见头部「前端模块先装依赖」。gvt 的 prettier / oxlint / tsc /
#  vite build 都靠 `npx --no-install` 从模块目录的 node_modules 取工具，
#  装了才不会把「环境缺依赖」误报成「代码没格式化 / 构建失败」。
#  跳过条件与 dev 线完全一致：node_modules 在，且 .lock-hash == package-lock sha256。
# ------------------------------------------------------------
FRONTEND_DIR_DEFAULT="frontend/management"

# 从模块 toml 读 dir（与 gvt 口径一致：前端模块的 dir 就是模块目录）
module_dir() {
	sed -n 's/^[[:space:]]*dir[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$1" | head -1
}

prepare_frontend_deps() {
	_dir="$1"
	[ -n "$_dir" ] || _dir="$FRONTEND_DIR_DEFAULT"
	[ -f "$_dir/package-lock.json" ] || die "缺少 $_dir/package-lock.json（npm ci 必需）"

	_lock_hash="$(sha256sum "$_dir/package-lock.json" | cut -d' ' -f1)"
	_lock_mark="$_dir/node_modules/.lock-hash"
	if [ -d "$_dir/node_modules" ] && [ -f "$_lock_mark" ] &&
		[ "$(cat "$_lock_mark" 2>/dev/null || true)" = "$_lock_hash" ]; then
		log "前端依赖未变化（package-lock 哈希一致），跳过 npm ci：$_dir"
		return 0
	fi

	log "---- 安装前端依赖 $_dir（npm ci，node 镜像借 docker）----"
	_uid="$(id -u 2>/dev/null || echo 0)"
	_gid="$(id -g 2>/dev/null || echo 0)"
	_apk_mirror_cmd='if [ -n "${ALPINE_MIRROR:-}" ] && [ -f /etc/apk/repositories ]; then sed -i "s|dl-cdn.alpinelinux.org|${ALPINE_MIRROR}|g" /etc/apk/repositories; fi'
	_npm_ci="npm ci --no-audit --no-fund --fetch-timeout=600000 --fetch-retries=5 && printf '%s' $_lock_hash > node_modules/.lock-hash"
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		# --pull=always 与 run_module 同口径；NODE_IMAGE 见 scripts/cnb/image-env.sh
		"$@" run --rm --pull=always \
			-u "$_uid:$_gid" \
			-e HOME=/tmp \
			-e npm_config_registry="${npm_config_registry:-${NPM_REGISTRY:-https://registry.npmmirror.com}}" \
			-e ALPINE_MIRROR="${ALPINE_MIRROR:-mirrors.tuna.tsinghua.edu.cn}" \
			-v "$ROOT_DIR:/src" \
			-w "/src/$_dir" \
			"${NODE_IMAGE:-node:22-alpine}" \
			sh -c "$_apk_mirror_cmd; $_npm_ci"
	) || die "前端依赖安装失败（$_dir，npm ci）
       · 依赖装不上时前端检查必然红，且报错长得像代码问题（UNRESOLVED_IMPORT /
         ERR_MODULE_NOT_FOUND）—— 先看这里的 npm 输出，别去改 vite.config；
       · 源地址：NPM_REGISTRY=${NPM_REGISTRY:-https://registry.npmmirror.com}
         与 frontend/management/package-lock.json 的 resolved 保持一致。"
	log "✅ 前端依赖就绪（$_dir/node_modules）"
}

# ------------------------------------------------------------
# 单模块执行（并行化的**单元**）
#
#  一个模块要做的全部事情，按顺序：
#    ①（仅前端）装依赖 → ②强制拉镜像 → ③跑检查镜像 → ④把退出码落盘
#
#  ⚠️ 这个函数就是被 fork 出去的**子进程主体**，因此它的 stdout/stderr
#     由调用方重定向到模块专属日志文件（并行时不能交叉写终端）。
#     它自己不打印汇总，也不 exit 整个脚本 —— 退出码通过 .rc 文件回传，
#     因为 `(...)&` 的子 shell 退出码在 `wait` 时只能拿到一个，
#     而我们需要「模块名 → 退出码」的映射来做多模块汇总。
run_one_module() {
	_id="$1"
	_img="$2"
	_rc=0

	# ① 前端模块先备好依赖（ISSUE #29）：检查项要真实跑 prettier/oxlint/tsc/vite，
	#    干净检出下没有 node_modules，缺了会把「环境缺依赖」误报成「代码问题」。
	case "$_id" in
	frontend/*) prepare_frontend_deps "$(module_dir "$FRONTEND_TOML")" || return $? ;;
	esac

	# ② 每次检查前强制拉取镜像（ISSUE #51）：失败即非 0 返回，
	#    本模块判红（调用方据此汇总）——**不降级用节点上的旧镜像**。
	#    并行下标红只影响本模块，另一条线照常跑完。
	pull_image "$_img" || return 1

	# ③ 跑检查：`gvt hook -m <模块>`，检查项/阈值全由 .gvt 配置决定
	run_module "$_id" "$_img" || _rc=$?

	if [ "$_rc" = "0" ]; then
		log "✅ $_id 通过"
	else
		printf '[gvt-hook] ❌ %s 未通过（退出码 %s）\n' "$_id" "$_rc" >&2
		# gvt 把详细日志写 .gvtLog/（已 gitignore），失败时指路省一轮找日志
		[ -f "$ROOT_DIR/.gvtLog/gvt-hook.log" ] &&
			printf '[gvt-hook]    详情：.gvtLog/gvt-hook.log（项级摘要） / .gvtLog/gvt-err.log（原始输出）\n' >&2
	fi
	return "$_rc"
}

# ------------------------------------------------------------
# 并行调度：每模块一个子进程，同时起跑
#
#  · 日志落 ${GVT_CHECK_LOG_DIR}/<模块>.log（目录名里的 `/` 换成 `_`），
#    wait 完后按模块成块回放 —— 并行时重定向到文件，避免两路输出交错；
#  · 退出码落 <模块>.rc：后台进程的失败不会自动传播，必须显式收齐；
#  · 单模块时**不起后台**（直接前台跑，日志就是终端本身）：
#    只改后端或只改前端是最常见的场景，多一层 fork + 中转没有必要。
# ------------------------------------------------------------
GVT_CHECK_LOG_DIR="${GVT_CHECK_LOG_DIR:-${TMPDIR:-/tmp}/gvt-check-logs}"
mkdir -p "$GVT_CHECK_LOG_DIR"

# 模块名 → 日志/状态文件名（`/` 不能进文件名）
log_name() { printf '%s' "$1" | tr '/' '_'; }

# 模块 → 检查镜像（模块类型只有两类，映射集中一处，两条分支共用）
module_image() {
	case "$1" in
	backend) printf '%s' "$BACKEND_IMAGE" ;;
	frontend/*) printf '%s' "$FRONTEND_IMAGE" ;;
	*) die "未知模块类型：$1（预期 backend 或 frontend/*，见 .gvt/hook/ 目录结构）" ;;
	esac
}

FAIL_MODULES=""
OK_MODULES=""

# dry-run 只打印「将要做什么」，不真跑（本地排障用）
dry_run_one() {
	_id="$1"
	_img="$2"
	case "$_id" in
	frontend/*) log "[dry-run] $GATE_ENGINE_DESC run ... node 镜像 npm ci（前端依赖）" ;;
	esac
	log "[dry-run] $GATE_ENGINE_DESC pull $_img"
	log "[dry-run] $GATE_ENGINE_DESC run ... $_img hook -m $_id"
}

# 单模块（最常见的「只改后端 / 只改前端」）：**前台**直接跑，不起后台 ——
# 进程数不虚增，日志就是终端本身，无需中转与回放。
# ⚠️ 判据用 `wc -w` 数词数（POSIX sh 下没有数组，这是最稳的计数方式）。
if [ "$(printf '%s' "$MODULES" | wc -w)" = "1" ]; then
	_id="$MODULES"
	_img="$(module_image "$_id")"
	if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
		dry_run_one "$_id" "$_img"
		OK_MODULES="$OK_MODULES $_id"
	else
		_rc=0
		run_one_module "$_id" "$_img" || _rc=$?
		if [ "$_rc" = "0" ]; then
			OK_MODULES="$OK_MODULES $_id"
		else
			FAIL_MODULES="$FAIL_MODULES $_id"
		fi
	fi
else
	# 多模块：**逐个 fork 出去、先全部起跑**（这就是「前后端并行」的落点），
	# 跑完再统一 wait 汇总。每模块的 `模块:pid` 记进 _JOBS。
	#
	# ⚠️ 两条纪律，少一条就会静默出错：
	#   · 输出必须各自落文件 —— 两路同时写终端会交错成乱码，失败时看不出谁红；
	#   · 退出码必须各自落 .rc 文件 —— 后台进程的失败不会自动成为脚本的失败
	#     （`cmd &` 的返回码被丢弃），不落盘就会把红吞成假绿。
	log "并行检查模块：$MODULES（各自独立进程、互不等待）"
	_JOBS=""
	for _id in $MODULES; do
		_img="$(module_image "$_id")"
		if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
			dry_run_one "$_id" "$_img"
			OK_MODULES="$OK_MODULES $_id"
			continue
		fi
		_ln="$(log_name "$_id")"
		(
			# 不作重复的 `---- gvt hook -m ... ----` 抬头：run_module 里已经打过，
			# 这里再打一遍会在日志里出现两行连着一样的标题（实测观感很乱）。
			# ⚠️ 子 shell 里 $$ 仍是父进程 PID，故用 $PPID 记「挂在哪个父任务下」；
			# 真正的子进程 PID 由上层 `$!` 捕获并打在启动日志里（两者对照排障用）。
			log "（模块子进程启动，父 PID $PPID）"
			rc=0
			run_one_module "$_id" "$_img" || rc=$?
			printf '%s\n' "$rc" >"$GVT_CHECK_LOG_DIR/$_ln.rc"
			exit "$rc"
		) >"$GVT_CHECK_LOG_DIR/$_ln.log" 2>&1 &
		_pid=$!
		_JOBS="$_JOBS $_id:$_pid"
		log "▶ $_id 已启动（PID $_pid，日志：$GVT_CHECK_LOG_DIR/$_ln.log）"
	done

	# 等**全部**子进程结束（不用 `wait -n` 提前返回）：一个模块判红时让另一个
	# 跑完，一次 CI 就能看到全部结论，不必为另一半再跑一轮。
	for _job in $_JOBS; do
		_id="${_job%%:*}"
		_ln="$(log_name "$_id")"
		wait "${_job##*:}" || true
		_rc="$(cat "$GVT_CHECK_LOG_DIR/$_ln.rc" 2>/dev/null || echo 1)"
		# 成块回放本模块日志：多路并行也不会交错成乱码。
		# ⚠️ 不加 `[gvt-hook] ` 前缀 —— 模块日志里 `log()` 已经打过，
		#    叠加会变成 `[gvt-hook] [gvt-hook] ...`（本地实测）；用固定缩进
		#    既区分「这是回放内容」，也能让原始 docker/gvt 输出对齐。
		printf '\n[gvt-hook] ===== %s 输出（%s）=====\n' "$_id" "$GVT_CHECK_LOG_DIR/$_ln.log"
		if [ -f "$GVT_CHECK_LOG_DIR/$_ln.log" ]; then
			sed 's/^/  | /' "$GVT_CHECK_LOG_DIR/$_ln.log"
		fi
		if [ "$_rc" = "0" ]; then
			OK_MODULES="$OK_MODULES $_id"
		else
			FAIL_MODULES="$FAIL_MODULES $_id"
		fi
	done
fi

# ------------------------------------------------------------
# 汇总
# ------------------------------------------------------------
printf '\n[gvt-hook] ================= 汇总 =================\n'
printf '[gvt-hook] 通过模块：%s\n' "${OK_MODULES# }"
if [ -n "$FAIL_MODULES" ]; then
	printf '[gvt-hook] ❌ 未通过模块：%s\n' "${FAIL_MODULES# }"
	printf '[gvt-hook] 本地复现（与 CI 同一条命令）：\n'
	for _id in $FAIL_MODULES; do
		printf '[gvt-hook]     docker pull <check-镜像>\n'
		printf '[gvt-hook]     docker run --rm --pull=always -v "$PWD":$PWD -w $PWD <check-镜像> hook -m %s\n' "$_id"
	done
	exit 1
fi
printf '[gvt-hook] ✅ 规范检查全部通过（模块：%s）\n' "$(printf '%s' "$MODULES" | tr ' ' ',')"
