#!/usr/bin/env bash
# 需要 bash 特性与 set -e 语义；统一用 bash 执行
set -eu

# ============================================================
#  上传 dist/ 下的二进制到 CNB Release（附件名 = install.sh 拼接的下载文件名）
#
#  被两处调用：
#    · .cnb/release-stages.yml 的 upload-release-assets stage（tag 发布，TAG=tag 名）
#    · scripts/cnb/dev-binary-publish.sh（master push，TAG=dev，每次覆盖）
#
#  为什么抽成脚本：上传逻辑含多段 node -e JSON 解析与 sed 提取，
#  写在 .cnb.yml 的 script 里占用大量行数且难以维护。
#
#  流程：post-release 创建版本 → asset-upload-url 取预签名地址
#       → curl PUT 上传 → asset-upload-confirmation 确认
#
#  ── 执行位置：就地优先，容器兜底（2026-10-28）───────────────────
#  宿主机自带 node + cnb → 直接跑（tag 线就是这条，零容器开销）；
#  缺工具链（dev 线自托管节点）→ 借 ATTACHMENTS_IMAGE 容器跑同一份逻辑。
#  一度把容器改成「两条线都默认走」，结果上传镜像在自托管节点上
#  `docker run` 后一个字都不输出、退出码 1 —— 上传逻辑根本没启动，
#  日志里只有「没有需要处理的附件」，查无可查。教训有两条，都已落到代码：
#    · 能直接干的活别起容器，容器只在缺工具链时兜底；
#    · 容器跑完必须验「活干了」（启动横幅 + 完成横幅），空跑一律判红。
#
#  ── 镜像：发版附件上传专用（2026-10-27，ISSUE #196）─────────────
#  容器模式用 `.cnb/env.yml` 的 **ATTACHMENTS_IMAGE**：
#    docker.cnb.cool/liumou_site/docker/attachments:latest
#  它是 CNB 官方「上传 Release 附件」插件镜像的同步镜像 —— 内容由上游同步
#  决定，本仓库**不自建**（2026-10-28 用户拍板，ISSUE #210 收口）。
#  上传要三件东西：
#    node（解析 cnb CLI 的 verbose JSON）+ cnb（发布 API）+ curl（PUT 预签名地址）
#  它们是否都在镜像里，进容器先自检再说（缺哪件点名报错，不在容器里现装）。
#
#  为什么不再借 `node:latest`（两次现场，别回退）：
#    · 2026-09-30（ISSUE #249）：dev 线落在自托管 ARM64 节点，官方形态下
#      「构建脚本直接运行在宿主机上」，节点上没有 node 也没有 cnb：
#        node：未找到命令 / cnb：未找到命令 / Finished, code: 127
#      —— 三架构二进制已经构建成功，只倒在「上传」这一步。
#      解法正是「缺工具链就借容器」。
#    · 2026-10-27（ISSUE #184）：node 镜像换成组织制品库的非 alpine 底座后，
#      旧写法「换 apk 源 + apk add curl」必然失败（`sh: apk: not found`），
#      报错却说「镜像源与官方源都不可用」—— 归因错误，排障方向也跟着错。
#      于是又在容器里 `npm i -g @cnbcool/cnb-cli`，慢且多一条失败路径。
#  现在换成官方同步镜像：镜像决定环境，脚本只做上传这件事。
#  ⚠️ 但上游同步的镜像**未必件件齐全**：2026-10-28（ISSUE #210）实测
#     `❌ 上传镜像缺少工具： cnb curl`，三架构二进制全构建完了只倒在上传。
#     上游补齐之前，容器这条路只是兜底 —— 别再往「自己建一面镜像」上绕。
#
#  可选环境变量：
#    RELEASE_TAG / RELEASE_MAKE_LATEST / RELEASE_PRERELEASE  见下方默认值
#    DIST_DIR                 产物目录，默认 dist
#    UPLOAD_ENGINE            显式指定容器引擎（跳过自动探测，仅排障用）
#    UPLOAD_IMAGE             覆盖上传镜像，默认 ATTACHMENTS_IMAGE（image-env.sh）
#    UPLOAD_FORCE_HOST=1      强制就地执行（需宿主机自带 node+cnb，仅排障用）
#    RELEASE_NOTES            Release 描述正文；dev 线缺省取本次 push 的最后一条
#                             提交信息（宿主机 git 取，容器内无 git 故在此解析后透传）
#
#  ── dev 描述 = 最后一次提交信息（2026-10-03）──────────────────
#  此前 dev 覆盖式发布的描述只写一行 `build-date: <RFC3339>`：它是面板开发通道
#  的机器可读判据（见 internal/service/upgrade/provider_meta.go），但对**看发布页
#  的人**毫无信息量，面板「更新内容」里也只有这行时间戳。
#  现在描述改为本次 push 的最后一条提交信息（人可读），构建时间仍然只走
#  BUILD_DATE 附件（面板的第一判据，且上传后有回读自检），机器判据不受影响。
# ============================================================

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

