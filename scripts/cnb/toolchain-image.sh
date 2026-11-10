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
#  ── 鉴权：每次都用 CNB_TOKEN 现登，且**只登在隔离目录**（2026-11-10）──
#  现场（构建 cnb-qo5-1k72e3sb1-001「前端依赖安装」，9s 判红）：
#      docker pull docker.cnb.cool/liumou_site/docker/node:latest
#      Error response from daemon: unauthorized: unauthorized to access package:
#        liumou_site/docker/node, action: pull
#  根因不是网络，是**残留认证**：CNB 制品库的镜像是私有的，拉取必须登录；
#  而自托管节点是长住机器，`$HOME/.docker/config.json` 里可能躺着**上一次构建
#  写入、构建结束就随 CNB_TOKEN 一起失效**的凭据。docker 见到 config 里有该
#  registry 的 auth 就带上去，registry 判它过期 → 401/unauthorized。
#  （旧实现正是这么留下凭据的：缓存镜像线 docker login 后不指定 DOCKER_CONFIG，
#    直接写节点共享的 ~/.docker；那把登录已经随 dev-base-image 一起删掉。）
#  所以这里两条一起做，缺一不可：
#    ① 只读/只写**隔离的 DOCKER_CONFIG**（mktemp -d，跑完即删）——
#       既不看节点的残留凭据（不会被过期 auth 毒到），也不把本次令牌留在节点上；
#    ② 需要登录的 registry（CNB 制品库）**先现登**再拉：
#       `docker login <host> -u cnb --password-stdin`，密码取 CNB_TOKEN
#       （平台每个 Job 注入的临时令牌，构建结束自动销毁）。
#  ⚠️ 别把 ② 改成「依赖节点上已有的登录」：那份要么不存在（新节点），
#     要么是过期的（老节点）—— 两种都是 401，且症状一模一样。
#  ⚠️ 也别为了省一次登录去掉 ①：`docker login` 默认写 ~/.docker，
#     等于把令牌留在共享节点上，下一条流水线就会拿到过期凭据。
#
#  ── 各调用点原先差在哪 ──────────────────────────────────────
#  scripts/cnb/gvt-hook-check.sh 自 2026-10-06（ISSUE #51）起就是
#  「每次都强制拉取」，但**没有重试**（`gvt_with_timeout ... pull` 一次定生死）；
#  二进制线（build-binaries.sh 的 docker_env）
#  则**完全依赖 docker run 的隐式拉取** —— 连「拉的是哪份镜像」都没写进日志。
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
#    CNB_TOKEN               平台注入的临时令牌（构建结束自动销毁）——
#                            CNB 制品库私有包的拉取凭据，密码走 --password-stdin
#    CNB_TOKEN_USER_NAME     令牌对应的用户名（平台固定注入 `cnb`，缺省即 cnb）
#    CNB_DOCKER_REGISTRY     制品库地址（平台注入，缺省 docker.cnb.cool）；
#                            判断「这面镜像要不要先登录」时与它比对
#    TMPDIR                  隔离凭据目录的落点（默认 /tmp，跑完即删）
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

