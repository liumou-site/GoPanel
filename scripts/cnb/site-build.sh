#!/usr/bin/env bash
# ============================================================
#  官网（VitePress）构建脚本 —— master push 使用
#
#  产物：frontend/vitepress/.vitepress/dist
#  源码：frontend/vitepress/（VitePress 最新稳定版，devDependency）
#
#  ── 执行环境（与 dev 镜像线同口径）────────────────────────────
#  master push 的官网线跑**根组织 ARM64 自托管构建机**
#  （runner.namespace: group + tags: [linux, arm64, 96C512G]，见 .cnb/dev.yml）。
#  CNB 官方文档《构建节点》「限制」原文：
#    「自定义 Runner 默认不开启 Docker 能力，**构建脚本直接运行在宿主机上**，
#      因此：runner.cpus 配置无效；不能使用基于 Docker 镜像的构建环境
#      （pipeline.docker.image 等不会生效）；OverlayFS 不可用。」
#  ⇒ 本脚本**模式自适应**（两种节点形态都能过）：
#      ① 节点有可用 docker（宿主机直跑形态，官方正常形态）
#         → `docker run node:22-alpine` 借工具链（与 dns-go 官网线同一口径）；
#      ② 节点是容器模式（useDocker 打开，平台已注入 node，由 job 的
#         `docker: {image: node:...}` 提供）→ 就地执行。
#     ⚠️ 不要改成 stage 级 `image:`：宿主机直跑节点上平台会在**派发阶段**
#        直接以 `Runner does not enable Docker.` 拒掉该 stage。
#
#  ── 为什么脚本内自带 npm 源 ───────────────────────────────────
#  工具链是 `docker run --rm`，容器里不会继承宿主机的 npmrc；
#  镜像源统一由 NPM_REGISTRY 经 -e 注入（默认 registry.npmmirror.com），
#  并在构建前打印实际生效地址（与 scripts/cnb/mirror-env.sh 同口径）。
#
#  ── 为什么不提交 lockfile 的产物目录 ─────────────────────────
#  `node_modules/` 与 `.vitepress/{dist,cache}` 已在 frontend/vitepress/.gitignore
#  中忽略（仓库根 .gitignore 也覆盖 dist）。
#
#  用法：
#    bash scripts/cnb/site-build.sh
#  可用环境变量：
#    SITE_DIR          官网目录（默认 frontend/vitepress）
#    NPM_REGISTRY      npm 源（默认 https://registry.npmmirror.com）
#    SITE_NODE_IMAGE   借工具链用的 node 镜像（默认 node:22-alpine）
# ============================================================
set -eu

cd "$(dirname "$0")/../.."

# 工具链镜像的「显式拉取 + 有限重试」（ISSUE #174：docker run 隐式拉取失败
# 时只报平台侧 ERR_BAD_RESPONSE，日志里看不出是哪面镜像在拉）
# shellcheck source=scripts/cnb/toolchain-image.sh
. scripts/cnb/toolchain-image.sh

SITE_DIR="${SITE_DIR:-frontend/vitepress}"
NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}"
SITE_NODE_IMAGE="${SITE_NODE_IMAGE:-docker.cnb.cool/liumou_site/docker/node:latest}"

if [ ! -f "$SITE_DIR/package.json" ]; then
	echo "❌ 未找到官网目录 $SITE_DIR/package.json" >&2
	exit 1
fi

# ------------------------------------------------------------
# 1. 探测容器引擎（与 scripts/cnb/build-binaries.sh 同口径：
#    硬编码绝对路径优先 → PATH → 常见安装路径，必须过 docker info 探活）
# ------------------------------------------------------------
SITE_ENGINE=""
if [ -n "${DOCKER:-}" ]; then
	SITE_ENGINE="$DOCKER"
elif [ -x /usr/bin/docker ]; then
	SITE_ENGINE=/usr/bin/docker
else
	for _c in docker podman nerdctl; do
		if command -v "$_c" >/dev/null 2>&1; then
			SITE_ENGINE="$(command -v "$_c")"
			break
		fi
	done
fi
if [ -z "$SITE_ENGINE" ]; then
	for _c in /usr/local/bin/docker /usr/bin/podman /usr/local/bin/podman \
		/usr/bin/nerdctl /usr/local/bin/nerdctl; do
		if [ -x "$_c" ]; then
			SITE_ENGINE="$_c"
			break
		fi
	done
fi
if [ -n "$SITE_ENGINE" ]; then
	if ! "$SITE_ENGINE" info >/dev/null 2>&1; then
		echo "⚠ 探测到 $SITE_ENGINE 但 \`info\` 未通过（daemon 未运行 / socket 不可访问），改用就地执行"
		SITE_ENGINE=""
	fi
