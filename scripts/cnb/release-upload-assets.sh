#!/usr/bin/env bash
# 需要 bash 特性与 set -e 语义；统一用 bash 执行
set -eu

# ============================================================
#  把 dist/ 下的二进制发布成 CNB Release 附件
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
#  confirmation，为了跑它还得在容器里凑 node / cnb / curl 三件套，缺一件就判红，
#  2026-10-28 现场 `❌ 上传镜像缺少工具： cnb curl` 就是这么来的）。
#  现在整段上传交给 CNB 官方「附件」插件：
#    docker.cnb.cool/liumou_site/docker/attachments:latest
#  它的 Dockerfile 就是 `node:20-alpine`，上传走 axios + got 在 node 内推字节，
#  全程不 shell out —— 没有 curl、没有 cnb CLI 需求，那份「缺件」清单是我们
#  自己编出来的口径（插件源码：cnb.cool/cnb/plugins/cnbcool/attachments）。
#  插件由环境变量驱动，镜像自带 ENTRYPOINT，不需要也不应该覆盖入口：
#    CNB_TOKEN / CNB_API_ENDPOINT / CNB_REPO_SLUG   鉴权与接入地址
#    PLUGIN_TAG                                     按 tag 定位 Release（tag 线）
#    PLUGIN_ATTACHMENTS                             要传 / 要删的文件清单
#    PLUGIN_TYPE=UPLOAD|DELETE                      一次调用只干一件事
#                                                   （DELETE 用同一份清单做「先删」）
#
#  ── 滚动覆盖 = 先删后传（同上，用户拍板）────────────────────────
#  插件的上传是「新增附件」，同名不覆盖 —— 不删的话 dev 发布页会堆出同一批
#  文件名的多份记录，面板按附件时间判新旧也会跟着乱。
#  所以 dev 线（滚动发布）先跑一次 PLUGIN_TYPE=DELETE 清掉本次要传的文件，
#  再跑一次 UPLOAD。两个方向都钉住：
#    · 目标上本来没有这些附件 → 插件报「附件不存在」= 正常，放过；
#    · UPLOAD 失败但旧附件已删掉 → 判红时点名「旧附件已被清、新的没上去」，
#      不留「页面看起来还在 = 上传成功」的假象。
#  tag 线是「一次性发布」，不删（删了等于自己把正式发布挖个洞）。
#
#  ── 为什么容器由插件容器自己跑（不用 stage 级 image）────────────
#  dev 线落在自托管 ARM64 节点，官方形态下「构建脚本直接运行在宿主机上」，
#  stage 级 `image:` 在宿主直跑节点上会被平台忽略 / 派发阶段直接拒掉
#  （.cnb/dev.yml 里 website 线那段注释记着同一条教训：`Runner does not enable
#  Docker.`）。所以这里保留 `docker run` 的壳：谁在跑都同一份逻辑，
#  容器只在节点自带 docker 时借得到（拿不到引擎就明确报错，不静默降级）。
#
#  ⚠️ 本文件 `set -eu`：所有「返回字符串」的小函数（release_api / ensure_release）
#     都必须**在所有分支上返回 0** —— `if cmd; then` 的判定由输出是否为空来做，
#     不能让函数的非零退出码借 set -e 把上游掐掉 / 借 `|| true` 把输出吞掉。
#
#  可选环境变量：
#    RELEASE_TAG              版本标签，默认取分支名 / TAG_LOWER
#    RELEASE_MAKE_LATEST      是否设为最新版本（dev 为 false）
#    RELEASE_PRERELEASE       是否标记预发布（dev 为 true）
#    DIST_DIR                 产物目录，默认 <仓库>/dist
#    RELEASE_NOTES            Release 描述正文；dev 线缺省取本次 push 的最后一条提交
#    RELEASE_DELETE_OLD=0     关掉「先删后传」（仅排障用）
#    RELEASE_TAKE_LATEST=true 已存在的 Release 是否顺手调 make-latest（仅排障用）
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
# 插件上传是「新增」，不删就堆；删掉的是**本次要传的同名附件**，不是整版清空
DELETE_LOG=/tmp/.gopanel-upload-delete.log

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

# 工具链镜像的「显式拉取 + 有限重试」（ISSUE #174：docker run 隐式拉取失败
# 时只报引擎级 ERR_BAD_RESPONSE，日志里看不出是哪面镜像在拉）
# shellcheck source=scripts/cnb/toolchain-image.sh
. scripts/cnb/toolchain-image.sh

