#!/usr/bin/env bash
# ============================================================
#  gvt 规范检查 —— 直接用 gvt 官方的检查环境镜像
#
#  诉求（ISSUE #14 / #38 / ISSUE #100）：push 与 PR 都要触发规范检查，且
#  **不改动构建发布**；检查实现直接用 gvt 项目已发布的镜像，
#  **不在 CI 里重建 / 拼装任何检查环境**。
#
#  ── 2026-10-09（ISSUE #100）：不再自己拼检查环境 ─────────────
#  gvt 侧（https://cnb.cool/liumou_site/gvt）本轮更新了前端钩子的用法：
#    · `check-frontend` 的基础镜像换成 vite+，Node **由 vite+ 在运行期按
#      被检查项目的声明解析**（`.node-version` / `engines.node`），不再是
#      一个构建期常量；
#    · 项目依赖（npm ci / pnpm install --frozen-lockfile / bun install）
#      **由 gvt 自己在检查前的「基础步骤」里装**（见 run_prepare.go 的
#      `*_prepare`），不再是调用方的责任；
#    · 入口脚本 `gvt-check` 会先问「当前用户写不写得进工作区」，写不进
#      （CI 检出目录归 root）就以 `sudo -n` 以 root 重跑（gvt issue #247）——
#      所以前端镜像默认用户是 `vp`（非 root）这件事，调用方不必知道。
#
#  于是本脚本**删掉了自己拼环境的那两步**（此前它们各自带着一段长注释）：
#    · `prepare_frontend_deps`（借 node 镜像 `npm ci`，ISSUE #29）
#      → 现在由镜像入口 + gvt 自己装，装的是被检查项目声明的那条链；
#    · `prewarm_go_modcache`（借检查镜像 `go mod download` 预热 GOMODCACHE）
#      → 现在由镜像入口的 `install-tools.sh` 与 gvt 自己处理；
#    · 连带的 `-v "$GVT_GO_MOUNT:/go"`（历史上为遮住镜像内被污染的 /go）
#      → 一起删除：检查环境**完全由镜像决定**，少一层变量、少一个怀疑对象。
#  这三样留在脚本里只会「与镜像抢目录」（自己装的与镜像装的不是同一份，
#  报错形状还都像代码问题）。**新增检查能力时先看镜像有没有，别再自己拼。**
#
#  ── 镜像是什么 ─────────────────────────────────────────────
#  gvt 项目把代码检查能力打包成两个**多架构**（linux/amd64 + linux/arm64）镜像：
#    ccr.ccs.tencentyun.com/gvt-check/backend     Go 后端
#    ccr.ccs.tencentyun.com/gvt-check/frontend    Vue / React 前端
#  镜像内已装好 go / node 工具链、gvt 本体与各检查工具（goimports /
#  staticcheck / unparam / golangci-lint / oxlint / prettier…），入口脚本
#  会把参数透传给 `gvt`。挂源码、传模块即可，宿主机什么都不用装。
#  详见 https://docs.gvt.liumou.site/docker/check-images
#
#  ⚠️ **地址取腾讯云 CCR**（`ccr.ccs.tencentyun.com/gvt-check/...`，ISSUE #83）：
#     gvt 侧 `check-*` 的 canonical 位置是 CNB 制品库
#     （`docker.cnb.cool/liumou_site/gvt/...`），但那份**拉取前必须 docker login**
#     （CNB 访问令牌、registry-package 读权限），未登录/凭据失效时按
#     「匿名不放行」处理，报的正是 `unauthorized to access package`（issue #138）。
#     CCR 上这份是发版时用 `buildx imagetools create` 从 CNB 原样复制过去的，
#     同 tag、同平台（多架构），**可匿名拉取** —— 本仓库的检查线不注入制品库
#     凭据，所以对外消费必须走 CCR。地址与 `.cnb/env.yml` 的
#     `GVT_CHECK_*_IMAGE` 同源。
#     ⚠️ 别再改回 CNB 地址：2026-10-09 ISSUE #100 改过一次，PR/PUSH 两条线
#        当场 15s 双红（拒绝理由即上面那句 unauthorized），已回退。
#
#  ── 一次调用 = 一个模块 ─────────────────────────────────────
#  前后端各是**一条独立流水线**（`.cnb/dev.yml` / `.cnb/pr-produce.yml` 的
#  push / pull_request 数组项），各有工作区 / 状态 / 耗时 / 生命周期，
#  一方判红不连带终止另一方。因此本脚本是「**单模块、单进程**」：
#  入参 / `GVT_CHECK_MODULES` 指定**一个**模块，脚本只跑它，退出码即结论。
#  并行 / 拆分的落点全在**流水线声明**上，不在本脚本里。
#
#  ⚠️ 不指定模块时进入**变更检测模式**：只打印本次命中哪些模块，不执行检查
#     （本地排障用：想知道「这次 push 会查什么」而不想真跑镜像）。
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
#    GVT_CHECK_MODULES       指定要检查的模块（**取第一个**，逗号/空格分隔均可）
#    GVT_CHECK_IMAGE_BACKEND / GVT_CHECK_IMAGE_FRONTEND
#                            覆盖镜像地址（默认见 .cnb/env.yml 的 .images-cn.build）
#    GVT_CHECK_DRY_RUN=1     只打印将执行的命令，不真跑（本地排障；不需要引擎）
#    GVT_CHECK_IMAGE_PULL=0  跳过强制拉取（改用节点已有镜像；排障用，日常别关）
#    GVT_SKIP_CHECKS         本次运行**关掉**的检查项（取值唯一来源 .cnb/env.yml，
#                            本地直接跑时本脚本从该文件兜底读）——见下一节
#
#  ── 关掉的检查项（当前为**空**：一项都不关，2026-10-09 ISSUE #100 起）──
#  曾被关过的只有 govulncheck（ISSUE #205）：它报的是 Go 标准库漏洞
#  （Fixed in go1.27.2），而当时的检查镜像内置 go1.27.1 且 GOTOOLCHAIN=local ——
#  升 go.mod 依赖一条都解不掉，却每天记在每个 PR 头上。
#  **1.3.0 镜像内置 go1.27.2，那个理由不成立了**，故已按「四步开回来」开回
#  （见 .cnb/env.yml 的 GVT_SKIP_CHECKS 注释）。
#
#  ⚠️ 要**再关**某项时只有一种做法：**写进配置**
#     （`.gvt/hook/backend/backend.toml` 的 `[某项] enabled = false`），
#     并把它同步进 .cnb/env.yml 的 GVT_SKIP_CHECKS（三处一起，会判红）。
#     配置即事实源：读配置的人看到的就是 gvt 实际会跳过的项，没有「另一处开关」。
#     历史上试过「运行期复制一份 .gvt 副本、改副本再挂回容器」（PR #96~#99 五轮），
#     真因是副本根被挂到容器内的 `$PWD/.gvt`、与 `-v "$PWD:$PWD"` 形成嵌套挂载；
#     那条路已删除，**不要再加回来**。
#     代价说清楚：被关掉的项不再出现在检查结果里（`.gvtLog/gvt-hook.log` 只剩一行
#     「跳过：检查项 X 已关闭（配置中 enabled = false）」），
#     所以「本次关了哪些项」由本脚本每次运行打进 CI 日志，作为运行期回执。
#     这仍是「如实记录」，不是假绿 —— 假绿指的是「明明没查却说查过了」。
#
#  ⚠️ **严禁**在运行期就地改工作区的 .gvt/**（sed -i）：容器以 root 写入会留下
#     清理不掉的 root 属主文件；且中途失败时工作区停在「配置被改过」的状态 ——
#     而失败现场恰恰最需要可复现。要改就改**提交进库**的那份配置。
#
#  ── 每次先强制拉取镜像（2026-10-06，ISSUE #51）──────────────
#  「gvt 镜像已经更新了」——而 docker run 默认只认**本地已有**的镜像：
#  镜像在远端更新后，不显式 pull 的节点会一直用旧层，检查结论与 gvt 当前版本脱节。
#  因此每次检查前都 `pull` 一遍，并额外用 `--pull=always` 兜底 run：
#    · `pull` 显式执行 → 拉取过程有独立日志与失败退出码，排障时一眼可见，不用猜；
#    · `--pull=always`  → 即使有人把 run 换成别的形态，也不会回落到旧层；
#    · 失败即判红（**不降级用本地镜像**）：门禁宁可红，也不拿旧镜像给一个假绿。
#
#  ── 后端为什么要 GVT_TOOLS_ONLY=backend ─────────────────────
#  本仓库根目录有 `frontend/vitepress/package.json`（官网），而 `check-backend`
#  镜像里**没有 npm / node**。gvt 入口脚本在跑检查前会做一次**前端包管理器
#  自检**，它扫的是 `.gvt/hook/` 下**全部**模块（不看本次 `-m` 指定了谁）——
#  于是会把 vitepress 当成前端模块，以
#  `[install-tools] 错误：项目使用 npm（/workspace/frontend/vitepress），但镜像内没有该命令`
#  退出 1，**Go 检查一项都没轮到**。
#  `GVT_TOOLS_ONLY=backend` 让入口脚本跳过那次自检（它是 install-tools.sh 早就
#  为「只有 Go 工具链」的调用方准备的开关）。`-m` 与它是两件事：
#    · `-m` 决定 gvt 查谁；· `GVT_TOOLS_ONLY` 决定入口脚本准备哪侧工具链。
#  只做前者不做后者，就会在入口那一步死掉，而报错讲的是 npm。
#  前端镜像自带 npm，**不需要**这个变量（也刻意不设）。
#
#  ── 输出必须实时可见（2026-10-08，ISSUE #76 现场）────────────
#  平台看门狗按「任务多久没有输出」判死。检查镜像里跑的是 golangci-lint 这类
#  「先静默几分钟、最后一次性吐结论」的工具，而 `docker run` **默认没有 TTY**，
#  容器里认为 stdout 是管道 → **块缓冲**（攒满 4KB/8KB 才吐一坨）。
#  两头一叠，这几分钟里 CI 日志一个字都没有，进程被看门狗掐掉（返回码 -1 /
#  signal 9），日志正好停在检查项标题那一行 —— 看起来像代码问题，实则是
#  输出被吞。解法三条，缺一不可：
#    · `docker run -t` —— 让容器内认为 stdout 是终端，改**行缓冲**；
#    · replay_until_done —— 输出落盘后由宿主机侧**实时回放**到 CI 日志；
#    · 心跳 —— 工具自己长时间不吐东西时（nilaway / gosec 全量上千文件）
#      **自己产出输出**把看门狗喂住；心跳只报「已运行多久」，不伪造任何结论。
#
#  ⚠️ 回放**不能**写成 `cmd | tee`：POSIX sh 没有 `pipefail`，管道退出码是
#     tee 的（恒 0），检查的真实失败会被吞成「全绿」—— 本仓库最忌讳的假绿。
#     故一律走**重定向 + wait**，退出码如实返回。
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

