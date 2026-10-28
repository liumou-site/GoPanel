#!/usr/bin/env bash
# ============================================================
#  把一批文件发布成 CNB Release 附件 —— 上传整段交给官方附件插件容器
#
#  为什么以「注释头 + 函数库」的形式存在（2026-10-28，ISSUE #212）：
#    用户拍板两条口径 ——「上传交给插件容器，不要自己搞」，
#    「dev 的滚动覆盖用先删除再重新发布」。原先这套逻辑是本仓库
#    release-upload-assets.sh 私有的；「同步到其他项目」时若各抄一份，
#    抄本之间必然漂移（本仓库已有前车之鉴：同一段上传逻辑曾在三个脚本里
#    各长一版，最后只有一版是对的）。所以把「插件怎么调」抽成这一份，
#    各项目只传自己的参数进来。
#
#  ── 用法（被调用方一定是 `bash`，不是 `sh`）──────────────────
#    . scripts/cnb/release-plugin.sh
#    release_plugin_publish \
#      --release-tag dev \
#      --release-name "RRoute dev" \
#      --release-notes-file /tmp/notes.md \
#      --kind pre \
#      --delete-old 1 \
#      --image  docker.cnb.cool/liumou_site/docker/attachments:latest \
#      -- ./dist/app.exe ./dist/SHA256SUMS.txt
#
#    —— 建/取版本 →（可选）先 DELETE 同名附件 → 插件 UPLOAD → 回读校验。
#       任何一步不成立都返回非 0 并点名原因，**不产假绿**。
#
#  ── 插件是插件，不是 shell 环境（踩过的坑，别回退）──────────
#  镜像是 `node:20-alpine` + `ENTRYPOINT /plugins/dist/entrypoint.js`，
#  上传全程在 node 内完成（取预签名地址 → 推字节 → 确认），不 shell out。
#  于是：
#    · **不要** `--entrypoint sh`：覆盖入口等于把上传逻辑关掉，
#      容器只吐一句「没有需要处理的附件」就退出（ISSUE #208 现场）；
#    · **不要**往容器里装 curl / cnb：那是「自己拼 API」时代的依赖清单，
#      现在没有缺件这回事（ISSUE #210 的 `缺少工具： cnb curl` 就是这么自造的）。
#  参数由环境变量驱动，一次调用只干一件事：
#    CNB_TOKEN / CNB_API_ENDPOINT / CNB_REPO_SLUG   鉴权与接入地址（平台注入）
#    PLUGIN_TYPE=UPLOAD|DELETE                      本次要干的事
#    PLUGIN_TAG                                     按 tag 定位 Release
#    PLUGIN_ATTACHMENTS                             JSON 数组清单（相对 cwd）
#
#  ── 滚动覆盖 = 先删后传 ────────────────────────────────────
#  插件的上传是「新增附件」，同名不覆盖 —— 不删就会在发布页堆出同一批文件名
#  的多份记录，客户端按附件时间判新旧也会跟着乱。所以滚动线（dev）先跑一次
#  DELETE 再 UPLOAD；一次性发布（tag 线）不删，删了等于自己把正式发布挖个洞。
#
#  ── 清单里写什么（ISSUE #219 现场 + 2026-10-28 双前缀翻车，别回退）──────
#  插件把**清单里的字符串当 glob** 去比对「相对 cwd 的 displayPath」，
#  所以清单必须和挂载布局对齐。我们挂的是 `-v "$workdir:/work/dist:ro" -w /work`，
#  displayPath 就是 `dist/<名>` —— 只写裸文件名一个字都对不上：
#  插件打印「检测到文件：[]」后**退出码 0** 收工，附件一个没上去。
#  （2026-10-28 构建 cnb-0kc-1k60nnrhb-002 就是这么红的：先删后传把旧的
#    三个归档删了，再「成功」地一个也没传。）
#  清单形态由 _rp_attach_list 统一给出：每个文件**只给一条** `dist/<名>`。
#  ⚠️ 曾经同时给 `dist/<名>` + `./dist/<名>` 两条「兼容」——实机构建
#    （2026-10-28 cnb-jjk-1k60p73r0-002）证明 micromatch 对两条**都匹配**
#    同一个 displayPath：每个产物被原样上传两遍（5 个附件传了 10 次），
#    发布页堆出双份记录、白烧一倍带宽。挂载布局由本文件写死，displayPath
#    恒为 `dist/<名>`，一条就够 —— 别再回退成双前缀。
#    改挂载布局时这里与 _RP_MOUNT_DIR 一起改，别只改一边。
#
#  ── 为什么仍然 `docker run`，而不是 stage 级 `image:` ────────
#  发布线多数落在自托管节点：官方形态下「构建脚本直接运行在宿主机上」，
#  stage 级 `image:` 会被平台忽略、甚至在派发阶段直接拒掉
#  （`Runner does not enable Docker.`，见 .cnb/dev.yml 的 website 段注释）。
#  保留 docker run 的壳，则在平台构建机与自托管节点上是同一份逻辑；
#  拿不到引擎就**明确报错**，不静默降级。
#
#  ── 版本由谁建 ─────────────────────────────────────────────
#  插件只认「已存在的 Release」，建版本与写描述只能走 API。这里按可用工具
#  依次降级，三条路径调同一个接口，口径不漂：
#    ① 宿主机 cnb CLI（平台构建机天然有）；
#    ② 宿主机 node + cnb-release-api.mjs（只用内置 fetch，不装依赖）；
#    ③ 插件镜像里的 node（node:20-alpine 自带 fetch）。
#
#  ⚠️ 可重入但不隐式：`release_plugin_publish` 不改调用方的标签语义
#     （make-latest / prerelease / draft 全由参数决定），也不删别人的附件。
# ============================================================

