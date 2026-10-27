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
#  ── ⚠️ node / cnb 从哪来（2026-09-30，ISSUE #249）──────────────
#  本脚本用到 `node`（解析 cnb CLI 的 verbose JSON）与 `cnb`（发布 API），
#  两者**都由 Node.js 提供**：`cnb` 就是 `#!/usr/bin/env node` 的 JS 脚本
#  （/usr/local/lib/node_modules/@cnbcool/cnb-cli/bin/cnb.js），
#  所以它们的可用性与「job 里有没有 node」完全绑定：
#
#    · tag 发布线（平台构建机）：job 自带 node + cnb，直接就地执行；
#    · dev 线（自托管 ARM64 节点直跑宿主机）：官方形态下
#      「构建脚本直接运行在宿主机上」，节点上既没有 node 也没有 cnb，于是：
#        scripts/cnb/release-upload-assets.sh:行37: node：未找到命令
#        scripts/cnb/release-upload-assets.sh:行54: cnb：未找到命令
#        Finished, code: 127      ← 三架构二进制已构建成功，只倒在「上传」这步
#
#  修复思路与 build-binaries.sh / site-deploy.sh 完全一致（本仓库既定套路）：
#  **工具链缺了就借容器** —— 用节点 docker 起一个 node 镜像，把仓库挂进去，
#  容器里装 @cnbcool/cnb-cli 后跑同一套上传逻辑。
#  容器不需要「复刻」宿主机，只需要 node + cnb + curl + 网络 + 能看到 dist/。
#
#  ⚠️ curl 的来源**不假设发行版**（2026-10-27，ISSUE #184）：容器镜像已从
#     node:22-alpine 换成组织制品库的 docker.cnb.cool/liumou_site/docker/node:latest，
#     它不是 alpine、没有 apk。旧写法「先换 apk 源再 apk add curl」于是必然失败
#     （`sh: apk: not found`），而报错却说自己「镜像源与官方源都不可用」——
#     归因错了，排障方向也跟着错。现在只判断「有没有 curl」，详见容器分支的注释。
#
#  可选环境变量：
#    RELEASE_TAG / RELEASE_MAKE_LATEST / RELEASE_PRERELEASE  见下方默认值
#    DIST_DIR                 产物目录，默认 dist
#    UPLOAD_ENGINE            显式指定容器引擎（跳过自动探测，仅排障用）
#    UPLOAD_NODE_IMAGE        node 镜像，默认同 NODE_IMAGE（image-env.sh）
#    CNB_CLI_VERSION          @cnbcool/cnb-cli 版本，默认 latest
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

# 国内镜像加速（容器内装 cnb CLI 走 npmmirror）。
# 静默 source：本脚本的日志重点是上传进度，中间不插镜像播报。
if [ -f scripts/cnb/mirror-env.sh ]; then
	CNB_MIRROR_QUIET=1
	export CNB_MIRROR_QUIET
	# shellcheck disable=SC1091
	. scripts/cnb/mirror-env.sh
fi
# 镜像地址唯一来源（提供 NODE_IMAGE=node:22-alpine）
if [ -f scripts/cnb/image-env.sh ]; then
	CNB_IMAGE_QUIET=1
	export CNB_IMAGE_QUIET
	# shellcheck disable=SC1091
	. scripts/cnb/image-env.sh
fi

NODE_IMAGE="${UPLOAD_NODE_IMAGE:-${NODE_IMAGE:-node:22-alpine}}"
CNB_CLI_VERSION="${CNB_CLI_VERSION:-latest}"
NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}"

log() { printf '[release-upload] %s\n' "$*"; }

# ------------------------------------------------------------
# 1. 执行模式判定：宿主机自带 node+cnb → 就地；否则借容器
#    （口径与 build-binaries.sh 的 MODE 判定保持一致）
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

MODE="host"
if [ "${UPLOAD_FORCE_CONTAINER:-0}" = "1" ] || [ "$HAVE_HOST_TOOLS" != "1" ]; then
	MODE="container"
fi

if [ "$MODE" = "container" ] && [ "$ENGINE_READY" != "1" ]; then
	cat >&2 <<EOF
[release-upload] ❌ 既没有宿主机 node/cnb，也没有可用的容器引擎 —— 无法上传 Release 附件

  · node：${NODE_BIN:-缺}    cnb：${CNB_BIN:-缺}
  · 容器引擎：${ENGINE_BIN:-未找到}（info 探活 $([ "$ENGINE_READY" = 1 ] && echo 通过 || echo 失败)）

  两条线的正常形态：
    · tag 发布线（平台构建机）：job 自带 node + cnb，直接就地执行；
    · dev 线（自托管节点）：节点自带 docker 即可，本脚本临时起 node 容器借工具链。
  环境侧问题（dockerd 未运行 / socket 无权限）由运维处理，
  节点事实见 prepare-diag stage 打印的日志。
