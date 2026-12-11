#!/usr/bin/env bash
# ============================================================
#  国内镜像加速配置（CNB 流水线 + 本地构建共用）
#
#  背景：CNB 构建机与 Docker 构建容器默认访问官方源
#        （registry.npmjs.org / proxy.golang.org / dl-cdn.alpinelinux.org），
#        国内网络下 npm install / go mod download / apk add 极易超时，
#        导致 lint、前端构建、后端编译、镜像构建整条流水线失败。
#
#  解决：在任何依赖下载动作【之前】统一注入国内镜像源。
#        本文件被 .cnb.yml 各阶段的 script 开头 source，
#        也被 scripts/cnb/build-binaries.sh source，
#        保证「宿主机执行」与「容器内执行」两条路径行为一致。
#
#  用法：
#    . scripts/cnb/mirror-env.sh        # 设置环境变量，并打印实际生效的镜像源
#    scripts/cnb/mirror-env.sh --npmrc  # 额外写出 ~/.npmrc（供 npm/pnpm 读取）
#    scripts/cnb/mirror-env.sh --print  # 仅打印将要生效的镜像源
#    CNB_MIRROR_QUIET=1 . ...           # 静默模式，不打印（默认会打印）
#
#  设计要点：默认在 source 时**立即打印**生效的镜像地址，
#  保证任何 go / npm / apk 下载动作之前，日志里都能看到「用的是哪个源」，
#  便于一眼确认加速是否生效（用户诉求：下载依赖之前先显示配置镜像加速）。
#
#  附带：同时导出 CI=true（pnpm/npm 非交互前置条件，避免
#        ERR_PNPM_ABORTED_REMOVE_MODULES_DIR_NO_TTY，见文件内对应注释）。
#
#  关闭开关（任选，便于排查上游源问题或海外节点复用）：
#    CNB_MIRROR_DISABLE=1       关闭全部加速
#    CNB_MIRROR_NPM=0           仅关闭 npm 加速
#    CNB_MIRROR_GO=0            仅关闭 Go 加速
#    CNB_MIRROR_ALPINE=0        仅关闭 apk 加速（不影响 Dockerfile 内 ARG 默认值）
#
#  自定义（值为空字符串即禁用该项）：
#    NPM_REGISTRY / GOPROXY_MIRROR / ALPINE_MIRROR / APK_MIRROR
# ============================================================

# 该脚本需被 source 才有效（直接执行不会影响父 shell）；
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
_CNB_MIRROR_SOURCED=0
if cnb_sourced "scripts/cnb/mirror-env.sh" "${0:-}"; then
  _CNB_MIRROR_SOURCED=1
fi

# ---------- 默认镜像源 ----------
# 优先级：外部已显式设置 > 本文件默认值
# npm：淘宝 npmmirror（与 frontend/management/pnpm-lock.yaml 中
#      "resolved": "https://registry.npmmirror.com/..." 完全一致，锁定可复现）
: "${NPM_REGISTRY:=https://registry.npmmirror.com}"
# Go：七牛 goproxy.cn（国内最稳，同时提供 sumdb 校验代理）
: "${GOPROXY_MIRROR:=https://goproxy.cn,direct}"
# GOSUMDB：**必须把校验请求也指到 goproxy.cn**，不要只写主机名。
#
# ⚠️ 2026-10-05（ISSUE #35）：原值为 `sum.golang.google.cn`（只写主机名），
#    在构建节点上解析到 180.163.151.171 后握手超时：
#      go: golang.org/x/vuln/cmd/govulncheck@v1.8.0: verifying module:
#          Get "https://sum.golang.google.cn/lookup/golang.org/x/vuln@v1.8.0":
#          dial tcp 180.163.151.171:443: i/o timeout
#    golangci-lint / goimports / gosec 都装完了，只有 govulncheck 卡在校验，
#    于是检查环境装配失败、整条 gvt-hook 流水线判红。
#    （2026-10-06 ISSUE #38 起该装配由 gvt 官方检查镜像承担，坑的性质不变。）
#    根因是它把校验交给**另一个域名**：那个域名是国内 CDN、按网络解析到不同 IP，
#    节点侧命中哪个 IP 全凭运气 —— Go 的校验通道成了单点，与 GOPROXY 是否可用无关。
#
# 写法说明（Go 规范，`go help environment` / `go help goproxy`）：
#     GOSUMDB 的值可以是 `<dbname>` 或 `<dbname> <url>`。
#     只写主机名时，Go 会去 `https://<主机名>/` 自己找校验库；
#     带上 URL 时，**校验请求走这个 URL**，`dbname` 仅用于签名校验的身份比对。
#   故：`sum.golang.org https://goproxy.cn/sumdb/sum.golang.org`
#     · dbname 必须是 `sum.golang.org`：sumdb 的路径名固定，写
#       `sum.golang.google.cn` 实测返回 404（`/sumdb/sum.golang.google.cn/...`）；
#     · URL 复用 goproxy.cn —— 与 GOPROXY **同一个主机、同一条已验证通道**，
#       校验不再走第二个域名的 DNS 抽奖。
#     离线/镜像源自带缓存时也可叠 `direct` 兜底：URL 可写成逗号分隔的多个候选。
: "${GOSUMDB_MIRROR:=sum.golang.org https://goproxy.cn/sumdb/sum.golang.org}"
# Alpine apk：清华源（alpine 容器内 apk add 加速）
# ⚠️ 2026-10-05（ISSUE #29）：原用 mirrors.ustc.edu.cn，因该源对 alpine 的
#    APKINDEX 返回 403（`WARNING: fetching .../APKINDEX.tar.gz: HTTP 403`），
#    导致容器内 `apk add curl` 失败、上传 Release 附件时报 `curl: not found`（退出码 127）。
#    改用清华大学镜像源（实测 200）。换源时务必确认目标源对 alpine 目录可用。
: "${ALPINE_MIRROR:=mirrors.tuna.tsinghua.edu.cn}"
# PyPI：清华源（gvt / 脚本中如有 pip 安装）
: "${PIP_INDEX_MIRROR:=https://pypi.tuna.tsinghua.edu.cn/simple}"

