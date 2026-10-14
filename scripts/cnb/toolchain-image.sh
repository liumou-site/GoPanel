#!/usr/bin/env bash
# ============================================================
#  工具链镜像的「强制拉取 + 有限重试」（CNB 流水线共用）
#
#  ── 为什么要有这个文件（ISSUE #174 现场）────────────────────
#  构建 cnb-b9j-1k4t2s2g6 有两条流水线判红，两条都不是代码问题：
#    · 前端编译（-002）193ms：
#        Finished, code: ERR_BAD_RESPONSE, duration: 0.1s
#      上一步「前端依赖安装」刚用 node:22-alpine 装完依赖（53.8s，成功），
#      紧接着这一步在**进入 npm run build 之前**就死了 —— docker 拉镜像 /
#      创建容器失败（`ERR_BAD_RESPONSE` 即 registry 侧 502/503 那类错误）。
#    · 后端规范检查（-004）42.8s：`socket hang up`（ECONNRESET），
#      日志停在拉取 gvt 检查镜像那一步。
#  共同点：**都在拉镜像这一步失败，且都没有重试**。
#  `docker run` 不带 `--pull` 时对「本地没有该镜像」是**隐式拉取**：
#  失败直接以引擎错误退出，调用方只看到一个平台侧的 `ERR_BAD_RESPONSE`，
#  连「哪面镜像、拉取失败在第几层」都没有 —— 这正是本轮最难定位的地方。
#
#  ── 做法 ────────────────────────────────────────────────────
#  凡是要借**远端工具链镜像**的调用点，进容器之前先显式 `pull` 一次：
#    · 拉取失败**重试**（默认 3 次，退避 2s/4s/8s）——来源是 registry 的
#      瞬时故障，重试是唯一不牺牲正确性的处置；
#    · 重试仍失败才报错，且把**镜像名 + 引擎 + 尝试次数**一起说出来；
#    · 显式 pull 让拉取过程有独立输出与退出码，排障时一眼可见。
#
#  ── 各调用点原先差在哪 ──────────────────────────────────────
#  scripts/cnb/gvt-hook-check.sh 自 2026-10-06（ISSUE #51）起就是
#  「每次都强制拉取」，但**没有重试**（`gvt_with_timeout ... pull` 一次定生死）；
#  二进制线（build-binaries.sh 的 docker_env）与官网线（site-build / site-deploy）
#  则**完全依赖 docker run 的隐式拉取** —— 这两处连「拉的是哪面镜像」都没写进日志。
#  本文件一次补齐：统一「显式拉取 + 上界 + 有限重试 + 失败即明确报错」。
#
#  ⚠️ 不降级用本地旧层：镜像更新后本地旧层会让构建/检查结论与当前版本脱节。
#     拉取失败宁可判红（重试后再失败），也不拿旧镜像给一个假绿。
#
#  用法：
#    . scripts/cnb/toolchain-image.sh
#    cnb_pull_image "$DOCKER_BIN" "$NODE_IMAGE" 3
#
#  环境变量：
#    CNB_IMAGE_PULL_RETRY    拉取重试次数（默认 3；=1 表示只拉一次，不重试）
#    CNB_IMAGE_PULL_TIMEOUT  单次拉取上界秒数（默认 600；无 timeout 命令则不设上界）
# ============================================================

# 需 source 才有效（「是否被 source」的判定走共享工具，POSIX sh 兼容）
_cnb_ti_self="${BASH_SOURCE:-$0}"
_cnb_ti_guard="$(dirname "$_cnb_ti_self")/sourced-guard.sh"
if [ ! -f "$_cnb_ti_guard" ] && [ -f "scripts/cnb/sourced-guard.sh" ]; then
  _cnb_ti_guard="scripts/cnb/sourced-guard.sh"
fi
# 直接执行时**不报错**（与 mirror-env.sh / image-env.sh 同款姿势）：
# 只给一句提示就退出 0 —— 它是个纯函数库，被直接跑一次没有任何语义，
# 但「被误当成脚本跑」不该让调用方看到一次失败。
_CNB_TI_SOURCED=0
if [ -f "$_cnb_ti_guard" ]; then
  # shellcheck source=scripts/cnb/sourced-guard.sh
  . "$_cnb_ti_guard"
  if cnb_sourced "scripts/cnb/toolchain-image.sh" "${0:-}"; then
    _CNB_TI_SOURCED=1
  fi
else
  echo "[toolchain-image] 找不到 sourced-guard.sh（预期与 %s 同目录，或从仓库根目录 source）" "$_cnb_ti_self" >&2
fi

if [ "$_CNB_TI_SOURCED" != "1" ]; then
  echo "[toolchain-image] 提示：请用 source 方式加载才能生效：. scripts/cnb/toolchain-image.sh" >&2
  exit 0
fi

# cnb_pull_timeout_bin：找一个可用的 timeout；找不到就返回空串（退化为直接跑）
#  ⚠️ 自托管节点不保证有 GNU coreutils，故不做「必须有 timeout」的假设。
cnb_pull_timeout_bin() {
  for _t in /usr/bin/timeout /bin/timeout; do
    [ -x "$_t" ] && printf '%s\n' "$_t" && return 0
  done
  command -v timeout 2>/dev/null || true
}

# cnb_pull_image <引擎可执行文件> <镜像> [重试次数]
#   返回 0 = 镜像已在本地（拉取成功）；非 0 = 重试后仍失败。
cnb_pull_image() {
  _ti_engine="$1"
  _ti_image="$2"
  _ti_retry="${3:-${CNB_IMAGE_PULL_RETRY:-3}}"
  case "$_ti_retry" in
  '' | *[!0-9]*) _ti_retry=3 ;;
  esac
  [ "$_ti_retry" -ge 1 ] || _ti_retry=1
  _ti_timeout_sec="${CNB_IMAGE_PULL_TIMEOUT:-600}"
  _ti_timeout_bin="$(cnb_pull_timeout_bin)"

  printf '[toolchain-image] 拉取镜像（上界 %ss，最多 %s 次）：%s\n' \
    "$_ti_timeout_sec" "$_ti_retry" "$_ti_image"
  _ti_n=1
  while :; do
    _ti_rc=0
    if [ -n "$_ti_timeout_bin" ]; then
      "$_ti_timeout_bin" -k 10 "$_ti_timeout_sec" "$_ti_engine" pull "$_ti_image" || _ti_rc=$?
    else
      printf '[toolchain-image] ⚠️  未找到 timeout，本次拉取没有等待上界\n'
      "$_ti_engine" pull "$_ti_image" || _ti_rc=$?
    fi
    [ "$_ti_rc" = "0" ] && return 0

    printf '[toolchain-image] ⚠️  拉取失败（第 %s/%s 次，退出码 %s）：%s\n' \
      "$_ti_n" "$_ti_retry" "$_ti_rc" "$_ti_image" >&2
    [ "$_ti_n" -ge "$_ti_retry" ] && return "$_ti_rc"

    # 退避 2s / 4s / 8s…：registry 的 502 / 连接重置多为瞬时故障，
    # 退避一轮再试即可恢复；不做无限重试（那会把真实故障拖到平台超时）。
    _ti_backoff=$((1 << _ti_n))
    printf '[toolchain-image] %ss 后重试…\n' "$_ti_backoff"
    sleep "$_ti_backoff"
    _ti_n=$((_ti_n + 1))
  done
}

return 0
