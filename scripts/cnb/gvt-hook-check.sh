#!/usr/bin/env bash
# ============================================================
#  gvt 规范检查（把本地提交钩子的检查项，在 push 流水线里重放一遍）
#
#  诉求（ISSUE #14）：push 触发**独立的**规范检查，口径照现有 .gvt 钩子配置，
#  在流水线里全部开启，但不得影响构建发布 —— 因此它是一条**平行任务**。
#
#  ── 为什么不直接跑 `gvt hook` ──────────────────────────────
#    gvt 的 hook 是**提交前**检查：读 git 暂存区（`gvt hook -t` 的 -t 是
#    「测试模式」，照样按暂存区算）。流水线的工作区由平台克隆而来，
#    没有「本次提交的暂存区」这个输入 —— 直接跑要么空过（假绿），
#    要么把整仓当改动（假红）。所以本脚本做的是**按 .gvt 配置逐项重放**，
#    检查项、阈值、命令全部从 TOML 读取，不落第二份口径。
#
#  ── 不装任何工具 ────────────────────────────────────────────
#    本仓库的门禁一律**探测而不安装**（历史教训：宿主机直跑时装包 =
#    污染构建节点，装出来的还常起不来）。gvt 本体、以及配置里
#    `enabled = false` 的 staticcheck / nilaway / golangci-lint /
#    gosec / govulncheck / goimports 等，一律不进流水线。
#
#  ── 执行形态：与 build-binaries.sh 同一套自适应 ──────────────
#    · host 模式：job 容器自带 go（平台构建机 + `docker.image`）→ 就地跑；
#    · docker 模式：自托管节点直跑宿主机（官方形态，脚本里没有 go）→
#      用节点自带的 docker 跑 GOLANG_IMAGE / NODE_IMAGE 借工具链。
#    两种模式执行**同一段 shell**，只有「在哪执行」不同。
#    ⚠️ 容器模式把工作区按 $PWD 原路径挂载（不映射到 /src）：与
#      checks.yml 的 lint-frontend 同一姿势，宿主/容器只一套路径语义。
#
#  ── 检查项（以 .gvt/hook/ 的实际值为准）────────────────────
#    后端 .gvt/hook/backend/GoPanel.toml（dir="."）：
#      go_vet / go_build / go_test / go_mod_tidy / forbid_panic /
#      logging / todo_fixme / line_count（只警告）
#    前端 .gvt/hook/frontend/frontend-management.toml（dir="frontend/management"）：
#      ts-types / lint / format / build（default_build_mode 决定构建模式）
#    `check_order` 里未列出的项（go_nilaway / staticcheck / golangci_lint /
#    goimports / gosec / govulncheck / import_blacklist / test_coverage）
#    在 gvt 里就是跳过语义，这里同样跳过并打印原因。
#
#  ── 可覆盖的环境变量 ────────────────────────────────────────
#    GVT_CHECK_MODE          强制工具链模式：host | docker（缺省自动判定）
#    GVT_CHECK_SKIP_BACKEND=1   只跑前端模块
#    GVT_CHECK_SKIP_FRONTEND=1  只跑后端模块
#    GVT_CHECK_DRY_RUN=1     只打印将执行的命令，不真跑（本地排障）
#    GVT_CHECK_GO_PATHS      限定 go 检查的包（默认 ./...，排障用）
#    GO_TMP_DIR / GO_CACHE_DIR / GO_PATH_DIR / GOMODCACHE_DIR
#                            同 build-binaries.sh（默认落在 .build-cache/）
#
#  ⚠️ 不要加「失败就跳过」的兜底：这是门禁。拿不到工具链 → 明确报错；
#     可选工具没启用 → 明确打印跳过原因。两者都不是静默放行。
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

GVT_GLOBAL=".gvt/hook.toml"
BACKEND_HOOK=".gvt/hook/backend/GoPanel.toml"
FRONTEND_HOOK=".gvt/hook/frontend/frontend-management.toml"

# 构建缓存目录：与 build-binaries.sh 同源（自托管节点上跨构建持久）。
# ⚠️ GOTMPDIR 指向的目录 go **不会**自动创建，缺失时 go 直接以
#    `go: creating work dir: stat ...: no such file or directory` 退出
#    （build-binaries.sh 踩过，见该文件注释），故每次执行前都 mkdir -p。
GO_TMP_DIR="${GO_TMP_DIR:-$ROOT_DIR/.build-cache/gotmp}"
GO_CACHE_DIR="${GO_CACHE_DIR:-$ROOT_DIR/.build-cache/gocache}"
GO_PATH_DIR="${GO_PATH_DIR:-$ROOT_DIR/.build-cache/gopath}"
GOMODCACHE_DIR="${GOMODCACHE_DIR:-$GO_PATH_DIR/pkg/mod}"
export GOMODCACHE="$GOMODCACHE_DIR"

