# ============================================================
#  Release 附件上传用的工具链镜像（CI 内部使用，非交付物）
#
#  ── 为什么要自己建（ISSUE #210 现场，别再回退）──────────────
#  上传 Release 附件要三件东西：node（解析 cnb CLI 的 verbose JSON）、
#  cnb（发布 API）、curl（PUT 预签名地址）。此前直接把 CNB 官方
#  「上传 Release 附件」插件镜像的同步镜像当兜底镜像用，注释里写着
#  「开箱可用」—— 但那是**插件**镜像，内容是 entrypoint.js 加它自己的
#  最小依赖。dev 线（自托管节点，宿主机没有 node / cnb）实测：
#      ❌ 上传镜像缺少工具： cnb curl
#  三架构二进制全部构建完成，只倒在上传这一步。
#
#  结论：兜底镜像的内容**必须由本仓库决定**，不能猜上游同步了什么。
#  于是这里只做一件很窄的事：在官方 node 镜像上装 curl 与 cnb CLI。
#  上层 node 基础镜像换版本不影响「有没有 cnb」，因为装它的是本文件。
#
#  ── 基础镜像 ────────────────────────────────────────────────
#  取仓库同源的 NODE_IMAGE（由构建脚本 --build-arg 传入，默认在
#  scripts/cnb/image-env.sh），不另外钉一个 node 版本 —— 换基础镜像
#  只需改一处。上传逻辑只用 node 的 JSON 解析与 fetch，要求很低。
#  改完必须过 scripts/cnb/attachments-image.sh 的容器内自证再说推送。
# ============================================================
# 基础镜像由构建脚本 --build-arg 传入（默认取 image-env.sh 的 NODE_IMAGE），
# 与仓库其他构建同源，避免镜像地址散落两处。
ARG NODE_IMAGE=docker.cnb.cool/liumou_site/docker/node:latest
FROM ${NODE_IMAGE}

# cnb CLI：发布 API 的唯一入口。版本跟随 npm 上的稳定版（@cnbcool/cnb-cli），
# 不钉死补丁号 —— 它是平台侧的客户端，跟平台走比跟本仓库走更安全。
# curl：PUT 预签名地址必须用 curl（node fetch 传大文件容易踩内存）。
# 装完立刻自检：构建期就判红，别把「镜像少一件」留给运行期才发现。
RUN set -eu; \
    if command -v apk >/dev/null 2>&1; then \
      apk add --no-cache curl ca-certificates; \
    elif command -v apt-get >/dev/null 2>&1; then \
      apt-get update && apt-get install -y --no-install-recommends curl ca-certificates \
      && rm -rf /var/lib/apt/lists/*; \
    else \
      echo "基础镜像既没有 apk 也没有 apt-get，无法安装 curl" >&2; exit 1; \
    fi; \
    npm install -g --no-audit --no-fund @cnbcool/cnb-cli; \
    node -v; cnb --version; curl --version | head -n 1

# 上传脚本用 --entrypoint sh 覆盖入口，这里给个明确的默认值，
# 免得有人误以为它是插件镜像（插件镜像的 entrypoint 会吞掉 sh -c 的参数）。
ENTRYPOINT []
CMD ["sh"]