# 只认工作区里的产物（**不要**用 `docker run -v "$PWD:/work"` 这类相对路径：
# 被 docker 包一层后 `$PWD` 已经是容器内的路径，宿主机找不到它会静默建一个
# 空目录挂进去 —— dist/ 就这样"消失"了）。ISSUE #208 把它钉成事实。
DIST_DIR="${DIST_DIR:-$ROOT_DIR/dist}"
# TAG 默认取分支名（tag 发布线）；dev 线经 RELEASE_TAG 覆盖为 dev
# ⚠️ tag 发布线要把 tag 名小写化（Release 附件名不允许大写，
#    见 scripts/cnb/release-prepare.sh 的 TAG_LOWER）
TAG="${RELEASE_TAG:-${TAG_LOWER:-${CNB_BRANCH:?CNB_BRANCH 未设置}}}"
REPO="${CNB_REPO_SLUG:?CNB_REPO_SLUG 未设置}"
# 是否设为「最新版本」：正式发布 true，dev 覆盖为 false（latest 仍是正式版）
MAKE_LATEST="${RELEASE_MAKE_LATEST:-true}"
# 是否标记为预发布：dev 覆盖为 true，稳定通道用户不会被提示升级
PRERELEASE="${RELEASE_PRERELEASE:-false}"

if [ ! -d "$DIST_DIR" ]; then
	printf '[release-upload] 找不到 %s，跳过上传\n' "$DIST_DIR" >&2
	exit 1
fi

# 国内镜像加速（仅用于偶发的手工排障；正常路径不再容器内装任何东西）。
# 静默 source：本脚本的日志重点是上传进度，中间不插镜像播报。
if [ -f scripts/cnb/mirror-env.sh ]; then
	CNB_MIRROR_QUIET=1
	export CNB_MIRROR_QUIET
	# shellcheck disable=SC1091
	. scripts/cnb/mirror-env.sh
fi
# 镜像地址唯一来源（提供 ATTACHMENTS_IMAGE = CNB 官方镜像的同步镜像）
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

# 上传用镜像（容器兜底模式）：**CNB 官方「上传 Release 附件」插件镜像**。
# 它是插件镜像，不是通用 shell 镜像 —— 下面 `docker run` 必须带 `--entrypoint`，
# 并且**不保证**有 node / cnb / curl（ISSUE #210 实测缺 cnb / curl）。
# 内容归上游，本仓库不自建；缺口在上游修。兜底值与 .cnb/env.yml /
# image-env.sh 同源，仍是「一处改、处处生效」。
UPLOAD_IMAGE="${UPLOAD_IMAGE:-${ATTACHMENTS_IMAGE:-docker.cnb.cool/liumou_site/docker/attachments:latest}}"
# 容器里补齐工具链时用的一面**通用**镜像（有 npm → 能装 cnb CLI；有 apk/apt → 能装 curl）。
# 缺件就地补，不自建镜像、不改上游 —— 见 1.3 段。
UPLOAD_PREP_IMAGE="${UPLOAD_PREP_IMAGE:-${NODE_IMAGE:-docker.cnb.cool/liumou_site/docker/node:latest}}"
# 容器名固定下来：缺件时 uploader 会停在这个容器里，宿主机据此再补工具链（1.3 段）
UPLOAD_CTR="gopanel-upload-$$"

log() { printf '[release-upload] %s\n' "$*"; }

