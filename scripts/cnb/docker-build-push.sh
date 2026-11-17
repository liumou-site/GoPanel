#!/bin/sh
# docker-build-push.sh —— 在组织 arm64 构建机上直接 docker build + push 产品镜像。
#
# 用法：
#   docker-build-push.sh <panel|statistics> <镜像:tag> [镜像:tag ...]
#
#   push 线（master）：docker-build-push.sh panel      "$PANEL_IMAGE:dev"
#                     docker-build-push.sh statistics "$STATISTICS_IMAGE:${STATISTICS_TAG_PREFIX}dev"
#   tag 线           ：docker-build-push.sh panel      "$PANEL_IMAGE:latest" "$PANEL_IMAGE:$版本"
#                     docker-build-push.sh statistics "$STATISTICS_IMAGE:${STATISTICS_TAG_PREFIX}latest" "$STATISTICS_IMAGE:${STATISTICS_TAG_PREFIX}$版本"
#
# 口径（2026-11-17 用户拍板）：
#   · **只构建 linux/arm64**：构建机本身就是 arm64，直接 `docker build`；
#     不声明 --platform、不创建多平台 builder、不产出 manifest list；
#   · 一个目标一个镜像：panel → Dockerfile + GoPanel-linux-arm64；
#     statistics → Dockerfile.statistics + GoPanel-statistics-linux-arm64；
#   · 登录凭据隔离：DOCKER_CONFIG 指向一次性目录，登录态不落节点默认 ~/.docker；
#   · 构建后校验镜像 Architecture=arm64，避免在非 arm64 节点上产出错架构还推上去。
#
# 前置：dist/<对应裸二进制> 已就绪（build-binaries.sh 用 BINARY_PACK=0 产出），
#       CNB_TOKEN 在环境里（流水线自动注入），用于制品库 docker login。
set -eu

usage() {
	echo "用法: $0 <panel|statistics> <镜像:tag> [镜像:tag ...]" >&2
}

[ "$#" -ge 2 ] || { usage; exit 1; }
_target="$1"
shift

case "$_target" in
	panel)
		_dockerfile="Dockerfile"
		_binary="GoPanel-linux-arm64"
		_entry="/app/GoPanel"
		;;
	statistics)
		_dockerfile="Dockerfile.statistics"
		_binary="GoPanel-statistics-linux-arm64"
		_entry="/app/GoPanel-statistics"
		;;
	*)
		echo "未知构建目标: $_target（只支持 panel / statistics）" >&2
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

[ -f "dist/$_binary" ] || {
	echo "缺少 dist/$_binary —— 编译段需带 BINARY_TARGET=$_target BINARY_PACK=0" >&2
	exit 1
}
[ -f "$_dockerfile" ] || { echo "缺少 $_dockerfile" >&2; exit 1; }
command -v docker >/dev/null 2>&1 || { echo "节点没有 docker，无法构建镜像" >&2; exit 1; }
[ -n "${CNB_TOKEN:-}" ] || { echo "缺少 CNB_TOKEN（流水线自动注入；本地手动跑需自行提供制品库令牌）" >&2; exit 1; }

# ---- 构建上下文：只放本次要 COPY 的裸二进制（无需 .dockerignore） ----
_context="$(mktemp -d)"
_docker_config="$(mktemp -d)"
trap 'rm -rf "$_context" "$_docker_config"' EXIT
cp "dist/$_binary" "$_context"/
export DOCKER_CONFIG="$_docker_config"

# ---- 制品库登录（凭据隔离；用完即登出，临时配置目录随 trap 删除） ----
echo "$CNB_TOKEN" | docker login docker.cnb.cool -u cnb --password-stdin

# ---- 单架构 docker build（普通 builder，不创建多平台 builder） ----
_tag_args=""
for _tag in "$@"; do
	_tag_args="$_tag_args --tag $_tag"
done

echo "[docker-build-push] 目标=$_target 镜像=$* 架构=linux/arm64 入口=$_entry"
# shellcheck disable=SC2086
docker build \
	--build-arg BASE_IMAGE="${ALPINE_IMAGE:-alpine:3}" \
	--build-arg TARGETARCH=arm64 \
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