GO_PATHS="${GVT_CHECK_GO_PATHS:-./...}"

# ------------------------------------------------------------
# 检查范围：**本次 push 改动的文件**（而不是全仓）
#
#  这是本脚本与 gvt 本地行为对齐的关键一条。gvt hook 是提交前钩子，
#  它看的输入是**本次暂存的文件**；若这里改成「全仓」，门禁会在上线第一天
#  就被存量代码判红（本仓库存量里有 fmt.Print 裸输出与 TODO 注释），
#  结果是「检查天天红 → 没人看」，与诉求里的「不影响构建发布」也南辕北辙。
#  所以：范围 = 本次 push 相对上一次成功构建的差异文件；
#  拿不到基线时退化为**只查本次提交**（CNB_COMMIT 的 parent）。
#
#  实现：git diff --name-only <base> HEAD。基线取 CNB_BUILD_BEFORE_SHA
#  这类「上一次构建的提交」变量（平台注入，缺失时逐级回退），
#  都拿不到时用 HEAD~1；仓库只有一个提交时退化为空集（= 没有任何改动可查）。
#  ⚠️ 不要退回 `git ls-files` 全仓：就变成上面说的「存量判红」。
# ------------------------------------------------------------
CHANGED_FILES_CACHE=""
changed_files() {
	[ -n "$CHANGED_FILES_CACHE" ] && {
		printf '%s\n' "$CHANGED_FILES_CACHE"
		return 0
	}
	_base=""
	for _c in "${CNB_BUILD_BEFORE_SHA:-}" "${CNB_BEFORE_SHA:-}" "${CNB_PUSH_BEFORE:-}"; do
		[ -n "$_c" ] && _base="$_c" && break
	done
	if [ -z "$_base" ]; then
		_base="$(git rev-parse -q --verify HEAD~1 2>/dev/null || true)"
	fi
	if [ -n "$_base" ] && git cat-file -e "$_base^{commit}" 2>/dev/null; then
		CHANGED_FILES_CACHE="$(git diff --name-only --no-renames "$_base" HEAD 2>/dev/null || true)"
		log "检查范围：$_base..HEAD（相对上一次构建的改动文件）"
	else
		# 只查本次提交（首次构建 / 单提交仓库）
		CHANGED_FILES_CACHE="$(git diff --name-only --no-renames HEAD^ HEAD 2>/dev/null || git ls-files 2>/dev/null || true)"
		log "检查范围：本次提交（拿不到构建基线，已退化为 HEAD^..HEAD）"
	fi
	printf '%s\n' "$CHANGED_FILES_CACHE"
}

# 本次 push 里改动的 Go 源码（供 grep 类检查用）
CHANGED_GO=""
CHANGED_GO_COLLECTED=0
collect_changed_go() {
	[ "$CHANGED_GO_COLLECTED" = "1" ] && return 0
	CHANGED_GO_COLLECTED=1
	for _f in $(changed_files); do
		case "$_f" in
		*.go)
			case "$_f" in */vendor/*) continue ;; esac
			[ -f "$_f" ] || continue
			CHANGED_GO="$CHANGED_GO $_f"
			;;
		esac
	done
	if [ -n "$CHANGED_GO" ]; then
		log "本次改动的 Go 文件：$(printf '%s' "$CHANGED_GO" | sed 's/^ *//; s/ /, /g')"
	else
		log "本次改动不含 Go 文件 —— 依赖静态分析的项（go_vet / go_build / go_test / go_mod_tidy）将按 gvt 语义跳过"
	fi
}

# ------------------------------------------------------------
# TOML 读取（按 [section] 切片，不做完整 TOML 解析）
#
# 为什么不上通用解析器：门禁镜像里不一定有 python/yq（checks.yml 里的
# check-yaml-script-posix.sh 也是纯 awk），而这里只有一种查询需求 ——
# 「某个 section 下的某个键」。
#
# 统一口径（这三个函数共用）：
#   · 键路径按「带点的完整路径」书写，如 line_count.max_lines；
#   · **section 归属**才算命中：键路径去掉最后一段后，必须与该行所在
#     section 同名（顶层键的 section 是空串）。于是 `enabled` 只会命中
#     顶层的模块总开关，不会命中 [go_vet] 里的 enabled —— 这是本仓库
#     分组配置的常态，前面版本漏了这层判断，全部检查项都被判成「未启用」。
#   · `[[go_build.entries]]` 这类数组表按 `go_build.entries` 归一化。
#   · 只取**第一个**命中；不依赖 awk 的 `next`（本仓库门禁跑在多种 awk 上，
#     保持最朴素的写法，少一个可变行为）。
# ------------------------------------------------------------