# 兜底地址与 .cnb/env.yml / scripts/cnb/image-env.sh 同源（CNB 制品库）。
BACKEND_IMAGE="${GVT_CHECK_IMAGE_BACKEND:-${GVT_CHECK_BACKEND_IMAGE:-ccr.ccs.tencentyun.com/gvt-check/backend:latest}}"
FRONTEND_IMAGE="${GVT_CHECK_IMAGE_FRONTEND:-${GVT_CHECK_FRONTEND_IMAGE:-ccr.ccs.tencentyun.com/gvt-check/frontend:latest}}"

# ------------------------------------------------------------
# 关掉的检查项（GVT_SKIP_CHECKS）—— 只做「清单校验 + 日志交代」
#
#  「关掉某项」的落点**只有一处**：`.gvt/hook/backend/backend.toml` 的
#  `[govulncheck] enabled = false`（配置即事实源）。本段做两件事：
#    ① 逐字校验 `.cnb/env.yml` 的 GVT_SKIP_CHECKS 与下面这个清单一致（口径漂移判红）；
#    ② 把「关了哪项 / 为什么关 / 何时能开」打进 CI 日志，作为运行期回执。
# ------------------------------------------------------------
# 当前值 = **空**（一项都不关）：govulncheck 的阻塞点随 1.3.0 镜像（内置
# go1.27.2）消失，已按「四步开回来」全部做完（见 .cnb/env.yml 的说明）。
GVT_SKIP_CHECKS_EXPECTED=""
GVT_SKIP_WHY=""
GVT_SKIP_UNBLOCK=""
#  ⚠️ 要再关某项时：把它的名字写进 GVT_SKIP_CHECKS_EXPECTED，**并**把
#     .gvt/hook/backend/backend.toml 里那一项改成 enabled = false，
#     再同步 .cnb/env.yml 的 GVT_SKIP_CHECKS（三处一起，C.2.1.3 会判红）。

