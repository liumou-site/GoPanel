#!/usr/bin/env bash
# ============================================================
#  官网部署到腾讯云 EdgeOne Pages —— master push 使用
#
#  前置：先执行 scripts/cnb/site-build.sh 产出
#        frontend/vitepress/.vitepress/dist
#
#  ── 为什么用 EdgeOne Pages 的 CLI 直传 ───────────────────────
#  EdgeOne Pages 支持「CLI 直接上传静态产物」与「Git 关联自动构建」两种方式。
#  这里选直传：产物的构建过程（Vitepress + 国内 npm 源）已经在 CNB 流水线里
#  完成并有缓存，不需要 EdgeOne 侧再复现一套构建环境；也避免站点构建日志
#  散落在两个平台。
#  参考实现（同组织项目）：https://cnb.cool/liumou_site/dns-go
#
#  ── 凭据 ────────────────────────────────────────────────────
#  EDGEONE_API_TOKEN 必须由 imports 的 secrets 提供
#  （仓库 / 组织「环境变量」里配置同名的 secret 亦可）。
#  缺失时**明确失败**（不静默跳过）：官网是 push 线的一等产物，
#  假绿比红更难发现。
#
#  ── 站点名 ──────────────────────────────────────────────────
#  项目名默认 gopanel-website，可用 EDGEONE_PROJECT_NAME 覆盖
#  （与 EdgeOne 控制台里的 Pages 项目名一致，首次部署会自动创建）。
#
#  用法：
#    bash scripts/cnb/site-deploy.sh
#  可用环境变量：
#    EDGEONE_API_TOKEN      必填，EdgeOne API Token
#    EDGEONE_PROJECT_NAME   Pages 项目名（默认 gopanel-website）
#    EDGEONE_DIST_DIR       产物目录（默认 frontend/vitepress/.vitepress/dist）
#    EDGEONE_CLI_VERSION    edgeone CLI 版本（默认 latest）
#    SITE_NODE_IMAGE        借工具链用的 node 镜像（默认 node:22-alpine）
#    SITE_DEPLOY_DRY_RUN    置 1 只做前置校验，不真正部署（排障用）
# ============================================================
set -eu

cd "$(dirname "$0")/../.."

# 工具链镜像的「显式拉取 + 有限重试」（ISSUE #174：docker run 隐式拉取失败
# 时只报平台侧 ERR_BAD_RESPONSE，日志里看不出是哪面镜像在拉）
# shellcheck source=scripts/cnb/toolchain-image.sh
. scripts/cnb/toolchain-image.sh

EDGEONE_PROJECT_NAME="${EDGEONE_PROJECT_NAME:-gopanel-website}"
EDGEONE_DIST_DIR="${EDGEONE_DIST_DIR:-frontend/vitepress/.vitepress/dist}"
EDGEONE_CLI_VERSION="${EDGEONE_CLI_VERSION:-latest}"
SITE_NODE_IMAGE="${SITE_NODE_IMAGE:-node:22-alpine}"
NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}"

# ------------------------------------------------------------
# 1. 前置校验（产物 + 凭据）
# ------------------------------------------------------------
if [ ! -d "$EDGEONE_DIST_DIR" ]; then
	echo "❌ 未找到官网产物目录 $EDGEONE_DIST_DIR —— 请先执行 scripts/cnb/site-build.sh" >&2
	exit 1
fi
if [ ! -f "$EDGEONE_DIST_DIR/index.html" ]; then
	echo "❌ 产物目录 $EDGEONE_DIST_DIR 内没有 index.html，疑似构建不完整" >&2
	exit 1
fi
: "${EDGEONE_API_TOKEN:?缺少 EDGEONE_API_TOKEN（请在仓库 / 组织 secrets 中配置，参考 secrets 仓库的 envs.yml）}"

echo ">>> 官网产物：$EDGEONE_DIST_DIR（$(find "$EDGEONE_DIST_DIR" -type f | wc -l) 个文件）"
echo ">>> EdgeOne 项目：$EDGEONE_PROJECT_NAME"

if [ "${SITE_DEPLOY_DRY_RUN:-0}" = "1" ]; then
	echo ">>> SITE_DEPLOY_DRY_RUN=1 —— 仅做前置校验，跳过真实部署"
	exit 0
fi

# ------------------------------------------------------------
# 2. 探测容器引擎（与 site-build.sh 同口径）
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
if [ -n "$SITE_ENGINE" ] && ! "$SITE_ENGINE" info >/dev/null 2>&1; then
	echo "⚠ 探测到 $SITE_ENGINE 但 \`info\` 未通过，改用就地执行"
	SITE_ENGINE=""
fi

# EdgeOne CLI 调用（makers deploy：上传已有静态产物到指定 Pages / Makers 项目）
# ⚠️ 子命令是 `makers`（`pages` 只是已废弃的别名）；
#    `-n` 项目名（不存在则创建，需为「直接上传」类型）、`-t` API Token。
#    产物已在流水线里构建完成，这里只做上传，不让 EdgeOne 再触发一次构建。
SITE_DEPLOY_CMD="npx -y edgeone@$EDGEONE_CLI_VERSION makers deploy $EDGEONE_DIST_DIR -n $EDGEONE_PROJECT_NAME -t \"\$EDGEONE_API_TOKEN\""

# 部署耗时（ISSUE #3）：首次要拉 edgeone CLI（npx -y），之后才是上传耗时
_deploy_t0=$(date +%s)
if [ -n "$SITE_ENGINE" ]; then
	echo ">>> [官网部署] 借节点容器引擎：$SITE_ENGINE（镜像 $SITE_NODE_IMAGE）"
	# 进容器之前先确保镜像在本地（显式 pull + 有限重试，ISSUE #174）：
	# 隐式拉取失败时只看到引擎级 ERR_BAD_RESPONSE，排障时无从下手。
	cnb_pull_image "$SITE_ENGINE" "$SITE_NODE_IMAGE" || {
		echo "❌ 工具链镜像不可用（拉取重试后仍失败）：$SITE_NODE_IMAGE" >&2
		echo "   · 这是**拉镜像**这一步失败（registry 502 / 连接重置），不是代码问题；" >&2
		echo "   · 明细见上方 [toolchain-image] 的输出；可用 CNB_IMAGE_PULL_RETRY 放大重试次数。" >&2
		exit 1
	}
	# shellcheck disable=SC2016  # 命令串需在容器内展开
	"$SITE_ENGINE" run --rm \
		-v "$PWD:/work" -w /work \
		-e CI=true \
		-e EDGEONE_API_TOKEN \
		-e "npm_config_registry=$NPM_REGISTRY" \
		"$SITE_NODE_IMAGE" sh -c "set -e; $SITE_DEPLOY_CMD"
else
	if ! command -v npx >/dev/null 2>&1; then
		echo "❌ 本地没有可用容器引擎，也没有 npx —— 无法部署官网" >&2
		echo "   处理：让官网线落到「宿主机直跑 + 装了 docker」的自托管节点，" >&2
		echo "        或给节点开启 useDocker（平台注入 node 后走就地执行）。" >&2
		exit 1
	fi
	echo ">>> [官网部署] 就地执行（node $(node -v)）"
	sh -c "set -e; $SITE_DEPLOY_CMD"
fi

echo ">>> 官网部署用时 $(( $(date +%s) - _deploy_t0 ))s"
echo ">>> 官网部署完成：$EDGEONE_PROJECT_NAME"
