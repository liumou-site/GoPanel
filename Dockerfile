# ============================================================
#  GoPanel 面板镜像（多架构：linux/amd64 + linux/arm64）
#
#  设计约束：**目标架构零 RUN** —— RUN 只出现在 BUILDPLATFORM（构建机原生
#  架构）的准备阶段，目标架构段只有 FROM + COPY。这样 buildx 在 arm64 构建
#  机上出 amd64 镜像不需要 QEMU / binfmt（ISSUE #238 口径的镜像版延伸：
#  能原生交叉的绝不做架构模拟）。
#
#  构建上下文：只放裸二进制的临时目录（由 scripts/cnb/docker-build-push.sh
#  装配），COPY 的文件名与 build-binaries.sh 产物一致：
#    GoPanel-linux-amd64 / GoPanel-linux-arm64
#  因此不需要 .dockerignore（上下文里本来就没有别的东西）。
#
#  基础镜像：默认 alpine:3；流水线经 --build-arg BASE_IMAGE 注入制品库同步
#  镜像（.cnb/env.yml 的 ALPINE_IMAGE，与 image-env.sh 同源）。
#  标签策略（scripts/cnb/docker-build-push.sh）：
#    push 线 → :dev（滚动覆盖）
#    tag 线  → :latest + :<版本号> 双标签
# ============================================================

# 证书 / 时区在构建机原生架构准备（BUILDPLATFORM = 执行 buildx 的那台机），
# 免去目标架构上的 apk 联网安装
ARG BASE_IMAGE=alpine:3
FROM --platform=$BUILDPLATFORM ${BASE_IMAGE} AS certs
RUN apk add --no-cache ca-certificates tzdata

# 目标架构运行层：只做 FROM + COPY（零执行，无需任何目标架构模拟）
FROM ${BASE_IMAGE}
ARG TARGETARCH
COPY GoPanel-linux-${TARGETARCH} /app/GoPanel
COPY --from=certs /etc/ssl/certs /etc/ssl/certs
COPY --from=certs /usr/share/zoneinfo /usr/share/zoneinfo

# 面板默认监听 12395（管理端）；统计端形态监听 12396（[statistics] enabled 时）
EXPOSE 12395 12396

WORKDIR /app/data
ENTRYPOINT ["/app/GoPanel"]
