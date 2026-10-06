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
#    GVT_CHECK_CACHE_DIR     工具链缓存目录（挂到 /root/.cache 与 /go，跨构建复用）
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

# 工具链缓存：跨构建复用镜像内的 gvt 与各检查工具安装结果。
#  ⚠️ 默认落在**仓库之外**（系统临时目录）：后端模块 dir="."，`gvt hook -m`
#     会走遍全仓且不读 .gitignore，缓存在仓内会被当成源码扫描（gofmt/行数必红）。
GVT_CHECK_CACHE_DIR="${GVT_CHECK_CACHE_DIR:-${TMPDIR:-/tmp}/gvt-check-cache}"
case "$GVT_CHECK_CACHE_DIR/" in
"$ROOT_DIR"/*) die "缓存目录必须位于仓库之外：$GVT_CHECK_CACHE_DIR（仓库根 $ROOT_DIR）" ;;
esac
mkdir -p "$GVT_CHECK_CACHE_DIR/go" "$GVT_CHECK_CACHE_DIR/gvtcache"

# ------------------------------------------------------------
# 跑一个模块：把仓库挂到 /workspace，参数透传给镜像内的 gvt
#
#  · 镜像 ENTRYPOINT 是 gvt-check：默认 `gvt hook --all`，我们显式传
#    `hook -m <模块>`，让 gvt 对该模块全量检查（不依赖 git 状态）；
#  · 挂载用 $PWD（不是硬编码 /workspace）：镜像的 WORKDIR 与挂载点一致，
#    避免 docker 忽略 -w 后保留镜像 CMD 把要跑的命令吞掉（历史踩坑）；
#  · 同时把 WORKSPACE 指到挂载点：镜像入口据此定位项目根（读 .gvt/check.env
#    的 gvt 版本、跑 gvt hook），否则它会去默认的 /workspace 找、落空；
#  · 缓存挂到镜像内的 /go（GOMODCACHE）与 /root/.cache/gvt，跨构建复用。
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
		"$@" run --rm \
			-v "$PWD:$PWD" -w "$PWD" \
			-v "$GVT_CHECK_CACHE_DIR/go:/go" \
			-v "$GVT_CHECK_CACHE_DIR/gvtcache:/root/.cache/gvt" \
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

FAIL_MODULES=""
OK_MODULES=""

for _id in $MODULES; do
	case "$_id" in
	backend) _img="$BACKEND_IMAGE" ;;
	frontend/*) _img="$FRONTEND_IMAGE" ;;
	*) die "未知模块类型：$_id（预期 backend 或 frontend/*，见 .gvt/hook/ 目录结构）" ;;
	esac
	if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
		log "[dry-run] $GATE_ENGINE_DESC run ... $_img hook -m $_id"
		OK_MODULES="$OK_MODULES $_id"
		continue
	fi
	_rc=0
	run_module "$_id" "$_img" || _rc=$?
	if [ "$_rc" = "0" ]; then
		OK_MODULES="$OK_MODULES $_id"
		log "✅ $_id 通过"
	else
		FAIL_MODULES="$FAIL_MODULES $_id"
		printf '[gvt-hook] ❌ %s 未通过（退出码 %s）\n' "$_id" "$_rc" >&2
		# gvt 把详细日志写 .gvtLog/（已 gitignore），失败时指路省一轮找日志
		[ -f "$ROOT_DIR/.gvtLog/gvt-hook.log" ] &&
			printf '[gvt-hook]    详情：.gvtLog/gvt-hook.log（项级摘要） / .gvtLog/gvt-err.log（原始输出）\n' >&2
	fi
done

# ------------------------------------------------------------
# 汇总
# ------------------------------------------------------------
printf '\n[gvt-hook] ================= 汇总 =================\n'
printf '[gvt-hook] 通过模块：%s\n' "${OK_MODULES# }"
if [ -n "$FAIL_MODULES" ]; then
	printf '[gvt-hook] ❌ 未通过模块：%s\n' "${FAIL_MODULES# }"
	printf '[gvt-hook] 本地复现（与 CI 同一条命令）：\n'
	for _id in $FAIL_MODULES; do
		printf '[gvt-hook]     docker run --rm -v "$PWD":$PWD -w $PWD <check-镜像> hook -m %s\n' "$_id"
	done
	exit 1
fi
printf '[gvt-hook] ✅ 规范检查全部通过（模块：%s）\n' "$(printf '%s' "$MODULES" | tr ' ' ',')"