# toml_lookup <文件> <带点键路径>
#   输出命中行的原始值；未命中（含 section 不匹配）输出空。
toml_lookup() {
	awk -v want="$2" '
		BEGIN {
			n = split(want, p, ".")
			target = p[n]
			sec_want = ""
			for (i = 1; i < n; i++) { sec_want = sec_want (i > 1 ? "." : "") p[i] }
		}
		{
			trim = $0
			gsub(/^[[:space:]]+/, "", trim)
			if (substr(trim, 1, 1) == "[") {
				# section 行：[x] / [[x.y]] → 去掉方括号与空白
				gsub(/^\[+/, "", trim); gsub(/\]+.*$/, "", trim)
				gsub(/[[:space:]"'"'"']/, "", trim)
				sec = trim
			} else if (substr(trim, 1, 1) != "#" && trim != "") {
				key = $0
				sub(/[[:space:]]*=.*$/, "", key)
				gsub(/[[:space:]]/, "", key)
				if (key == target && sec == sec_want) {
					v = $0
					sub(/^[^=]*=[[:space:]]*/, "", v)
					sub(/[[:space:]]*$/, "", v)
					print v
					exit
				}
			}
		}
	' "$1"
}

# toml_raw <文件> <带点键路径> → 原始值（未去引号；键不存在则输出空）
toml_raw() { toml_lookup "$1" "$2"; }

toml_str() {
	_r="$(toml_raw "$1" "$2")"
	_r="${_r%\"}"
	_r="${_r#\"}"
	_r="${_r%\'}"
	_r="${_r#\'}"
	printf '%s' "$_r"
}

# toml_bool <文件> <带点键路径> → 1 / 0（键缺失输出空）
toml_bool() {
	_r="$(toml_raw "$1" "$2")"
	case "$_r" in
	true | True | TRUE | 1) printf '1' ;;
	false | False | FALSE | 0) printf '0' ;;
	*) printf '' ;;
	esac
}

# toml_arr <文件> <带点键路径> → 逗号分隔（引号与空白已去掉；键缺失输出空）
toml_arr() {
	_r="$(toml_raw "$1" "$2")"
	case "$_r" in
	\[*\]) ;;
	*) return 0 ;;
	esac
	_r="${_r#\[}"
	_r="${_r%\]}"
	printf '%s' "$_r" | tr -d '"' | tr -d "'" | tr -d ' ' | tr '\n' ','
}

# gvt_enabled <配置文件> <检查项名> → 1 该检查项启用 / 0 跳过
#   判定口径：模块总开关 [顶层] enabled，且该检查项所在 section 的 enabled；
#   检查项**没有自己的 section / enabled** 时视为未启用（= gvt 的跳过语义）。
gvt_enabled() {
	_cfg="$1"
	_item="$2"
	[ -f "$_cfg" ] || {
		printf '0'
		return 0
	}
	# 模块总开关：顶层 enabled（toml_lookup 保证只命中顶层那个）
	[ "$(toml_bool "$_cfg" "enabled")" = "1" ] || {
		printf '0'
		return 0
	}
	# 检查项自己的 enabled；缺 section / 缺该键 → 0（= gvt 的跳过语义）。
	# ⚠️ 这里**不能**用 `[ "$_v" = "1" ]` 之外的真值兜底：配置里写
	#    `enabled = true` 才算启用，没写就是不启用，与 gvt 一致。
	_v="$(toml_bool "$_cfg" "$_item.enabled")"
	[ -n "$_v" ] || _v=0
	printf '%s' "$_v"
}

# gvt_arg_str <文件> <带点键路径>：数组 → 空格分隔；字符串 → 原样
gvt_arg_str() {
	_item="$2"
	_ct="$(toml_raw "$1" "$_item")"
	case "$_ct" in
	\[*\])
		_csv="$(toml_arr "$1" "$_item")"
		printf '%s' "$_csv" | tr ',' ' ' | sed 's/^ *//; s/ *$//'
		;;
	*)
		toml_str "$1" "$_item"
		;;
	esac
}

# ------------------------------------------------------------
# 0. 全局开关与模块配置
# ------------------------------------------------------------
[ -f "$BACKEND_HOOK" ] || die "缺少后端钩子配置 $BACKEND_HOOK（本地 gvt 配置是这条流水线的唯一口径来源）"
[ -f "$FRONTEND_HOOK" ] || die "缺少前端钩子配置 $FRONTEND_HOOK"

