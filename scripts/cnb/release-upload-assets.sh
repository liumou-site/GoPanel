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
#  ── 镜像：发版附件上传专用（2026-10-27，ISSUE #196）─────────────
#  容器模式一律用 `.cnb/env.yml` 的 **ATTACHMENTS_IMAGE**：
#    docker.cnb.cool/liumou_site/docker/attachments:latest
#  它是 **CNB 官方镜像的同步镜像**，上传要用的三件东西开箱可用：
#    node（解析 cnb CLI 的 verbose JSON）+ cnb（发布 API）+ curl（PUT 预签名地址）。
#  于是容器里**零安装**：不装 cnb CLI、不装 curl、不猜发行版。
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
#  现在换成官方同步镜像：**镜像决定环境**，脚本只做上传这件事。
#
#  可选环境变量：
#    RELEASE_TAG / RELEASE_MAKE_LATEST / RELEASE_PRERELEASE  见下方默认值
#    DIST_DIR                 产物目录，默认 dist
#    UPLOAD_ENGINE            显式指定容器引擎（跳过自动探测，仅排障用）
#    UPLOAD_IMAGE             覆盖上传镜像，默认 ATTACHMENTS_IMAGE（image-env.sh）
#    UPLOAD_FORCE_CONTAINER=1 强制走容器（即便宿主机已有 node/cnb，仅排障用）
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

DIST_DIR="${DIST_DIR:-dist}"
# TAG 默认取分支名（tag 发布线）；dev 线经 RELEASE_TAG 覆盖为 dev
TAG="${RELEASE_TAG:-${CNB_BRANCH:?CNB_BRANCH 未设置}}"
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

# 上传用镜像：官方同步镜像（node + cnb + curl 已就绪）。
# 兜底值与 .cnb/env.yml / image-env.sh 同源，三处一起改。
UPLOAD_IMAGE="${UPLOAD_IMAGE:-${ATTACHMENTS_IMAGE:-docker.cnb.cool/liumou_site/docker/attachments:latest}}"

log() { printf '[release-upload] %s\n' "$*"; }

# ------------------------------------------------------------
# 1. 执行模式判定
#
#    · **容器模式（默认，两条线都走这条）**：起 ATTACHMENTS_IMAGE 容器上传。
#      为什么默认容器而不是「宿主机有 node 就地跑」：
#        - 口径统一。tag 线（平台构建机）与 dev 线（自托管节点）环境不同，
#          就地跑等于「上传成功与否取决于这台机上碰巧装了什么」；
#        - 平台构建机的 cnb CLI 版本随平台走，容器镜像里的版本随镜像走 ——
#          后者是本仓库自己钉的，出了问题能改、能回滚。
#    · **就地模式**：仅当显式 `UPLOAD_FORCE_CONTAINER=0`，且宿主机真有 node+cnb。
#      只给排障用（引擎起不来时先看上传逻辑本身有没有问题）。
#    · 容器不可用时**明确报错**，不静默退回就地（避免"看着绿了其实没传"）。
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
HAVE_HOST_TOOLS=0
if [ -n "$NODE_BIN" ] && [ -n "$CNB_BIN" ]; then
	HAVE_HOST_TOOLS=1
fi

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
ENGINE_READY=0
if [ -n "$ENGINE_BIN" ] && "$ENGINE_BIN" info >/dev/null 2>&1; then ENGINE_READY=1; fi

MODE="container"
if [ "${UPLOAD_FORCE_CONTAINER:-1}" = "0" ] && [ "$HAVE_HOST_TOOLS" = "1" ]; then
	MODE="host"
fi

if [ "$MODE" = "container" ] && [ "$ENGINE_READY" != "1" ]; then
	cat >&2 <<EOF