# 开关值：环境变量优先，其次从 .cnb/env.yml 兜底（本地直接跑时）
if [ -z "${GVT_SKIP_CHECKS+x}" ] && [ -f "$ROOT_DIR/.cnb/env.yml" ]; then
	GVT_SKIP_CHECKS="$(sed -n 's/^[[:space:]]*GVT_SKIP_CHECKS:[[:space:]]*"\([^"]*\)".*/\1/p' "$ROOT_DIR/.cnb/env.yml" | head -1)"
fi
GVT_SKIP_CHECKS="${GVT_SKIP_CHECKS:-}"
if [ "$GVT_SKIP_CHECKS" != "$GVT_SKIP_CHECKS_EXPECTED" ]; then
	die "GVT_SKIP_CHECKS 与停用清单不符（开关=\"${GVT_SKIP_CHECKS:-空}\" / 清单=$GVT_SKIP_CHECKS_EXPECTED）
      · 这个开关动的是「检查强度」：清单改了这里也必须改，否则「关了什么」没有唯一事实源；
      · 取值来源见 .cnb/env.yml 的 .env-cn.dev / .env-cn.pr（本地直接跑时本脚本从该文件兜底读）；
      · 要把某项**开回来**，就把它从清单里去掉，并把配置里那一项改回 enabled = true（别只改一处）。"
fi

# ------------------------------------------------------------
# 模块标识 + 各自 toml（标识必须与检出目录名无关，见头部说明）
BACKEND_ID="backend"
BACKEND_TOML=".gvt/hook/backend/backend.toml"
FRONTEND_ID="frontend/management"
FRONTEND_TOML=".gvt/hook/frontend/frontend-management.toml"

# 被检查的模块配置在本机的**绝对路径**（读源文件的入口）
module_toml_abs() {
	case "$1" in
	backend) printf '%s/%s\n' "$ROOT_DIR" "$BACKEND_TOML" ;;
	frontend/*) printf '%s/%s\n' "$ROOT_DIR" "$FRONTEND_TOML" ;;
	*) die "未知模块：$1（无法定位模块配置）" ;;
	esac
}

# ------------------------------------------------------------
# 模块 → 检查镜像（模块类型只有两类，映射集中一处）
# ------------------------------------------------------------
module_image() {
	case "$1" in
	backend) printf '%s' "$BACKEND_IMAGE" ;;
	frontend/*) printf '%s' "$FRONTEND_IMAGE" ;;
	*) die "未知模块类型：$1（预期 backend 或 frontend/*，见 .gvt/hook/ 目录结构）" ;;
	esac
}

# ------------------------------------------------------------
# 变更检测：只回答「本次改了哪些模块」，不执行检查
#
#  基线取上一次构建的提交（平台注入），拿不到退化到 HEAD~1 / 本次提交。
#  ⚠️ 绝不用 `git ls-files`：那会把未改动的文件也算进来，等于每次都全跑。
#
#  ⚠️ 模块归属判据必须与流水线的 **job 级 ifModify**（.paths-gvt-backend /
#     .paths-gvt-frontend）**同源**：
#       · 这里是「不指定模块时打印什么」，本地排障看；
#       · YAML 那边是「哪个 job 跑不跑」，CI 结论看。
#     两处不一致会出现「打印说该查前端、实际前端 job 被 skip」的迷惑状态 ——
#     改任一处都要同步另一处。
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
GLOBAL_HIT=0
detect_modules() {
	for _f in $(changed_files); do
		case "$_f" in
		frontend/management/*) HIT_FRONTEND=1 ;;
		esac
		case "$_f" in
		*.go | go.mod | go.sum | go.work | go.work.sum) HIT_BACKEND=1 ;;
		esac
		# 规则本身 / 构建逻辑变了：两侧都要重跑（与 .paths-gvt-* 的全局触发项一致）
		case "$_f" in
		.gvt/* | .githooks/* | .pre-commit-config.yaml | scripts/cnb/* | .cnb/*)
			GLOBAL_HIT=1
			HIT_BACKEND=1
			HIT_FRONTEND=1
			;;
		esac
	done
}

# 本次要查的模块：显式指定优先（**取第一个** —— 一次调用只干一个模块）
MODULE=""
if [ -n "${GVT_CHECK_MODULES:-}" ]; then
	MODULE="$(printf '%s' "$GVT_CHECK_MODULES" | tr ',' ' ' | awk '{print $1}')"
	log "GVT_CHECK_MODULES 已指定模块：$MODULE（一次调用只跑一个模块）"
else
	detect_modules
	HITS=""
	[ "$HIT_BACKEND" = "1" ] && HITS="$HITS $BACKEND_ID"
	[ "$HIT_FRONTEND" = "1" ] && HITS="$HITS $FRONTEND_ID"
	if [ -z "$HITS" ]; then
		log "本次变更未命中任何 gvt 模块（改的是文档 / 无关目录）—— 无需检查"
		exit 0
	fi
	# 变更检测模式：只打印结论，不执行检查。
	# 每个模块由**各自一条流水线**承载（见 .cnb/dev.yml / .cnb/pr-produce.yml），
	# 所以这里不再自己挑一个跑 —— 想知道结论就去构建页面看那两条流水线。
	log "本次变更命中模块：${HITS# }（后端=$HIT_BACKEND 前端=$HIT_FRONTEND 全局触发=$GLOBAL_HIT）"
	log "各模块由各自一条流水线执行（gvt-backend / gvt-frontend，各一格状态）——"
	log "本脚本不指定 GVT_CHECK_MODULES 时只做变更检测，不执行检查。"
	printf '[gvt-hook] 本地复现（任选其一）：\n'
	for _id in $HITS; do
		printf '[gvt-hook]     GVT_CHECK_MODULES=%s bash scripts/cnb/gvt-hook-check.sh\n' "$_id"
	done
	exit 0
fi

# 模块配置必须真实存在（路径写错要在这里响亮失败，而不是到 gvt 里静默失败）
case "$MODULE" in
backend) [ -f "$BACKEND_TOML" ] || die "后端钩子配置不存在：$BACKEND_TOML（后端标识 $BACKEND_ID 依赖这个文件名）" ;;
frontend/*) [ -f "$FRONTEND_TOML" ] || die "前端钩子配置不存在：$FRONTEND_TOML（前端标识 $FRONTEND_ID 依赖这个文件）" ;;
esac

IMG="$(module_image "$MODULE")"

# ------------------------------------------------------------
# .gvt 配置树自检（不做副本、不额外挂载，只做「在位」断言）
#  容器只挂仓库本身（`-v "$PWD:$PWD"`），`.gvt` 用的就是工作区里那份。
#  这里做一次**响亮的**在位断言 —— 缺了/残了要在这里就报出来，
#  而不是让 gvt 找不到模块后打一行「检查失败」就 exit 1。
#  ⚠️ 后端模块配置固定叫 backend.toml（标识恒为 backend），前端与它同树，
#     缺任何一个都在这里判红。
# ------------------------------------------------------------
_cfg_tree="$ROOT_DIR/.gvt"
[ -d "$_cfg_tree" ] || die "工作区里没有 .gvt 配置树：$_cfg_tree（后端标识依赖 .gvt/hook/backend/backend.toml）"
[ -f "$_cfg_tree/hook/backend/backend.toml" ] || die "工作区的配置树不完整：$_cfg_tree/hook/backend/backend.toml 不存在"
[ -d "$_cfg_tree/hook/frontend" ] ||
	die "工作区的配置树不完整：$_cfg_tree/hook/frontend 不存在（前端模块配置与后端同树）"
log "检查配置：直接使用工作区的 .gvt 配置树 $_cfg_tree（不做副本、不额外挂载）"

# 停用清单**只对后端生效**：清单里的项（govulncheck）只长在后端模块配置里，
# 前端 toml 里没有这一节 —— 那不是「清单与配置不同源」，而是「本模块不适用」。
SKIP_FOR_MODULE=""
case "$MODULE" in
backend) SKIP_FOR_MODULE="$GVT_SKIP_CHECKS" ;;
*) SKIP_FOR_MODULE="" ;;
esac

if [ -n "$SKIP_FOR_MODULE" ]; then
	log "⚠️  本次运行关闭了检查项：$SKIP_FOR_MODULE（清单唯一来源 .cnb/env.yml 的 GVT_SKIP_CHECKS，仅对 $MODULE 生效）"
	log "    为什么关：$GVT_SKIP_WHY"
	log "    何时能开：$GVT_SKIP_UNBLOCK"
	log "    开回来之前，这一项**不会**在 CI 里判红 —— 「它过了」这句话在当前形态下不成立。"
fi

# ------------------------------------------------------------
# 入口脚本的环境变量
#   · 后端镜像里没有 npm/node，而仓库根有 vitepress 的前端声明 —— 必须
#     用 GVT_TOOLS_ONLY=backend 让入口跳过前端包管理器自检（见头部）。
#   · 前端镜像自带 npm/node，不设这个变量（设了反而跳过它该做的准备）。
#   · GVT_LANG 统一中文输出（与仓库其余文档口径一致）。
#   · 用 `-e` 显式传入，不靠宿主机环境继承（`set -eu` 下「有没有这个变量」
#     会影响入口行为，显式比继承可读）。
# ------------------------------------------------------------
entry_env_args() {
	case "$1" in
	backend) printf '%s\n' "-e" "GVT_TOOLS_ONLY=backend" ;;
	*) ;;
	esac
}

# dry-run 只打印「将要做什么」，不真跑（本地排障；此时可以没有容器引擎）
if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
	log "[dry-run] pull $IMG"
	log "[dry-run] run --rm --init -t --pull=always -v \"\$PWD\":\$PWD -w \"\$PWD\" -e WORKSPACE=\"\$PWD\" -e CI=true -e GVT_LANG=zh $(entry_env_args "$MODULE" | tr '\n' ' ')$IMG hook -m $MODULE"
	printf '[gvt-hook] ✅ %s（dry-run，未真正执行）\n' "$MODULE"
	exit 0
fi

# ------------------------------------------------------------
# 容器引擎：检查镜像是一个 docker 镜像，必须有能跑它的引擎。
#   · PR / dev（master push）走**根组织自托管构建机**（官方形态：脚本直跑宿主机
#     → 用**节点自带的 docker**）；
#   · 节点上平台不注入 dind，本线也刻意不声明 `services: [docker]`
#     （自托管节点上 Prepare 会以返回码 125 失败，ISSUE #144/#145 实测）。
#  解析交给共享的 host-engine.sh（硬编码路径优先 + `info` 真探活），
#  拿不到就**明确报错** —— 不静默跳过、不产假绿。
#
#  引擎是换行分隔的位参序列，展开与调用必须在**同一层**完成。
#
#  ⚠️ 不要包成 `engine() { set -- ...; "$@"; }` 这种函数 —— `set --` 改的是
#     **当前函数的**位置参数，它会把调用方传进来的参数（`run --rm -v ...`）
#     整批覆盖掉，于是实际执行的是**裸 `docker`**：docker 打一屏 usage、返回 0，
#     脚本据此判「✅ 通过」—— 检查一项没跑，却给出全绿（ISSUE #38 现场：
#     gvt 规范检查 stage 从 62s 掉到 311ms，日志里两屏 docker --help）。
#
#  因此用**子 shell**：`set --` 只污染子 shell，调用方位置参数原封不动，
#  业务参数在 `"$@"` 之后追加（顺序：引擎前缀 → 应用参数）。
# ------------------------------------------------------------
. "$ROOT_DIR/scripts/cnb/host-engine.sh"
cnb_resolve_engine >/dev/null 2>&1 || die "无可用容器引擎（docker/podman/nerdctl 均不可用）—— 无法运行 gvt 检查镜像。
      · 容器模式节点：检查 dockerd / socket 权限（节点事实见 scripts/cnb/prepare-diag.sh）；
      · 宿主机直跑节点：节点应自带 docker（官方形态），缺则由运维修节点。
      门禁**不装工具链**、也不静默跳过。"
log "容器引擎：$GATE_ENGINE_DESC"

# 登录镜像所在仓库（有凭据就登，没有则走公开拉取）。
#
#  密码一律走 --password-stdin，避免 token 出现在进程列表 / 日志里。
#  凭据名**不是猜的**：与 gvt 仓库同步镜像时用的是同一份密钥
#  （secrets 的 tencent-registry.yml，key 逐字为 TENCENT_REGISTRY /
#   TENCENT_USER / TENCENT_PASSWORD）。名字对不上时读到的是空值，
#  这里**不静默**：有 token 没域名这种半截状态直接报错，因为它的症状
#  （拉取 401）会被读成「网络问题」。
if [ -n "${TENCENT_REGISTRY:-}" ]; then
	if [ -n "${TENCENT_USER:-}" ] && [ -n "${TENCENT_PASSWORD:-}" ]; then
		log "登录镜像仓库 ${TENCENT_REGISTRY}"
		(
			_old_ifs="$IFS"
			IFS='
'
			# shellcheck disable=SC2086
			set -- $GATE_ENGINE_SET
			IFS="$_old_ifs"
			printf '%s' "$TENCENT_PASSWORD" | "$@" login "$TENCENT_REGISTRY" \
				-u "$TENCENT_USER" --password-stdin
		) >/dev/null 2>&1 ||
			log "⚠️  ${TENCENT_REGISTRY} 登录失败（继续尝试公开拉取）"
	else
		die "注入了 TENCENT_REGISTRY 却缺少 TENCENT_USER / TENCENT_PASSWORD
      —— 三个变量是同一份密钥（secrets 的 tencent-registry.yml）的 key，
         半截状态只会在拉取时变成 401，读起来像网络问题，故在此直接报错。"
	fi
fi

# ------------------------------------------------------------
# 工作目录：日志落盘 / 镜像缓存都用它，**必须落在仓库之外**。
#  ⚠️ 后端模块 dir="."，`gvt hook -m` 会走遍全仓且不读 .gitignore ——
#     落在仓内会被当成源码扫描（gofmt / 行数 / TODO 必红）。
#  ⚠️ 目录名带**本次检出**的指纹：前后端是**两条并发流水线**，但同落组织构建机
#     —— 也就是**同一个 /tmp**。固定目录名会让两条流水线抢同一份日志路径，
#     现场（构建 cnb-i92-1k4ftqbae-001）表现为「日志里只剩对面半行」。
#     指纹取检出路径（平台为每条流水线各自准备检出，路径本就唯一）。
# ------------------------------------------------------------
GVT_CHECK_CACHE_BASE="${TMPDIR:-/tmp}/gvt-check-cache"
if [ -n "${GVT_CHECK_CACHE_DIR:-}" ]; then
	: # 外部显式指定优先（本地排障，与 TMPDIR 同口径可覆盖）
else
	if command -v sha256sum >/dev/null 2>&1; then
		GVT_CHECK_CACHE_KEY="$(printf '%s' "$ROOT_DIR" | sha256sum | cut -c1-8)"
	else
		GVT_CHECK_CACHE_KEY="$(printf '%s' "$ROOT_DIR" | cksum | awk '{print $1}')"
	fi
	GVT_CHECK_CACHE_DIR="${GVT_CHECK_CACHE_BASE}/${GVT_CHECK_CACHE_KEY}"
fi
case "$GVT_CHECK_CACHE_DIR/" in
"$ROOT_DIR"/*) die "工作目录必须位于仓库之外：$GVT_CHECK_CACHE_DIR（仓库根 $ROOT_DIR）" ;;
esac
mkdir -p "$GVT_CHECK_CACHE_DIR"

# ------------------------------------------------------------
# 实时回放 + 心跳：把「静默期很长」的命令输出边跑边打进 CI 日志
#
#  见头部「输出必须实时可见」。用法：
#    _rc=0
#    ( set -- $GATE_ENGINE_SET; "$@" run ... ) >"$log" 2>&1 &
#    _pid=$!
#    replay_until_done "$log" "$_pid" "<步骤名>" || _rc=$?
#  即：调用方自己 `&` 起后台子 shell 并把 stdout/stderr 重定向到 $log，
#  然后把 pid 交给本函数回放 —— 这样既不碰调用方的位置参数（`set --` 的坑），
#  也不必把引擎命令塞进 `sh -c` 的嵌套引号里。
#  ⚠️ 回放期间会周期性 `sleep`，故它只适合「长时间静默」的调用点。
# ------------------------------------------------------------
REPLAY_SILENT_SEC=0
REPLAY_WARN_SEC="${GVT_CHECK_SILENT_WARN_SEC:-480}"
replay_until_done() {
	_rp_log="$1"
	_rp_pid="$2"
	_rp_name="${3:-检查}"
	_rp_played=0
	_rp_ticks=0
	while kill -0 "$_rp_pid" 2>/dev/null; do
		if [ -s "$_rp_log" ]; then
			_rp_total="$(wc -l <"$_rp_log" | tr -d '[:space:]')"
			if [ "$_rp_total" -gt "$_rp_played" ]; then
				sed -n "$((_rp_played + 1)),${_rp_total}p" "$_rp_log"
				_rp_played="$_rp_total"
				REPLAY_SILENT_SEC=0
			fi
		fi
		REPLAY_SILENT_SEC=$((REPLAY_SILENT_SEC + 2))
		if [ "$REPLAY_SILENT_SEC" -ge "$REPLAY_WARN_SEC" ]; then
			printf '[gvt-hook] ⏳ 已 %s 分 %s 秒没有新的检查输出（容器仍在运行）。\n' "$((REPLAY_SILENT_SEC / 60))" "$((REPLAY_SILENT_SEC % 60))"
			printf '[gvt-hook]    平台阈值是「10 分钟无输出即强制关闭」，本行是为了把\n'
			printf '[gvt-hook]    「死在哪个检查项」提前写进日志；同一命令可在本地复现。\n'
			REPLAY_SILENT_SEC=0
		fi
		# 心跳：被跑的工具**本身**可能长时间一个字都不吐 —— nilaway / gosec
		# 全量分析 1000+ 文件时实测静默 10 分钟，直到被平台看门狗掐掉。
		# 平台看的是「多久没有输出」，那就**自己产出输出**：每 ~30s 打一行。
		# ⚠️ 只报「已运行时长」，不伪造任何检查结论。
		_rp_ticks=$((_rp_ticks + 1))
		if [ $((_rp_ticks % 15)) = 0 ]; then
			printf '[gvt-hook] …仍在检查 %s（已 %ss，工具静默属正常）\n' "$_rp_name" "$((_rp_ticks * 2))"
		fi
		sleep 2
	done

	_rp_rc=0
	wait "$_rp_pid" || _rp_rc=$?

	# 收尾：补齐最后一轮没来得及回放的尾巴（失败结论行通常在这里）
	if [ -s "$_rp_log" ]; then
		_rp_total="$(wc -l <"$_rp_log" | tr -d '[:space:]')"
		if [ "$_rp_total" -gt "$_rp_played" ]; then
			sed -n "$((_rp_played + 1)),${_rp_total}p" "$_rp_log"
		fi
	fi
	return "$_rp_rc"
}

# ------------------------------------------------------------
# 每次检查前**强制拉取镜像**（ISSUE #51）—— 见头部「每次先强制拉取镜像」
# ------------------------------------------------------------
pull_image() {
	_img="$1"
	if [ "${GVT_CHECK_IMAGE_PULL:-1}" != "1" ]; then
		log "⚠️  跳过镜像拉取（GVT_CHECK_IMAGE_PULL=0，使用节点已有镜像）：$_img"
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
       · 制品库登录是否成功（见上方「登录镜像仓库」日志）；
       · 镜像地址是否存在 / 可访问（.cnb/env.yml 的 GVT_CHECK_*_IMAGE）；
       · 网络与鉴权问题由运维处理 —— 门禁**不降级**用节点上的旧镜像，
         那会让检查结论与 gvt 当前版本脱节（ISSUE #51）。"
}

# 把 .gvtLog 下的明细文件回放到 CI 日志（只读、不判红）
#   ⚠️ 末尾用 `|| true`：本函数是**附加信息**，读不到不能反过来改变检查结论。
#   gvt 把 .gvtLog/ 写在 **WORKSPACE** 下；WORKSPACE 恒为**工作区**（$PWD），
#   所以根就是 $ROOT_DIR/.gvtLog。
_dump_gvtlog() {
	_dumped=0
	_gvtlog_root=""
	[ -d "$ROOT_DIR/.gvtLog" ] && _gvtlog_root="$ROOT_DIR/.gvtLog"

	# ① 项级摘要（gvt-hook.log）：判红时「哪一个检查项没过」就写在里面 ——
	#    这是最该先给读者的一行，比任何工具明细都直接。
	if [ -n "$_gvtlog_root" ] && [ -s "$_gvtlog_root/gvt-hook.log" ]; then
		log "---- 项级摘要：gvt-hook.log（失败项在这里）----"
		tail -n 80 "$_gvtlog_root/gvt-hook.log" || true
		_dumped=1
	fi

	# ② 模块自己的报告：`.gvtLog/<模块>/` 下是前端线最该看的那份 ——
	#    前端检查项（vite build / tsc / prettier…）的失败原文留在那里，
	#    而 ① 的 gvt-hook.log 只给到「失败模块: frontend/management」这一行。
	#    后端在 `.gvtLog/root/`（模块 dir="."），前端在 `.gvtLog/frontend-management/`。
	if [ -n "$_gvtlog_root" ]; then
		for _d in "$_gvtlog_root"/*/; do
			[ -d "$_d" ] || continue
			case "$_d" in */check-trace/) continue ;; esac
			_mod="${_d#"$_gvtlog_root"/}"
			_mod="${_mod%/}"
			for _f in "$_d"*.log "$_d"*.txt "$_d"*.md; do
				[ -s "$_f" ] || continue
				log "---- 模块报告：.gvtLog/$_mod/$(basename "$_f") ----"
				tail -n 120 "$_f" || true
				_dumped=1
			done
		done
	fi

	# ③ 兜底：上面一条都没命中时，把「没有明细可放」这件事说出来 ——
	#    静默返回会让下一次排障又以为「脚本忘了回放」，白再找一轮。
	if [ "$_dumped" = "0" ]; then
		log "（未找到可回放的 .gvtLog 明细：已查 $ROOT_DIR/.gvtLog，含各模块子目录）"
	fi
	return 0
}