fi

# ------------------------------------------------------------
# 2. 构建（两种形态：借 docker 工具链 / 就地执行）
# ------------------------------------------------------------
SITE_BUILD_CMD='
set -e
node -v
# 依赖一律走 pnpm（版本由 package.json 的 packageManager 经 corepack 决定）
corepack enable >/dev/null 2>&1 || true
pnpm -v
# ⚠️ VitePress 的「最后更新于」（themeConfig.lastUpdated）会调用 `git log -1` 取
#    文件时间戳；node:22-alpine 里**没有 git**，spawn 抛 ENOENT 直接让 build 判红
#    （构建 cnb-ee2-1k3jfl2ia-005：`[vitepress] spawn git ENOENT`）。
#    配置侧已把 lastUpdated 关成 false（不依赖 git）；这里再做一次「有 git 就用、
#    没有就跳过」的兜底自检，构建日志里一眼可见，避免同类问题再次以神秘报错出现。
if command -v git >/dev/null 2>&1; then
	echo ">>> [官网构建] 容器内有 git：$(git --version)"
else
	echo ">>> [官网构建] 容器内无 git（VitePress lastUpdated 已关闭，构建不依赖 git）"
fi
# 步骤级计时（ISSUE #3）：装依赖 vs 构建，快慢是两种优化方向
_t0=$(date +%s)
pnpm install --frozen-lockfile
echo ">>> 官网依赖安装用时 $(( $(date +%s) - _t0 ))s"
_t1=$(date +%s)
pnpm run build
echo ">>> 官网编译用时 $(( $(date +%s) - _t1 ))s"
echo ">>> 官网构建完成：$(find .vitepress/dist -type f | wc -l) 个文件"
'

if [ -n "$SITE_ENGINE" ]; then
	echo ">>> [官网构建] 借节点容器引擎：$SITE_ENGINE（镜像 $SITE_NODE_IMAGE）"
	# 进容器之前先确保镜像在本地（显式 pull + 有限重试，ISSUE #174）：
	# 隐式拉取失败时只看到引擎级 ERR_BAD_RESPONSE，排障时无从下手。
	cnb_pull_image "$SITE_ENGINE" "$SITE_NODE_IMAGE" || {
		echo "❌ 工具链镜像不可用（拉取重试后仍失败）：$SITE_NODE_IMAGE" >&2
		echo "   · 这是**拉镜像**这一步失败（registry 502 / 连接重置），不是代码问题；" >&2
		echo "   · 明细见上方 [toolchain-image] 的输出；可用 CNB_IMAGE_PULL_RETRY 放大重试次数。" >&2
		exit 1
	}
	echo ">>> [官网构建] 依赖源：$NPM_REGISTRY"
	# shellcheck disable=SC2016  # $SITE_BUILD_CMD 需在容器内展开，不能由宿主机替换
	"$SITE_ENGINE" run --rm \
		-v "$PWD/$SITE_DIR:/site" -w /site \
		-e CI=true \
		-e "npm_config_registry=$NPM_REGISTRY" \
		-e "NPM_CONFIG_REGISTRY=$NPM_REGISTRY" \
		-e "COREPACK_NPM_REGISTRY=$NPM_REGISTRY" \
		"$SITE_NODE_IMAGE" sh -c "$SITE_BUILD_CMD"
else
	if ! command -v node >/dev/null 2>&1; then
		echo "❌ 本地没有可用容器引擎，也没有 node —— 无法构建官网" >&2
		echo "   处理（二选一，均在 CNB 控制台，属节点侧配置）：" >&2
		echo "     ① 让官网线落到「宿主机直跑 + 装了 docker」的自托管节点；" >&2
		echo "     ② 或给该节点开启 useDocker（容器模式，平台注入 node 后走就地执行）。" >&2
		exit 1
	fi
	echo ">>> [官网构建] 就地执行（node $(node -v)），依赖源：$NPM_REGISTRY"
	cd "$SITE_DIR"
	# 就地执行时显式带 registry 确保源生效（容器场景 npmrc 可能指向官方源）
	command -v pnpm >/dev/null 2>&1 || corepack enable >/dev/null 2>&1 || true
	_t0=$(date +%s)
	pnpm install --frozen-lockfile --registry="$NPM_REGISTRY"
	echo ">>> 官网依赖安装用时 $(( $(date +%s) - _t0 ))s"
	_t1=$(date +%s)
	pnpm run build
	echo ">>> 官网编译用时 $(( $(date +%s) - _t1 ))s"
	echo ">>> 官网构建完成：$(find .vitepress/dist -type f | wc -l) 个文件"
fi

echo ">>> 产物目录：$SITE_DIR/.vitepress/dist"