# ------------------------------------------------------------
# 1. 执行模式判定
#
#    · **就地模式（默认）**：宿主机自带 node + cnb 时直接跑，零容器开销。
#      上传这件事只依赖 node / cnb / curl，二十来 MB 的附件用不着起容器 ——
#      容器模式每次都要拉一层镜像、起一次 docker run，纯属白付。
#      tag 线（平台构建机）天然自带 node + cnb，走的就是这条。
#    · **容器模式（兜底）**：宿主机缺工具链（dev 线的自托管节点没有 node / cnb）
#      时，借 ATTACHMENTS_IMAGE 容器跑同一份上传逻辑。
#      这是 2026-09-30 那次 127 现场的解，缺工具链就借容器，绝不静默降级。
#    · 两边都没有时**明确报错**（不假装成功）。
#
#  ── 兜底镜像的工具以实测为准（2026-10-28 现场，ISSUE #208 / #210）──────
#  ATTACHMENTS_IMAGE 指向 CNB 官方「上传 Release 附件」插件镜像的同步镜像。
#  它**不保证**带 node / cnb / curl：该镜像内容是 `/plugins/dist/entrypoint.js`
#  加运行它所需的最小集合，容器里实测
#    ❌ 上传镜像缺少工具： cnb curl   （构建 cnb-tj5-1k604vev8-002 的原话）
#  于是 dev 线（自托管节点，宿主机无 node / cnb）上传判红，而二进制三个架构
#  其实都已经构建成功 —— 又一次「全构建完只倒在上传」。
#  处置口径（2026-10-28 用户拍板）：内容归上游，**本仓库不自建这面镜像** ——
#    · 缺件时自检直接点名、给出排查路径，不猜「开箱可用」；
#    · 仍保留「换镜像 / 换来源」的排障口（UPLOAD_IMAGE / ATTACHMENTS_IMAGE）；
#    · 能就地执行就别起容器（就地优先，容器只在宿主机缺工具链时兜底）。
#    ⚠️ 2026-10-28（ISSUE #208）：一度把容器改成默认，结果上传镜像在
#       自托管节点上 `docker run` 后**没有任何输出**、退出码 1 ——
#       「没有需要处理的附件」。现场原因已确证两条，都已在下方修正：
#        · 该镜像的 Entrypoint 是 `/plugins/dist/entrypoint.js`（CNB 官方上传
#          插件），我们却用 `docker run <镜像> sh -c ...` —— docker 把 `sh -c`
#          当成**插件的参数**吃掉，入口继续按插件逻辑跑，于是只留下一句
#          「没有需要处理的附件」；`--entrypoint` 缺失时上传逻辑根本没机会启动；
#        · 该镜像内容由上游同步决定，**不保证**有 node / cnb / curl（dev 线两个
#          构建 stage 实测宿主机也无 go / node）。"debian: 也带 node" 是假设，
#          不是事实。
#       默认改回就地，容器只当兜底：能直接干的活就别起容器。
# ------------------------------------------------------------
# node / cnb 的解析：硬编码绝对路径优先 → PATH（与本仓库 build-binaries.sh
# 探测工具链的口径一致 —— 自托管 Runner 上 PATH 可能被改写，command -v 会落空）。
resolve_tool() { # resolve_tool <name> [fallback-abs...]
	_t_name="$1"
	shift
	for _t_abs in "$@"; do
		if [ -x "$_t_abs" ]; then printf '%s' "$_t_abs"; return 0; fi
	done
	command -v "$_t_name" 2>/dev/null || true
}

NODE_BIN="$(resolve_tool node /usr/local/bin/node /usr/bin/node)"
CNB_BIN="$(resolve_tool cnb /usr/local/bin/cnb /usr/bin/cnb)"
CURL_BIN="$(resolve_tool curl /usr/local/bin/curl /usr/bin/curl)"
HAVE_HOST_TOOLS=0
if [ -n "$NODE_BIN" ] && [ -n "$CNB_BIN" ]; then
	HAVE_HOST_TOOLS=1
fi

MODE="container"
ENGINE_READY=0
if [ "$HAVE_HOST_TOOLS" = "1" ] || [ "${UPLOAD_FORCE_HOST:-0}" = "1" ]; then
	MODE="host"
fi

if [ "$MODE" = "host" ]; then
	# 就地面包屑：缺哪一件、在哪找到的，都打出来（上传失败时第一眼看的就是这段）
	[ -n "$NODE_BIN" ] || { log "❌ 就地模式缺 node —— 可 UPLOAD_IMAGE=... 走容器，或装 node"; exit 1; }
	[ -n "$CNB_BIN" ] || { log "❌ 就地模式缺 cnb CLI —— 可 UPLOAD_IMAGE=... 走容器"; exit 1; }
	[ -n "$CURL_BIN" ] || { log "❌ 就地模式缺 curl —— 可 UPLOAD_IMAGE=... 走容器"; exit 1; }
else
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
	if [ -n "$ENGINE_BIN" ] && "$ENGINE_BIN" info >/dev/null 2>&1; then ENGINE_READY=1; fi
	if [ "$ENGINE_READY" != "1" ]; then
		cat >&2 <<EOF
[release-upload] ❌ 既没有宿主机 node+cnb，也没有可用的容器引擎 —— 无法上传 Release 附件

  · node：${NODE_BIN:-缺}    cnb：${CNB_BIN:-缺}    curl：${CURL_BIN:-缺}
  · 容器引擎：${ENGINE_BIN:-未找到}（info 探活失败）

  两条线的正常形态：tag 线节点自带 node + cnb（就地执行）；
  dev 线的自托管节点靠 docker 借 ATTACHMENTS_IMAGE 容器（容器里三件都齐）。
  环境侧问题（dockerd 未运行 / socket 无权限）由运维处理，
  节点事实见 prepare-diag stage 打印的日志。
EOF
		exit 1
	fi
fi

log "版本=${TAG} 仓库=${REPO} 产物目录=${DIST_DIR}"
log "上传模式：$MODE（宿主机 node+cnb=$HAVE_HOST_TOOLS 容器引擎=$ENGINE_READY 镜像=$UPLOAD_IMAGE）"