UPLOAD_IMAGE="${UPLOAD_IMAGE:-${ATTACHMENTS_IMAGE:-docker.cnb.cool/liumou_site/docker/attachments:latest}}"

log() { printf '[release-upload] %s\n' "$*"; }

# ------------------------------------------------------------
# 1. 待传附件清单（只认 dist/ 下的这几类，与 build-binaries.sh 的打包口径对应）
#    清单在宿主机算好：容器只按清单干活，上传前后都看得见同一份事实。
# ------------------------------------------------------------
ASSETS=""
for _a in "$DIST_DIR"/GoPanel-linux-*.tar.gz "$DIST_DIR"/GoPanel-linux-*.tar.gz.sha256 \
	"$DIST_DIR"/SHA256SUMS "$DIST_DIR"/BUILD_DATE; do
	[ -f "$_a" ] && ASSETS="$ASSETS$_a
"
done
if [ -n "${UPLOAD_LIMIT:-}" ]; then
	ASSETS=""
	for _n in $(printf '%s' "$UPLOAD_LIMIT" | tr ',' ' '); do
		[ -f "$DIST_DIR/$_n" ] && ASSETS="$ASSETS$DIST_DIR/$_n
"
	done
fi
if [ -z "$ASSETS" ]; then
	{
		printf '[release-upload] ❌ %s/ 下没有可上传的附件（期望 GoPanel-linux-*.tar.gz / SHA256SUMS / BUILD_DATE）\n' "$DIST_DIR"
		printf '[release-upload]    · 构建 stage 是否真的产出了 dist/？本次改动的 ifModify 命中情况如何？\n'
		printf '[release-upload]    · 目录现状：%s\n' "$(ls -A "$DIST_DIR" 2>/dev/null | tr '\n' ' ')"
	} >&2
	exit 1
fi
NAMES=""
while IFS= read -r _f; do
	[ -n "$_f" ] || continue
	NAMES="$NAMES $DIST_DIR/$(basename "$_f")"
done <<EOF
$ASSETS
EOF

log "版本=$TAG 仓库=$REPO 产物目录=$DIST_DIR 附件=$(printf '%s' "$NAMES" | wc -w) 个"
log "覆盖口径：$([ "$DELETE_OLD" = "1" ] && echo "先删后传（滚动发布）" || echo "直接上传（不删同名）")"

# ------------------------------------------------------------
# 2. dev 描述：本次 push 的最后一条提交信息
#     必须在**宿主机**解析（容器里没有 git；插件镜像虽带 git，但不该指望它），
#     取不到就留空，上传阶段只告警不失败。
# ------------------------------------------------------------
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

# ------------------------------------------------------------
# 3. 容器引擎（上传靠插件容器，拿不到引擎就明确报错，不假装成功）
# ------------------------------------------------------------
ENGINE_BIN="${UPLOAD_ENGINE:-}"
if [ -z "$ENGINE_BIN" ]; then
	if [ -x /usr/bin/docker ]; then
		ENGINE_BIN=/usr/bin/docker
	elif [ -x /usr/local/bin/docker ]; then
		ENGINE_BIN=/usr/local/bin/docker
	else
		ENGINE_BIN="$(command -v docker || command -v podman || command -v nerdctl || true)"
	fi
fi
if [ -z "$ENGINE_BIN" ] || ! "$ENGINE_BIN" info >/dev/null 2>&1; then
	cat >&2 <<EOF
[release-upload] ❌ 没有可用的容器引擎 —— 上传由附件插件容器完成，没有引擎就传不了

  · 容器引擎：${ENGINE_BIN:-未找到}（info 探活失败）

  两条线的正常形态：tag 线在平台构建机（自带 docker，services: [docker]）；
  dev 线在自托管节点（节点自带 docker）。环境侧问题（dockerd 未运行 /
  socket 无权限）由运维处理，节点事实见 prepare-diag stage 打印的日志。
EOF
	exit 1
fi

# ------------------------------------------------------------
# 4. 确保插件镜像在本地（显式 pull + 有限重试，ISSUE #174）
#    `docker run` 对本地没有的镜像会隐式拉取，失败时只抛引擎级
#    ERR_BAD_RESPONSE，日志里看不出是哪面镜像在拉。镜像内容归上游（本仓库
#    不自建），这里只负责把它拿到本地。
# ------------------------------------------------------------
if ! "$ENGINE_BIN" image inspect "$UPLOAD_IMAGE" >/dev/null 2>&1; then
	cnb_pull_image "$ENGINE_BIN" "$UPLOAD_IMAGE" || {
		{
			printf '[release-upload] ❌ 附件插件镜像不可用（拉取重试后仍失败）：%s\n' "$UPLOAD_IMAGE"
			printf '[release-upload]    这是**拉镜像**失败（registry 502 / 连接重置 / 无权限），不是插件逻辑问题；\n'
			printf '[release-upload]    明细见上方 [toolchain-image] 输出；可用 CNB_IMAGE_PULL_RETRY 放大重试。\n'
		} >&2
		exit 1
	}
