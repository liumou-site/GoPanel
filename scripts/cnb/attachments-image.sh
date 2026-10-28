#!/usr/bin/env bash
# ============================================================
#  上传工具链镜像（ATTACHMENTS_IMAGE）的构建 + 自证 + 推送
#
#  ── 它解决什么（ISSUE #210）────────────────────────────────
#  dev 线（master push，自托管 ARM64 节点）宿主机没有 node / cnb，
#  上传 Release 附件只能借容器。此前借的是 CNB 官方「上传 Release 附件」
#  插件镜像的同步镜像，注释写着「node + cnb + curl 开箱可用」——实测：
#      ❌ 上传镜像缺少工具： cnb curl      （构建 cnb-tj5-1k604vev8-002）
#  二进制三架构全部构建成功，上传 100% 判红。
#
#  本次口径：兜底镜像**由本仓库自己建**（.cnb/tools/attachments-image/
#  Dockerfile：node 官方镜像 + curl + cnb CLI），本脚本负责
#  「构建 → 容器内自证三件工具都在 → 推制品库」。
#
#  ── 两种触发方式（共用本脚本，各自产出不同地址）─────────────
#    1. 自动（默认）：.cnb/dev.yml 的 attachments-image 并行流水线，
#       在 Dockerfile / 本脚本指纹变化或镜像不存在时构建，推
#       `.../attachments:<Dockerfile 指纹>`（不可变 tag，用完即稳定）。
#    2. 手动：.cnb/release-stages.yml 的 publish-attachments-image 片段
#       （tag 发布线可以手动带上它），推 `:latest` + 指纹 tag。
#
#  ── 为什么必须容器内自证 ────────────────────────────────────
#  「Dockerfile 里写了 npm i -g cnb-cli」≠「镜像里真的有 cnb」：基础镜像
#  NODE_IMAGE 是组织制品库的同步镜像，底座可能是 alpine 也可能是别的；
#  装错、装到别处、PATH 不含全局 bin 目录，构建会"成功"但运行期缺工具。
#  这里在同一面镜像里跑一遍 `command -v node cnb curl`，缺就判红 ——
#  与被上传脚本的自检同口径，谁也别骗谁。
#
#  可选环境变量：
#    ATTACHMENTS_IMAGE        目标镜像地址（默认 image-env.sh 的同名变量）
#    ATTACHMENTS_IMAGE_TAG    覆盖 tag（默认自动：流水线推 Dockerfile 指纹，
#                             手动发布推 latest）
#    ATTACHMENTS_PUSH=0       只构建 + 自证，不推送（本地排障用）
#    ATTACHMENTS_FORCE=1      跳过「远端已有该 tag」的短路判断，强制重建
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

. scripts/cnb/image-env.sh 2>/dev/null || true
. scripts/cnb/toolchain-image.sh

IMAGE_DIR=".cnb/tools/attachments-image"
DOCKERFILE="$IMAGE_DIR/Dockerfile"
TARGET_IMAGE="${ATTACHMENTS_IMAGE:-docker.cnb.cool/liumou_site/docker/attachments:latest}"

log() { printf '[attachments-image] %s\n' "$*"; }

if [ ! -f "$DOCKERFILE" ]; then
	log "❌ 找不到 $DOCKERFILE"
	exit 1
fi

# ------------------------------------------------------------
# 1. 引擎（与 release-upload-assets.sh 同口径：绝对路径优先 → PATH）
# ------------------------------------------------------------
ENGINE=""
for _c in "${GATE_ENGINE:-}" /usr/bin/docker /usr/local/bin/docker; do
	if [ -n "$_c" ] && [ -x "$_c" ]; then ENGINE="$_c"; break; fi
done
if [ -z "$ENGINE" ]; then
	ENGINE="$(command -v docker || command -v podman || true)"
fi
if [ -z "$ENGINE" ] || ! "$ENGINE" info >/dev/null 2>&1; then
	log "❌ 没有可用的容器引擎（$ENGINE），无法构建上传镜像"
	exit 1
fi

# ------------------------------------------------------------
# 2. 指纹：Dockerfile + 本脚本（自证逻辑变了也要重建）
#    用作**不可变 tag**：内容变则 tag 变，节点侧不用关心「latest 又是哪版」。
# ------------------------------------------------------------
FINGERPRINT="$(cat "$DOCKERFILE" scripts/cnb/attachments-image.sh | sha256sum | cut -c1-12)"
IMAGE_REF="${TARGET_IMAGE%:*}"
TAG="${ATTACHMENTS_IMAGE_TAG:-$FINGERPRINT}"
BUILD_TAG="$IMAGE_REF:$TAG"
log "目标镜像：$BUILD_TAG（指纹 $FINGERPRINT）"

# ------------------------------------------------------------
# 3. 短路：远端已有这个 tag 就不用重建（指纹 tag 的内容按定义不会变）
# ------------------------------------------------------------
if [ "${ATTACHMENTS_FORCE:-0}" != "1" ] && [ "${ATTACHMENTS_PUSH:-1}" = "1" ]; then
	if "$ENGINE" manifest inspect "$BUILD_TAG" >/dev/null 2>&1; then
		log "✓ 远端已有 $BUILD_TAG（内容由指纹决定，跳过构建）"
		exit 0
	fi
fi

# ------------------------------------------------------------
# 4. 构建
# ------------------------------------------------------------
log "构建中（基础镜像 $NODE_IMAGE）……"
# shellcheck disable=SC2086
"$ENGINE" build \
	--pull \
	--build-arg "NODE_IMAGE=$NODE_IMAGE" \
	-f "$DOCKERFILE" \
	-t "$BUILD_TAG" \
	"$IMAGE_DIR"

# ------------------------------------------------------------
# 5. 容器内自证：node / cnb / curl 一个都不能少
#    这是本次要修的**那个**失败点，所以判据就写在失败信息里。
# ------------------------------------------------------------
log "自证工具链：node / cnb / curl"
if ! "$ENGINE" run --rm --entrypoint sh "$BUILD_TAG" -c '
	set -eu
	_missing=""
	for _t in node cnb curl; do
		command -v "$_t" >/dev/null 2>&1 || _missing="$_missing $_t"
	done
	if [ -n "$_missing" ]; then
		echo "缺少工具：$_missing" >&2
		exit 1
	fi
	echo "node $(node -v) / cnb $(cnb --version 2>/dev/null | head -n 1) / $(curl --version | head -n 1)"
'; then
	log "❌ $BUILD_TAG 自证失败 —— 这面镜像不能当上传兜底（缺件原因见上）"
	exit 1
fi

# ------------------------------------------------------------
# 6. 推送
# ------------------------------------------------------------
if [ "${ATTACHMENTS_PUSH:-1}" != "1" ]; then
	log "ATTACHMENTS_PUSH=0 —— 只构建 + 自证，不推送（本地镜像：$BUILD_TAG）"
	exit 0
fi
log "推送 $BUILD_TAG"
"$ENGINE" push "$BUILD_TAG"
echo "$BUILD_TAG" > /tmp/gopanel-attachments-image-ref
log "✓ 上传镜像就绪：$BUILD_TAG"