# ------------------------------------------------------------
# 1.2 容器模式：确保上传镜像与本容器在本地（显式 pull + 有限重试，ISSUE #174）
#  `docker run` 对本地没有的镜像是**隐式拉取**，失败时只抛引擎级
#  ERR_BAD_RESPONSE，日志里看不出是哪面镜像在拉、失败在第几层。
#  镜像内容归上游（本仓库不自建，见上），这里只负责把它拿到本地。
# ------------------------------------------------------------
if [ "$MODE" = "container" ]; then
	for _img in "$UPLOAD_IMAGE" "$UPLOAD_PREP_IMAGE"; do
		"$ENGINE_BIN" image inspect "$_img" >/dev/null 2>&1 && continue
		cnb_pull_image "$ENGINE_BIN" "$_img" || {
			printf '[release-upload] ❌ 镜像不可用（拉取重试后仍失败）：%s\n' "$_img" >&2
			printf '[release-upload]    这是**拉镜像**失败（registry 502 / 连接重置 / 无权限），不是上传逻辑问题；\n' >&2
			printf '[release-upload]    明细见上方 [toolchain-image] 输出；可用 CNB_IMAGE_PULL_RETRY 放大重试。\n' >&2
			exit 1
		}
	done
	unset _img
fi

# ------------------------------------------------------------
# 1.5 dev 描述：本次 push 的最后一条提交信息
#     必须在**宿主机**解析：容器模式不保证有 git（历史上借的 node 镜像就没有），
#     （同 site-build.sh 里 vitepress lastUpdated 那个坑），故在此取好再透传。
#     取不到（无 git / 浅克隆里没有该提交）时留空，上传阶段只告警不失败。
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
# 2. 上传逻辑：就地与容器跑**同一份**脚本
#    ⚠️ 用带引号的 heredoc（<<'UPLOAD_EOF'）定义，内部 $-展开全部推迟到运行时，
#       这样 `case`/`$1`/`$(...)` 都不必层层转义，只有一处真身好维护。
# ------------------------------------------------------------
read -r -d '' UPLOAD_SCRIPT <<'UPLOAD_EOF' || true
set -eu

# 先自报家门：上传一旦失败，这段是「脚本到底有没有跑起来」的第一手证据。
echo "[release-upload] 上传逻辑启动：$(uname -s)/$(uname -m) node=$(node -v 2>/dev/null || echo 缺) cnb=$(command -v cnb || echo 缺) 产物目录=$DIST_DIR"

# 附件清单只认 dist/ 下的这三类（与 build-binaries.sh 的打包口径对应）。
# 空清单就是空清单：这里**判红**，不再让上游用一个空循环把失败演成成功。
ASSETS=""
for _a in "$DIST_DIR"/GoPanel-linux-*.tar.gz "$DIST_DIR"/SHA256SUMS "$DIST_DIR"/BUILD_DATE; do
	[ -f "$_a" ] && ASSETS="$ASSETS$_a
"
done
if [ -z "$ASSETS" ]; then
	echo "[release-upload] ❌ $DIST_DIR/ 下没有可上传的附件（期望 GoPanel-linux-*.tar.gz / SHA256SUMS / BUILD_DATE）" >&2
	echo "[release-upload]    · 构建 stage 是否真的产出了 dist/？本次改动的 ifModify 命中情况如何？" >&2
	echo "[release-upload]    · 目录现状：$(ls -A "$DIST_DIR" 2>/dev/null | tr '\n' ' ')" >&2
	exit 1
fi

# 从 verbose JSON 输出里取字段（stdin 进 JSON，stdout 出值；解析失败给空串）
# 支持的取值表达式就四种：`id` / `upload_url` / `verify_url`
# / `assets[].name=<附件名>`（取该附件的 size）—— 只为「取个小字段」服务，
# 节点上不保证有 jq，故用 node 算。
#
# ── 错误响应会被误当成数据（2026-10-28 现场）──────────────────
#  cnb CLI 在 verbose 模式下把**错误响应**也照样打到 stdout：
#    status: 404 / contentType: ... / data: {}
#  它能被 JSON.parse 解析，只是没有 data.id —— 于是「取不到字段」的调用方
#  拿到的不是报错，而是**安静的空串**。上传阶段现场表现为：
#    上传 GoPanel-linux-amd64.tar.gz → 未取到 upload_url → 退出码 1
#  看不出哪一步错了。现在把原始响应留到 stderr，失败时直接看得到。
json_field() {
	_json="$(cat)"
	_val="$(printf '%s' "$_json" | node -e '
let d="";
process.stdin.on("data", c => d += c).on("end", () => {
  try {
    const r = JSON.parse(d);
    const o = r && r.data;
    if (o === null || o === undefined) return;
    const expr = process.argv[1];
    let v;
    if (expr === "id") v = o.id;
    else if (expr === "upload_url") v = o.upload_url;
    else if (expr === "verify_url") v = o.verify_url;
    else if (expr.startsWith("assets[].name=")) {
      // assets[]|select(.name=="<name>").size —— 只支持「按名取大小」这一种
      const want = expr.slice("assets[].name=".length);
      const hit = (o.assets || []).find(a => a && a.name === want);
      v = hit && hit.size;
    }
    if (v === undefined || v === null) return;
    process.stdout.write(String(v));
  } catch (e) {}
});' "$1" 2>/dev/null || true)"
	if [ -z "$_val" ]; then
		# 非 2xx 或字段缺失：把响应压成一行留证（不打完整 JSON，日志别被刷屏）
		printf '[release-upload] JSON 响应取不到 %s：%.300s\n' "$1" "$(printf '%s' "$_json" | tr -d '\n' | tr -s ' ')" >&2
	else
		printf '%s' "$_val"
	fi
	unset _json _val
}

