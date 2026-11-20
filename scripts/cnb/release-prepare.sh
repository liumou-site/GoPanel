#!/usr/bin/env bash
# ============================================================
#  tag 发布二进制构建的公共准备（被 .cnb/release-stages.yml 的 build-binaries source）
#
#  为什么抽成脚本而不是写在 YAML 里：
#    release 的 binaries / upload-assets 两个 stage 共用同一套
#    「tag 小写化 + 构建日期」样板。写在 YAML 里要靠 env 传多行脚本 + eval，
#    可读性差、易被引号/换行坑到；抽成脚本后各 stage 只需
#    `. scripts/cnb/release-prepare.sh`。
#
#  用法（必须在 set -e 之后、任何下载动作之前）：
#    . scripts/cnb/release-prepare.sh
#
#  导出变量：
#    TAG_LOWER      tag 名小写化（Release 附件名不允许大写，如 v1.0.0-Beta → v1.0.0-beta）
#    BUILD_DATE     构建时间（ISO8601，Asia/Shanghai / UTC+8）
#    MIRROR_ARGS    依赖下载加速 --build-arg 串（npm/Go/apk；供 build-binaries 借容器时使用）
#
#  ⚠️ 2026-09-30 曾删除全部镜像推送；2026-11-17 起只有统计端构建 arm64
#     镜像（客户端只发二进制；构建推送在 scripts/cnb/docker-build-push.sh
#     内自行 docker login），本文件不再持有 REGISTRY_BASE / HARBOR_BASE /
#     IMAGE_ARGS 等旧变量。
# ============================================================

# Release 附件名不允许大写：tag 名（如 v1.0.0-Beta）统一转小写
TAG_LOWER="$(printf '%s' "${CNB_BRANCH:-}" | tr '[:upper:]' '[:lower:]')"
export TAG_LOWER

# CNB 构建机默认 UTC；注入时间统一按大陆时区（Asia/Shanghai, UTC+8）生成。
# 固定 +08:00 后缀：BuildDate / BuildTime 都按 RFC3339 解析，避免落成 UTC 的 Z。
# 构建机若缺 tzdata（TZ=Asia/Shanghai 会静默退回 UTC），改用 POSIX 时区串
# CST-8（同样表示 UTC+8，不依赖 zoneinfo），避免时间与后缀不一致。
_cnb_build_tz=Asia/Shanghai
[ "$(TZ=$_cnb_build_tz date +%z 2>/dev/null)" = '+0800' ] || _cnb_build_tz=CST-8
BUILD_DATE="$(TZ=$_cnb_build_tz date +'%Y-%m-%dT%H:%M:%S+08:00')"
unset _cnb_build_tz
export BUILD_DATE

# 镜像内 / 容器内 npm ci / go mod download / apk add 走国内源
# （build-binaries 借 docker 工具链容器时经 -e 注入；值为空的项不传）
#
# ⚠️ 这里拼的是「给 shell 再词法切分」的字符串，值里含空格就会被拆开：
#   GOSUMDB_MIRROR="sum.golang.org https://goproxy.cn/sumdb/sum.golang.org"
#   → `--build-arg GOSUMDB=sum.golang.org https://goproxy.cn/...`（3 个词）
#     第 3 个词没有 `--build-arg` 前缀，docker build 会当成 **构建上下文路径**。
#   故含空格的值必须整体加引号：`--build-arg GOSUMDB="<值>"`。
#   引号进不了最终 argv（被调用方的 shell 吃掉），docker 收到的仍是
#   `GOSUMDB=sum.golang.org https://...` 这一个 argv。
# ⚠️ 当前无消费方（.cnb/release.yml 不再用它），保留仅为兼容旧调用；
#    新增使用处务必 `eval` 或改用数组，别再靠裸词法切分。
_quote_arg() {
  case "$1" in
  *" "*) printf '%s' "\"$1\"" ;;
  *) printf '%s' "$1" ;;
  esac
}
MIRROR_ARGS=""
if [ -n "${NPM_REGISTRY:-}" ]; then
  MIRROR_ARGS="$MIRROR_ARGS --build-arg NPM_REGISTRY=$(_quote_arg "$NPM_REGISTRY")"
fi
if [ -n "${GOPROXY_MIRROR:-}" ]; then
  MIRROR_ARGS="$MIRROR_ARGS --build-arg GOPROXY=$(_quote_arg "$GOPROXY_MIRROR")"
fi
if [ -n "${GOSUMDB_MIRROR:-}" ]; then
  MIRROR_ARGS="$MIRROR_ARGS --build-arg GOSUMDB=$(_quote_arg "$GOSUMDB_MIRROR")"
fi
if [ -n "${ALPINE_MIRROR:-}" ]; then
  MIRROR_ARGS="$MIRROR_ARGS --build-arg ALPINE_MIRROR=$(_quote_arg "$ALPINE_MIRROR")"
fi
export MIRROR_ARGS

# 工具链基础镜像地址（build-binaries 借容器用；同源 .cnb/env.yml）
# shellcheck disable=SC1091
. scripts/cnb/image-env.sh

printf '[release-prepare] tag=%s build-date=%s\n' "$TAG_LOWER" "$BUILD_DATE"
printf '[release-prepare] mirror-args=%s\n' "$MIRROR_ARGS"