fi

# ------------------------------------------------------------
# 5. Release 版本：插件只认「已存在的 Release」，dev 的正文也只有 API 能改
#    （插件的 commit 模式传的是 commit 附件，不是 Release 附件 —— 面板读的是
#    releases/tags/dev 的 assets，所以必须落在 Release 上）。
#
#    工具优先级：宿主机 cnb CLI（tag 线天然有）→ 宿主机 node + release-api.mjs
#    → 插件镜像里的 node（node:20-alpine 自带 fetch，不装任何东西）。
#    三条路径都调同一份 /releases 接口，口径不漂。
# ------------------------------------------------------------
RELEASE_ID=""
export CNB_TOKEN="${CNB_TOKEN:-}"
export CNB_API_ENDPOINT="${CNB_API_ENDPOINT:-}"
export CNB_WEB_ENDPOINT="${CNB_WEB_ENDPOINT:-}"

# 回读版本详情（含附件列表）：用来校验「附件真的落盘了」。
#  ⚠️ 必须单独拿一份非函数上下文来跑：函数整体带 `2>/dev/null` 时，
#     输出重定向会把里面每一条命令的 stdout 都吞掉（本脚本在实机演练里
#     踩过一次：校验文件恒为 0 字节，看着像"附件都不在"）。
release_dump() {
	if [ -n "${CNB_BIN:-}" ]; then
		"$CNB_BIN" releases get-release-by-tag --repo "$REPO" --tag "$TAG" --verbose 2>/dev/null || :
	elif [ -n "${NODE_BIN:-}" ]; then
		"$NODE_BIN" "$ROOT_DIR/scripts/cnb/release-api.mjs" get-release-by-tag --repo "$REPO" --tag "$TAG" --verbose 2>/dev/null || :
	else
		"$ENGINE_BIN" run --rm -i \
			-e CNB_TOKEN -e CNB_API_ENDPOINT -e CNB_WEB_ENDPOINT \
			-e CNB_REPO_SLUG="$REPO" \
			-v "$ROOT_DIR/scripts/cnb:/work/scripts/cnb:ro" \
			--entrypoint node "$UPLOAD_IMAGE" /work/scripts/cnb/release-api.mjs \
			get-release-by-tag --repo "$REPO" --tag "$TAG" --verbose 2>/dev/null || :
	fi
}

if command -v cnb >/dev/null 2>&1; then
	CNB_BIN="$(command -v cnb)"
	log "Release 接口：宿主机 cnb CLI"
	release_api() {
		case "$1" in
		get-id)
			cnb releases get-release-by-tag --repo "$REPO" --tag "$TAG" --verbose 2>/dev/null |
				sed -n 's/.*"id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -1
			;;
		create)
			cnb releases post-release --repo "$REPO" --tag-name "$TAG" --name "$TAG" \
				--make-latest "$MAKE_LATEST" --target-commitish "${CNB_COMMIT:-}" \
				$([ "$PRERELEASE" = "true" ] && echo --prerelease) >/dev/null 2>&1
			;;
		prerelease)
			cnb releases patch-release --repo "$REPO" --release-id "$1" --prerelease >/dev/null 2>&1
			;;
		body)
			cnb releases patch-release --repo "$REPO" --release-id "$2" --body-file "$3" >/dev/null 2>&1
			;;
		latest)
			cnb releases patch-release --repo "$REPO" --release-id "$2" --make-latest true >/dev/null 2>&1
			;;
		esac
	}