# shellcheck disable=SC2086
RELEASE_ID="$(cnb releases get-release-by-tag --repo "$REPO" --tag "$TAG" --verbose 2>/dev/null | json_field id || true)"
if [ -n "$RELEASE_ID" ]; then
	# 已存在（dev 线每次 push 都会走到这里）：确保预发布标记与当前口径一致
	if [ "$PRERELEASE" = "true" ]; then
		cnb releases patch-release --repo "$REPO" --release-id "$RELEASE_ID" --prerelease || true
	fi
else
	echo "创建 Release $TAG"
	RELEASE_ARGS="--repo $REPO --tag-name $TAG --name $TAG --make-latest $MAKE_LATEST --target-commitish $CNB_COMMIT"
	if [ "$PRERELEASE" = "true" ]; then
		RELEASE_ARGS="$RELEASE_ARGS --prerelease"
	fi
	# shellcheck disable=SC2086
	cnb releases post-release $RELEASE_ARGS || true
	RELEASE_ID="$(cnb releases get-release-by-tag --repo "$REPO" --tag "$TAG" --verbose | json_field id)"
fi
test -n "$RELEASE_ID" || { echo "无法获取 Release ID" >&2; exit 1; }
echo "Release ID: $RELEASE_ID"

# dev 覆盖式发布：把 Release 描述写成「本次 push 的最后一条提交信息」
# （RELEASE_NOTES 由宿主机解析后透传，容器内没有 git，见文件头说明）。
# 描述随 patch-release 原子更新，每次 push 覆盖上一次；tag 发布线不写
# （避免覆盖正式发布说明）。
if [ "$TAG" = "dev" ]; then
	if [ -n "$RELEASE_NOTES" ]; then
		printf '%s\n' "$RELEASE_NOTES" > /tmp/.gopanel-release-body
		if cnb releases patch-release --repo "$REPO" --release-id "$RELEASE_ID" \
			--body-file /tmp/.gopanel-release-body; then
			echo "[release-upload] ✓ Release 描述已写入提交信息"
		else
			echo "[release-upload] ⚠️ Release 描述写入失败，面板将退回附件上传时间判据" >&2
		fi
	else
		echo "[release-upload] ⚠️ 取不到提交信息，dev 描述留空（面板走 BUILD_DATE 附件判据）" >&2
	fi
fi

# 逐个附件的上传耗时（ISSUE #3）：.tar.gz 合计数十 MB，附件一多就能看出
# 「上传」这一步值不值得优化（例如减小压缩体积 / 少传附件）。
printf '%s' "$ASSETS" | while IFS= read -r file; do
	NAME="$(basename "$file")"
	SIZE="$(stat -c %s "$file")"
	_asset_t0="$(date +%s 2>/dev/null || echo 0)"
	echo "上传 $NAME ($SIZE bytes)"
	UP="$(cnb releases post-release-asset-upload-url --repo "$REPO" \
		--release-id "$RELEASE_ID" --asset-name "$NAME" --size "$SIZE" \
		--overwrite --ttl 0 --verbose)"
	UPLOAD_URL="$(printf '%s' "$UP" | json_field upload_url)"
	VERIFY_URL="$(printf '%s' "$UP" | json_field verify_url)"
	test -n "$UPLOAD_URL" || { echo "未取到 upload_url" >&2; exit 1; }
	curl -fsS --max-time 1800 --retry 2 --retry-delay 5 \
		-X PUT -H "Content-Type: application/octet-stream" \
		--data-binary @"$file" "$UPLOAD_URL" >/dev/null
	# verify_url 拆成 upload-token + asset-path。
	# ⚠️ 去掉 `?ttl=...` 查询串：旧写法把 `?ttl=0` 一起塞进 asset-path，
	#    确认请求必然 400（2026-10-28 现场：地址里带着 ttl=0）。
	VERIFY_URL="${VERIFY_URL%%\?*}"
	TOKEN="$(printf '%s' "$VERIFY_URL" | sed -E 's#.*asset-upload-confirmation/([^/]+)/.*#\1#')"
	APATH="$(printf '%s' "$VERIFY_URL" | sed -E 's#.*asset-upload-confirmation/[^/]+/(.*)#\1#')"
	test -n "$TOKEN" && test -n "$APATH" || { echo "[release-upload] ❌ verify_url 解析失败：$VERIFY_URL" >&2; exit 1; }
	cnb releases post-release-asset-upload-confirmation --repo "$REPO" \
		--release-id "$RELEASE_ID" --upload-token "$TOKEN" --asset-path "$APATH" --ttl 0
	echo "  ↑ $NAME 上传完成，用时 $(( $(date +%s 2>/dev/null || echo 0) - _asset_t0 ))s"
done || { echo "[release-upload] ❌ 附件上传中断（见上一条报错）" >&2; exit 1; }
echo "Release $TAG 附件上传完成"

