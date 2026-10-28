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
#  ── 运行位置与上传方式（2026-09-30 ISSUE #249 / 2026-10-28 ISSUE #212）──
#  本脚本跑在**自托管 ARM64 节点宿主机**上，节点既没有 node 也没有 cnb
#  （构建日志原文：`工具链模式：docker（宿主机 go=0 node=0 docker=1）`）。
#  上传整段交给 CNB 官方附件插件容器：
#    docker.cnb.cool/liumou_site/docker/attachments:latest
#  （官方插件镜像的同步镜像，本仓库不自建；这面镜像**只**用于上传，
#    构建仍走 go / node 镜像，各司其职）。
#  dev 是滚动覆盖：先 DELETE 清掉本次要传的同名附件，再 UPLOAD 新的
#  —— 插件上传是「新增」，不删就会在发布页堆出多份同名附件。
#  本脚本不做任何工具链准备，只覆盖 dev 语义后调用通用上传脚本；
#  「怎么调插件」在 scripts/cnb/release-plugin.sh（跨项目共用的唯一一份）。
# ============================================================
set -eu

# 固定发布到 dev 版本（与 .cnb/dev.yml 的流水线名对应）
export RELEASE_TAG="dev"
# 不作为最新版本，避免影响正式发布
export RELEASE_MAKE_LATEST="false"
# 标记为预发布，稳定通道用户不会被提示
export RELEASE_PRERELEASE="true"

bash scripts/cnb/release-upload-assets.sh