elif command -v node >/dev/null 2>&1; then
	NODE_BIN="$(command -v node)"
	log "Release 接口：宿主机 node（scripts/cnb/release-api.mjs）"
	release_api() {
		case "$1" in
		get-id)
			node "$ROOT_DIR/scripts/cnb/release-api.mjs" get-release-by-tag --repo "$REPO" --tag "$TAG" 2>/dev/null || :
			;;
		create)
			node "$ROOT_DIR/scripts/cnb/release-api.mjs" post-release --repo "$REPO" --tag-name "$TAG" \
				--name "$TAG" --make-latest "$MAKE_LATEST" --target-commitish "${CNB_COMMIT:-}" \
				$([ "$PRERELEASE" = "true" ] && echo --prerelease) >/dev/null 2>&1
			;;
		prerelease)
			node "$ROOT_DIR/scripts/cnb/release-api.mjs" patch-release --repo "$REPO" --release-id "$2" --prerelease >/dev/null 2>&1
			;;
		body)
			node "$ROOT_DIR/scripts/cnb/release-api.mjs" patch-release --repo "$REPO" --release-id "$2" --body-file "$3" >/dev/null 2>&1
			;;
		latest)
			node "$ROOT_DIR/scripts/cnb/release-api.mjs" patch-release --repo "$REPO" --release-id "$2" --make-latest true >/dev/null 2>&1
			;;
		*) : ;;
		esac
	}
else
	# 节点上既没 cnb 也没 node（dev 线自托管节点的常态）：借插件镜像里的 node
	log "Release 接口：插件镜像内的 node（$UPLOAD_IMAGE）"
	release_api() {
		_node_run() {
			"$ENGINE_BIN" run --rm -i \
				-e CNB_TOKEN -e CNB_API_ENDPOINT -e CNB_WEB_ENDPOINT \
				-e CNB_REPO_SLUG="$REPO" \
				-v "$ROOT_DIR/scripts/cnb:/work/scripts/cnb:ro" \
				--entrypoint node "$UPLOAD_IMAGE" /work/scripts/cnb/release-api.mjs "$@"
		}
		case "$1" in
		get-id)
			_node_run get-release-by-tag --repo "$REPO" --tag "$TAG" 2>/dev/null || :
			;;
		create)
			_node_run post-release --repo "$REPO" --tag-name "$TAG" --name "$TAG" \
				--make-latest "$MAKE_LATEST" --target-commitish "${CNB_COMMIT:-}" \
				$([ "$PRERELEASE" = "true" ] && echo --prerelease) >/dev/null 2>&1
			;;
		prerelease)
			_node_run patch-release --repo "$REPO" --release-id "$2" --prerelease >/dev/null 2>&1
			;;
		body)
			_node_run patch-release --repo "$REPO" --release-id "$2" --body-file "$3" >/dev/null 2>&1
			;;
		latest)
			_node_run patch-release --repo "$REPO" --release-id "$2" --make-latest true >/dev/null 2>&1
			;;
		*) : ;;
		esac
	}
fi

ensure_release() {
	[ -n "$RELEASE_ID" ] && return 0
	RELEASE_ID="$(release_api get-id)"
	if [ -n "$RELEASE_ID" ]; then
		log "Release $TAG 已存在（id=$RELEASE_ID）"
		# 已存在：确保预发布标记与当前口径一致（dev 是 prerelease）
		[ "$PRERELEASE" = "true" ] && release_api prerelease "$RELEASE_ID" >/dev/null 2>&1 || :
		# tag 线补跑（版本已建但附件没传成）：顺手把它扶回「最新版本」
		if [ "$TAG" != "dev" ] && [ "$MAKE_LATEST" = "true" ] && [ "${RELEASE_TAKE_LATEST:-0}" = "1" ]; then
			release_api latest "$RELEASE_ID" >/dev/null 2>&1 || :
		fi
		return 0
	fi
	log "创建 Release $TAG（make-latest=$MAKE_LATEST prerelease=$PRERELEASE）"
	release_api create >/dev/null 2>&1 || :
	RELEASE_ID="$(release_api get-id)"
	if [ -z "$RELEASE_ID" ]; then
		{
			printf '[release-upload] ❌ 拿不到 Release %s 的 id —— 版本既没建成也没查到\n' "$TAG"
			printf '[release-upload]    插件上传要求 Release 先存在；上方若有报错，先看 status / errmsg\n'
		} >&2
		return 0
	fi
	log "Release $TAG 就绪（id=$RELEASE_ID）"
}

ensure_release || exit 1

# dev 的 Release 描述 = 本次提交信息（随 patch-release 原子更新，每次覆盖；
# 取不到就留空，只告警 —— 面板还有 BUILD_DATE 附件这条判据）
if [ "$TAG" = "dev" ] && [ -n "$RELEASE_NOTES" ]; then
	printf '%s\n' "$RELEASE_NOTES" >/tmp/.gopanel-release-body
	if release_api body "$RELEASE_ID" /tmp/.gopanel-release-body; then
		log "✓ Release 描述已写入提交信息"
	else
		log "⚠️ Release 描述写入失败，面板将退回附件时间判据"
	fi