# 防重复 source（多个脚本共用时不重复定义）
[ "${_CNB_RELEASE_PLUGIN_SH:-}" = "1" ] && return 0
_CNB_RELEASE_PLUGIN_SH=1

_RP_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")/../.." && pwd)"
# 插件容器里产物目录的挂载点相对路径（-v "$workdir:/work/$_RP_MOUNT_DIR:ro" -w /work）。
# ⚠️ 它就是清单字符串的前缀：displayPath 相对 cwd，两边必须逐字对上（ISSUE #219）。
_RP_MOUNT_DIR=dist
_RP_NOTES_FILE=/tmp/.cnb-release-notes
_RP_UPLOAD_LOG=/tmp/.cnb-release-upload.log
_RP_DELETE_LOG=/tmp/.cnb-release-delete.log
_RP_VERIFY_JSON=/tmp/.cnb-release-verify.json
# 上传收尾标记：插件完成一次上传时会打这一行。
#  ⚠️ 必须用 `grep -F` 匹配固定串：它带方括号，当正则用会被解释成字符类，
#     于是「明明打了这一行也说没打到」（本地演练已复现）。
#  ⚠️ 插件镜像跟官方同步、收尾话术会漂（2026-10-28 现场镜像只打「结束上传」，
#     不再打这一行）：所以标记缺失**不单独判红**，还要看逐文件「上传成功」
#     条数（见 release_plugin_publish 里的上传判定）。
_RP_DONE_MARKER='[上传完成]'

_rp_log() { printf '[release-plugin] %s\n' "$*"; }
_rp_err() { printf '[release-plugin] ❌ %s\n' "$*" >&2; }

# ------------------------------------------------------------
# 容器引擎：先看显式指定，再认硬编码路径，最后 PATH
#  （自托管节点上 PATH 可能被改写，`command -v` 会落空 —— 与本仓库其它
#   ｜ 借容器的脚本同一口径）
# ------------------------------------------------------------
release_plugin_engine() {
	if [ -n "${UPLOAD_ENGINE:-}" ]; then
		printf '%s' "$UPLOAD_ENGINE"
		return 0
	fi
	for _e in /usr/bin/docker /usr/local/bin/docker; do
		if [ -x "$_e" ]; then printf '%s' "$_e"; return 0; fi
	done
	command -v docker 2>/dev/null || command -v podman 2>/dev/null || command -v nerdctl 2>/dev/null || true
}

# ------------------------------------------------------------
# 版本接口（建/取/改描述）：把三条工具路径收敛成同名的四个动作
#   设置 _RP_API_TOOL 后，调用 release_plugin_api <动作> [参数...]
#   动作：get-id / create / prerelease / body / latest
#  ⚠️ 每个动作**在所有分支上都 return 0**：调用方用「输出是否为空」判定，
#     非零退出码会借 set -e 把上游掐掉（本文件被 set -eu 的脚本 source）。
# ------------------------------------------------------------
_rp_api_init() {
	local repo="$1" tag="$2" image="$3"
	_RP_API_REPO="$repo"
	_RP_API_TAG="$tag"
	_RP_API_IMAGE="$image"
	_RP_API_MJS="$_RP_ROOT/scripts/cnb/cnb-release-api.mjs"
	if command -v cnb >/dev/null 2>&1; then
		_RP_API_TOOL="cnb"
		_rp_log "版本接口：宿主机 cnb CLI"
	elif command -v node >/dev/null 2>&1; then
		_RP_API_TOOL="node"
		_rp_log "版本接口：宿主机 node（scripts/cnb/cnb-release-api.mjs）"
	else
		_RP_API_TOOL="container"
		_rp_log "版本接口：插件镜像内的 node（$image）"
	fi
}

# 用插件镜像里的 node 跑同一份 mjs（宿主机既没 cnb 也没 node 时的兜底）
#  ⚠️ 函数名曾写成 `_rp_node_run`（调用方）与 `_rp_node_in_container`（定义）
#    两处不一致：`container` 分支一旦被选中就是「command not found」，
#    而它恰恰是自托管节点上一旦踩到就**必然**走的路径（ISSUE #217）。
_rp_node_run() {
	_RP_NODE_ENGINE="${_RP_NODE_ENGINE:-$(release_plugin_engine)}"
	[ -n "$_RP_NODE_ENGINE" ] || { _rp_err "需要用插件镜像里的 node，但找不到容器引擎" >&2; return 1; }
	"$_RP_NODE_ENGINE" run --rm -i \
		-e CNB_TOKEN -e CNB_API_ENDPOINT -e CNB_WEB_ENDPOINT \
		-e CNB_REPO_SLUG="$_RP_API_REPO" \
		-v "$_RP_ROOT/scripts/cnb:/work/scripts/cnb:ro" \
		--entrypoint node "$_RP_API_IMAGE" /work/scripts/cnb/cnb-release-api.mjs "$@"
}