# ------------------------------------------------------------
# 跑本模块：把仓库挂到容器里，参数透传给镜像内的 gvt
#
#  · 镜像 ENTRYPOINT 是 gvt-check：默认 `gvt hook --all`，我们显式传
#    `hook -m <模块>`，让 gvt 对该模块全量检查（不依赖 git 状态）；
#  · 挂载用 $PWD（不是硬编码 /workspace）：镜像的 WORKDIR 与挂载点一致，
#    避免 docker 忽略 -w 后保留镜像 CMD 把要跑的命令吞掉（历史踩坑）；
#  · WORKSPACE 恒指**工作区**（$PWD）：镜像入口与 gvt 据此定位项目根，
#    模块 `dir` 也按它解析 —— 必须是**真实源码所在的工作区**；
#  · **不再挂任何缓存目录 / 不再预热依赖**：环境完全由镜像决定（见头部）。
#  · `--rm` 不留容器；`--init` 让 gvt 的子进程收到信号时能被正常回收。
#  · ⚠️ `-t` 不是「为了颜色好看」：见头部「输出必须实时可见」。
#  · ⚠️ 不要改用 `cmd | tee`：POSIX sh 没有 pipefail，真实退出码会被 tee 吞掉。
#   这里是**重定向**，退出码由 wait 如实取回。
run_module() {
	_id="$1"
	_img="$2"
	log "---- gvt hook -m $_id（$_img）----"
	_log="$GVT_CHECK_CACHE_DIR/gvt-check-$(printf '%s' "$_id" | tr '/' '-').log"
	: >"$_log"
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		"$@" run --rm --init -t --pull=always \
			-v "$PWD:$PWD" -w "$PWD" \
			-e WORKSPACE="$PWD" \
			-e CI=true \
			-e GVT_LANG=zh \
			-e GOPROXY="${GOPROXY:-https://goproxy.cn,direct}" \
			-e GOSUMDB="${GOSUMDB:-sum.golang.org https://goproxy.cn/sumdb/sum.golang.org}" \
			-e NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}" \
			-e npm_config_registry="${npm_config_registry:-${NPM_REGISTRY:-https://registry.npmmirror.com}}" \
			$(entry_env_args "$_id") \
			"$_img" \
			hook -m "$_id"
	) >"$_log" 2>&1 &
	_rc=0
	replay_until_done "$_log" "$!" "$_id" || _rc=$?
	# 「假绿」兜底：gvt 找不到模块源码时会**跳过检查并通过**，
	#   原文 `模块 <dir> 未找到任何源文件，跳过检查` + `✓ 全部检查通过`。
	#   那是「项目根指错了地方」这类问题的典型症状（模块 dir 解析到没有源码的
	#   目录上）—— 退出码是 0，门禁却一项没查。
	#   这里把它翻成判红：门禁宁可红，也不给一个「什么都没查」的绿。
	if grep -q '未找到任何源文件，跳过检查' "$_log" 2>/dev/null; then
		log "❌ 模块 $_id 被判「未找到任何源文件，跳过检查」—— 这是假绿，不是通过："
		log "   · gvt 按 WORKSPACE 解析模块的 dir，找不到源码时会跳过并要求 exit 0；"
		log "   · 多半是 WORKSPACE / 挂载点指到了没有源码的目录（模块 dir 落空）；"
		log "     见本脚本「跑本模块」段的挂载注释；"
		log "   · 修的是挂载，不是去改 gvt 的结论。"
		return 1
	fi
	if [ "$_rc" != "0" ]; then
		log "❌ 原始输出已留存：$_log（退出码 $_rc）"
		log "   · 退出码 -1 / 137：多半是「10 分钟无输出」被平台看门狗掐掉，"
		log "     而不是检查真的报错 —— 对照上面最后一个检查项标题与最后一行输出，"
		log "     那里就是它卡住的位置；"
		log "   · 退出码 1 / 2：检查本身判红，明细见下面回放或 .gvtLog/ 目录。"
		# gvt 对**部分**检查项只在 CI 里打一行「完整 <工具> 输出：<路径>」，
		# 明细本身留在容器内的 .gvtLog/ 下 —— 容器一退出就没了，
		# 日志里只剩「检测到风险」四个字，等于没给线索。
		# 这里把 .gvtLog 下的明细文件回放到 CI 日志（有就放、没有就跳过）。
		_dump_gvtlog
	fi
	return "$_rc"
}