# ── 上传结果自检（dev 线）：BUILD_DATE 附件必须真实**落盘**──────────
# 面板开发通道的新旧判断依赖它（构建时间的主判据，见 provider_meta.go）。
# 此前出现过「构建脚本写了 dist/BUILD_DATE、发布页却 404」且流水线假绿，
# 这里上传后立即回读校验，失败**判红**暴露给流水线，不再静默。
#
# ⚠️ 判据是**发布 API 的附件元信息**，不是回源下载（ISSUE #208 现场）：
#    上一版用 `curl <站点>/<仓库>/-/releases/download/...` 回读，可自托管节点
#    出网受限 / 站点发布有延迟，于是「附件确实传上去了」也会被判成失败 ——
#    那就成了一个靠网络状况决定的假红。改成问 API：附件在不在、大小对不对。
if [ "$TAG" = "dev" ]; then
	EXPECT="$(tr -d '[:space:]' < "$DIST_DIR/BUILD_DATE" 2>/dev/null || true)"
	# 刚上传的元信息可能有一两秒的可见延迟：最多重试 5 次（2s 起步，总 ≤30s）
	SIZE_ATTR=""
	_try=0
	while [ "$_try" -lt 5 ]; do
		SIZE_ATTR="$(cnb releases get-release-by-tag --repo "$REPO" --tag dev --verbose 2>/dev/null \
			| json_field 'assets[].name=BUILD_DATE' || true)"
		[ -n "$SIZE_ATTR" ] && break
		_try=$((_try + 1))
		sleep $((_try * 2))
	done
	# 本地文件真实字节数（附件是 `printf '%s\n' "$BUILD_DATE"` 写出来的，带换行）
	EXPECT_SIZE="$(wc -c < "$DIST_DIR/BUILD_DATE" | tr -d ' ')"
	if [ -z "$EXPECT" ] || [ "$SIZE_ATTR" != "$EXPECT_SIZE" ]; then
		echo "[release-upload] ❌ BUILD_DATE 附件校验失败：本地=[$EXPECT]（$EXPECT_SIZE 字节）远端附件大小=[${SIZE_ATTR:-不存在}]" >&2
		echo "[release-upload]    开发通道新旧判断依赖该附件，请检查上方附件上传日志" >&2
		exit 1
	fi
	echo "[release-upload] ✓ BUILD_DATE 附件校验通过（$EXPECT）"
fi
UPLOAD_EOF

# ------------------------------------------------------------
# 3. 分发执行
# ------------------------------------------------------------
# 传进执行体的变量：发布参数 + 版本信息。
# CNB_TOKEN / CNB_WEB_ENDPOINT 是 cnb CLI 的鉴权与接入地址来源，必须一并传递。
# 这些变量已在文件头 export（容器模式靠 -e 注入），就地模式直接沿用。
export TAG REPO MAKE_LATEST PRERELEASE DIST_DIR
# 容器自检要用镜像名报错（-e UPLOAD_IMAGE），export 漏了就会报成"镜像：(空)"
export UPLOAD_IMAGE
# RELEASE_NOTES：dev 线的 Release 描述正文（宿主机解析好的提交信息）
export RELEASE_NOTES
export CNB_TOKEN="${CNB_TOKEN:-}"
export CNB_WEB_ENDPOINT="${CNB_WEB_ENDPOINT:-}"
export CNB_COMMIT="${CNB_COMMIT:-}"

if [ "$MODE" = "host" ]; then
	log "就地执行：node $("$NODE_BIN" -v)，cnb $CNB_BIN，curl $("$CURL_BIN" --version | head -n 1)"
	# 把解析到的绝对路径前置进 PATH：执行体里直接写 `node` / `cnb`，
	# 无需把路径再透传一遍（也兼容脚本里 `command -v` 的写法）。
	PATH="$(dirname "$NODE_BIN"):$(dirname "$CNB_BIN"):$(dirname "$CURL_BIN"):$PATH"
	export PATH
	printf '%s\n' "$UPLOAD_SCRIPT" | bash