# release_plugin_api get-id
# release_plugin_api create <make-latest:true|false> <prerelease:true|false> [target-commitish]
# release_plugin_api prerelease <release-id>
# release_plugin_api body <release-id> <file>
# release_plugin_api latest <release-id>
release_plugin_api() {
	local act="$1"; shift || true
	case "$_RP_API_TOOL" in
	cnb)
		case "$act" in
		get-id)
			# ⚠️ 只认第一个 id：版本详情里 assets 数组的每一项也带 id，
			#    贪婪匹配会把附件 id 当成版本 id（PasswordReset 仓库踩过）。
			#    输出是 YAML，`id:` 第一次出现就是版本自己的 id。
			# ⚠️ ISSUE #217 现场：这条 sed 写的是 `id:`（JSON 里没有这种形状），
			#    而 `--verbose` 打的是 **JSON**（`"id": "2105524351444844544"`），
			#    于是「版本明明在，脚本说没有」→ 上传 stage 判红。
			#    现在两种渲染都认：JSON 的 `"id": "42"` / `"id": 42`，
			#    以及 cnb CLI 默认（非 --verbose）的 YAML `id: "42"`。
			#    只取第一次出现（版本自己的 id；assets 里的 id 在后面）。
			cnb releases get-release-by-tag --repo "$_RP_API_REPO" --tag "$_RP_API_TAG" --verbose 2>/dev/null |
				awk 'match($0, /"id"[[:space:]]*:[[:space:]]*"?[^",]+/) {
					v = substr($0, RSTART, RLENGTH)
					sub(/^"id"[[:space:]]*:[[:space:]]*"?/, "", v)
					print v; exit
				} /^[[:space:]]*id:/ {
					v = $0; sub(/^[[:space:]]*id:[[:space:]]*/, "", v)
					gsub(/[",]/, "", v); print v; exit
				}'
			;;
		create)
			cnb releases post-release --repo "$_RP_API_REPO" --tag-name "$_RP_API_TAG" \
				--name "${_RP_API_NAME:-$_RP_API_TAG}" --make-latest "$1" \
				--target-commitish "${3:-${CNB_COMMIT:-}}" \
				$([ "$2" = "true" ] && echo --prerelease) >/dev/null 2>&1
			;;
		prerelease) cnb releases patch-release --repo "$_RP_API_REPO" --release-id "$1" --prerelease >/dev/null 2>&1 ;;
		body) cnb releases patch-release --repo "$_RP_API_REPO" --release-id "$1" --body-file "$2" >/dev/null 2>&1 ;;
		latest) cnb releases patch-release --repo "$_RP_API_REPO" --release-id "$1" --make-latest true >/dev/null 2>&1 ;;
		esac
		;;
	node)
		case "$act" in
		get-id) node "$_RP_API_MJS" get-release-by-tag --repo "$_RP_API_REPO" --tag "$_RP_API_TAG" 2>/dev/null || : ;;
		create)
			node "$_RP_API_MJS" post-release --repo "$_RP_API_REPO" --tag-name "$_RP_API_TAG" \
				--name "${_RP_API_NAME:-$_RP_API_TAG}" --make-latest "$1" \
				--target-commitish "${3:-${CNB_COMMIT:-}}" \
				$([ "$2" = "true" ] && echo --prerelease) >/dev/null 2>&1
			;;
		prerelease) node "$_RP_API_MJS" patch-release --repo "$_RP_API_REPO" --release-id "$1" --prerelease >/dev/null 2>&1 ;;
		body) node "$_RP_API_MJS" patch-release --repo "$_RP_API_REPO" --release-id "$1" --body-file "$2" >/dev/null 2>&1 ;;
		latest) node "$_RP_API_MJS" patch-release --repo "$_RP_API_REPO" --release-id "$1" --make-latest true >/dev/null 2>&1 ;;
		esac
		;;
	container)
		# 镜像里没有本仓库的 scripts 树以外的东西：只挂那一份 mjs
		case "$act" in
		get-id)
			# 同 cnb 分支：mjs 非 --verbose 时直接打 id，--verbose 时是 JSON。
			# 这里不带 --verbose，所以原样输出即可（stderr 静默只用于「探存在性」）。
			_rp_node_run get-release-by-tag --repo "$_RP_API_REPO" --tag "$_RP_API_TAG" 2>/dev/null || :
			;;
		create)
			_rp_node_run post-release --repo "$_RP_API_REPO" --tag-name "$_RP_API_TAG" \
				--name "${_RP_API_NAME:-$_RP_API_TAG}" --make-latest "$1" \
				--target-commitish "${3:-${CNB_COMMIT:-}}" \
				$([ "$2" = "true" ] && echo --prerelease) >/dev/null 2>&1
			;;
		prerelease) _rp_node_run patch-release --repo "$_RP_API_REPO" --release-id "$1" --prerelease >/dev/null 2>&1 ;;
		body) _rp_node_run patch-release --repo "$_RP_API_REPO" --release-id "$1" --body-file "$2" >/dev/null 2>&1 ;;
		latest) _rp_node_run patch-release --repo "$_RP_API_REPO" --release-id "$1" --make-latest true >/dev/null 2>&1 ;;
		esac
		;;
	esac
	return 0
}