# ---------- 总开关 ----------
if [ "${CNB_MIRROR_DISABLE:-0}" = "1" ]; then
  [ "$_CNB_MIRROR_SOURCED" = "1" ] && echo "[mirror-env] CNB_MIRROR_DISABLE=1，跳过全部镜像加速"
  return 0 2>/dev/null || exit 0
fi

# ---------- npm / pnpm ----------
# 通过环境变量 + .npmrc 双保险：npm_config_registry 对 npm/pnpm 均生效，
# .npmrc 兜底覆盖 npx / pnpm run 等子进程场景。
if [ "${CNB_MIRROR_NPM:-1}" != "0" ] && [ -n "$NPM_REGISTRY" ]; then
  export npm_config_registry="$NPM_REGISTRY"
  export NPM_CONFIG_REGISTRY="$NPM_REGISTRY"
  # 依赖下载超时与重试：弱网环境更稳
  export npm_config_fetch_timeout="${npm_config_fetch_timeout:-600000}"
  export npm_config_fetch_retries="${npm_config_fetch_retries:-5}"
  export npm_config_fund=false
  export npm_config_audit=false
  export PNPM_REGISTRY="$NPM_REGISTRY"
fi

# ---------- CI 标记（pnpm / npm 的非交互前置条件）----------
# 为什么必须设：pnpm 在「非 TTY（无终端）」环境下，一旦判定
#   「已有 node_modules 需要重建」（例如 store-dir/虚拟store 变更、
#    创建该 node_modules 的 pnpm 版本与本机不同、依赖清单有改动），
#   会先询问是否删除 node_modules；无 TTY 时无法询问，直接报错退出：
#     ERR_PNPM_ABORTED_REMOVE_MODULES_DIR_NO_TTY
#     Aborted removal of modules directory due to no TTY
#   pnpm 官方给出的解法就是「CI 环境设置 CI=true」（或 confirmModulesPurge=false）。
# CNB stage / docker run 都是无 TTY 的非交互环境，且构建脚本的语义本就是
#   「需要重建就直接重建」，因此这里统一置为 true。
# 注意：CI=true 是 pnpm/npm 识别的通用约定（已显式设置的值不覆盖）。
export CI="${CI:-true}"

# ---------- Go ----------
if [ "${CNB_MIRROR_GO:-1}" != "0" ] && [ -n "$GOPROXY_MIRROR" ]; then
  export GOPROXY="$GOPROXY_MIRROR"
  export GOSUMDB="$GOSUMDB_MIRROR"
  # 关闭 Go 遥测；工具链允许自动升级：go.mod 可能声明高于镜像内置的补丁版
  # （如 go1.27.5 vs 镜像 go1.27.4），钉 local 会让依赖安装/编译直接判红。
  export GOTELEMETRY="${GOTELEMETRY:-off}"
  export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}"
  # 模块缓存落盘位置（CNB 构建机同名缓存目录可复用）
  : "${GOMODCACHE:=${HOME:-/root}/go/pkg/mod}"
  export GOMODCACHE
fi

# ---------- apk（Alpine）----------
if [ "${CNB_MIRROR_ALPINE:-1}" != "0" ] && [ -n "$ALPINE_MIRROR" ]; then
  export ALPINE_MIRROR
fi

# ---------- pip ----------
if [ -n "$PIP_INDEX_MIRROR" ]; then
  export PIP_INDEX_URL="$PIP_INDEX_MIRROR"
  export PIP_TRUSTED_HOST="${PIP_INDEX_MIRROR#*://}"
fi

# ---------- 可选：写出 ~/.npmrc ----------
write_npmrc() {
  [ -n "$NPM_REGISTRY" ] || return 0
  local npmrc="${HOME:-/root}/.npmrc"
  # 幂等：已指向同一 registry 则不重复写
  if [ -f "$npmrc" ] && grep -q "registry=$NPM_REGISTRY" "$npmrc" 2>/dev/null; then
    return 0
  fi
  {
    echo "registry=$NPM_REGISTRY"
    echo "fetch-timeout=600000"
    echo "fetch-retries=5"
  } >> "$npmrc"
  echo "[mirror-env] 已写入 $npmrc（registry=$NPM_REGISTRY）"
}

print_summary() {
  echo "[mirror-env] npm   registry = ${NPM_REGISTRY:-<disabled>}"
  echo "[mirror-env] go    GOPROXY  = ${GOPROXY_MIRROR:-<disabled>}  GOSUMDB = ${GOSUMDB_MIRROR:-<disabled>}"
  echo "[mirror-env] apk   mirror   = ${ALPINE_MIRROR:-<disabled>}"
  echo "[mirror-env] pip   index    = ${PIP_INDEX_MIRROR:-<disabled>}"
}

case "${1:-}" in
  --npmrc)
    write_npmrc
    print_summary
    ;;
  --print)
    print_summary
    ;;
esac

if [ "$_CNB_MIRROR_SOURCED" = "1" ]; then
  # 已被 source，环境变量已生效。
  # 默认打印一次汇总：确保「依赖下载之前」日志里能看到实际生效的镜像源。
  if [ "${CNB_MIRROR_QUIET:-0}" != "1" ]; then
    print_summary
  fi
else
  echo "[mirror-env] 提示：请用 source 方式加载才能生效：. scripts/cnb/mirror-env.sh" >&2
  exit 0
fi
