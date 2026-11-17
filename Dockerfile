# ============================================================
#  GoPanel 面板镜像（仅 linux/arm64）
#
#  构建方式（2026-11-17 起）：
#    · 组织自托管 **arm64 构建机**上直接 `docker build`，**不再使用 buildx**，
#      也不做 amd64/arm64 manifest list —— 只承诺 arm64；
#    · 构建上下文只放裸二进制（由 scripts/cnb/docker-build-push.sh 装配），
#      COPY 的文件名与 build-binaries.sh 的产物一致：
#        GoPanel-linux-arm64
#    · 统计端是**独立镜像**（Dockerfile.statistics），不再塞进本镜像。
#
#  标签策略（scripts/cnb/docker-build-push.sh）：
#    push 线 → :dev（滚动覆盖）
#    tag 线  → :latest + :<版本号> 双标签
# ============================================================

ARG BASE_IMAGE=alpine:3
FROM ${BASE_IMAGE} AS certs
RUN apk add --no-cache ca-certificates tzdata

FROM ${BASE_IMAGE}
# 只构建 arm64；默认值让普通 `docker build`（未注入 TARGETARCH）也能找到文件。
ARG TARGETARCH=arm64
COPY GoPanel-linux-${TARGETARCH} /app/GoPanel
COPY --from=certs /etc/ssl/certs /etc/ssl/certs
COPY --from=certs /usr/share/zoneinfo /usr/share/zoneinfo

# 面板监听 12395
EXPOSE 12395

WORKDIR /app/data
ENTRYPOINT ["/app/GoPanel"]
