#!/bin/sh
# docker-build-push.sh —— 在组织 arm64 构建机上直接 docker build + push 产品镜像。
#
# 用法：
#   docker-build-push.sh <statistics> <镜像:tag> [镜像:tag ...]
#
#   push 线（master）：docker-build-push.sh statistics "$STATISTICS_IMAGE:${STATISTICS_TAG_PREFIX}dev"
#   tag 线           ：docker-build-push.sh statistics "$STATISTICS_IMAGE:${STATISTICS_TAG_PREFIX}latest" "$STATISTICS_IMAGE:${STATISTICS_TAG_PREFIX}$版本"
#
# 口径（2026-11-25 起：多阶段源码构建）：
#   · 客户端只发二进制，**不构建 Docker**；统计端是唯一容器制品；
#   · **只构建 linux/arm64**：构建机本身就是 arm64，直接 `docker build`，
#     不声明 --platform、不创建多平台 builder、不产出 manifest list；
#   · statistics → Dockerfile.statistics（前端 + Go 全在镜像内编译，
#     BuildKit 缓存挂载加速），不再要求宿主机预编译裸二进制；
#   · 登录凭据隔离：DOCKER_CONFIG 指向一次性目录，登录态不落节点默认 ~/.docker；
#   · 构建后校验镜像 Architecture=arm64，避免在非 arm64 节点上产出错架构还推上去。
#
# 前置：仓库源码（git 工作区）就绪，CNB_TOKEN 在环境里（流水线自动注入，
#       本地手动跑需自行提供制品库令牌）。
set -eu

usage() {
	echo "用法: $0 statistics <镜像:tag> [镜像:tag ...]" >&2
}

[ "$#" -ge 2 ] || { usage; exit 1; }
_target="$1"
shift

case "$_target" in
	statistics)
		_dockerfile="Dockerfile.statistics"
		_entry="/app/GoPanel-statistics"
		;;
	*)
		echo "未知构建目标: $_target（只支持 statistics；客户端不构建 Docker）" >&2
		usage
		exit 1
		;;
esac

for _tag in "$@"; do
	case "$_tag" in
		*:* ) ;;
		* ) echo "tag 必须带冒号（镜像:tag），收到: $_tag" >&2; exit 1 ;;
	esac
done

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO_ROOT"

# ---- 架构闸门：本脚本的承诺就是 arm64 单架构 ----
_arch="$(uname -m)"
case "$_arch" in
	arm64|aarch64) ;;
	*)
		echo "当前节点架构是 $_arch，本流水线只构建 linux/arm64，不使用多平台构建/QEMU。" >&2
		echo "请在组织 arm64 构建机上运行（runner.tags 含 arm64）。" >&2
		exit 1
		;;
esac

[ -f "$_dockerfile" ] || { echo "缺少 $_dockerfile" >&2; exit 1; }
command -v docker >/dev/null 2>&1 || { echo "节点没有 docker，无法构建镜像" >&2; exit 1; }
[ -n "${CNB_TOKEN:-}" ] || { echo "缺少 CNB_TOKEN（流水线自动注入；本地手动跑需自行提供制品库令牌）" >&2; exit 1; }

# ---- 注入二进制版本信息（与 build-binaries.sh 同口径）----
BUILD_VERSION="${BUILD_VERSION:-${CNB_BRANCH:-dev}}"
BUILD_CHANNEL="${BUILD_CHANNEL:-}"
if [ -z "$BUILD_CHANNEL" ]; then
	case "$BUILD_VERSION" in
		[0-9]*|v[0-9]*) BUILD_CHANNEL="stable" ;;
		*) BUILD_CHANNEL="dev" ;;
	esac
fi
GIT_COMMIT="${GIT_COMMIT:-${CNB_COMMIT:-unknown}}"
BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
NPM_REGISTRY="${NPM_REGISTRY:-${npm_config_registry:-https://registry.npmmirror.com}}"

# ---- 构建上下文：git 跟踪的源码（不含 node_modules / 旧 dist / .git）----
# Dockerfile 多阶段自己编前端和 Go，不再靠 .dockerignore（仓库明令禁止）。
_context="$(mktemp -d)"
_docker_config="$(mktemp -d)"
trap 'rm -rf "$_context" "$_docker_config"' EXIT
git ls-files -z | tar --null -T - -cf - | tar -xf - -C "$_context"
export DOCKER_CONFIG="$_docker_config"

# ---- 制品库登录（凭据隔离；用完即登出，临时配置目录随 trap 删除）----
echo "$CNB_TOKEN" | docker login docker.cnb.cool -u cnb --password-stdin

# ---- 单架构 docker build（普通 builder；BuildKit 只提供缓存挂载，不做多平台）----
_tag_args=""
for _tag in "$@"; do
	_tag_args="$_tag_args --tag $_tag"
done

echo "[docker-build-push] 目标=$_target 镜像=$* 架构=linux/arm64 入口=$_entry"
# shellcheck disable=SC2086
DOCKER_BUILDKIT=1 docker build \
	--build-arg BASE_IMAGE="${ALPINE_IMAGE:-docker.cnb.cool/liumou_site/docker/alpine:latest}" \
	--build-arg NODE_IMAGE="${NODE_IMAGE:-docker.cnb.cool/liumou_site/docker/node:latest}" \
	--build-arg GOLANG_IMAGE="${GOLANG_IMAGE:-docker.cnb.cool/liumou_site/gvt/check-go:latest}" \
	--build-arg TARGETARCH=arm64 \
	--build-arg BUILD_VERSION="$BUILD_VERSION" \
	--build-arg BUILD_CHANNEL="$BUILD_CHANNEL" \
	--build-arg BUILD_DATE="$BUILD_DATE" \
	--build-arg GIT_COMMIT="$GIT_COMMIT" \
	--build-arg NPM_REGISTRY="$NPM_REGISTRY" \
	$_tag_args \
	-f "$_dockerfile" "$_context"

# 明确校验产物架构，防止错架构镜像被推上去
_first_tag="$1"
_image_arch="$(docker image inspect --format '{{.Architecture}}' "$_first_tag")"
[ "$_image_arch" = "arm64" ] || {
	echo "镜像架构为 $_image_arch，期望 arm64 —— 拒绝推送" >&2
	exit 1
}

for _tag in "$@"; do
	docker push "$_tag"
done

docker logout docker.cnb.cool >/dev/null 2>&1 || true
echo "镜像已推送（arm64）：$*"