if [ -f "$GVT_GLOBAL" ] && [ "$(toml_bool "$GVT_GLOBAL" "enabled")" = "0" ]; then
	log "gvt 钩子总开关 $GVT_GLOBAL 的 enabled=false —— 与本地提交口径一致，跳过全部检查"
	exit 0
fi

BACKEND_DIR="$(toml_str "$BACKEND_HOOK" "dir")"
[ -n "$BACKEND_DIR" ] || BACKEND_DIR="."
FRONTEND_DIR="$(toml_str "$FRONTEND_HOOK" "dir")"
[ -n "$FRONTEND_DIR" ] || FRONTEND_DIR="frontend/management"

log "配置：$BACKEND_HOOK（dir=$BACKEND_DIR）/ $FRONTEND_HOOK（dir=$FRONTEND_DIR）"

# ------------------------------------------------------------
# 1. 工具链来源判定（与 build-binaries.sh 同一套：host 优先，否则 docker）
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

RUN_BACKEND=1
[ "${GVT_CHECK_SKIP_BACKEND:-0}" = "1" ] && RUN_BACKEND=0
RUN_FRONTEND=1
[ "${GVT_CHECK_SKIP_FRONTEND:-0}" = "1" ] && RUN_FRONTEND=0
[ "$RUN_BACKEND" = "0" ] && log "GVT_CHECK_SKIP_BACKEND=1：本轮只跑前端模块"
[ "$RUN_FRONTEND" = "0" ] && log "GVT_CHECK_SKIP_FRONTEND=1：本轮只跑后端模块"

# 该模块是否真的需要工具链（配置里全是文本类检查时就不需要）
NEED_GO_TOOLCHAIN=0
for _i in go_vet go_build go_test go_mod_tidy; do
	[ "$RUN_BACKEND" = "1" ] || break
	[ "$(gvt_enabled "$BACKEND_HOOK" "$_i")" = "1" ] && NEED_GO_TOOLCHAIN=1
done
NEED_NODE_TOOLCHAIN=0
for _i in ts-types lint format build; do
	[ "$RUN_FRONTEND" = "1" ] || break
	[ "$(gvt_enabled "$FRONTEND_HOOK" "$_i")" = "1" ] && NEED_NODE_TOOLCHAIN=1
done

MODE="${GVT_CHECK_MODE:-}"
if [ -z "$MODE" ]; then
	# 只要有一个需要的工具链在宿主机上拿不到，就整条走容器模式
	# （混合模式会让「前端在容器、后端在宿主机」这种不存在的场景凭空出现）
	if [ "$NEED_GO_TOOLCHAIN" = "1" ] && [ "$HAVE_HOST_GO" != "1" ]; then
		MODE="docker"
	elif [ "$NEED_NODE_TOOLCHAIN" = "1" ] && [ "$HAVE_HOST_NODE" != "1" ]; then
		MODE="docker"
	else
		MODE="host"
	fi
fi
if [ "$MODE" = "docker" ] && [ "$DOCKER_READY" != "1" ]; then
	die "需要容器引擎借工具链，但 ${DOCKER_BIN:-未找到 docker} 不可用（docker info 失败）。
      · 容器模式节点：检查节点 dockerd / socket 权限（节点事实见 scripts/cnb/prepare-diag.sh）；
      · 宿主机直跑节点：节点应自带 docker（官方形态），缺则由运维修节点。
      本门禁**不装工具**，也不静默跳过。"
fi
log "工具链模式：$MODE（宿主机 go=$HAVE_HOST_GO node=$HAVE_HOST_NODE docker=$DOCKER_READY）"

CONTAINER_UID="$(id -u 2>/dev/null || echo 0)"
CONTAINER_GID="$(id -g 2>/dev/null || echo 0)"