# 回读整份版本详情（含附件列表）
#  ⚠️ 必须**脱离函数上下文**执行：函数整体带 `2>/dev/null` 时，
#     输出重定向会把里面每条命令的 stdout 一起吞掉（实机演练踩过：
#     校验文件恒 0 字节，看着像「附件都不在」）。
release_plugin_dump() {
	if [ "$_RP_API_TOOL" = "cnb" ]; then
		cnb releases get-release-by-tag --repo "$_RP_API_REPO" --tag "$_RP_API_TAG" --verbose 2>/dev/null || :
	elif [ "$_RP_API_TOOL" = "node" ]; then
		node "$_RP_API_MJS" get-release-by-tag --repo "$_RP_API_REPO" --tag "$_RP_API_TAG" --verbose 2>/dev/null || :
	else
		_rp_node_run get-release-by-tag --repo "$_RP_API_REPO" --tag "$_RP_API_TAG" --verbose 2>/dev/null || :
	fi
}

# 确保 Release 存在（不存在就建）。成功时把 id 写进 _RP_RELEASE_ID。
#  ⚠️ 建失败**不在这里 exit**：把「为什么没建成」的原始输出留给调用方先打出来，
#     再由调用方判红 —— 直接 exit 会让失败原因被后半段的判断盖住。
#  ⚠️ 建版本这一步的 stdout/stderr 落进 _RP_CREATE_LOG 并在失败时回放：
#     ISSUE #217 现场留下的唯一一句话是「拿不到 id —— 版本既没建成也没查到」，
#     而「为什么会建不成」（403 无权限 / 422 参数 / tag 已存在）被
#     `>/dev/null 2>&1` 吞掉了，等于把定位成本全推给下一个人。
release_plugin_ensure_release() {
	local make_latest="$1" prerelease="$2" target="${3:-}"
	# ⚠️ 日志路径**不要**用 `local`：本函数里带重定向的复合命令 `{ ...; } >"$file"`
	#    会在子 shell 里展开参数，而 `local` 变量在子 shell 里取到的是空串 ——
	#    症状是 `: No such file or directory`，看起来像「建版本没输出」。
	#    全局变量名带 _RP_ 前缀，与其它中间量一致。
	_RP_CREATE_LOG=/tmp/.cnb-release-create.log
	: >"$_RP_CREATE_LOG" 2>/dev/null || _RP_CREATE_LOG=/dev/null
	_RP_RELEASE_ID="$(release_plugin_api get-id)"
	if [ -n "$_RP_RELEASE_ID" ]; then
		_rp_log "Release $_RP_API_TAG 已存在（id=$_RP_RELEASE_ID）"
		[ "$prerelease" = "true" ] && release_plugin_api prerelease "$_RP_RELEASE_ID" >/dev/null 2>&1
		return 0
	fi
	_rp_log "创建 Release $_RP_API_TAG（make-latest=$make_latest prerelease=$prerelease）"
	# 不改 release_plugin_api 的签名（内部各分支自带 2>/dev/null，是给「探存在性」
	# 用的）：建版本这一次把输出截到文件，失败时回放 —— 静默只属于探测，
	# 不该属于「会动远端状态」的那一步。
	# ⚠️ `set -e` 必须**在赋值之前**关掉：`local rc=$?` 是单独一条赋值命令，
	#    出现在 set +e 之前就会被上一句的非零退出码直接掐掉（自测用例 1 现场）。
	local rc=0
	set +e
	release_plugin_api create "$make_latest" "$prerelease" "$target" >"$_RP_CREATE_LOG" 2>&1
	rc=$?
	set -e
	_RP_RELEASE_ID="$(release_plugin_api get-id)"
	if [ -n "$_RP_RELEASE_ID" ]; then
		_rp_log "Release $_RP_API_TAG 就绪（id=$_RP_RELEASE_ID）"
	else
		_rp_err "建 Release $_RP_API_TAG 之后仍然拿不到 id（create 退出码 $rc）"
		if [ -s "$_RP_CREATE_LOG" ]; then
			printf '[release-plugin] 建版本输出（末尾 10 行）：\n' >&2
			tail -n 10 "$_RP_CREATE_LOG" >&2
		else
			printf '[release-plugin] 建版本这一步一个字都没输出（rc=%s）\n' "$rc" >&2
		fi
	fi
	return 0
}