# cnb_image_registry_host <镜像引用>
#   打印 registry 主机；没有显式主机（Docker Hub 简写）时打印空串。
#     docker.cnb.cool/liumou_site/docker/node:latest → docker.cnb.cool
#     liumou_site/docker/node:latest                → （空）
#     registry.local:5000/a/b:tag                   → registry.local:5000
#   判据：有斜杠，且第一段含 `.` / `:`（含端口）或逐字为 localhost。
cnb_image_registry_host() {
  _ih_ref="$1"
  case "$_ih_ref" in
  */*) ;;
  *) return 0 ;;
  esac
  _ih_first="${_ih_ref%%/*}"
  case "$_ih_first" in
  localhost | *.* | *:*) printf '%s\n' "$_ih_first" ;;
  esac
  return 0
}

# cnb_image_is_cnb_registry <镜像引用>
#   是否 CNB 制品库（私有包，拉取前必须登录）。地址与平台变量同源：
#   CNB_DOCKER_REGISTRY（构建内注入）缺省 docker.cnb.cool。
cnb_image_is_cnb_registry() {
  _ic_host="$(cnb_image_registry_host "$1")"
  [ -n "$_ic_host" ] || return 1
  [ "$_ic_host" = "${CNB_DOCKER_REGISTRY:-docker.cnb.cool}" ] && return 0
  case "$_ic_host" in
  *.cnb.cool) return 0 ;;
  esac
  return 1
}

# cnb_pull_auth_prepare <引擎> <镜像>
#   ① 把 DOCKER_CONFIG 指向**本次运行专属**的临时目录（跑完即删）：
#      既不会读到节点上残留的（多半已过期的）凭据，也不会把本次令牌留在节点；
#   ② 镜像在 CNB 制品库时，用 CNB_TOKEN **现登**一次。
#   清理信息写进 _CNB_PULL_AUTH_*，由 cnb_pull_auth_cleanup 收尾。
#   ⚠️ 登录失败**不在这里判红**：让 pull 自己去撞真实错误（可能是网络、
#      也可能是权限不足），本函数只负责把「登没登上」写进日志。
cnb_pull_auth_prepare() {
  _pa_engine="$1"
  _pa_image="$2"
  _CNB_PULL_AUTH_DIR=""
  _CNB_PULL_AUTH_PREV_SET=0
  _CNB_PULL_AUTH_PREV_DC=""
  if [ "${DOCKER_CONFIG+set}" = "set" ]; then
    _CNB_PULL_AUTH_PREV_SET=1
    _CNB_PULL_AUTH_PREV_DC="$DOCKER_CONFIG"
  fi
  _pa_dir="$(mktemp -d "${TMPDIR:-/tmp}/gopanel-docker-auth.XXXXXX" 2>/dev/null)" || _pa_dir=""
  if [ -n "$_pa_dir" ]; then
    _CNB_PULL_AUTH_DIR="$_pa_dir"
    DOCKER_CONFIG="$_pa_dir"
    export DOCKER_CONFIG
  else
    printf '[toolchain-image] ⚠️  建不出隔离凭据目录（mktemp 不可用）—— 本次登录会写节点默认的 ~/.docker，注意清理由此产生的残留\n' >&2
  fi

  cnb_image_is_cnb_registry "$_pa_image" || return 0
  _pa_host="$(cnb_image_registry_host "$_pa_image")"
  if [ -z "${CNB_TOKEN:-}" ]; then
    printf '[toolchain-image] ⚠️  未拿到 CNB_TOKEN —— %s 是私有制品库，匿名拉取会 401\n' "$_pa_host" >&2
    return 0
  fi
  if printf '%s' "$CNB_TOKEN" |
    "$_pa_engine" login "$_pa_host" -u "${CNB_TOKEN_USER_NAME:-cnb}" --password-stdin >/dev/null 2>&1; then
    printf '[toolchain-image] 已登录 %s（用户名 %s，隔离 DOCKER_CONFIG，令牌不落节点）\n' \
      "$_pa_host" "${CNB_TOKEN_USER_NAME:-cnb}"
  else
    printf '[toolchain-image] ⚠️  docker login %s 失败 —— 继续尝试拉取，真实原因见下方 registry 报错\n' "$_pa_host" >&2
  fi
  return 0
}

# cnb_pull_auth_cleanup：恢复原 DOCKER_CONFIG、删除隔离目录（幂等）
cnb_pull_auth_cleanup() {
  if [ "${_CNB_PULL_AUTH_PREV_SET:-0}" = "1" ]; then
    DOCKER_CONFIG="${_CNB_PULL_AUTH_PREV_DC:-}"
    export DOCKER_CONFIG
  else
    unset DOCKER_CONFIG
  fi
  if [ -n "${_CNB_PULL_AUTH_DIR:-}" ]; then
    rm -rf "$_CNB_PULL_AUTH_DIR" 2>/dev/null || true
  fi
  _CNB_PULL_AUTH_DIR=""
  _CNB_PULL_AUTH_PREV_SET=0
  _CNB_PULL_AUTH_PREV_DC=""
  return 0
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

  # 凭据：隔离目录 + 需要时现登（见文件头「鉴权」一节）
  cnb_pull_auth_prepare "$_ti_engine" "$_ti_image"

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
    if [ "$_ti_rc" = "0" ]; then
      cnb_pull_auth_cleanup
      return 0
    fi

    printf '[toolchain-image] ⚠️  拉取失败（第 %s/%s 次，退出码 %s）：%s\n' \
      "$_ti_n" "$_ti_retry" "$_ti_rc" "$_ti_image" >&2
    if [ "$_ti_n" -ge "$_ti_retry" ]; then
      cnb_pull_auth_cleanup
      return "$_ti_rc"
    fi

    # 退避 2s / 4s / 8s…：registry 的 502 / 连接重置多为瞬时故障，
    # 退避一轮再试即可恢复；不做无限重试（那会把真实故障拖到平台超时）。
    _ti_backoff=$((1 << _ti_n))
    printf '[toolchain-image] %ss 后重试…\n' "$_ti_backoff"
    sleep "$_ti_backoff"
    _ti_n=$((_ti_n + 1))
  done
}

return 0
