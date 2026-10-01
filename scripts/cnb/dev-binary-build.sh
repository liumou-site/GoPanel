#!/usr/bin/env bash
# ============================================================
#  CNB dev（master push）二进制构建 —— 薄封装
#
#  自 2026-09-30（ISSUE #238）起，三架构二进制构建统一走**原生交叉编译**，
#  不再使用 buildx 多平台（也不需要 QEMU / docker-container builder）：
#  见 scripts/cnb/build-binaries.sh 头部说明（Go 的 GOOS/GOARCH 天生支持
#  任意架构，一条原生 arm64 构建机即可出全 amd64 / arm64 / arm/v7）。
#
#  本脚本只负责把 dev 线的口径钉死，然后转交公共脚本：
#    · 版本号固定 `dev`（与 Release `dev` 标签对应，运行期「检查更新」识别来源）；
#    · 产物目录 dist/（dev-binary-publish.sh 从这里上传）。
#
#  运行位置：根组织 ARM64 自托管构建节点（runner.namespace: group + tags），
#  job 不声明 services / docker.image（官方形态：脚本直跑宿主机），
#  故 docker 就是**节点自己的 docker**；节点上没必要装 go / node ——
#  build-binaries.sh 会用容器借工具链（容器跑本机架构，交叉编译由 go 完成）。
#
#  用法：
#    bash scripts/cnb/dev-binary-build.sh
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

# dev 版本号固定为 dev（与 Release 标签、内嵌版本号一致）
export BUILD_VERSION="dev"

bash scripts/cnb/build-binaries.sh