# run_in_env <镜像> <工作目录> <命令串>
#   host  → 在 $ROOT_DIR/<工作目录> 就地 sh -c 执行；
#   docker→ 按 $PWD 原路径挂载，在 $PWD/<工作目录> 执行。
run_in_env() {
	_rie_image="$1"
	_rie_dir="$2"
	_rie_cmd="$3"
	if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
		log "[dry-run][$MODE] cd $_rie_dir && sh -c <$_rie_image>"
		printf '%s\n' "$_rie_cmd" | sed 's/^/    | /'
		return 0
	fi
	mkdir -p "$GO_TMP_DIR" "$GO_CACHE_DIR" "$GO_PATH_DIR" "$GOMODCACHE"
	if [ "$MODE" = "host" ]; then
		(
			cd "$ROOT_DIR/$_rie_dir" || exit 1
			sh -c "$_rie_cmd"
		)
		return $?
	fi
	"$DOCKER_BIN" run --rm \
		-u "$CONTAINER_UID:$CONTAINER_GID" \
		-e HOME=/tmp \
		-e GOCACHE="$GO_CACHE_DIR" \
		-e GOPATH="$GO_PATH_DIR" \
		-e GOMODCACHE="$GOMODCACHE" \
		-e GOTMPDIR="$GO_TMP_DIR" \
		-e GOPROXY="${GOPROXY:-${GOPROXY_MIRROR:-https://goproxy.cn,direct}}" \
		-e GOSUMDB="${GOSUMDB:-${GOSUMDB_MIRROR:-sum.golang.google.cn}}" \
		-e GOTOOLCHAIN=local \
		-e GOTELEMETRY=off \
		-e CGO_ENABLED=0 \
		-e CI=true \
		-e NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}" \
		-e npm_config_registry="${npm_config_registry:-${NPM_REGISTRY:-https://registry.npmmirror.com}}" \
		-e ALPINE_MIRROR="${ALPINE_MIRROR:-mirrors.ustc.edu.cn}" \
		-v "$PWD:$PWD" \
		-w "$PWD/$_rie_dir" \
		"$_rie_image" sh -c "$_rie_cmd"
}

# 容器内的 apk 源替换（幂等；只对 alpine 系镜像有意义）
apk_mirror_cmd='if [ -n "${ALPINE_MIRROR:-}" ] && [ -f /etc/apk/repositories ]; then sed -i "s|dl-cdn.alpinelinux.org|${ALPINE_MIRROR}|g" /etc/apk/repositories; fi'

# ------------------------------------------------------------
# 2. 结果登记（通过 / 失败 / 跳过都逐条打印，便于判断「这次到底查了什么」）
# ------------------------------------------------------------
FAIL_ITEMS=""
OK_ITEMS=""
SKIP_ITEMS=""

mark_fail() { FAIL_ITEMS="$FAIL_ITEMS $1"; }
mark_ok() {
	case " $OK_ITEMS " in *" $1 "*) ;; *) OK_ITEMS="$OK_ITEMS $1" ;; esac
}
mark_skip() {
	case " $SKIP_ITEMS " in *" $1 "*) ;; *) SKIP_ITEMS="$SKIP_ITEMS $1" ;; esac
}

