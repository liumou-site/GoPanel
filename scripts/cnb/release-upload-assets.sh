#!/usr/bin/env bash
# 需要 bash 特性与 set -e 语义；统一用 bash 执行
set -eu

# ============================================================
#  把 dist/ 下的二进制发布成 CNB Release 附件（本仓库的「积木」层）
#
#  被两处调用：
#    · .cnb/release-stages.yml 的 upload-release-assets stage（tag 发布，TAG=tag 名）
#    · scripts/cnb/dev-binary-publish.sh（master push，TAG=dev，dev 滚动覆盖）
#
#  附件名 = install.sh 拼接的下载文件名：
#    GoPanel-linux-<arch>.tar.gz / GoPanel-linux-<arch>.tar.gz.sha256 / SHA256SUMS / BUILD_DATE
#
#  ── 上传这件事交给官方插件容器（2026-10-28 用户拍板，ISSUE #212）──────
#  用户原话：「上传交给插件容器，不要自己搞」。
#  所以这里**不再自己拼 API**（旧写法是 cnb CLI 取预签名地址 + curl PUT +
#  confirmation，为了跑它还得在容器里凑 node / cnb / curl 三件套，缺一件就判红）。
#
#  ── 本文件现在只做「本仓库专属」的三件事 ─────────────────────
#  插件怎么调（建版本 / 先删后传 / 回读校验 / 工具降级）已经抽成公共积木
#  `scripts/cnb/release-plugin.sh`（同目录，2026-10-28）。抽出来的理由很实在：
#  同一段上传逻辑在本仓库内已出现过三个版本（本地拼 API / 缺件就补 / 交插件），
#  每次返工都要在三处里找真身 —— 一个可复用的入口比三份「差不多」的脚本可靠。
#  于是这里只剩：
#    ① 清单怎么算（dist/ 下哪几个文件算产物）；
#    ② 版本语义（tag 线正式 / dev 线滚动覆盖、预发布、最新版本）；
#    ③ dev 的描述取本次提交信息（宿主机有 git，容器里没有）。
#  「怎么传上去」全部交给积木，本文件不再出现 PLUGIN_* 与 docker run 的细节。
#
#  可选环境变量：
#    RELEASE_TAG              版本标签，默认取分支名 / TAG_LOWER
#    RELEASE_MAKE_LATEST      是否设为最新版本（dev 为 false）
#    RELEASE_PRERELEASE       是否标记预发布（dev 为 true）
#    DIST_DIR                 产物目录，默认 <仓库>/dist
#    RELEASE_NOTES            Release 描述正文；dev 线缺省取本次 push 的最后一条提交
#    RELEASE_DELETE_OLD=0     关掉「先删后传」（仅排障用）
#    UPLOAD_LIMIT             只处理指定附件（逗号分隔的文件名，仅排障用）
#    UPLOAD_ENGINE            显式指定容器引擎（跳过自动探测，仅排障用）
#    UPLOAD_IMAGE             覆盖插件镜像，默认 ATTACHMENTS_IMAGE（image-env.sh）
#
#  ── dev 描述 = 最后一次提交信息（2026-10-03）──────────────────
#  此前 dev 覆盖式发布的描述只写一行 `build-date: <RFC3339>`：它是面板开发通道
#  的机器可读判据（见 internal/service/upgrade/provider_meta.go），但对**看发布页
#  的人**毫无信息量，面板「更新内容」里也只有这行时间戳。
#  现在描述改为本次 push 的最后一条提交信息（人可读），构建时间仍然只走
#  BUILD_DATE 附件（面板的第一判据，且发布后有回读自检），机器判据不受影响。
# ============================================================

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

