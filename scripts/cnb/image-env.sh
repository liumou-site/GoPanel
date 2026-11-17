#!/usr/bin/env bash
# ============================================================
#  工具链基础镜像地址（CNB 流水线 + 本地构建共用）
#
#  现状（2026-09-18，ISSUE #157 用户拍板）：
#    **内网 Harbor 里没有的镜像，就直接用公网（docker.io）地址**，
#    不再靠「构建时逐个探活 + 自动回退」去猜。
#    地址直接写清楚，构建期零网络探测，结果确定。
#
#  用途（2026-11-17 起：工具链 + 双产品镜像）：
#    面板与统计端各交付一个 linux/arm64 镜像（PANEL_IMAGE /
#    STATISTICS_IMAGE）；这里的基础镜像既用于门禁工具链容器与
#    build-binaries.sh 借 go / node 的容器（MODE=docker 分支），
#    也作为产品镜像 Dockerfile 的 BASE_IMAGE。
#  因此本文件只做一件事：
#    把 .cnb/env.yml 的 .images-cn.build（随 Pipeline env 注入）转成
#    docker build / run 的 `--build-arg` 串（`$IMAGE_ARGS`）并导出镜像变量，各入口只需：
#      . scripts/cnb/image-env.sh
#    地址本身**不在这里做任何判断 / 改写 / 探测**（无 FOR 循环、无 curl、无回退），
#    该走公网的项在 .cnb/env.yml 里直接写公网地址。
#
#  取值来源（唯一）：.cnb/env.yml 的 .images-cn.build
#    · 流水线内：由 Pipeline env 注入（env 名 IMAGE_*_IMAGE / *_IMAGE 同名）；
#    · 直接执行（本地 / 调试）：用下面的内置默认值，与 .cnb/env.yml 同源。
#
#  用法：
#    . scripts/cnb/image-env.sh              # 导出 IMAGE_ARGS（并打印生效地址）
#    . scripts/cnb/image-env.sh --print      # 仅打印将生效的基础镜像地址
# ============================================================

# 该脚本需被 source 才有效（直接执行不会影响父 shell，仅打印）；
# 「是否被 source」的判断走共享工具（bash / zsh / POSIX sh 三档），
# ⚠️ 不要用 `${BASH_SOURCE[0]}`：数组下标是 bash 专有语法，dash 下
#    `Bad substitution` 并**立即退出**（CNB PR #162 门禁秒红的根因）。
_cnb_self="${BASH_SOURCE:-$0}"
_cnb_guard="$(dirname "$_cnb_self")/sourced-guard.sh"
if [ ! -f "$_cnb_guard" ] && [ -f "scripts/cnb/sourced-guard.sh" ]; then
  _cnb_guard="scripts/cnb/sourced-guard.sh"
fi
if [ -f "$_cnb_guard" ]; then
  # shellcheck source=scripts/cnb/sourced-guard.sh
  . "$_cnb_guard"
else
  echo "[cnb] 找不到 sourced-guard.sh（预期与 %s 同目录，或从仓库根目录 source）" "$_cnb_self" >&2
  cnb_sourced() { return 1; }
fi
_CNB_IMAGE_SOURCED=0
if cnb_sourced "scripts/cnb/image-env.sh" "${0:-}"; then
  _CNB_IMAGE_SOURCED=1
fi

# ---------- 默认基础镜像（与 .cnb/env.yml 保持一致）----------
#  取值原则（ISSUE #157 用户拍板）：内网 Harbor 有的用 Harbor，没有的直接用公网。
#  · Harbor 有（内网同步过，见 .cnb/env.yml 的 .images-cn 注释）：
#      node 22-alpine、golang 1.26-alpine
#  · Harbor 没有 → 公网 docker.io：
#      alpine:3.20（ISSUE #159 实测 Harbor 缺该 tag）
#  · 2026-09-30：面板曾改为仅二进制交付并删除产品 Dockerfile；
#    2026-11-14 恢复 docker 制品交付（产品镜像 PANEL_IMAGE，见下方与
#    .cnb/env.yml 的 PANEL_IMAGE），nginx / caddy 基础镜像不回归。
#  改为 docker.io 官方简名而不是公共代理前缀：Docker 默认 registry 就是 docker.io，
#  国内构建节点已在 daemon 侧配置 registry-mirrors，代理写进镜像地址没有额外收益。
: "${NODE_IMAGE:=docker.cnb.cool/liumou_site/docker/node:latest}"
# ⚠️ Go 构建镜像用 check-go 而不是 go 官方镜像：它自带 go1.27.4 + git
#    （本仓库依赖 cnb.cool 模块走直连 git，go 官方镜像不带 git，
#    缺了的现场是 `unable to resolve git version`，cnb-e2k-1k75t8npp-001）。
: "${GOLANG_IMAGE:=docker.cnb.cool/liumou_site/gvt/check-go:latest}"
: "${ALPINE_IMAGE:=docker.cnb.cool/liumou_site/docker/alpine:latest}"
# 面板产品镜像（docker 制品线的推送目标，2026-11-14 恢复）。
# 它是本仓库**产出**的镜像（其余都是消费的工具链镜像），push 线打 :dev 滚动
# 标签、tag 线打 :latest + :<版本> 双标签；与 .cnb/env.yml 的 PANEL_IMAGE 同源。
# 2026-11-17 起只构建 linux/arm64（组织 arm64 构建机直接 docker build，不用 buildx）。
: "${PANEL_IMAGE:=docker.cnb.cool/liumou178/gopanel}"
# 统计端产品镜像（独立入口 cmd/statistics；统计端只发镜像、不发二进制）。
# ⚠️ CNB 的容器类制品**按源码仓库归属**，不能为 gopanel-statistics 另开一个
#    制品库（那个地址没有对应源码仓库，push 会 401 unauthorized）。因此统计端与
#    面板共用 docker.cnb.cool/liumou178/gopanel 这个仓库，用 statistics- 前缀
#    的 tag 区分：statistics-dev / statistics-latest / statistics-<版本>。
: "${STATISTICS_IMAGE:=docker.cnb.cool/liumou178/gopanel}"
: "${STATISTICS_TAG_PREFIX:=statistics-}";
# Release 附件上传专用镜像（ISSUE #196 / #212）：
# CNB 官方「附件」插件镜像的同步镜像（上游就是 node:20-alpine），
# 内容归上游，本仓库不自建。
#   · 它是**插件**镜像：上传由它自己按 PLUGIN_* 参数干完，**不要**覆盖入口、
#     也不要往里装工具（上传走 node 内的 axios / got，不需要 curl / cnb CLI）；
#   · 用法见 scripts/cnb/release-upload-assets.sh：DELETE 清同名 → UPLOAD 传新。
# ⚠️ 只归上传用：构建仍走 GOLANG_IMAGE / NODE_IMAGE，各司其职 ——
#    升级上传镜像不该顺带换掉编译用的 go / node 版本。
: "${ATTACHMENTS_IMAGE:=docker.cnb.cool/liumou_site/docker/attachments:latest}"

