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
#    SITE_DEPLOY_ALLOW_QUOTA_FAIL
#                           置 1 时「EdgeOne 侧配额/额度用尽」不判红，只告警跳过
#                           （默认不设 = 判红：官网是 push 线一等产物，假绿更难发现）
#
#  退出码契约（ISSUE #219）：
#    0   部署成功（站点已是本次产物，调用方可写回指纹基准）
#    75  额度类失败且已放过（**站点没更新**，调用方不许写回基准）
#    其他 真失败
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
SITE_NODE_IMAGE="${SITE_NODE_IMAGE:-docker.cnb.cool/liumou_site/docker/node:latest}"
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

# ------------------------------------------------------------
# 3. 执行部署，并按错误类型分流（ISSUE #192）
#
#  `Build count exceeds monthly limit` 这类报错来自 **EdgeOne 账号额度**，
#  与本次改动的代码 / 构建产物无关：重跑、改脚本都不会让它变绿，只能等到
#  下个计费周期，或在 EdgeOne 控制台升级套餐 / 调高额度。
#  此时把 CLI 的原始报错翻译成人话再说一遍，避免下一次还要翻日志猜。
# ------------------------------------------------------------
EDGEONE_QUOTA_PATTERN='exceeds monthly limit|monthly limit|quota exceeded|quota limit'

_run_deploy() {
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
}

set +e
_run_deploy 2>&1 | tee /tmp/edgeone-deploy.log
_deploy_rc=${PIPESTATUS[0]}
set -e

if [ "$_deploy_rc" -ne 0 ]; then
	# 退出码取 tee 之前的 CLI 退出码（PIPESTATUS[0]），tee 自己总是 0
	if grep -qiE "$EDGEONE_QUOTA_PATTERN" /tmp/edgeone-deploy.log; then
		echo "❌ 官网部署被 EdgeOne 账号额度拦下：$(grep -iE "$EDGEONE_QUOTA_PATTERN" /tmp/edgeone-deploy.log | tail -1)" >&2
		echo "   这不是代码 / 构建产物的问题 —— CLI 已上传成功，是 EdgeOne 侧拒绝创建部署。" >&2
		echo "   处理（三选一）：" >&2
		echo "     · 到 EdgeOne 控制台看 Pages 项目的用量与配额，等下个计费周期重置；" >&2
		echo "     · 升级套餐 / 提高「每月构建与部署次数」额度（额度按账号算，不按项目）；" >&2
		echo "     · 临时不拦 CI：给 website 流水线加 SITE_DEPLOY_ALLOW_QUOTA_FAIL=1，" >&2
		echo "       部署会告警跳过而不是判红（不推荐长期开，官网会静默停更）。" >&2
		# 退出码 75 = 「额度类失败，已按告警放过」的专用码（ISSUE #219）。
		# 调用方据此决定「要不要写回指纹基准」—— 绝不能只看 0：
		# 额度用尽时站点**没有更新**，基准写回等于宣布「这次的内容已经在线上」，
		# 等额度恢复后反而会被判「无改动」，官网从此停跟（ISSUE #196 同款事故）。
		if [ "${SITE_DEPLOY_ALLOW_QUOTA_FAIL:-0}" = "1" ]; then
			echo ">>> SITE_DEPLOY_ALLOW_QUOTA_FAIL=1 —— 额度类失败按告警处理，本次不判红" >&2
			exit 75
		fi
		exit 1
	fi
	echo "❌ 官网部署失败（edgeone CLI 退出码 $_deploy_rc），明细见上方输出" >&2
	exit "$_deploy_rc"
fi

echo ">>> 官网部署用时 $(( $(date +%s) - _deploy_t0 ))s"
echo ">>> 官网部署完成：$EDGEONE_PROJECT_NAME"
