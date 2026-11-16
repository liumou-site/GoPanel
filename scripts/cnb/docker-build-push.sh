#!/bin/sh
# docker-build-push.sh 构建并推送面板多架构镜像（amd64 + arm64 → manifest list）。
#
# 用法：docker-build-push.sh <镜像:tag> [镜像:tag ...]
#   dev 线（push）：docker-build-push.sh "$PANEL_IMAGE:dev"          —— 滚动覆盖
#   tag 线        ：docker-build-push.sh "$PANEL_IMAGE:latest" "$PANEL_IMAGE:$版本"
#
# 前置条件：
#   dist/GoPanel-linux-amd64 与 dist/GoPanel-linux-arm64 裸二进制已就绪
#   （build-binaries.sh 需带 BINARY_PACK=0 或 BINARY_KEEP_RAW=1）；
#   CNB_TOKEN 在环境里（流水线自动注入），用于制品库 docker login。
#
# 口径（与仓库既有红线一致）：
#   · 登录凭据隔离：DOCKER_CONFIG 指向一次性目录，登录态不落节点默认 ~/.docker
#     （check-dev-multistage 的「裸 docker login」门禁要求，2026-11-12 起）；
#   · 目标架构零 RUN：Dockerfile 的 RUN 只在 BUILDPLATFORM（证书准备），
#     多平台构建不需要 QEMU / binfmt；
#   · buildx 不可用**明确报错**，不静默降级成单架构（多架构 manifest 是承诺）。
set -eu

[ "$#" -ge 1 ] || { echo "用法: $0 <镜像:tag> [镜像:tag ...]" >&2; exit 1; }
for _tag in "$@"; do
	case "$_tag" in
		*:* ) ;;
		* ) echo "tag 必须带冒号（镜像:tag），收到: $_tag" >&2; exit 1 ;;
	esac
done

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO_ROOT"

# ---- 前置检查：产物与 buildx（缺了明确报错，不降级） ----
for _arch in amd64 arm64; do
	[ -f "dist/GoPanel-linux-$_arch" ] || {
		echo "缺少 dist/GoPanel-linux-$_arch —— 构建段需带 BINARY_PACK=0（dev 线）或 BINARY_KEEP_RAW=1（tag 线）" >&2
		exit 1
	}
done
command -v docker >/dev/null 2>&1 || { echo "节点没有 docker，无法构建镜像" >&2; exit 1; }
docker buildx version >/dev/null 2>&1 || {
	echo "节点缺少 docker buildx 插件 —— 多架构镜像构建需要它（安装：发行版包 docker-buildx 或" >&2
	echo "  https://docs.docker.com/build/install-buildx/）" >&2
	exit 1
}
[ -n "${CNB_TOKEN:-}" ] || { echo "缺少 CNB_TOKEN（流水线自动注入；本地手动跑需自行提供制品库令牌）" >&2; exit 1; }

# ---- 构建上下文：裸二进制的最小临时目录（无需 .dockerignore） ----
_context="$(mktemp -d)"
_docker_config="$(mktemp -d)"
trap 'rm -rf "$_context" "$_docker_config"' EXIT
cp dist/GoPanel-linux-amd64 dist/GoPanel-linux-arm64 "$_context"/
export DOCKER_CONFIG="$_docker_config"

# ---- 制品库登录（凭据隔离；用完即登出，临时配置目录随 trap 删除） ----
echo "$CNB_TOKEN" | docker login docker.cnb.cool -u cnb --password-stdin

# ---- builder：多平台需要 docker-container driver；名字固定、幂等创建 ----
_builder=gopanel-multiarch
if ! docker buildx inspect "$_builder" >/dev/null 2>&1; then
	docker buildx create --name "$_builder" --driver docker-container --use >/dev/null
fi
docker buildx use "$_builder"

# ---- 构建并推送（--push 直接推 manifest list） ----
_tag_args=""
for _tag in "$@"; do
	_tag_args="$_tag_args --tag $_tag"
done
# shellcheck disable=SC2086
docker buildx build \
	--platform linux/amd64,linux/arm64 \
	--build-arg BASE_IMAGE="${ALPINE_IMAGE:-alpine:3}" \
	$_tag_args \
	--push \
	-f Dockerfile "$_context"

docker logout docker.cnb.cool >/dev/null 2>&1 || true
echo "镜像已推送：$*"