# ------------------------------------------------------------
# 插件调用：一次一件事
#   release_plugin_run <UPLOAD|DELETE> <引擎> <镜像> <tag> <清单json> <日志>
# ------------------------------------------------------------
release_plugin_run() {
	local type="$1" engine="$2" image="$3" tag="$4" list="$5" log="$6" work="$7"
	local rc=0
	# ⚠️ `set +e` 只包住这条管道，`PIPESTATUS[0]` 紧跟其后取值 ——
	#    中间插任何一条命令（哪怕只是 `set -e`）都会把 PIPESTATUS 覆盖掉，
	#    于是插件 exit 1 也会被判成成功（本地演练复现过这条假绿）。
	#    容器的 stdout 落盘，失败时由调用方把日志最后几行打出来。
	#  ⚠️ 插件参数走**导出的环境变量 + `-e NAME`**，不在命令行上拼 `-e NAME=值`：
	#    只在命令行给值时，有些 `sh` 实现（busybox/dash）不给该名字定义环境变量，
	#    插件读到的仍是空串 —— 症状是「清单明明传了，插件说没有需要处理的附件」。
	#    导出后 `-e NAME` 透传的是**已存在的值**，两种 sh 下行为一致。
	_p_attachments="$list"
	export CNB_REPO_SLUG _p_attachments
	set +e
	CNB_REPO_SLUG="$CNB_REPO_SLUG" \
		PLUGIN_TYPE="$type" \
		PLUGIN_TAG="$tag" \
		PLUGIN_ATTACHMENTS="$_p_attachments" \
		PLUGIN_TTL=0 \
		TZ=Asia/Shanghai \
		"$engine" run --rm \
		-e CNB_TOKEN -e CNB_API_ENDPOINT -e CNB_WEB_ENDPOINT \
		-e CNB_REPO_SLUG \
		-e PLUGIN_TYPE \
		-e PLUGIN_TAG \
		-e PLUGIN_ATTACHMENTS \
		-e PLUGIN_TTL \
		-e TZ \
		-v "$work:/work/$_RP_MOUNT_DIR:ro" -w /work \
		"$image" >"$log" 2>&1
	rc=$?
	set -e
	# 插件输出照旧回放到 CI 日志（失败时这段就是第一手证据）
	[ -s "$log" ] && cat "$log"
	return "$rc"
}

# 把绝对路径清单转成插件要的 JSON 数组（相对 cwd，即挂载点 /work）
#
# ⚠️ 清单里的路径必须**带上相对挂载点的那一层目录**（ISSUE #219 现场）。
#    插件（cnbcool/attachments）解析清单的链路是：
#      PLUGIN_ATTACHMENTS → AttachmentParser.parseAttachment(path)
#      → find([path])：walkdir 遍历 cwd，displayPath = 相对 cwd 的路径
#      → globFilter → micromatch(displayPath, [path])
#    micromatch 拿**清单里的字符串**当 glob 去比对 displayPath，两边必须对上。
#    我们挂的是 `-v "$workdir:/work/dist:ro" -w /work`，
#    displayPath 于是是 `dist/GoPanel-linux-amd64.tar.gz` —— 带 `dist/` 这一层。
#    旧写法只给裸文件名（`GoPanel-linux-amd64.tar.gz`），一个字都对不上：
#    插件打印「检测到文件：[]」然后**退出码 0** 收工（静默空跑），
#    我们的收尾标记判定把它抓成红 —— 红对了，但根因在清单形态。
#    改挂载布局时这里与 _RP_MOUNT_DIR 一起改，别只改一边（ISSUE #219）。
#    ⚠️ 每个文件只给一条：2026-10-28 实机（cnb-jjk-1k60p73r0-002）证明
#       `dist/<名>` 与 `./dist/<名>` 两条会被 micromatch 同时命中，
#       每个产物上传两遍 —— 双前缀「兼容」是白烧带宽 + 发布页堆双份。
_rp_attach_rel() {
	printf '%s/%s' "$_RP_MOUNT_DIR" "$(basename "$1")"
}
_rp_attach_list() {
	local out="[" sep="" rel
	for f in "$@"; do
		rel="$(_rp_attach_rel "$f")"
		out="$out$sep\"$rel\""
		sep=","
	done
	printf '%s]' "$out"
}