[release-upload] ❌ 既没有宿主机 node/cnb，也没有可用的容器引擎 —— 无法上传 Release 附件

  · node：${NODE_BIN:-缺}    cnb：${CNB_BIN:-缺}
  · 容器引擎：${ENGINE_BIN:-未找到}（info 探活 $([ "$ENGINE_READY" = 1 ] && echo 通过 || echo 失败)）

  两条线的正常形态：节点自带 docker 即可（tag 线由 job 的 services: [docker] 注入 dind），
  本脚本起 ATTACHMENTS_IMAGE 容器上传 —— 容器里 node / cnb / curl 全都有，零安装。
  环境侧问题（dockerd 未运行 / socket 无权限）由运维处理，
  节点事实见 prepare-diag stage 打印的日志。
  排障时可 UPLOAD_FORCE_CONTAINER=0 临时改成就地执行（需宿主机自带 node+cnb）。
EOF
	exit 1
fi

log "版本=${TAG} 仓库=${REPO} 产物目录=${DIST_DIR}"
log "上传模式：$MODE（宿主机 node+cnb=$HAVE_HOST_TOOLS 容器引擎=$ENGINE_READY 镜像=$UPLOAD_IMAGE）"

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

# 从 verbose JSON 输出里取字段（stdin 进 JSON，stdout 出值；解析失败给空串）
json_field() {
	node -e 'let d="";process.stdin.on("data",c=>d+=c).on("end",()=>{try{const r=JSON.parse(d);process.stdout.write(String((r.data&&r.data.'"$1"')||""))}catch(e){process.stdout.write("")}})'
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
find "$DIST_DIR" -type f | while read -r file; do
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
	TOKEN="$(printf '%s' "$VERIFY_URL" | sed -E 's#.*asset-upload-confirmation/([^/]+)/(.*)#\1#')"
	APATH="$(printf '%s' "$VERIFY_URL" | sed -E 's#.*asset-upload-confirmation/([^/]+)/(.*)#\2#')"
	cnb releases post-release-asset-upload-confirmation --repo "$REPO" \
		--release-id "$RELEASE_ID" --upload-token "$TOKEN" --asset-path "$APATH" --ttl 0
	echo "  ↑ $NAME 上传完成，用时 $(( $(date +%s 2>/dev/null || echo 0) - _asset_t0 ))s"
done
echo "Release $TAG 附件上传完成"

# ── 上传结果自检（dev 线）：BUILD_DATE 附件必须真实可达 ─────────────
# 面板开发通道的新旧判断依赖它（构建时间的主判据，见 provider_meta.go）。
# 此前出现过「构建脚本写了 dist/BUILD_DATE、发布页却 404」且流水线假绿，
# 这里上传后立即回读校验，失败**判红**暴露给流水线，不再静默。
if [ "$TAG" = "dev" ]; then
	sleep 3
	EXPECT="$(tr -d '[:space:]' < "$DIST_DIR/BUILD_DATE" 2>/dev/null || true)"
	SITE="${CNB_WEB_ENDPOINT:-https://cnb.cool}"
	GOT="$(curl -fsSL --max-time 30 "${SITE}/${REPO}/-/releases/download/dev/BUILD_DATE" 2>/dev/null | tr -d '[:space:]' || true)"
	if [ -z "$EXPECT" ] || [ "$GOT" != "$EXPECT" ]; then
		echo "[release-upload] ❌ BUILD_DATE 附件校验失败：expect=[$EXPECT] got=[$GOT]" >&2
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
# RELEASE_NOTES：dev 线的 Release 描述正文（宿主机解析好的提交信息）
export RELEASE_NOTES
export CNB_TOKEN="${CNB_TOKEN:-}"
export CNB_WEB_ENDPOINT="${CNB_WEB_ENDPOINT:-}"
export CNB_COMMIT="${CNB_COMMIT:-}"

if [ "$MODE" = "host" ]; then
	log "就地执行：node $("$NODE_BIN" -v)，cnb $CNB_BIN"
	# 把解析到的绝对路径前置进 PATH：执行体里直接写 `node` / `cnb`，
	# 无需把路径再透传一遍（也兼容脚本里 `command -v` 的写法）。
	PATH="$(dirname "$NODE_BIN"):$(dirname "$CNB_BIN"):$PATH"
	export PATH
	printf '%s\n' "$UPLOAD_SCRIPT" | bash
else
	log "容器执行：$ENGINE_BIN run $UPLOAD_IMAGE（官方同步镜像：node + cnb + curl 已就绪，零安装）"
	# 进容器之前先确保镜像在本地（显式 pull + 有限重试，ISSUE #174）：
	# `docker run` 对本地没有的镜像是**隐式拉取**，失败时只抛引擎级
	# ERR_BAD_RESPONSE，日志里看不出是哪面镜像在拉、失败在第几层。
	cnb_pull_image "$ENGINE_BIN" "$UPLOAD_IMAGE" || {
		printf '[release-upload] ❌ 上传镜像不可用（拉取重试后仍失败）：%s\n' "$UPLOAD_IMAGE" >&2
		printf '[release-upload]    这是**拉镜像**失败（registry 502 / 连接重置 / 无权限），不是上传逻辑问题；\n' >&2
		printf '[release-upload]    明细见上方 [toolchain-image] 输出；可用 CNB_IMAGE_PULL_RETRY 放大重试。\n' >&2
		exit 1
	}
	# ⚠️ 容器以当前用户跑（产物 / 挂载目录属主正确）；整个仓库挂进 /work，
	#    dist/ 里的大二进制不必额外拷贝。CNB_TOKEN 走 -e 传值，不落命令行、不进日志。
	#    ⚠️ 脚本**不能**走 stdin 管道给 `sh -c`：那样 $0/$1 归属会变，函数里的
	#    `"$1"`（json_field 的字段名）会取到错的值甚至触发 set -u 报错。
	#    这里把整段脚本作为 `sh -c` 的**单个参数**传入，位置参数语义最干净。
	#
	#  ── 为什么容器里不再有任何安装动作（ISSUE #196）───────────────
	#  镜像 = ATTACHMENTS_IMAGE（CNB 官方镜像的同步镜像），上传要的三件东西都在：
	#    · node —— 解析 cnb CLI 的 verbose JSON；
	#    · cnb  —— 发布 API（`cnb releases ...`）；
	#    · curl —— PUT 预签名地址，把几十 MB 的附件推上去。
	#  历史上这里曾 `apk add curl` + `npm i -g @cnbcool/cnb-cli`，两次翻车：
	#    · ISSUE #184：底座换成非 alpine 后 `sh: apk: not found`，
	#      报错却写「镜像源与官方源都不可用」（归因错误）；
	#    · ISSUE #249：干脆漏装，上传阶段才 127 退出，二进制已白构建一轮。
	#  现在只做**能力自检**：三件缺任何一件就明确点名报错，绝不静默降级，
	#  也不在容器里装东西（装东西 = 又一条会红的路径）。
	# ⚠️ 用带引号的 heredoc 定义自检串：内部 $-展开全部推迟到容器里执行，
	#    不必层层转义（与上面 UPLOAD_SCRIPT 同一写法）。
	read -r -d '' CONTAINER_PREP <<'PREP_EOF' || true
_missing=''
for _t in node cnb curl; do
  command -v "$_t" >/dev/null 2>&1 || _missing="$_missing $_t"
done
if [ -n "$_missing" ]; then
  echo "[release-upload] ❌ 上传镜像缺少工具：$_missing" >&2
  echo "[release-upload]    镜像：$UPLOAD_IMAGE" >&2
  echo "[release-upload]    该镜像应为 CNB 官方发版镜像的同步镜像（node + cnb + curl）；" >&2
  echo "[release-upload]    地址见 .cnb/env.yml 的 ATTACHMENTS_IMAGE，别改回普通 node 镜像。" >&2
  exit 1
fi
echo "[release-upload] 工具就绪：node $(node -v 2>/dev/null) / cnb $(command -v cnb) / $(curl --version 2>/dev/null | head -n 1)"
PREP_EOF
	"$ENGINE_BIN" run --rm \
		-u "$(id -u):$(id -g)" \
		-e HOME=/tmp \
		-e TAG -e REPO -e MAKE_LATEST -e PRERELEASE -e DIST_DIR \
		-e RELEASE_NOTES \
		-e CNB_TOKEN -e CNB_WEB_ENDPOINT -e CNB_COMMIT \
		-v "$ROOT_DIR:/work" -w /work \
		"$UPLOAD_IMAGE" sh -c "$CONTAINER_PREP
$UPLOAD_SCRIPT"
fi