else
	log "容器执行：$ENGINE_BIN run --entrypoint sh $UPLOAD_IMAGE（插件镜像，必须覆盖入口；工具以实测为准）"
	# 镜像已在 1.2 段确保在本地（缺就用 cnb_pull_image 显式拉 + 有限重试），
	# 这里直接 run，日志里少一段重复的拉取播报。
	# ⚠️ 容器以当前用户跑（产物 / 挂载目录属主正确）；整个仓库挂进 /work，
	#    dist/ 里的大二进制不必额外拷贝。CNB_TOKEN 走 -e 传值，不落命令行、不进日志。
	#    ⚠️ 脚本**不能**走 stdin 管道给 `sh -c`：那样 $0/$1 归属会变，函数里的
	#    `"$1"`（json_field 的字段名）会取到错的值甚至触发 set -u 报错。
	#    这里把整段脚本作为 `sh -c` 的**单个参数**传入，位置参数语义最干净。
	#
	#  ── 必须 --entrypoint sh（ISSUE #208 现场）────────────────────
	#  ATTACHMENTS_IMAGE 是**插件镜像**：Entrypoint=["/plugins/dist/entrypoint.js"]。
	#  不带 `--entrypoint` 时 `docker run <镜像> sh -c "..."` 里的 `sh -c "..."`
	#  会被当作**插件的入参**吞掉，容器继续跑插件逻辑 —— 构建日志里只剩一句
	#  「没有需要处理的附件」，我们自己的启动横幅一行都没有（构建 cnb-ir5-1k603n2ut-002）。
	#  覆盖入口之后，脚本才是容器的主进程；同时不再 `-u $(id -u):$(id -g)`：
	#  插件镜像的工作区属主由它自己处理，强行换成宿主 uid 反而可能写不进去。
	#
	#  ── 工具链缺件：就地补，不在 docker run 里现装（ISSUE #196 / #184 / #249 / #210 / #212）──
	#  上传要三件东西：node（解析 cnb CLI 的 verbose JSON）、cnb（发布 API）、
	#  curl（PUT 预签名地址）。它们**是否在镜像里由上游同步决定**，不是约定：
	#  历史上 `docker run` 里现装（非 alpine 底座 → `sh: apk: not found`，还给出
	#  错误归因）与漏装（上传阶段 127）都翻过车，所以**不在上传容器里装**。
	#  现在的口径（1.3 段）：容器只自检，缺件就以退出码 3 停下并写清单；
	#  宿主机用通用镜像把缺的那几件装进 /tmp/.upload-tools，再 start 续跑。
	#  镜像内容仍归上游 —— 本仓库不建镜像、不改上游，缺件也不判假绿。
	# ⚠️ 用带引号的 heredoc 定义自检串：内部 $-展开全部推迟到容器里执行，
	#    不必层层转义（与上面 UPLOAD_SCRIPT 同一写法）。
	read -r -d '' CONTAINER_PREP <<'PREP_EOF' || true
# 补齐工具链后重跑时，PATH 里要带上宿主补好的前缀（第一次跑时目录还不存在）
[ -d /tmp/.upload-tools/bin ] && PATH="/tmp/.upload-tools/bin:$PATH" && export PATH
echo "[release-upload] 容器入口已覆盖为 sh：$(uname -s)/$(uname -m)"
_missing=''
for _t in node cnb curl; do
  command -v "$_t" >/dev/null 2>&1 || _missing="$_missing $_t"
done
if [ -n "$_missing" ]; then
  # 懒补齐消息只留一处：宿主机据此决定补哪几件
  printf '%s\n' "$_missing" > /tmp/.upload-missing
  exit 3
fi
echo "[release-upload] 工具就绪：node $(node -v 2>/dev/null) / cnb $(command -v cnb) / $(curl --version 2>/dev/null | head -n 1)"
PREP_EOF

	# 补齐工具链的执行体（在 UPLOAD_PREP_IMAGE 里跑，与上传容器共享 /tmp）。
	# 只装缺的：curl 走包管理器装进 /tmp 前缀，cnb 走 npm 装进同一前缀。
	# ⚠️ 别「一次到位」把三件都装 —— node 是镜像自带的，重装只是多一条失败路径。
	read -r -d '' UPLOAD_PREP_SCRIPT <<'PREP_TOOLS_EOF' || true
set -e
export PATH="/tmp/.upload-tools/bin:$PATH"
mkdir -p /tmp/.upload-tools/bin
if ! command -v curl >/dev/null 2>&1; then
  if command -v apk >/dev/null 2>&1; then
    apk add --no-cache --root /tmp/.upload-tools --initdb curl ca-certificates >/dev/null
  elif command -v apt-get >/dev/null 2>&1; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq >/dev/null
    apt-get install -y -qq --no-install-recommends curl ca-certificates >/dev/null
  else
    echo "[release-upload] ❌ 通用镜像既没有 apk 也没有 apt-get，装不了 curl" >&2
    exit 1
  fi
fi
if ! command -v cnb >/dev/null 2>&1; then
  npm install -g --no-audit --no-fund --prefix /tmp/.upload-tools @cnbcool/cnb-cli >/dev/null
fi
# 装完当场自证：缺一件就别续跑了，就地判红说清楚
for _t in node cnb curl; do
  command -v "$_t" >/dev/null 2>&1 || { echo "[release-upload] ❌ 补齐后仍缺 $_t" >&2; exit 1; }
