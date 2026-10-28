#!/usr/bin/env bash
# ============================================================
#  CNB dev（master push）二进制发布脚本
#
#  把上一步 dist/ 下的二进制上传到 Release `dev` 版本。
#  每次 push 覆盖同名附件（--overwrite），不新增版本。
#
#  为什么单独抽一层：release-upload-assets.sh 是 tag 发布线共用的通用上传脚本，
#  dev 线需要覆盖它的三个默认值（tag / make-latest / prerelease），
#  直接改通用脚本会把 dev 语义渗进 release 线，故用本脚本注入环境变量后再调用。
#
#  与 tag 发布的区别：
#    · tag 用分支名（v5.4.0），dev 固定用 `dev`；
#    · dev 不设为「最新版本」（latest 仍是正式发布）；
#    · dev 标记为预发布（prerelease），稳定通道用户不会被提示升级。
#
#  ── 运行位置与上传镜像（2026-09-30 ISSUE #249 / 2026-10-27 ISSUE #196）──
#  本脚本跑在**自托管 ARM64 节点宿主机**上，节点既没有 node 也没有 cnb
#  （构建日志原文：`工具链模式：docker（宿主机 go=0 node=0 docker=1）`）。
#  上传需要 node（解析 JSON）+ cnb（发布 API）+ curl（PUT 预签名地址）。
#  release-upload-assets.sh 的取舍是**就地优先**（节点上碰巧有就直接跑），
#  缺工具链时才借 **ATTACHMENTS_IMAGE** 容器兜底：
#    docker.cnb.cool/liumou_site/docker/attachments:latest
#  （CNB 官方镜像的同步镜像，内容由上游决定、本仓库不自建 —— 这面镜像**只**
#   用于上传，构建仍走 go / node 镜像，各司其职）。
#  本脚本不做任何工具链准备，只覆盖 dev 语义后调用通用上传脚本。
# ============================================================
set -eu

# 固定发布到 dev 版本（与 .cnb/dev.yml 的流水线名对应）
export RELEASE_TAG="dev"
# 不作为最新版本，避免影响正式发布
export RELEASE_MAKE_LATEST="false"
# 标记为预发布，稳定通道用户不会被提示
export RELEASE_PRERELEASE="true"

bash scripts/cnb/release-upload-assets.sh
