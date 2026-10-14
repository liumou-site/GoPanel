#!/usr/bin/env bash
# ============================================================
#  依赖缓存基础镜像（ISSUE #160）
#
#  ── 为什么需要（用户原话）────────────────────────────────────
#    「目前 PUSH 构建每次都全量下载依赖，可以增加一个基础镜像构建，
#      如果 go.mod 有变动则重新构建，构建任务需要等缓存镜像任务完成或
#      跳过才能开始」。
#
#  ── 它解决的是什么 ──────────────────────────────────────────
#  dev 二进制线每个 stage 都在**新工作区**里跑（路径带构建号），
#  模块缓存若放工作区内等于每次从零：
#    · `go mod download`（三目标平台）与 `npm ci` 每次全量走网络；
#    · 真正编进二进制的依赖集**由 go.mod / go.sum / package-lock.json 决定**，
#      源码变了依赖没变 —— 这部分重复下载是纯浪费。
#  本脚本把这份「依赖债」固化成一层镜像：
#    · **指纹 = sha256(go.mod + go.sum + frontend/management/package-lock.json)**；
#    · 指纹命中（制品库里已有该 tag 的镜像）→ **跳过构建**，直接复用；
#    · 指纹未命中 → 构建并推送，供后续构建（乃至其他节点）复用。
#  指纹只跟依赖清单走：改业务代码不会触发重建，改依赖才会。
#
#  ── 缓存放哪儿、谁用得上（2026-10-14，ISSUE #160 二轮）────────
#  同一份镜像里有三份「下过的东西」，消费方不同、挂载方式不同：
#    <GO_CACHE_ROOT>/paths/pkg/mod   Go 模块缓存（GOMODCACHE），二进制线与检查线共用；
#    <GO_CACHE_ROOT>/npm-cache        npm 全局下载缓存（_cacache），检查线挂进镜像；
#    <FRONTEND_DIR>/node_modules      装好的前端依赖，二进制线自己用（不进检查镜像，
#                                     镜像里那条链由 gvt 按 packageManager 决定）。
#  ⚠️ 三处都必须落在**工作区之外**：gvt 的后端模块 dir="."，会走遍全仓；
#     仓库内多出几百兆 node_modules / 模块缓存会被当成源码扫描（gofmt / 行数 /
#     TODO 必红），且它不读 .gitignore。
#
#  ── 三种模式 ────────────────────────────────────────────────
#    prepare   判定指纹命中/未命中，写 `<工作区>/.build-cache/base-image.state`
#              （导出 BASE_IMAGE_REF / BASE_IMAGE_HIT），**永不失败**：
#              拿不到引擎/镜像仓库时按「未命中」处理，由 build 模式决定成败。
#    build     指纹未命中才真正构建 + 推送；已命中直接返回（=「跳过」）。
#    use       把镜像里的 GOMODCACHE / node_modules 取到工作区缓存目录，
#              供后续 stage 直接复用（不取 = 白构建）。
#
#  ── 缓存镜像地址 ────────────────────────────────────────────
#  默认推到 CNB 制品库（跨节点可复用）：
#    $CNB_DOCKER_REGISTRY/$CNB_REPO_SLUG_LOWERCASE/gopanel-build-cache:<指纹>
#  凭据：流水线内自带 CNB_TOKEN（制品库读写权限），脚本内 `docker login` 使用。
#  可用 BASE_IMAGE_REF 覆盖（排障 / 换仓库时用）。
#
#  ── 可用环境变量 ────────────────────────────────────────────
#    BASE_IMAGE_REF        覆盖镜像地址（默认由上述规则推导）
#    DEPS_FINGERPRINT      覆盖指纹（默认按上面三个文件算）
#    BASE_IMAGE_STATE_FILE 状态文件路径（默认 <工作区>/.build-cache/base-image.state）
#    GOLANG_IMAGE          builder 基础镜像（默认见 image-env.sh）
#    BASE_IMAGE_USE_FALLBACK_OK
#                          取缓存失败时是否允许降级（默认 1 = 允许，记日志后继续）
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

# 国内镜像加速 + 基础镜像地址（与其余 CI 脚本同源）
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

log() { printf '\033[32m[cnb-base-image]\033[0m %s\n' "$*"; }
warn() { printf '\033[33m[cnb-base-image]\033[0m %s\n' "$*" >&2; }
die() {
	printf '\033[31m[cnb-base-image]\033[0m %s\n' "$*" >&2
	exit 1
}