# ------------------------------------------------------------
# 3. 后端（文本类检查 + go 类检查）
# ------------------------------------------------------------
# line_count：与 gvt 同口径 —— **只警告、不阻断**
line_count_backend() {
	_warn_lines="$(toml_raw "$BACKEND_HOOK" "line_count.warn_lines")"
	_max_lines="$(toml_raw "$BACKEND_HOOK" "line_count.max_lines")"
	_twarn="$(toml_raw "$BACKEND_HOOK" "line_count.test_warn_lines")"
	_tmax="$(toml_raw "$BACKEND_HOOK" "line_count.test_max_lines")"
	_wl_file="$(toml_str "$GVT_GLOBAL" "line_count_file_whitelist_file")"
	_wl=""
	if [ -n "$_wl_file" ] && [ -f ".gvt/$_wl_file" ]; then
		_wl="$(grep -vE '^[[:space:]]*(#|$)' ".gvt/$_wl_file" 2>/dev/null || true)"
	fi
	_over=""
	_soft=""
	_skip_count=0
	for _f in $(changed_files); do
		case "$_f" in
		*.go) ;;
		*)
			continue
			;;
		esac
		[ -f "$_f" ] || continue
		case "$_f" in */vendor/*) continue ;; esac
		_hit_wl=0
		for _w in $_wl; do
			[ "$_w" = "$_f" ] && _hit_wl=1
		done
		[ "$_hit_wl" = "1" ] && {
			_skip_count=$((_skip_count + 1))
			continue
		}
		_n="$(wc -l <"$_f" 2>/dev/null | tr -d ' ')"
		case "$_n" in
		'' | *[!0-9]*) continue ;;
		esac
		_wl_th="$_warn_lines"
		_max_th="$_max_lines"
		case "$_f" in
		*_test.go)
			[ -n "$_twarn" ] && _wl_th="$_twarn"
			[ -n "$_tmax" ] && _max_th="$_tmax"
			;;
		esac
		if [ -n "$_max_th" ] && [ "$_n" -gt "$_max_th" ] 2>/dev/null; then
			_over="$_over $_f($_n>$_max_th)"
		elif [ -n "$_wl_th" ] && [ "$_n" -gt "$_wl_th" ] 2>/dev/null; then
			_soft="$_soft $_f($_n>$_wl_th)"
		fi
	done
	[ -n "$_soft" ] && warn "单文件行数偏多（warn_lines，仅告警）：$_soft"
	if [ -n "$_over" ]; then
		warn "单文件行数超 max_lines（gvt 本地口径同为**警告**，不阻断）：$_over"
	fi
	_soft_n=0
	for _x in $_soft; do _soft_n=$((_soft_n + 1)); done
	_over_n=0
	for _x in $_over; do _over_n=$((_over_n + 1)); done
	log "line_count：已检查本次改动的 Go 文件；白名单命中 $_skip_count 个；超 warn_lines $_soft_n 处、超 max_lines $_over_n 处（gvt 口径均为警告）"
}

check_forbid_panic() {
	collect_changed_go
	_a=""
	for _f in $CHANGED_GO; do
		case "$_f" in *_test.go) continue ;; esac
		_c="$(grep -nE '^[[:space:]]*(panic|log\.Panicf?|log\.Panicln)\(' "$_f" 2>/dev/null || true)"
		[ -n "$_c" ] && _a="$_a
  $_f: $_c"
	done
	[ -z "$_a" ] && return 0
	printf '[gvt-hook] ❌ forbid_panic：业务 Go 代码出现 panic()：%s\n' "$_a" >&2
	return 1
}

check_logging() {
	collect_changed_go
	_a=""
	for _f in $CHANGED_GO; do
		case "$_f" in *_test.go) continue ;; esac
		_c="$(grep -nE '(^|[^[:alnum:]_.])fmt\.(Print|Printf|Println)\(' "$_f" 2>/dev/null || true)"
		[ -n "$_c" ] && _a="$_a
  $_f: $_c"
	done
	[ -z "$_a" ] && return 0
	printf '[gvt-hook] ❌ logging：出现 fmt.Print* 裸输出（请改用项目日志库）：%s\n' "$_a" >&2
	return 1
}

# todo_fixme：只匹配**注释里的**标记（代码字符串里出现 TODO 不算）
check_todo_fixme() {
	collect_changed_go
	_a=""
	for _f in $CHANGED_GO; do
		_c="$(grep -nE '(^|[[:space:]])(//|/\*|\*)[^"]*\<(TODO|FIXME|XXX|HACK|BUG)\>' "$_f" 2>/dev/null || true)"
		[ -n "$_c" ] && _a="$_a
  $_f: $_c"
	done
	[ -z "$_a" ] && return 0
	printf '[gvt-hook] ❌ todo_fixme：注释里仍有 TODO/FIXME/XXX/HACK/BUG：%s\n' "$_a" >&2
	return 1
}

if [ "$RUN_BACKEND" = "1" ]; then
	log "---- 后端模块（$BACKEND_HOOK，dir=$BACKEND_DIR）----"
	# 文本类检查（无工具链依赖）
	if [ "$(gvt_enabled "$BACKEND_HOOK" "line_count")" = "1" ]; then
		line_count_backend
		mark_ok "line_count(仅告警)"
	else
		mark_skip "line_count(enabled=false)"
	fi
	if [ "$(gvt_enabled "$BACKEND_HOOK" "forbid_panic")" = "1" ]; then
		check_forbid_panic && mark_ok "forbid_panic" || mark_fail "forbid_panic"
	else
		mark_skip "forbid_panic(enabled=false)"
	fi
	if [ "$(gvt_enabled "$BACKEND_HOOK" "logging")" = "1" ]; then
		check_logging && mark_ok "logging" || mark_fail "logging"
	else
		mark_skip "logging(enabled=false)"
	fi
	if [ "$(gvt_enabled "$BACKEND_HOOK" "todo_fixme")" = "1" ]; then
		check_todo_fixme && mark_ok "todo_fixme" || mark_fail "todo_fixme"
	else
		mark_skip "todo_fixme(enabled=false)"
	fi

	# go 类检查：一段 shell，一次容器起停（gvt 的语义本就是顺序执行、任一项失败即阻断）
	# 每项失败都打一条 `[gvt-hook-fail] <项名>` 标记：一段 shell 串行执行时
	# 退出码只能说明「有人失败」，标记才能把失败精确归属到具体检查项。
	#
	# ⚠️ 判定顺序：**本次改动不含 Go 文件 → go 类检查整体跳过**（与 gvt 只看
	#    暂存改动文件的语义一致）。否则每次改 YAML 都会重跑全仓 vet/build/test，
	#    既是无谓的核时开销，也会把「存量代码本来就不干净」变成天天空的红。
	collect_changed_go
	GO_NEEDED="$CHANGED_GO"
	GO_CMDS=""
	GO_NAMES=""
	for _pair in "go_vet:go vet $GO_PATHS" "go_build:go build $GO_PATHS" "go_test:go test $GO_PATHS"; do
		_n="${_pair%%:*}"
		_cmd="${_pair#*:}"
		if [ "$(gvt_enabled "$BACKEND_HOOK" "$_n")" != "1" ]; then
			mark_skip "$_n(enabled=false)"
		elif [ -z "$GO_NEEDED" ]; then
			mark_skip "$_n(本次改动无 Go 文件)"
		else
			GO_CMDS="$GO_CMDS
echo '---- $_n ----'
$_cmd || { printf '[gvt-hook-fail] $_n\\n'; exit 1; }"
			GO_NAMES="$GO_NAMES $_n"
		fi
	done
	if [ "$(gvt_enabled "$BACKEND_HOOK" "go_mod_tidy")" != "1" ]; then
		mark_skip "go_mod_tidy(enabled=false)"
	elif [ -z "$GO_NEEDED" ]; then
		mark_skip "go_mod_tidy(本次改动无 Go 文件)"
	else
		# gvt 的 go_mod_tidy：跑完 tidy 后比对 go.mod / go.sum 是否变化，
		# 变化说明依赖清单与源码不同步（本地钩子会顺手修复并阻断提交）
		GO_CMDS="$GO_CMDS
echo '---- go_mod_tidy ----'
go mod tidy || { printf '[gvt-hook-fail] go_mod_tidy\\n'; exit 1; }
if ! git diff --exit-code -- go.mod go.sum >/dev/null 2>&1; then
	echo 'go_mod_tidy：go.mod / go.sum 与源码不同步 —— 请本地执行 go mod tidy 后提交' >&2
	printf '[gvt-hook-fail] go_mod_tidy\\n'
	exit 1
fi"
		GO_NAMES="$GO_NAMES go_mod_tidy"
	fi

	if [ -z "$GO_CMDS" ]; then
		log "后端没有启用的 go 类检查，跳过工具链"
	else
		GO_SNIPPET="set -e
$apk_mirror_cmd
mkdir -p '$GO_TMP_DIR' '$GO_CACHE_DIR' '$GO_PATH_DIR' '$GOMODCACHE'
go version$GO_CMDS"
		log "执行后端 go 检查：$(printf '%s' "$GO_NAMES" | sed 's/^ *//')"
		_rc=0
		# 捕获输出：既原样透传（保留 `---- 项名 ----` 分段日志），
		# 又从中提取 `[gvt-hook-fail] <项名>` 标记做**精确归属** ——
		# 一段 shell 串行执行时退出码只说「有人失败」，标记才指出是谁。
		_out="$(run_in_env "$GOLANG_IMAGE" "$BACKEND_DIR" "$GO_SNIPPET" 2>&1)" || _rc=$?
		printf '%s\n' "$_out"
		if [ "$_rc" = "0" ]; then
			for _n in $GO_NAMES; do mark_ok "$_n"; done
		else
			printf '[gvt-hook] ❌ 后端 go 检查失败（退出码 %s）\n' "$_rc" >&2
			_marked="$(printf '%s\n' "$_out" | sed -n 's/^\[gvt-hook-fail\] //p' | tr '\n' ' ')"
			if [ -n "$_marked" ]; then
				for _n in $GO_NAMES; do
					case " $_marked " in
					*" $_n "*) mark_fail "$_n" ;;
					*) mark_ok "$_n" ;;
					esac
				done
			else
				# 工具链本身没起来（标记没来得及打）→ 全部标红，避免「静默漏报」
				for _n in $GO_NAMES; do mark_fail "$_n"; done
			fi
		fi
	fi