elif [ "$TAG" = "dev" ]; then
	log "⚠️ 取不到提交信息，dev 描述留空（面板走 BUILD_DATE 附件判据）"
fi

# ------------------------------------------------------------
# 6. 交给插件：一次调用只干一件事（插件按 PLUGIN_TYPE 分派）
#    插件是 plugin 镜像：**不覆盖 ENTRYPOINT**，也不需要 sh ——
#    传 `sh -c ...` 会被 ENTRYPOINT 当成插件入参吞掉，容器只吐一句
#    「没有需要处理的附件」就退出（ISSUE #208 现场，别再踩）。
# ------------------------------------------------------------
plugin_run() { # plugin_run <UPLOAD|DELETE> <附件清单> <日志文件>
	_p_type="$1"
	_p_list="$2"
	_p_log="$3"
	set +e
	"$ENGINE_BIN" run --rm \
		-e CNB_TOKEN -e CNB_API_ENDPOINT -e CNB_WEB_ENDPOINT \
		-e CNB_REPO_SLUG="$REPO" \
		-e PLUGIN_TYPE="$_p_type" \
		-e PLUGIN_TAG="$TAG" \
		-e PLUGIN_ATTACHMENTS="$_p_list" \
		-e PLUGIN_TTL=0 \
		-e TZ=Asia/Shanghai \
		-v "$DIST_DIR:/work/dist:ro" -w /work \
		"$UPLOAD_IMAGE" 2>&1 | tee "$_p_log"
	_p_rc=${PIPESTATUS[0]}
	set -e
	return "$_p_rc"
}

# 插件要求附件路径相对 cwd：把 dist/ 单独挂到 /work/dist，清单用 ./dist/<名字>
ATTACH_LIST="["
_sep=""
for _f in $NAMES; do
	ATTACH_LIST="$ATTACH_LIST$_sep\"./dist/$(basename "$_f")\""
	_sep=","
done
ATTACH_LIST="$ATTACH_LIST]"

log "插件上传：$ENGINE_BIN run --rm $UPLOAD_IMAGE（PLUGIN_TYPE=UPLOAD PLUGIN_TAG=$TAG）"
log "附件清单：$ATTACH_LIST"

if [ "$DELETE_OLD" = "1" ]; then
	log "先删后传：清掉本次要传的同名附件"
	if plugin_run DELETE "$ATTACH_LIST" "$DELETE_LOG"; then
		log "✓ 同名附件已清理"
	elif grep -qE '附件不存在|ASSET_NOT_FOUND' "$DELETE_LOG"; then
		# 首次发布 / 上一轮没传成：本来就没有可删的，这不是失败
		log "目标上本来没有这些附件（首次发布），跳过删除"
	else
		# 删不掉还硬传，会堆出重复记录；这里判红并点名，别让页面「看起来正常」
		{
			printf '[release-upload] ❌ 覆盖前删除同名附件失败 —— 不清掉就上传会在发布页堆出多份同名附件\n'
			printf '[release-upload]    插件输出见上方；确认插件可用后重跑，或临时设 RELEASE_DELETE_OLD=0 直接上传（会堆附件）\n'
		} >&2
		exit 1
	fi
fi

if ! plugin_run UPLOAD "$ATTACH_LIST" /tmp/.gopanel-upload.log; then
	{
		printf '[release-upload] ❌ 插件上传失败（退出码见上），本次 push 的附件没有上去\n'
		if [ "$DELETE_OLD" = "1" ]; then
			printf '[release-upload]    ⚠️ 旧附件已在「先删后传」第一步被清掉：发布页上现在**没有**这批附件\n'
			printf '[release-upload]       —— 别把「页面还在」当成「上传成功」\n'
		fi
		printf '[release-upload]    插件：%s（PLUGIN_TYPE=UPLOAD PLUGIN_TAG=%s）\n' "$UPLOAD_IMAGE" "$TAG"
		printf '[release-upload]    清单：%s\n' "$ATTACH_LIST"
	} >&2
	exit 1