MODE="${1:-}"
case "$MODE" in
prepare | build | use) ;;
*) die "用法: bash scripts/cnb/base-image.sh <prepare|build|use>" ;;
esac

DOCKERFILE="docker/base/Dockerfile.deps"
[ -f "$DOCKERFILE" ] || die "缺少 $DOCKERFILE（缓存镜像的构建定义）"

STATE_DIR="${BASE_IMAGE_CACHE_DIR:-$ROOT_DIR/.build-cache}"
STATE_FILE="${BASE_IMAGE_STATE_FILE:-$STATE_DIR/base-image.state}"

# ------------------------------------------------------------
# 缓存根目录（唯一计算处：use / 消费方必须同源）
#
#  ⚠️ 工作区路径带构建号（/data/orange-ci/runner/<id>/<SN>-001/workspace），
#     **每次构建都是新目录** ⇒ 落在工作区里的缓存下次构建不存在。
#     故优先用节点上的共享目录，取不到才退回工作区（行为与旧版一致，不会更差）。
#  口径与 scripts/cnb/build-binaries.sh 逐字同源（门禁断言两处一致）：
#    构件落点 = <缓存根>/paths/pkg/mod（= GOPATH/pkg/mod）与 <缓存根>/npm-cache
# ------------------------------------------------------------
cache_root_dir() {
	if [ -n "${GO_CACHE_ROOT:-}" ]; then
		printf '%s\n' "$GO_CACHE_ROOT"
		return 0
	fi
	if [ -n "${CNB_RUNNER_SHARED:-}" ] && [ -d "$CNB_RUNNER_SHARED" ] && [ -w "$CNB_RUNNER_SHARED" ]; then
		printf '%s\n' "$CNB_RUNNER_SHARED/gopanel-build-cache"
	elif [ -d /data/orange-ci/cache ] && [ -w /data/orange-ci/cache ]; then
		printf '%s\n' "/data/orange-ci/cache/gopanel-build-cache"
	else
		printf '%s\n' "$ROOT_DIR/.build-cache"
	fi
}

# ------------------------------------------------------------
# 1. 引擎（节点自带的 docker；缺引擎时按模式决定「明确报错」还是「降级」）
# ------------------------------------------------------------
ENGINE=""
if [ -x /usr/bin/docker ]; then
	ENGINE=/usr/bin/docker
elif command -v docker >/dev/null 2>&1; then
	ENGINE="$(command -v docker)"
fi
ENGINE_OK=0
if [ -n "$ENGINE" ] && "$ENGINE" info >/dev/null 2>&1; then ENGINE_OK=1; fi

# ------------------------------------------------------------
# 2. 依赖指纹（改依赖才重建）
# ------------------------------------------------------------
fingerprint() {
	# 三个文件共同决定「编进二进制的依赖集」：
	#   go.mod / go.sum           → Go 模块
	#   package-lock.json         → 管理端前端依赖（go:embed 的输入）
	# 缺失的文件用固定占位，保证指纹总是可算（缺文件本身会被别的门禁拦住）。
	_fp_files="go.mod go.sum frontend/management/package-lock.json"
	_fp_in=""
	for _f in $_fp_files; do
		if [ -f "$_f" ]; then
			_fp_in="$_fp_in$(sha256sum "$_f" | cut -d' ' -f1)"
		else
			_fp_in="${_fp_in}<missing:$_f>"
		fi
	done
	# 构建定义本身也要进指纹：Dockerfile 变了（预取口径变了）就该重建
	if [ -f "$DOCKERFILE" ]; then
		_fp_in="$_fp_in$(sha256sum "$DOCKERFILE" | cut -d' ' -f1)"
	fi
	printf '%s' "$_fp_in" | sha256sum | cut -c1-16
}

DEPS_FP="${DEPS_FINGERPRINT:-$(fingerprint)}"

# ------------------------------------------------------------
# 3. 镜像地址（默认推 CNB 制品库，跨节点复用）
# ------------------------------------------------------------
default_image_ref() {
	_registry="${CNB_DOCKER_REGISTRY:-docker.cnb.cool}"
	_slug="${CNB_REPO_SLUG_LOWERCASE:-${CNB_REPO_SLUG:-liumou_site/panel/gopanel}}"
	# 制品库路径一律小写（大写仓名会被 registry 拒绝）
	_slug="$(printf '%s' "$_slug" | tr '[:upper:]' '[:lower:]')"
	printf '%s/%s/gopanel-build-cache:%s' "$_registry" "$_slug" "$DEPS_FP"
}