# ------------------------------------------------------------
# 上传后回读校验：退出码 0 ≠ 附件真的挂上了，逐名核对一遍
#   release_plugin_verify <json 文件> <预期文件名...>
# ------------------------------------------------------------
release_plugin_verify() {
	local json="$1"; shift || true
	local names missing="" n b
	# 附件名：从版本详情里抠 `name: "..."` 的值。
	#  ⚠️ 用 awk 而**不用 sed**：sed 的字符类里写两个连续引号（`[^"]`）在本环境
	#     实测会整行不匹配，症状是「文件明明传上去了，校验说一个都没有」。
	#     awk 这边要避开的是另一种行：CNB 的紧凑 JSON 里有
	#     `assets[2]{name,path}:` —— 它含 `name` 不含 `name: `，故锚带空格的
	#     `name: `，并用引号切分取第 2 段。
	#  ⚠️ 两种渲染都要认（同 id 那条教训）：cnb CLI 的 `--verbose` 打 JSON
	#     （`"name": "A.txt"`），mjs 的 --verbose 也是 JSON。只认 YAML 的
	#     `name: "A.txt"` 会让「附件明明挂上了，校验说一个都没有」。
	names="$(awk '
		match($0, /"name"[[:space:]]*:[[:space:]]*"[^"]*"/) {
			v = substr($0, RSTART, RLENGTH); sub(/^"name"[[:space:]]*:[[:space:]]*"/, "", v); sub(/"$/, "", v); print v; next
		}
		/^[[:space:]]*name: / { v = $0; sub(/^[[:space:]]*name:[[:space:]]*/, "", v); gsub(/"/, "", v); print v }
	' "$json" 2>/dev/null || :)"
	if [ -z "$names" ]; then
		_rp_err "版本 $_RP_API_TAG 上一个附件都没有 —— 插件说传完了，接口却看不到" >&2
		return 1
	fi
	for n in "$@"; do
		b="$(basename "$n")"
		printf '%s\n' "$names" | grep -Fxq "$b" || missing="$missing $b"
	done
	if [ -n "$missing" ]; then
		_rp_err "这些附件没有出现在版本 $_RP_API_TAG 上：$missing" >&2
		return 1
	fi
	return 0
}

# ------------------------------------------------------------
# 主入口
#
#   release_plugin_publish [选项] -- <文件>...
#
#   --release-tag <tag>        必填，Release 标签
#   --repo <slug>              目标仓库，默认 CNB_REPO_SLUG（跨仓发布时显式给）
#   --release-name <name>      版本标题，默认同 tag
#   --release-notes <text>     版本描述
#   --release-notes-file <f>   版本描述（文件优先于 --release-notes）
#   --kind pre|stable          预发布标记，默认 stable
#   --make-latest true|false   是否设为最新版本，默认 true（滚动线应给 false）
#   --target-commitish <sha>   版本指向的提交，默认 CNB_COMMIT
#   --workdir <dir>            挂进容器的产物目录，默认这些文件的公共父目录
#   --delete-old 0|1           先删同名附件再传，默认 0（滚动覆盖给 1）
#   --image <ref>              插件镜像，默认 ATTACHMENTS_IMAGE / 官方同步镜像
#   --engine <path>            容器引擎，默认自动探测
#   --require-marker <text>    上传日志里希望出现的收尾标记，默认 [上传完成]
#                              （标记缺失但逐文件「上传成功」条数够也算过：
#                               插件镜像跟官方同步，收尾话术会漂）
# ------------------------------------------------------------
release_plugin_publish() {
	local tag="" repo="${CNB_REPO_SLUG:-}" name="" notes="" notes_file="" kind="stable"
	local make_latest="true" target="${CNB_COMMIT:-}" workdir="" delete_old="0"
	local image="${UPLOAD_IMAGE:-${ATTACHMENTS_IMAGE:-docker.cnb.cool/liumou_site/docker/attachments:latest}}"
	# ⚠️ 收尾标记的默认值**必须让 `:-` 两边都带引号**：
	#    写成 `"${X:-$_RP_DONE_MARKER}"` 时，未设 X 会让整个参数被当成
	#    赋值而把标记吞进 marker 变量里 —— 症状是「上传日志明明有那行，
	#    校验却说没有」（本地演练复现）。这里用显式 if 兜底，不留这个坑。
	local engine="" marker=""
	if [ -n "${RELEASE_PLUGIN_DONE_MARKER:-}" ]; then
		marker="$RELEASE_PLUGIN_DONE_MARKER"
	else
		marker="$_RP_DONE_MARKER"
	fi
	local files=()

	while [ $# -gt 0 ]; do
		case "$1" in
		--) shift; files=("$@"); break ;;
		--release-tag) tag="$2"; shift 2 ;;
		--repo) repo="$2"; shift 2 ;;
		--release-name) name="$2"; shift 2 ;;
		--release-notes) notes="$2"; shift 2 ;;
		--release-notes-file) notes_file="$2"; shift 2 ;;
		--kind) kind="$2"; shift 2 ;;
		--make-latest) make_latest="$2"; shift 2 ;;
		--target-commitish) target="$2"; shift 2 ;;
		--workdir) workdir="$2"; shift 2 ;;
		--delete-old) delete_old="$2"; shift 2 ;;
		--image) image="$2"; shift 2 ;;
		--engine) engine="$2"; shift 2 ;;
		--require-marker) marker="$2"; shift 2 ;;
		*) _rp_err "未知参数：$1" >&2; return 2 ;;
		esac
	done

	[ -n "$tag" ] || { _rp_err "--release-tag 未给" >&2; return 2; }
	[ -n "$repo" ] || { _rp_err "--repo 未给，且 CNB_REPO_SLUG 为空" >&2; return 2; }
	[ "${#files[@]}" -gt 0 ] || { _rp_err "没有待发布文件（-- 后面是空的）" >&2; return 2; }
	[ "$kind" = "pre" ] && local prerelease="true" || local prerelease="false"
	[ "$kind" = "pre" ] || [ "$kind" = "stable" ] || { _rp_err "--kind 只能是 pre 或 stable（拿到 $kind）" >&2; return 2; }

	# 文件必须真的在：少一个就会白跑一次「删 → 建 → 传」，而报错落在上传那步
	local f missing=""
	for f in "${files[@]}"; do
		[ -s "$f" ] || missing="$missing $f"
	done
	if [ -n "$missing" ]; then
		_rp_err "这些文件不在本地（缺文件或 0 字节）：$missing" >&2
		_rp_err "多半是构建 stage 没跑，或容器没把产物写进挂载目录" >&2
		return 1
	fi

	# 产物目录：默认取第一个文件所在目录（插件只挂这一层，清单相对 cwd）
	if [ -z "$workdir" ]; then
		workdir="$(cd "$(dirname "${files[0]}")" && pwd)"
	fi
	local abs=()
	for f in "${files[@]}"; do
		case "$f" in
		/*) abs+=("$f") ;;
		*) abs+=("$(cd "$(dirname "$f")" && pwd)/$(basename "$f")") ;;
		esac
	done

	# 引擎
	[ -n "$engine" ] || engine="$(release_plugin_engine)"
	if [ -z "$engine" ] || ! "$engine" info >/dev/null 2>&1; then
		{
			_rp_err "没有可用的容器引擎 —— 上传由附件插件容器完成，没有引擎就传不了"
			printf '  · 容器引擎：%s（info 探活失败）\n' "${engine:-未找到}"
			printf '  · 平台构建机需要 services: [docker]；自托管节点需要自带 docker。\n'
			printf '  · 环境侧问题（dockerd 未运行 / socket 无权限）由运维处理。\n'
		} >&2
		return 1
	fi

	# 镜像（显式拉取 + 有限重试：docker run 的隐式拉取失败只抛引擎级错误，看不出是哪面镜像）
	if [ -f "$_RP_ROOT/scripts/cnb/toolchain-image.sh" ]; then
		# shellcheck source=scripts/cnb/toolchain-image.sh
		. "$_RP_ROOT/scripts/cnb/toolchain-image.sh"
	fi
	if ! "$engine" image inspect "$image" >/dev/null 2>&1; then
		# 自测跳板：镜像检查换成固定函数名，自测里 stub 掉（默认仍走真拉取）
		if ! command -v "${RELEASE_PLUGIN_PULL_IMAGE:-cnb_pull_image}" >/dev/null 2>&1 ||
			! "${RELEASE_PLUGIN_PULL_IMAGE:-cnb_pull_image}" "$engine" "$image"; then
			_rp_err "插件镜像不可用（拉取重试后仍失败）：$image" >&2
			_rp_err "这是**拉镜像**失败（registry 502 / 连接重置 / 无权限），不是插件逻辑问题" >&2
			return 1
		fi
	fi

	# 版本：先确保它存在（插件只认已存在的 Release）
	_rp_api_init "$repo" "$tag" "$image"
	_RP_API_NAME="${name:-$tag}"
	release_plugin_ensure_release "$make_latest" "$prerelease" "$target"
	if [ -z "$_RP_RELEASE_ID" ]; then
		{
			_rp_err "拿不到 Release $tag 的 id —— 版本既没建成也没查到"
			printf '  · 目标仓库：%s\n' "$repo"
			printf '  · 插件上传要求 Release 先存在；上面若有报错，先看 status / errmsg\n'
		} >&2
		return 1
	fi

	# 版本描述（滚动线写提交信息；写失败只告警 —— 附件才是发布本体）
	if [ -n "$notes_file" ] && [ -s "$notes_file" ]; then
		if release_plugin_api body "$_RP_RELEASE_ID" "$notes_file"; then
			_rp_log "✓ 版本描述已更新（$notes_file）"
		else
			_rp_log "⚠️ 版本描述更新失败，附件不受影响"
		fi
	elif [ -n "$notes" ]; then
		printf '%s\n' "$notes" >"$_RP_NOTES_FILE"
		if release_plugin_api body "$_RP_RELEASE_ID" "$_RP_NOTES_FILE"; then
			_rp_log "✓ 版本描述已更新"
		else
			_rp_log "⚠️ 版本描述更新失败，附件不受影响"
		fi
	fi

	local list
	list="$(_rp_attach_list "${abs[@]}")"
	_rp_log "插件上传：$engine run --rm $image（PLUGIN_TYPE=UPLOAD PLUGIN_TAG=$tag）"
	_rp_log "附件清单：$list"

	if [ "$delete_old" = "1" ]; then
		_rp_log "先删后传：清掉本次要传的同名附件"
		if release_plugin_run DELETE "$engine" "$image" "$tag" "$list" "$_RP_DELETE_LOG" "$workdir"; then
			_rp_log "✓ 同名附件已清理"
		elif grep -qE '附件不存在|ASSET_NOT_FOUND' "$_RP_DELETE_LOG"; then
			_rp_log "目标上本来没有这些附件（首次发布），跳过删除"
		else
			{
				_rp_err "覆盖前删除同名附件失败 —— 不清掉就上传会在发布页堆出多份同名附件"
				printf '  · 插件输出见上方；确认插件可用后重跑，或临时关掉「先删后传」（会堆附件）\n'
			} >&2
			return 1
		fi
	fi

	local up_rc=0
	release_plugin_run UPLOAD "$engine" "$image" "$tag" "$list" "$_RP_UPLOAD_LOG" "$workdir" || up_rc=$?
	if [ "$up_rc" -ne 0 ]; then
		{
			_rp_err "插件上传失败（退出码见上），本次产物没有上去"
			if [ "$delete_old" = "1" ]; then
				printf '  ⚠️ 旧附件已在「先删后传」第一步被清掉：发布页上现在**没有**这批附件\n'
				printf '     —— 别把「页面还在」当成「上传成功」\n'
			fi
			printf '  · 插件：%s（PLUGIN_TYPE=UPLOAD PLUGIN_TAG=%s）\n' "$image" "$tag"
			printf '  · 清单：%s\n' "$list"
		} >&2
		# 插件输出的尾巴：失败时这就是第一手证据（文件为空说明容器压根没出字）
		if [ -s "$_RP_UPLOAD_LOG" ]; then
			printf '[release-plugin] 插件输出（末尾 20 行）：\n' >&2
			tail -n 20 "$_RP_UPLOAD_LOG" >&2
		else
			printf '[release-plugin] 插件一个字都没输出（日志为空）—— 多半是入口/镜像问题\n' >&2
		fi
		return 1
	fi
	# ── 上传判定（2026-10-28 放宽，别回退成「只认收尾标记」）──────────
	#  退出码 0 ≠ 传完了，但「传没传完」也不能只押在收尾标记上：
	#  插件镜像跟官方同步，收尾话术会漂 —— 2026-10-28 现场
	#  （cnb-jjk-1k60p73r0-002）镜像只打「结束上传」，不再打「[上传完成]」，
	#  10 个附件全部上传成功却被判红。现在两条证据**任满足其一**即放行：
	#    ① 收尾标记（默认 [上传完成]，--require-marker 可换）；
	#    ② 日志里逐文件「上传成功」条数 ≥ 清单文件数（插件每个文件传完
	#       都打一行「<附件名>：上传成功」，这是比收尾话术更硬的证据）。
	#  两条都没有 = 空跑（ISSUE #219：检测到文件：[] 后退出码 0），照旧判红；
	#  真正的兜底仍是后面的回读校验 —— 附件没挂上版本，怎么都过不去。
	#  ⚠️ grep -c 无匹配时退出码 1：命令替换必须带 `|| :`，否则 set -e
	#     会在这里把整个 publish 掐掉（本文件其他地方的同类教训同源）。
	local expect=${#abs[@]} okcnt=0
	okcnt="$(grep -c '上传成功' "$_RP_UPLOAD_LOG" 2>/dev/null || :)"
	case "$okcnt" in '' | *[!0-9]*) okcnt=0 ;; esac
	if ! grep -qF -- "$marker" "$_RP_UPLOAD_LOG"; then
		if [ "$okcnt" -ge "$expect" ]; then
			_rp_log "⚠️ 上传日志里没有「$marker」，但逐文件「上传成功」$okcnt/$expect 条 —— 按成功行放行"
		else
			{
				_rp_err "插件跑了，但上传没有真正完成（标记「$marker」缺失，「上传成功」$okcnt/$expect 条）"
				printf '  · 插件：%s\n' "$image"
				printf '  · 清单：%s\n' "$list"
				printf '  · 镜像入口 / 架构：\n'
				"$engine" image inspect -f '    Entrypoint={{json .Config.Entrypoint}} Cmd={{json .Config.Cmd}} Os/Arch={{.Os}}/{{.Architecture}}' "$image" 2>&1 | sed 's/^/  /'
			} >&2
			return 1
		fi
	fi
	_rp_log "✓ Release $tag 附件上传完成"

	# 回读校验（刚传完可能有一两秒可见延迟）
	local try=0 ok=0
	while [ "$try" -lt 5 ]; do
		release_plugin_dump >"$_RP_VERIFY_JSON"
		if [ -s "$_RP_VERIFY_JSON" ] && release_plugin_verify "$_RP_VERIFY_JSON" "${abs[@]}"; then
			ok=1
			break
		fi
		try=$((try + 1))
		# 刚传完可能有一两秒可见延迟；自测里用 RELEASE_PLUGIN_VERIFY_SLEEP=0 把它压掉
		sleep $((try * 2 * ${RELEASE_PLUGIN_VERIFY_SLEEP:-1}))
	done
	if [ "$ok" != "1" ]; then
		{
			_rp_err "上传后回读校验失败（重试 $try 次）"
			printf '  · 版本 %s / 仓库 %s\n' "$tag" "$repo"
			[ "$delete_old" = "1" ] && printf '  ⚠️ 滚动发布已删掉旧附件：页面上这批附件缺失就是真的缺失\n'
		} >&2
		return 1
	fi
	_rp_log "✓ 清单上的 ${#abs[@]} 个附件都在版本 $tag 上"
	return 0
}