# 只认工作区里的产物（**不要**用 `docker run -v "$PWD:/work"` 这类相对路径：
# 被 docker 包一层后 `$PWD` 已经是容器内路径，宿主机找不到它会静默建一个空目录
# 挂进去 —— dist/ 就这样"消失"了。ISSUE #208 把它钉成事实。
DIST_DIR="${DIST_DIR:-$ROOT_DIR/dist}"
# TAG 默认取分支名（tag 发布线）；dev 线经 RELEASE_TAG 覆盖为 dev
# ⚠️ tag 发布线要把 tag 名小写化（Release 附件名不允许大写，
#    见 scripts/cnb/release-prepare.sh 的 TAG_LOWER）
TAG="${RELEASE_TAG:-${TAG_LOWER:-${CNB_BRANCH:?CNB_BRANCH 未设置}}}"
REPO="${CNB_REPO_SLUG:?CNB_REPO_SLUG 未设置}"
# 是否设为「最新版本」：正式发布 true，dev 滚动发布为 false（latest 仍是正式版）
MAKE_LATEST="${RELEASE_MAKE_LATEST:-true}"
# 是否标记为预发布：dev 为 true，稳定通道用户不会被提示升级
PRERELEASE="${RELEASE_PRERELEASE:-false}"
# 滚动覆盖口径：dev 线先删后传（本次要传的文件全部先清掉再传）
if [ "$TAG" = "dev" ]; then
	DELETE_OLD="${RELEASE_DELETE_OLD:-1}"
else
	DELETE_OLD=0
fi

if [ ! -d "$DIST_DIR" ]; then
	printf '[release-upload] ❌ 找不到产物目录 %s —— 构建 stage 是否真的产出了 dist/？\n' "$DIST_DIR" >&2
	exit 1
fi

# 静默 source：日志重点是上传进度，中间不插镜像播报
if [ -f scripts/cnb/mirror-env.sh ]; then
	CNB_MIRROR_QUIET=1
	export CNB_MIRROR_QUIET
	# shellcheck disable=SC1091
	. scripts/cnb/mirror-env.sh
fi
# 镜像地址唯一来源（提供 ATTACHMENTS_IMAGE = 官方附件插件镜像的同步镜像）
if [ -f scripts/cnb/image-env.sh ]; then
	CNB_IMAGE_QUIET=1
	export CNB_IMAGE_QUIET
	# shellcheck disable=SC1091
	. scripts/cnb/image-env.sh
fi
# 上传积木（建版本 / 先删后传 / 回读校验 / 工具降级都在里面）
# shellcheck source=scripts/cnb/release-plugin.sh
. scripts/cnb/release-plugin.sh

log() { printf '[release-upload] %s\n' "$*"; }

# ------------------------------------------------------------
# 1. 待传附件清单（只认 dist/ 下的这几类，与 build-binaries.sh 的打包口径对应）
#    清单在宿主机算好：容器只按清单干活，上传前后都看得见同一份事实。
# ------------------------------------------------------------
ASSETS=()
for _a in "$DIST_DIR"/GoPanel-linux-*.tar.gz "$DIST_DIR"/GoPanel-linux-*.tar.gz.sha256 \
	"$DIST_DIR"/SHA256SUMS "$DIST_DIR"/BUILD_DATE; do
	[ -f "$_a" ] && ASSETS+=("$_a")
done
if [ -n "${UPLOAD_LIMIT:-}" ]; then
	ASSETS=()
	for _n in $(printf '%s' "$UPLOAD_LIMIT" | tr ',' ' '); do
		[ -f "$DIST_DIR/$_n" ] && ASSETS+=("$DIST_DIR/$_n")
	done
fi
if [ "${#ASSETS[@]}" -eq 0 ]; then
	{
		printf '[release-upload] ❌ %s/ 下没有可上传的附件（期望 GoPanel-linux-*.tar.gz / SHA256SUMS / BUILD_DATE）\n' "$DIST_DIR"
		printf '[release-upload]    · 构建 stage 是否真的产出了 dist/？本次改动的 ifModify 命中情况如何？\n'
		printf '[release-upload]    · 目录现状：%s\n' "$(ls -A "$DIST_DIR" 2>/dev/null | tr '\n' ' ')"
	} >&2
	exit 1
fi

log "版本=$TAG 仓库=$REPO 产物目录=$DIST_DIR 附件=${#ASSETS[@]} 个"
log "覆盖口径：$([ "$DELETE_OLD" = "1" ] && echo "先删后传（滚动发布）" || echo "直接上传（不删同名）")"