EOF
	exit 1
fi

log "版本=${TAG} 仓库=${REPO} 产物目录=${DIST_DIR}"
log "上传模式：$MODE（宿主机 node+cnb=$HAVE_HOST_TOOLS 容器引擎=$ENGINE_READY）"

# ------------------------------------------------------------
# 1.5 dev 描述：本次 push 的最后一条提交信息
#     必须在**宿主机**解析：容器模式用的是 node:22-alpine，里面没有 git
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
	log "借节点容器执行：$ENGINE_BIN run $NODE_IMAGE（容器内安装 @cnbcool/cnb-cli@$CNB_CLI_VERSION）"
	# ⚠️ 容器以当前用户跑（产物 / 挂载目录属主正确）；整个仓库挂进 /work，
	#    dist/ 里的大二进制不必额外拷贝。CNB_TOKEN 走 -e 传值，不落命令行、不进日志。
	#    ⚠️ 脚本**不能**走 stdin 管道给 `sh -c`：那样 $0/$1 归属会变，函数里的
	#    `"$1"`（json_field 的字段名）会取到错的值甚至触发 set -u 报错。
	#    这里把整段脚本作为 `sh -c` 的**单个参数**传入，位置参数语义最干净。
	# 容器内准备（按序，失败即整体失败）：
	#   ① curl —— ⚠️ node:22-alpine 基于 busybox，**不含 curl**，而上传要
	#      `curl -X PUT` 把二进制推到预签名地址，缺它必失败；
	#   ② cnb CLI（零依赖单文件 bundle，用 npmmirror 更快）。
	#   sed/find/stat/id 等由 busybox 提供，无需额外安装。
	#
	#  ── ⚠️ 不再用 apk（2026-10-27，ISSUE #184 现场）──────────────────
	#  容器镜像已由 node:22-alpine 换成组织制品库的
	#  `docker.cnb.cool/liumou_site/docker/node:latest` —— 它**不是 alpine**：
	#  没有 /etc/apk、没有 apk 命令。于是「先换 apk 源、再 apk add curl」整段失效：
	#      sh: 5: apk: not found
	#      sh: 5: apk: not found
	#      [release-upload] ❌ 容器内装 curl 失败（镜像源与官方源都不可用）
	#  那句「镜像源与官方源都不可用」是**归因错误**：真相是这个镜像里没有 apk。
	#  三架构二进制已构建成功，只倒在上传这一步。
	#
	#  现在的做法：**以「有没有 curl」为准，别的都不猜**。
	#    · 镜像自带 curl       → 直接用（当前 node:latest 就是这种）；
	#    · 有 apk（alpine 系） → 换国内源后 apk add 兜底；
	#    · 都没有              → 明确报错并点名镜像，不静默降级。
	#  此外把 curl 版本打出来：「自带」还是「现装」在日志里一眼可见。
	CONTAINER_PREP="if ! command -v curl >/dev/null 2>&1; then
  if [ -n \"\${ALPINE_MIRROR:-}\" ] && [ -f /etc/apk/repositories ]; then
    sed -i \"s|dl-cdn.alpinelinux.org|\${ALPINE_MIRROR}|g\" /etc/apk/repositories
    apk add --no-cache --quiet curl >&2 \
      || { echo '[release-upload] ❌ 容器内 apk 装 curl 失败（apk 源不可用）' >&2; exit 1; }
  fi
fi
command -v curl >/dev/null 2>&1 || {
  echo '[release-upload] ❌ 容器镜像里没有 curl，也没有可用的 apk —— 无法上传 Release 附件' >&2
  echo \"[release-upload]    镜像：$NODE_IMAGE（换一个自带 curl 的 tag，或在 .cnb/env.yml 调 NODE_IMAGE）\" >&2
  exit 1
}
echo \"[release-upload] curl：\$(curl --version 2>/dev/null | head -n 1)\"
npm install -g --no-audit --no-fund --registry '$NPM_REGISTRY' '@cnbcool/cnb-cli@$CNB_CLI_VERSION' >&2"
	"$ENGINE_BIN" run --rm \
		-u "$(id -u):$(id -g)" \
		-e HOME=/tmp \
		-e TAG -e REPO -e MAKE_LATEST -e PRERELEASE -e DIST_DIR \
		-e RELEASE_NOTES \
		-e CNB_TOKEN -e CNB_WEB_ENDPOINT -e CNB_COMMIT \
		-e NPM_REGISTRY="$NPM_REGISTRY" \
		-e ALPINE_MIRROR="${ALPINE_MIRROR:-mirrors.tuna.tsinghua.edu.cn}" \
		-v "$ROOT_DIR:/work" -w /work \
		"$NODE_IMAGE" sh -c "$CONTAINER_PREP
$UPLOAD_SCRIPT"
fi