fi

# ------------------------------------------------------------
# 4. 前端
# ------------------------------------------------------------
if [ "$RUN_FRONTEND" = "1" ]; then
	log "---- 前端模块（$FRONTEND_HOOK，dir=$FRONTEND_DIR）----"
	if [ "$NEED_NODE_TOOLCHAIN" = "0" ]; then
		log "前端没有启用的检查项，跳过"
	else
		# 依赖：与 lint-frontend 门禁同口径（有 lock 用 npm ci，否则 npm install）；
		# node_modules 已就绪时直接复用（dev 线前端依赖安装 stage 的产物）
		DEPS_CMD=""
		if [ -d "$ROOT_DIR/$FRONTEND_DIR/node_modules" ] && [ -n "$(ls -A "$ROOT_DIR/$FRONTEND_DIR/node_modules" 2>/dev/null)" ]; then
			log "复用已有 $FRONTEND_DIR/node_modules（与 gvt 本地行为一致）"
		else
			log "安装前端依赖（$FRONTEND_DIR）"
			if [ -f "$ROOT_DIR/$FRONTEND_DIR/package-lock.json" ]; then
				DEPS_CMD='npm ci --no-audit --no-fund --fetch-timeout=600000 --fetch-retries=5'
			else
				DEPS_CMD='npm install --no-audit --no-fund --fetch-timeout=600000 --fetch-retries=5'
			fi
		fi

		FE_CMDS=""
		FE_NAMES=""
		if [ -n "$DEPS_CMD" ]; then
			FE_CMDS="$FE_CMDS