# gvt 官方的代码检查环境镜像（多架构）。CI 的规范检查直接用它们，
# 不再自建工具链环境（ISSUE #38）。地址与 .cnb/env.yml 的 .images-cn.build 同源。
# 地址取 **腾讯云 CCR**（ISSUE #83）：gvt 侧发布这两个镜像的 canonical 位置是
# CNB 制品库，但那份**拉取前必须 docker login**（CNB 访问令牌），本仓库检查线
# 不注入制品库凭据 —— 报错即 `unauthorized to access package`（issue #138）。
# CCR 上这份是同 tag 匿名可拉的复制品，故对外消费走 CCR。
# ⚠️ 改回 CNB 地址会让 PR / PUSH 两条检查线秒红（2026-10-09 ISSUE #100 实测）。
# 2026-10-09（ISSUE #100）：tag 升到 **1.3.0** —— gvt 本轮更新了前端钩子的用法
# （vite+ 运行期解析 Node、入口脚本按需以 root 重跑），检查环境**完全由镜像决定**，
# 本仓库不再自己拼 env（见 scripts/cnb/gvt-hook-check.sh 头部）。
# tag 统一用 **`:latest`**：检查口径跟 gvt 官方发布走，最新检查项当天生效。
# 与 .cnb/env.yml 同源，要改就两处一起改。
: "${GVT_CHECK_BACKEND_IMAGE:=docker.cnb.cool/liumou_site/gvt/check-go:latest}"
: "${GVT_CHECK_FRONTEND_IMAGE:=docker.cnb.cool/liumou_site/gvt/check-frontend:latest}"

export NODE_IMAGE GOLANG_IMAGE ALPINE_IMAGE ATTACHMENTS_IMAGE PANEL_IMAGE STATISTICS_IMAGE STATISTICS_TAG_PREFIX
export GVT_CHECK_BACKEND_IMAGE GVT_CHECK_FRONTEND_IMAGE

# ---------- 生成 --build-arg 串（需按空白分词展开，故用普通字符串）----------
IMAGE_ARGS=""
if [ -n "${NODE_IMAGE:-}" ]; then IMAGE_ARGS="$IMAGE_ARGS --build-arg NODE_IMAGE=$NODE_IMAGE"; fi
if [ -n "${GOLANG_IMAGE:-}" ]; then IMAGE_ARGS="$IMAGE_ARGS --build-arg GOLANG_IMAGE=$GOLANG_IMAGE"; fi
if [ -n "${ALPINE_IMAGE:-}" ]; then IMAGE_ARGS="$IMAGE_ARGS --build-arg ALPINE_IMAGE=$ALPINE_IMAGE"; fi
export IMAGE_ARGS

print_images() {
  echo "[image-env] node    = ${NODE_IMAGE:-<官方>}"
  echo "[image-env] golang  = ${GOLANG_IMAGE:-<官方>}"
  echo "[image-env] alpine  = ${ALPINE_IMAGE:-<官方>}"
  echo "[image-env] attachments = ${ATTACHMENTS_IMAGE:-<官方>}"
  echo "[image-env] panel  = ${PANEL_IMAGE:-<未设置>}"
  echo "[image-env] statistics = ${STATISTICS_IMAGE:-<未设置>}:${STATISTICS_TAG_PREFIX:-statistics-}{dev,latest,<版本>}"
  echo "[image-env] gvt-check-go  = ${GVT_CHECK_BACKEND_IMAGE:-<官方>}"
  echo "[image-env] gvt-check-frontend = ${GVT_CHECK_FRONTEND_IMAGE:-<官方>}"
}

if [ "${1:-}" = "--print" ]; then
  print_images
fi

if [ "$_CNB_IMAGE_SOURCED" = "1" ]; then
  if [ "${CNB_IMAGE_QUIET:-0}" != "1" ]; then
    print_images
  fi
else
  echo "[image-env] 提示：请用 source 方式加载才能生效：. scripts/cnb/image-env.sh" >&2
  exit 0
fi