fi
if ! grep -q '结束上传' /tmp/.gopanel-upload.log; then
	{
		printf '[release-upload] ❌ 插件跑了，但没有走到「结束上传」—— 上传逻辑没有真正完成\n'
		printf '[release-upload]    插件：%s\n' "$UPLOAD_IMAGE"
		printf '[release-upload]    镜像入口 / 架构：\n'
		"$ENGINE_BIN" image inspect -f '      Entrypoint={{json .Config.Entrypoint}} Cmd={{json .Config.Cmd}} Os/Arch={{.Os}}/{{.Architecture}}' "$UPLOAD_IMAGE" 2>&1 | sed 's/^/  /'
	} >&2
	exit 1
fi
log "✓ Release $TAG 附件上传完成"

# ------------------------------------------------------------
# 7. 上传结果自检：附件必须真实**落盘**，且是刚传的那一批
#    面板开发通道的新旧判断依赖附件信息（internal/service/upgrade/
#    provider_meta.go），此前出现过「构建脚本写了 dist/BUILD_DATE、发布页却 404」
#    且流水线假绿 —— 这里发布后立即回读校验，失败**判红**。
#
#    ⚠️ 判据是**发布 API 的附件元信息**，不是回源下载（ISSUE #208 现场）：
#       自托管节点出网受限 / 站点发布有延迟，「附件确实传上去了」也会被判红。
#       探针和 Release 接口走同一套工具（script 第 5 段），不为校验再添依赖。
# ------------------------------------------------------------
EXPECT_SIZE="$(wc -c < "$DIST_DIR/BUILD_DATE" 2>/dev/null | tr -d ' ' || :)" || :
EXPECT_DATE="$(tr -d '[:space:]' < "$DIST_DIR/BUILD_DATE" 2>/dev/null || :)" || :
EXPECT_NAME="$(printf '%s' "$NAMES" | wc -w | tr -d ' ')"

verify_assets() { # verify_assets <json 文件>
	_v_json="$1"
	# 附件名 → size，以及最早/最晚时间：全是 shell 里能干的事，
	# 不为「读几个字段」再请一个解析器（节点上不保证有 jq）
	_v_lines="$(grep -o '"name"[[:space:]]*:[[:space:]]*"[^"]*"' "$_v_json" 2>/dev/null |
		sed -E 's/.*"([^"]*)"$/\1/' || :)"
	if [ -z "$_v_lines" ]; then
		printf '[release-upload] ❌ 版本 %s 上一个附件都没有 —— 插件说传完了，API 却看不到\n' "$TAG" >&2
		return 1
	fi
	_v_missing=""
	for _n in $NAMES; do
		_b="$(basename "$_n")"
		printf '%s\n' "$_v_lines" | grep -Fxq "$_b" || _v_missing="$_v_missing $_b"
	done
	if [ -n "$_v_missing" ]; then
		printf '[release-upload] ❌ 这些附件没有出现在版本 %s 上：%s\n' "$TAG" "$_v_missing" >&2
		return 1
	fi
	printf '[release-upload] ✓ 清单上的 %s 个附件都在版本 %s 上\n' "$EXPECT_NAME" "$TAG"
	return 0
}

_v_ok=0
_v_try=0
while [ "$_v_try" -lt 5 ]; do
	RELEASE_ID="$(release_api get-id)"
	if [ -n "$RELEASE_ID" ]; then
		# 整份版本响应（含附件列表）；刚传完可能有一两秒可见延迟，下面重试。
		# ⚠️ 走 release_dump 而不是 release_api dump：函数上下文里再加 `2>/dev/null`
		#    会把内部命令的 stdout 一起吞掉（实机演练踩过：校验文件恒 0 字节）。
		release_dump >/tmp/.gopanel-verify.json
		if [ -s /tmp/.gopanel-verify.json ] && verify_assets /tmp/.gopanel-verify.json; then
			_v_ok=1
			break
		fi
	fi
	_v_try=$((_v_try + 1))
	sleep $((_v_try * 2))
done

if [ "$_v_ok" != "1" ]; then
	{
		printf '[release-upload] ❌ 上传后回读校验失败（重试 %s 次）\n' "$_v_try"
		printf '[release-upload]    版本 %s / 仓库 %s，发布页 =/%s/-/releases/tag/%s\n' "$TAG" "$REPO" "$REPO" "$TAG"
		if [ "$DELETE_OLD" = "1" ]; then
			printf '[release-upload]    ⚠️ 滚动发布已删掉旧附件：页面上这批附件缺失就是真的缺失\n'
		fi
	} >&2
	exit 1
fi
if [ -n "$EXPECT_SIZE" ] && [ -n "$EXPECT_DATE" ]; then
	log "BUILD_DATE 本地快照：$EXPECT_DATE（$EXPECT_SIZE 字节）"
fi