echo '---- 前端依赖安装 ----'
$DEPS_CMD || { printf '[gvt-hook-fail] frontend.deps\\n'; exit 1; }"
		fi
		for _item in ts-types lint format; do
			if [ "$(gvt_enabled "$FRONTEND_HOOK" "$_item")" = "1" ]; then
				_cmd="$(toml_str "$FRONTEND_HOOK" "$_item.command")"
				[ -n "$_cmd" ] || _cmd="npx"
				_args="$(gvt_arg_str "$FRONTEND_HOOK" "$_item.args")"
				FE_CMDS="$FE_CMDS
echo '---- $_item ----'
$_cmd $_args || { printf '[gvt-hook-fail] frontend.$_item\\n'; exit 1; }"
				FE_NAMES="$FE_NAMES frontend.$_item"
			else
				mark_skip "frontend.$_item(enabled=false)"
			fi
		done
		if [ "$(gvt_enabled "$FRONTEND_HOOK" "build")" = "1" ]; then
			_bmode="$(toml_str "$FRONTEND_HOOK" "default_build_mode")"
			[ -n "$_bmode" ] || _bmode="dev"
			_bcmd="$(toml_str "$FRONTEND_HOOK" "build.modes.$_bmode.command")"
			_bargs="$(gvt_arg_str "$FRONTEND_HOOK" "build.modes.$_bmode.args")"
			if [ -z "$_bcmd" ]; then
				_bcmd="$(toml_str "$FRONTEND_HOOK" "build.command")"
				[ -n "$_bcmd" ] || _bcmd="npx"
				_bargs="$(gvt_arg_str "$FRONTEND_HOOK" "build.args")"
			fi
			_benv="$(toml_str "$FRONTEND_HOOK" "build.modes.$_bmode.env.NODE_ENV")"
			[ -n "$_benv" ] && FE_CMDS="$FE_CMDS
export NODE_ENV=$_benv"
			FE_CMDS="$FE_CMDS
echo '---- build（mode=$_bmode）----'
$_bcmd $_bargs || { printf '[gvt-hook-fail] frontend.build\\n'; exit 1; }"
			FE_NAMES="$FE_NAMES frontend.build"
		else
			mark_skip "frontend.build(enabled=false)"
		fi

		if [ -z "$FE_CMDS" ]; then
			log "前端没有可执行的检查，跳过"
		else
			FE_SNIPPET="set -e
$apk_mirror_cmd
node --version$FE_CMDS"
			log "执行前端检查：$(printf '%s' "$FE_NAMES" | sed 's/^ *//')"
			_rc=0
			# 同后端：原样透传输出，并从 `[gvt-hook-fail] <项名>` 标记精确归属失败项
			_out="$(run_in_env "$NODE_IMAGE" "$FRONTEND_DIR" "$FE_SNIPPET" 2>&1)" || _rc=$?
			printf '%s\n' "$_out"
			if [ "$_rc" = "0" ]; then
				for _n in $FE_NAMES; do mark_ok "$_n"; done
			else
				printf '[gvt-hook] ❌ 前端检查失败（退出码 %s）\n' "$_rc" >&2
				_marked="$(printf '%s\n' "$_out" | sed -n 's/^\[gvt-hook-fail\] //p' | tr '\n' ' ')"
				if [ -n "$_marked" ]; then
					for _n in $FE_NAMES; do
						case " $_marked " in
						*" $_n "*) mark_fail "$_n" ;;
						*) mark_ok "$_n" ;;
						esac
					done
				else
					for _n in $FE_NAMES; do mark_fail "$_n"; done
				fi
			fi
		fi
	fi
fi

# ------------------------------------------------------------
# 5. 汇总
# ------------------------------------------------------------
printf '\n[gvt-hook] ================= 汇总 =================\n'
printf '[gvt-hook] 通过：%s\n' "${OK_ITEMS# }"
printf '[gvt-hook] 跳过：%s\n' "${SKIP_ITEMS# }"
if [ -n "$FAIL_ITEMS" ]; then
	printf '[gvt-hook] ❌ 未通过：%s\n' "${FAIL_ITEMS# }"
	printf '[gvt-hook] 本地复现：gvt hook -t（或在对应目录按 .gvt/hook/ 配置逐项执行）\n'
	exit 1
fi
printf '[gvt-hook] ✅ 规范检查全部通过（口径来自 .gvt/hook/）\n'