IMAGE_REF="${BASE_IMAGE_REF:-$(default_image_ref)}"

log "模式=$MODE 指纹=$DEPS_FP"
log "缓存镜像=$IMAGE_REF"
log "引擎=${ENGINE:-<未找到>}（info 探活=$([ "$ENGINE_OK" = 1 ] && echo 通过 || echo 失败)）"

write_state() { # write_state <hit 0|1> <note>
	mkdir -p "$STATE_DIR" 2>/dev/null || true
	{
		printf 'BASE_IMAGE_REF=%s\n' "$IMAGE_REF"
		printf 'DEPS_FINGERPRINT=%s\n' "$DEPS_FP"
		printf 'BASE_IMAGE_HIT=%s\n' "$1"
		printf 'BASE_IMAGE_NOTE=%s\n' "$2"
	} >"$STATE_FILE" 2>/dev/null || true
}

# 制品库登录（仅当镜像地址是 CNB 制品库且拿得到 CNB_TOKEN 时）
registry_login() {
	case "$IMAGE_REF" in
	docker.cnb.cool/* | *.cnb.cool/*) ;;
	*) return 0 ;;
	esac
	[ -n "${CNB_TOKEN:-}" ] || {
		warn "无 CNB_TOKEN，跳过制品库登录（只可能命中节点本地已有镜像）"
		return 1
	}
	_reg_host="${IMAGE_REF%%/*}"
	_user="${CNB_DOCKER_REGISTRY_USER:-cnb}"
	printf '%s' "$CNB_TOKEN" | "$ENGINE" login "$_reg_host" -u "$_user" --password-stdin >/dev/null 2>&1 || {
		warn "docker login $reg_host 失败（凭据不可用 / 网络不通）"
		return 1
	}
	return 0
}

# 镜像是否已存在（本地优先，再问远端 manifest）
image_exists() {
	if "$ENGINE" image inspect "$IMAGE_REF" >/dev/null 2>&1; then return 0; fi
	if "$ENGINE" manifest inspect "$IMAGE_REF" >/dev/null 2>&1; then return 0; fi
	return 1
}

# ------------------------------------------------------------
# prepare：只判定，不构建（供流水线决定 build 步是否跳过）
# ------------------------------------------------------------
do_prepare() {
	_hit=0
	_note=""
	if [ "$ENGINE_OK" != "1" ]; then
		_note="无可用 docker 引擎，按未命中处理"
	elif ! registry_login; then
		_hit=0
		_note="制品库不可用，按未命中处理"
	elif image_exists; then
		_hit=1
		_note="指纹命中，跳过构建"
	else
		_hit=0
		_note="指纹未命中，需要重建"
	fi
	write_state "$_hit" "$_note"
	log "prepare：命中=$_hit（$_note）"
	# 暴露给流水线（CNB 的 result 通道）：后续 stage 用 `if: [ "$BASE_IMAGE_HIT" != "1" ]`
	# 决定是否真的重建，以及用 BASE_IMAGE_REF 复用同一镜像地址。
	printf '##[set-output BASE_IMAGE_HIT=%s]\n' "$_hit"
	printf '##[set-output BASE_IMAGE_REF=%s]\n' "$IMAGE_REF"
	printf '##[set-output DEPS_FINGERPRINT=%s]\n' "$DEPS_FP"
	# prepare 恒不失败：是否重建由 build 步负责
	return 0
}

# ------------------------------------------------------------
# build：未命中才构建 + 推送（命中即「跳过」）
# ------------------------------------------------------------
do_build() {
	[ "$ENGINE_OK" = "1" ] || die "无可用 docker 引擎（${ENGINE:-未找到}）—— 无法构建/复用缓存镜像。
      自托管节点：确认 dockerd 在跑、/var/run/docker.sock 可写（见 prepare-diag 输出）。"

	registry_login || true
	if image_exists; then
		log "指纹命中（$IMAGE_REF 已存在）→ 跳过缓存镜像构建"
		write_state 1 "已存在，跳过构建"
		return 0
	fi

	log "指纹未命中 → 构建缓存镜像（go mod download + npm ci）"
	# 与 build-binaries.sh 同口径的构建参数（模块图必须一致）
	"$ENGINE" build \
		-f "$DOCKERFILE" \
		--build-arg "DEPS_FINGERPRINT=$DEPS_FP" \
		--build-arg "TARGET_PLATFORMS=${TARGET_PLATFORMS:-amd64 arm64 arm:7}" \
		--build-arg "GO_BUILD_TAGS=${GO_BUILD_TAGS:-}" \
		--build-arg "GOPROXY=${GOPROXY:-${GOPROXY_MIRROR:-https://goproxy.cn,direct}}" \
		--build-arg "GOSUMDB=${GOSUMDB:-${GOSUMDB_MIRROR:-sum.golang.org https://goproxy.cn/sumdb/sum.golang.org}}" \
		--build-arg "NPM_REGISTRY=${NPM_REGISTRY:-https://registry.npmmirror.com}" \
		--build-arg "ALPINE_MIRROR=${ALPINE_MIRROR:-mirrors.tuna.tsinghua.edu.cn}" \
		-t "$IMAGE_REF" . || die "缓存镜像构建失败（$IMAGE_REF）"

	# 推送：失败不判红 —— 本地镜像已可被同一节点复用，
	# 推不上去只损失「跨节点复用」，不该拦住整条构建。
	if registry_login && "$ENGINE" push "$IMAGE_REF"; then
		log "缓存镜像已推送：$IMAGE_REF"
	else
		warn "缓存镜像推送失败（本地仍可用）：$IMAGE_REF"
	fi
	write_state 1 "本次构建完成"
	log "缓存镜像构建完成：$IMAGE_REF"
}

# ------------------------------------------------------------
# use：把镜像里的缓存取到工作区（后续 stage 直接复用，不走网络）
# ------------------------------------------------------------
do_use() {
	[ "$ENGINE_OK" = "1" ] || {
		if [ "${BASE_IMAGE_USE_FALLBACK_OK:-1}" = "1" ]; then
			warn "无可用 docker 引擎，跳过缓存复用（后续步骤仍会自行下载依赖）"
			return 0
		fi
		die "无可用 docker 引擎，无法复用缓存镜像"
	}
	registry_login || true
	if ! image_exists; then
		if [ "${BASE_IMAGE_USE_FALLBACK_OK:-1}" = "1" ]; then
			warn "缓存镜像不可用（$IMAGE_REF），跳过复用（后续步骤会自行下载依赖）"
			return 0
		fi
		die "缓存镜像不可用：$IMAGE_REF"
	fi

	# 先确保镜像在本地（命中远端时拉下来）
	"$ENGINE" image inspect "$IMAGE_REF" >/dev/null 2>&1 || {
		log "拉取缓存镜像：$IMAGE_REF"
		"$ENGINE" pull "$IMAGE_REF" || die "拉取缓存镜像失败：$IMAGE_REF"
	}

	# 缓存落点：与 build-binaries.sh 逐字同源
	# （默认 <GO_CACHE_ROOT>/paths/pkg/mod，GO_CACHE_ROOT 优先节点共享目录、
	#   退回工作区 .build-cache —— 这里必须算出同一个路径，否则「取出缓存」与
	#   「编译读缓存」是两处，等于白取；两处同源由门禁 check-dev-multistage 断言）
	_cache_root="$(cache_root_dir)"
	GO_CACHE_ROOT="$_cache_root"
	GO_PATH_DIR="${GO_PATH_DIR:-$GO_CACHE_ROOT/paths}"
	# GOMODCACHE 与 build-binaries.sh 逐字同源：<GO_CACHE_ROOT>/paths/pkg/mod
	_modcache_dir="${GOMODCACHE_DIR:-$GO_PATH_DIR/pkg/mod}"
	GOMODCACHE="$_modcache_dir"
	export GOMODCACHE
	_npm_cache_dir="${NPM_CACHE_DIR:-$GO_CACHE_ROOT/npm-cache}"
	_frontend_dir="${FRONTEND_DIR:-frontend/management}"
	mkdir -p "$_modcache_dir" "$_npm_cache_dir" "$_frontend_dir" 2>/dev/null || true

	# 用 docker create + docker cp 取出缓存（不启动容器，零运行期行为）
	_cid="$("$ENGINE" create "$IMAGE_REF" /bin/true)" || die "创建临时容器失败：$IMAGE_REF"
	# shellcheck disable=SC2064
	trap "'$ENGINE' rm -f '$_cid' >/dev/null 2>&1 || true" EXIT

	# 先比对内容哈希再决定要不要拷：
	#   · 目标目录正是「上一次从镜像里取出来的那份缓存」，而且引擎把它当成
	#     构建上下文挂进了容器（.build-cache 在工作区内）—— 无论目标多旧，
	#     覆盖它都是无害的：就是「整体替换成镜像里那份」；
	#   · 已存在**同名内容**时跳过，省掉一次几百兆的复制（日常 push 的常见路径）。
	#  ⚠️ 只要目录存在就跳过是错的：那会把上一次的旧缓存当成命中，
	#     而镜像里明明是新的（依赖变过）—— go 于是老老实实重新下载。
	_img_hash="$("$ENGINE" run --rm --entrypoint cat "$IMAGE_REF" /cache/hash 2>/dev/null | tr -d '[:space:]' || true)"
	_have_hash=""
	[ -s "$_modcache_dir/.cache-hash" ] && _have_hash="$(tr -d '[:space:]' <"$_modcache_dir/.cache-hash")"
	if [ -n "$_img_hash" ] && [ "$_img_hash" = "$_have_hash" ]; then
		log "Go 模块缓存已是镜像里那份（内容哈希一致），跳过拷贝"
	else
		log "取出 Go 模块缓存 → $_modcache_dir（整体替换为镜像里那份）"
		rm -rf "$_modcache_dir"
		mkdir -p "$_modcache_dir"
		if "$ENGINE" cp "$_cid:/cache/gomodcache/." "$_modcache_dir/" >/dev/null 2>&1; then
			chmod -R u+w "$_modcache_dir" 2>/dev/null || true
			[ -n "$_img_hash" ] && printf '%s' "$_img_hash" >"$_modcache_dir/.cache-hash" 2>/dev/null || true
		else
			warn "Go 模块缓存取出失败（后续会自行下载）"
		fi
	fi

	# npm 全局下载缓存（_cacache）：只给检查镜像用（二进制线的 node_modules 自己拎）
	# 同样先比哈希 —— 它比模块缓存小得多，但仍不值得每次白拷。
	_npm_hash="$("$ENGINE" run --rm --entrypoint cat "$IMAGE_REF" /cache/npmcache-hash 2>/dev/null | tr -d '[:space:]' || true)"
	_have_npm_hash=""
	[ -s "$_npm_cache_dir/.cache-hash" ] && _have_npm_hash="$(tr -d '[:space:]' <"$_npm_cache_dir/.cache-hash")"
	if [ -n "$_npm_hash" ] && [ "$_npm_hash" = "$_have_npm_hash" ]; then
		log "npm 下载缓存已是最新，跳过拷贝"
	else
		log "取出 npm 下载缓存 → $_npm_cache_dir"
		if "$ENGINE" cp "$_cid:/cache/npmcache/." "$_npm_cache_dir/" >/dev/null 2>&1; then
			chmod -R u+w "$_npm_cache_dir" 2>/dev/null || true
			[ -n "$_npm_hash" ] && printf '%s' "$_npm_hash" >"$_npm_cache_dir/.cache-hash" 2>/dev/null || true
		else
			warn "npm 下载缓存取出失败（检查镜像会自行联网安装）"
		fi
	fi

	log "取出前端依赖 → $_frontend_dir/node_modules"
	if [ -d "$_frontend_dir/node_modules" ]; then
		log "node_modules 已存在，跳过覆盖"
	else
		"$ENGINE" cp "$_cid:/cache/node_modules/." "$_frontend_dir/node_modules/" >/dev/null 2>&1 || \
			warn "前端依赖取出失败（后续会自行 npm ci）"
		# 写 lock-hash 标记：frontend-install.sh 据此跳过 npm ci
		if [ -f "$_frontend_dir/package-lock.json" ] && [ -d "$_frontend_dir/node_modules" ]; then
			sha256sum "$_frontend_dir/package-lock.json" | cut -d' ' -f1 \
				> "$_frontend_dir/node_modules/.lock-hash" 2>/dev/null || true
		fi
	fi
	log "缓存复用完成（Go 模块 + 前端依赖），后续步骤不再全量下载"
}

case "$MODE" in
prepare) do_prepare ;;
build) do_build ;;
use) do_use ;;
esac