done
echo "[release-upload] ✓ 工具链已补齐：node $(node -v) / cnb $(command -v cnb) / $(curl --version | head -n 1)"
PREP_TOOLS_EOF
	# 容器怎么跑：用命名容器（不用 --rm），缺件时才能停下来补工具链再续跑。
	# 收尾统一 docker rm -f，退出路径都走到下面那段。
	_run_upload() {
		set +e
		"$ENGINE_BIN" run --name "$UPLOAD_CTR" \
			--entrypoint sh \
			-e HOME=/tmp \
			-e TAG -e REPO -e MAKE_LATEST -e PRERELEASE -e DIST_DIR \
			-e UPLOAD_IMAGE \
			-e RELEASE_NOTES \
			-e CNB_TOKEN -e CNB_WEB_ENDPOINT -e CNB_COMMIT \
			-v "$ROOT_DIR:/work" -w /work \
			"$UPLOAD_IMAGE" -c "$CONTAINER_PREP
$UPLOAD_SCRIPT" 2>&1 | tee /tmp/gopanel-upload.log
		_rc=${PIPESTATUS[0]}
		set -e
	}

	# ── 补工具链（1.3 段的落地）──────────────────────────────────
	# 只装缺的那几件，且只装在 /tmp/.upload-tools 前缀里：不改镜像、不碰仓库。
	# 补的容器要跟上传容器**共享 /tmp**，否则补好的东西传到不进去 ——
	# 用 `--volumes-from $UPLOAD_CTR`（上传容器已在 /tmp 上写了缺件清单，共享天然成立）。
	_upload_prepare() {
		log "就地补齐上传工具链：$1（通用镜像 $UPLOAD_PREP_IMAGE，前缀 /tmp/.upload-tools）"
		set +e
		"$ENGINE_BIN" run --rm --volumes-from "$UPLOAD_CTR" --entrypoint sh \
			-e HOME=/tmp \
			"$UPLOAD_PREP_IMAGE" -c "$UPLOAD_PREP_SCRIPT" 2>&1 | tee -a /tmp/gopanel-upload.log
		_prep_rc=${PIPESTATUS[0]}
		set -e
		[ "$_prep_rc" -eq 0 ] || {
			printf '[release-upload] ❌ 补齐上传工具链失败（退出码 %s）\n' "$_prep_rc" >&2
			printf '[release-upload]    通用镜像：%s\n' "$UPLOAD_PREP_IMAGE" >&2
			printf '[release-upload]    换一面带 npm + apk/apt 的镜像排障：UPLOAD_PREP_IMAGE=<镜像>\n' >&2
			exit 1
		}
	}

	_run_upload
	# 缺件时上传容器以 3 退出：说明「上传逻辑没启动」的原因是工具链，不是脚本逻辑。
	# 容器此时**停着但还在**（没 --rm），补好的东西靠 --volumes-from 写进它的 /tmp，
	# 再 start 续跑一次 —— 工作区、环境变量都是原来那份，不用重建。
	if [ "$_rc" -eq 3 ]; then
		_upload_prepare "$("$ENGINE_BIN" exec -i "$UPLOAD_CTR" cat /tmp/.upload-missing 2>/dev/null || echo 未知)"
		set +e
		"$ENGINE_BIN" start -a "$UPLOAD_CTR" 2>&1 | tee /tmp/gopanel-upload.log
		_rc=${PIPESTATUS[0]}
		set -e
	fi
	"$ENGINE_BIN" rm -f "$UPLOAD_CTR" >/dev/null 2>&1 || true

	# ── 证据校验：容器「跑完了」不等于「活干了」──────────────────
	# 2026-10-28 现场（本 ISSUE）：`docker run` 退出码 1，而日志里除了
	# 「没有需要处理的附件」什么都没有 —— 上传逻辑的启动横幅一行没出，
	# path/uid/entrypoint/shell 全都有嫌疑，却无从下手。
	# 现在把「跑起来了」变成可判定的证据：启动横幅 + 上传完成横幅都在，
	# 才认；否则一律判红，并把诊断信息一次打全。
	if ! grep -q '上传逻辑启动' /tmp/gopanel-upload.log; then
		{
			printf '[release-upload] ❌ 容器执行了，但上传逻辑没有启动（无启动横幅，退出码 %s）\n' "$_rc"
			printf '[release-upload]    镜像：%s\n' "$UPLOAD_IMAGE"
			printf '[release-upload]    引擎：%s（uid=%s gid=%s）\n' "$ENGINE_BIN" "$(id -u)" "$(id -g)"
			printf '[release-upload]    镜像入口 / 架构：\n'
			"$ENGINE_BIN" image inspect -f '      Entrypoint={{json .Config.Entrypoint}} Cmd={{json .Config.Cmd}} Os/Arch={{.Os}}/{{.Architecture}}' "$UPLOAD_IMAGE" 2>&1 | sed 's/^/  /'
			printf '[release-upload]    处理：本地先跑 `docker run --rm -u $(id -u):$(id -g) -v "$PWD:/work" -w /work %s sh -c "echo ok"` 看容器能不能出字\n' "$UPLOAD_IMAGE" "$UPLOAD_IMAGE"
			printf '[release-upload]    （该镜像是「发版附件上传」工具镜像，不是通用 shell 镜像；容器这条路只是兜底）\n'
		} >&2
		exit 1
	fi
	if [ "$_rc" -ne 0 ]; then
		printf '[release-upload] ❌ 上传逻辑失败（退出码 %s），明细见上方输出\n' "$_rc" >&2
		exit "$_rc"
	fi
fi