# ------------------------------------------------------------
# 执行（单模块、单进程 —— 本脚本的全部职责）
#   ① 强制拉镜像 → ② 跑检查镜像 → ③ 如实返回退出码
#
#  ⚠️ 本脚本**不做并行/拆分**（ISSUE #59 三轮）：一次调用只跑一个模块，
#     拆分由**两条独立流水线**承载（.cnb/dev-produce.yml 的
#     .gvt-hook-backend-cnb / .gvt-hook-frontend-cnb，挂在 .cnb/dev.yml
#     的 push 数组两项上 → 各是 pipeline，互不连带终止）。
#     所以这里没有 fork / wait / 日志回放收集 —— 那些复杂度整体消失。
# ------------------------------------------------------------
pull_image "$IMG"

_rc=0
run_module "$MODULE" "$IMG" || _rc=$?

if [ "$_rc" = "0" ]; then
	printf '[gvt-hook] ✅ %s 检查通过\n' "$MODULE"
	exit 0
fi

printf '[gvt-hook] ❌ %s 未通过（退出码 %s）\n' "$MODULE" "$_rc" >&2
# gvt 把详细日志写 .gvtLog/（已 gitignore），失败时指路省一轮找日志
[ -f "$ROOT_DIR/.gvtLog/gvt-hook.log" ] &&
	printf '[gvt-hook]    详情：.gvtLog/gvt-hook.log（项级摘要） / .gvtLog/gvt-err.log（原始输出）\n' >&2
printf '[gvt-hook] 本地复现（与 CI 同一条命令）：\n' >&2
printf '[gvt-hook]     %s pull %s\n' "$GATE_ENGINE_DESC" "$IMG" >&2
printf '[gvt-hook]     %s run --rm --pull=always -t -v "$PWD":$PWD -w "$PWD" %s hook -m %s\n' "$GATE_ENGINE_DESC" "$IMG" "$MODULE" >&2
printf '[gvt-hook]     或：GVT_CHECK_MODULES=%s bash scripts/cnb/gvt-hook-check.sh\n' "$MODULE" >&2
exit "$_rc"