# ------------------------------------------------------------
# 2. dev 描述：本次 push 的最后一条提交信息
#     必须在**宿主机**解析（容器里没有 git；插件镜像虽带 git，但不该指望它），
#     取不到就留空，上传阶段只告警不失败。
# ------------------------------------------------------------
NOTES_FILE=""
RELEASE_NOTES="${RELEASE_NOTES:-}"
if [ "$TAG" = "dev" ] && [ -z "$RELEASE_NOTES" ]; then
	NOTES_COMMIT="${CNB_COMMIT:-HEAD}"
	NOTES_RAW=""
	if command -v git >/dev/null 2>&1; then
		NOTES_RAW="$(git -C "$ROOT_DIR" log -1 --no-color --format=%B "$NOTES_COMMIT" 2>/dev/null || true)"
		if [ -z "$NOTES_RAW" ]; then
			# 注入的 CNB_COMMIT 不在本地克隆里（浅克隆 / 强制推送），退回 HEAD
			NOTES_RAW="$(git -C "$ROOT_DIR" log -1 --no-color --format=%B 2>/dev/null || true)"
			NOTES_COMMIT="HEAD"
		fi
	else
		log "⚠️ 宿主机没有 git，dev 描述取不到提交信息"
	fi
	if [ -n "$NOTES_RAW" ]; then
		# 提交信息可能很长（AI 写的正文动辄上百行）：只取前 20 行并去掉尾部空行，
		# 免得把发布页和面板「更新内容」撑成一大段；超长时补一行截断提示。
		NOTES_LINES="$(printf '%s\n' "$NOTES_RAW" | awk 'END{print NR}')"
		NOTES_HEAD="$(printf '%s\n' "$NOTES_RAW" | awk 'NR<=20' \
			| awk '{l[NR]=$0} END{n=NR; while(n>0 && l[n] ~ /^[[:space:]]*$/) n--; for(i=1;i<=n;i++) print l[i]}')"
		if [ "$NOTES_LINES" -gt 20 ]; then
			RELEASE_NOTES="$NOTES_HEAD
…（提交信息共 $NOTES_LINES 行，已截断，完整内容见提交 $NOTES_COMMIT）"
		else
			RELEASE_NOTES="$NOTES_HEAD"
		fi
		log "dev 描述取自提交 $NOTES_COMMIT：$(printf '%s' "$RELEASE_NOTES" | head -n 1)"
	fi
fi
if [ "$TAG" = "dev" ] && [ -z "$RELEASE_NOTES" ]; then
	log "⚠️ 取不到提交信息，dev 描述留空（面板走 BUILD_DATE 附件判据）"
fi

# ------------------------------------------------------------
# 3. 交给积木：建/取版本 →（dev 先删）→ 插件上传 → 回读校验
#    dev 用 pre（预发布通道），tag 线用 stable —— 与面板的两个通道一一对应。
# ------------------------------------------------------------
_KIND="stable"
[ "$PRERELEASE" = "true" ] && _KIND="pre"

_UPLOAD_ARGS=(
	--release-tag "$TAG"
	--repo "$REPO"
	--release-name "$TAG"
	--kind "$_KIND"
	--make-latest "$MAKE_LATEST"
	--delete-old "$DELETE_OLD"
	--workdir "$DIST_DIR"
)
[ -n "$RELEASE_NOTES" ] && _UPLOAD_ARGS+=(--release-notes "$RELEASE_NOTES")
[ -n "${UPLOAD_IMAGE:-}" ] && _UPLOAD_ARGS+=(--image "$UPLOAD_IMAGE")
[ -n "${UPLOAD_ENGINE:-}" ] && _UPLOAD_ARGS+=(--engine "$UPLOAD_ENGINE")

release_plugin_publish "${_UPLOAD_ARGS[@]}" -- "${ASSETS[@]}" || exit 1

# ------------------------------------------------------------
# 4. 落一行本地快照：BUILD_DATE 是面板开发通道的第一判据，
#    记录它在本次产物里是什么，排障时先看这行对得上不对得上。
# ------------------------------------------------------------
EXPECT_SIZE="$(wc -c < "$DIST_DIR/BUILD_DATE" 2>/dev/null | tr -d ' ' || :)" || :
EXPECT_DATE="$(tr -d '[:space:]' < "$DIST_DIR/BUILD_DATE" 2>/dev/null || :)" || :
if [ -n "$EXPECT_SIZE" ] && [ -n "$EXPECT_DATE" ]; then
	log "BUILD_DATE 本地快照：$EXPECT_DATE（$EXPECT_SIZE 字节）"
fi
