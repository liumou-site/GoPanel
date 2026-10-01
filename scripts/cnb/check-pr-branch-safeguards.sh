#!/usr/bin/env bash
# ============================================================
#  PR 分支「外围改动」安全门禁（回归 CNB PR #162）
#
#  ── 为什么需要 ──────────────────────────────────────────────
#  PR 门禁（.cnb/pr.yml）取的是「预合并后」代码，即 **PR 分支**的配置。
#  但 PR 分支不是可信输入：按开放标准，**任何有写权限的人都能推分支**，
#  而同仓库分支推上去会**立即触发 push 型流水线**（本仓库的
#  dev 线 = master.push → 自托管构建机 → 推送公网镜像）。
#  也就是说：一个本该只改业务代码的 PR，顺手改几条流水线断言就可能
#  把 PR 门禁改成「永远绿」（假绿），并让 PR 分支的 push 流水线
#  跑在生产构建机上 —— 这两点都不该靠「评审时留意」来防。
#
#  ── 本门禁做什么 ────────────────────────────────────────────
#  只断言「**只读检查**」类改动，确认 PR 分支没有顺手放宽任何一条：
#    1. 顶层 key 不得重复 / 不得新增（include 合并是「同名后者覆盖」，
#       多写一个 `master:` 就能把 dev 线整个换掉 —— 静默生效）；
#    2. 所有分支触发（`<branch>:` 下的 push / pull_request / tag_push）必须
#       仍来自**受信清单**（.cnb/*.yml，且必须是入口 .cnb.yml 显式 include 的文件）；
#       改动文件本身**不做限制**（这正是要审的业务代码）；
#    3. 现有分支触发的条件（分支匹配）必须与基线一致 —— 只能从基线 read 出来，
#       PR 分支不得在受信文件里做任何调整；
#    4. runner.{namespace,tags} 必须与基线逐项一致 —— 落点不许被 PR 分支换掉；
#    5. `services:` 不得出现在任何受信文件里（ISSUE #144/#145：
#       自托管节点上声明它会让平台 Prepare 以 `-v .../:undefined` 失败，返回码 125）；
#    6. 门禁脚本不得被删/注水（含 ISSUE #163 新增的 host-engine.sh ——
#       dev 线门禁的引擎解析靠它；旧的 host-docker-env.sh 已随节点直连方案删除）。
#
#  ⚠️ 口径与边界（写清楚，避免越权 / 误伤）：
#    · 本门禁**只在 pr.yml 挂载**（pull_request 事件），dev / release 线不引用它，
#      因此改 .cnb/** 的**有意**改动走 push 线照常生效，不会自我锁死；
#    · 它是「同一 PR 内自我一致」的只读检查，**不阻止**后续单独 PR 调整流水线；
#    · 触发来源的「受信」= .cnb/*.yml + 入口 include 清单，不引入仓库外事实，
#      因此不依赖 PR 环境缺权限的 API。
#
#  ── 基线为什么取自 git 历史 ─────────────────────────────────
#  必须用「合并目标分支（push 侧）」的版本做基线，否则 PR 分支自己改了再自比，
#  天然恒等 —— 那就成了假绿。PR 事件下取基线顺序：
#    PR_BASE_SHA（平台注入，推荐）→ 兜底：当前提交的第一父提交（merge-base 近似）。
#  基线缺失时**明确失败**（宁可红，不给假绿）；纯本地探测可 CLAMP 跳过。
#
#  ── 停用状态（2026-09-22，ISSUE #195）──────────────────────
#  PR 线已停用：`.cnb/pr.yml` 不再被 `.cnb.yml` include，本脚本随之不再被执行。
#  文件保留（不是删除）是为了「恢复 PR 门禁时直接把原基线搬回来」——
#  归档口径：**注释行归档**（行首 `# `，见文件末尾），不再用
#  `: <<'X' ... X` heredoc —— 后者对 `{ ... } > 日志` 命令组不生效，
#  曾导致「已停用」的比对照常执行并在日志里判红（ISSUE #204 复查修正）；
#  扫描对象从「全部受信 YAML」变成「基线 + 未停用的受信 YAML」：
#    · 基线版本里的 PR 落点（services: / docker.image）不再参与比对（文件已非触发载体）；
#    · pr.yml 里作为「原配置副本」保留的 `services:` 不会被误判成红线违规。
#  ⚠️ 恢复方式：pr.yml 改回 include + 去掉归档段的行首 `# `。
#
#  用法：
#    PR_BASE_SHA=<base-sha> bash scripts/cnb/check-pr-branch-safeguards.sh
#    bash scripts/cnb/check-pr-branch-safeguards.sh --local   # 本地：无基线则跳过
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

ENTRY=".cnb.yml"
ALLOW_LOCAL_SKIP=0
[ "${1:-}" = "--local" ] && ALLOW_LOCAL_SKIP=1

fail=0
ok() { printf '[check-pr-branch-safeguards] ✅ %s\n' "$1"; }
bad() {
	printf '[check-pr-branch-safeguards] ❌ %s\n' "$1" >&2
	fail=1
}
warn() { printf '[check-pr-branch-safeguards] ⚠️  %s\n' "$1"; }

# ------------------------------------------------------------
# 0. 基线定位（合并目标分支的版本）
# ------------------------------------------------------------
BASE_REF="${PR_BASE_SHA:-${CNB_PULL_REQUEST_BASE_SHA:-}}"
if [ -z "$BASE_REF" ]; then
	BASE_REF="$(git rev-parse --verify -q 'HEAD^' || true)"
	[ -n "$BASE_REF" ] && warn "未注入 PR_BASE_SHA，回退用 HEAD^=$BASE_REF 作基线（近似合并目标）"
fi
if [ -z "$BASE_REF" ] || ! git cat-file -e "$BASE_REF:$ENTRY" 2>/dev/null; then
	if [ "$ALLOW_LOCAL_SKIP" = "1" ]; then
		echo '[check-pr-branch-safeguards] ⚠️  本地探测：拿不到基线版本，跳过（CI 中会判红）'
		exit 0
	fi
	bad "拿不到合并目标分支的 ${ENTRY}（基线）—— 无法做只读一致性检查，宁可判红不给假绿"
	echo '[check-pr-branch-safeguards] ❌ 基线缺失' >&2
	exit 1
fi
echo "[check-pr-branch-safeguards] 基线：$BASE_REF（$(git log -1 --format=%h "$BASE_REF")）"
echo '[check-pr-branch-safeguards] 本脚本当前只服务 release 线（PR 线已停用，ISSUE #195）'

# ------------------------------------------------------------
# 1. 入口 include 清单：必须是「固定清单」，PR 分支不得增删
#    include 合并语义 = 数组追加、对象同名键后者覆盖；多 include 一个文件
#    就能以「后者覆盖」的方式换掉任一顶层 key。
# ------------------------------------------------------------
list_includes() { # list_includes <git-rev | ""(工作区)>
	_rev="$1"
	if [ -n "$_rev" ]; then
		git show "$_rev:$ENTRY" 2>/dev/null
	else
		cat "$ENTRY"
	fi | sed -n '/^include:/,/^[^ -]/p' | sed -n 's/^[[:space:]]*-[[:space:]]*//p' | sed 's/[[:space:]]*$//'
}

INC_NOW="$(list_includes "")"
INC_BASE="$(list_includes "$BASE_REF")"

# release 线（仍启用）用「基线版 include 清单」做受信判定。
# ⚠️ 不能用「当前」清单：release 变化来自 PR 分支本身，当前清单是自比（恒等 → 假绿）。
INC_RELEASE_BASE="$(printf '%s\n' "$INC_BASE" | grep -Fxv -e '.cnb/pr.yml' || true)"

# ⚠️ 不用进程替换 `<(...)`：它是 bash 专有语法，而本脚本会被 `dash -n` 检查
#    （scripts/cnb/check-posix-sh.sh 的清单里就有它）→ `Syntax error: "(" unexpected`。
#    改用临时文件做集合差（mktemp 缺失时退到 TMPDIR 固定名）。
_diff_sets() { # _diff_sets <当前清单> <基线清单>
	_tmp="${TMPDIR:-/tmp}/cnb-safeguards.$$"
	printf '%s\n' "$1" | grep -Fxv -e '' > "$_tmp.now"
	printf '%s\n' "$2" | grep -Fxv -e '' > "$_tmp.base"
	grep -Fxvf "$_tmp.base" "$_tmp.now" || true
	rm -f "$_tmp.now" "$_tmp.base"
}
# ⚠️ ISSUE #195：比较集合统一用「基线版 release 清单」。
#    · 用「当前」清单做差集 = 拿 PR 分支改完的结果自比 → 恒等、永远绿（假绿）；
#    · 当前清单里少了 `.cnb/pr.yml` 属**已声明的停用动作**，不算「偷偷换线」。
INC_RELEASE_NOW="$(printf '%s\n' "$INC_NOW" | grep -Fxv -e '.cnb/pr.yml' || true)"
added="$(_diff_sets "$INC_RELEASE_NOW" "$INC_RELEASE_BASE")"
removed="$(_diff_sets "$INC_RELEASE_BASE" "$INC_RELEASE_NOW")"
if [ -z "$added" ] && [ -z "$removed" ]; then
	ok "${ENTRY} 的 release 线 include 清单未变（$(printf '%s\n' "$INC_RELEASE_NOW" | grep -c .) 个文件）"
else
	[ -n "$added" ] && bad "${ENTRY} 新增 include（后者会覆盖同名顶层 key，需人工确认）：$(printf '%s' "$added" | tr '\n' ' ')"
	[ -n "$removed" ] && bad "${ENTRY} 删除 include：$(printf '%s' "$removed" | tr '\n' ' ')"
fi
if printf '%s\n' "$INC_NOW" | grep -Fxq '.cnb/pr.yml'; then
	ok "${ENTRY} 仍在 include .cnb/pr.yml（PR 线启用）"
else
	ok "${ENTRY} 未 include .cnb/pr.yml（PR 线停用，ISSUE #195）"
fi

# ------------------------------------------------------------
# 2. 触发来源受信：PR 分支里的分支触发只允许来自受信清单
# ------------------------------------------------------------
# 顶层（缩进 0）的对象 key 即「分支/兜底段」；其下出现的
# push / pull_request / tag_push 即触发事件。
# ⚠️ 不用 `mapfile -t` / `"${ARR[@]}"`：bash 专有，dash 下 Syntax error
#    （本脚本在 check-posix-sh.sh 的 `dash -n` 清单里）。
BRANCH_KEYS="$(grep -nE '^[A-Za-z0-9_"$*./-]+:[[:space:]]*$' "$ENTRY" | grep -v '^[0-9]*:include:' | sed 's/^[0-9]*://' | sed 's/:[[:space:]]*$//' | tr -d '"')"
if [ -n "$BRANCH_KEYS" ]; then
	ok "${ENTRY} 里未发现意外的内联分支触发（仅顶层 include/约定）：$(printf '%s' "$BRANCH_KEYS" | tr '\n' ' ')"
else
	ok "${ENTRY} 只做 include 聚合，无内联分支触发"
fi

untrusted=""
for f in .cnb/*.yml .cnb/*.yaml; do
	[ -f "$f" ] || continue
	if printf '%s\n' "$INC_RELEASE_BASE" | grep -Fxq "$f"; then
		continue
	fi
	# ⚠️ ISSUE #195：停用中的 pr.yml 里仍留着 `pull_request:`（这是「原配置副本」，
	#    不是运行配置——文件已不在 include 清单里，平台不会加载它），不算违规。
	#    判据：它是否被当前 include 引用，而不是它内部写了什么。
	if [ "$f" = '.cnb/pr.yml' ] && ! printf '%s\n' "$INC_RELEASE_NOW" | grep -Fxq "$f"; then
		continue
	fi
	if grep -qE '^[[:space:]]+(push|pull_request|tag_push):[[:space:]]*$' "$f"; then
		untrusted="$untrusted $f"
	fi
done
if [ -n "$untrusted" ]; then
	bad "存在「未被 ${ENTRY} include 的文件里却写了分支触发」= 会静默覆盖受信配置：$untrusted"
else
	ok "所有分支触发均来自 ${ENTRY} 的 include 清单"
fi

# ------------------------------------------------------------
# 3. 顶层 key 唯一性（工作区，含所有受信文件）
# ------------------------------------------------------------
# 用「行首缩进为 0 且形如 key:」的行统计；同名即后者覆盖前者。
dup="$( {
	# ⚠️ 只用「入口 + 基线 release 清单」的文件集：PR 分支可控的文件（含停用中的
	#    pr.yml）不该被拉进来做一致性判定，否则它自己写重 key 会把 PR 判红。
	for f in "$ENTRY" $(printf '%s\n' "$INC_RELEASE_BASE" | grep -Fxv -e ''); do
		[ -f "$f" ] || continue
		sed -n 's/^\([A-Za-z0-9_"$.*/-]*\):[[:space:]]*$/\1/p' "$f"
	done
} | sed 's/"//g' | sort | uniq -d)"
if [ -n "$dup" ]; then
	bad "顶层 key 重复（include 合并时后者会静默覆盖前者）：$(printf '%s' "$dup" | tr '\n' ' ')"
else
	ok "顶层 key 全局唯一（无同名覆盖风险）"
fi

# ------------------------------------------------------------
# 4. 分支触发条件与 runner 落点：不得被 PR 分支调整
# ------------------------------------------------------------
# 基线里所有分支触发所在文件 + 其行「上下文指纹」必须原样保留。
check_file_identical() { # check_file_identical <文件> <描述>
	_f="$1"
	_desc="$2"
	if ! git cat-file -e "$BASE_REF:$_f" 2>/dev/null; then
		warn "$_f 在基线不存在，跳过「$_desc」比对（新增文件需人工确认）"
		return 0
	fi
	# ⚠️ 同样不用进程替换 `<(...)`（bash 专有，dash 下 Syntax error）：
	#    基线版本先落到临时文件再比对。
	_base_tmp="${TMPDIR:-/tmp}/cnb-safeguards-base.$$"
	git show "$BASE_REF:$_f" > "$_base_tmp" 2>/dev/null || true
	if diff -q "$_base_tmp" "$_f" >/dev/null 2>&1; then
		ok "$_f 与基线一致（$_desc 未被 PR 分支调整）"
	else
		bad "$_f 与基线不一致（$_desc 属于必须由维护者确认的改动）："
		diff -u "$_base_tmp" "$_f" | sed -n '1,40p' | sed 's/^/      /' >&2
	fi
	rm -f "$_base_tmp"
}

# 只有「当前仍被入口 include 的分支触发所在文件」需要原样：
#   dev.yml / release.yml / env.yml（PR 线停用后 pr.yml 已退出该集合）。
#   —— 它们是触发条件与落点的载体；checks.yml 等纯门禁片段允许调整，
#      但下面第 5 步会单独断言其中的安全红线。
#
# ⚠️ ISSUE #195：PR 线是否已停用 = 入口 include 里有没有 `.cnb/pr.yml`。
#    只看「基线里写过 pull_request」会把停用动作本身判红，所以口径按现状取：
#    · 已停用 → pr.yml / checks.yml 的 PR 专属段允许不一致（文件保留 + 注释引用既是预期）；
#    · 未停用 → 沿用原口径（逐字一致 + services 必须在位），防止 PR 分支偷偷放宽门禁。
PR_LINE_TRUSTED=0
printf '%s\n' "$INC_NOW" | grep -Fxq '.cnb/pr.yml' && PR_LINE_TRUSTED=1

for f in $(grep -lE '^[[:space:]]+(push|pull_request|tag_push):[[:space:]]*$' "$ENTRY" .cnb/*.yml 2>/dev/null | sort -u); do
	case "$f" in
	.cnb.yml) continue ;;
	esac
	case "$f" in
	.cnb/pr.yml)
		if [ "$PR_LINE_TRUSTED" = "1" ]; then
			check_file_identical "$f" "触发条件 / 落点"
		else
			ok "$f 已从 include 清单移除（PR 线停用，ISSUE #195）—— 不再作为触发载体比对"
		fi
		;;
	*)
		check_file_identical "$f" "触发条件 / 落点"
		;;
	esac
done

# ------------------------------------------------------------
# 4.1 门禁片段口径（仅 PR 线在用时生效）：
#     checks.yml 是 PR / release 共用的门禁定义，PR 线未停用时不得被 PR 分支调整
#     （否则 PR 可以把门禁改「永远绿」）。PR 线停用后它与触发条件无关，允许调整。
if [ "$PR_LINE_TRUSTED" = "1" ]; then
	check_file_identical ".cnb/checks.yml" "PR 门禁强度"
else
	ok ".cnb/checks.yml 不在 PR 线用中（ISSUE #195 停用），跳过逐字比对"
fi

# ------------------------------------------------------------
# 5. 安全红线：平台构建机线必须保留 `services: [docker]`，
#    且不得扩散到自托管节点线（ISSUE #144/#145：声明它会让平台 Prepare
#    以 `-v <workspace>/:undefined` 起 dind 失败，返回码 125）。
#    PR / release 走平台构建机，需要它给门禁提供 docker；
#    dev 走自托管节点，声明它必红。两边都要钉住。
#    PR 线停用时只钉 release（pr.yml 里的 services: 是「原配置副本」，不是运行配置）。
for _f in .cnb/release.yml; do
	[ -f "$_f" ] || continue
	if grep -qE '^[[:space:]]*services:[[:space:]]*$' "$_f"; then
		ok "$_f 保留 services:（平台构建机门禁需要 dind）"
	else
		bad "$_f 缺失 services: —— 门禁的 docker run 没有引擎，属 ISSUE #142 回归"
	fi
done
if [ "$PR_LINE_TRUSTED" = "1" ]; then
	_f=".cnb/pr.yml"
	if grep -qE '^[[:space:]]*services:[[:space:]]*$' "$_f"; then
		ok "$_f 保留 services:（平台构建机门禁需要 dind）"
	else
		bad "$_f 缺失 services: —— 门禁的 docker run 没有引擎，属 ISSUE #142 回归"
	fi
fi
# ⚠️ ISSUE #195：停用中的 pr.yml 里的 `services:` 是「原配置副本」，不是运行配置，
#    不参与「services 是否扩散到自托管线」的判定；
#    PR 线启用时保留原口径（pr.yml 必须带 services:，由上面单独断言）。
#    排除集固定为 pr.yml（原配置副本）+ release.yml（平台线，合法保留），
#    PR 线启用/停用两种状态下都成立，无需分支。
_svc_others="$(grep -lE '^[[:space:]]*services:[[:space:]]*$' .cnb/*.yml 2>/dev/null | grep -Fxv '.cnb/pr.yml' | grep -Fxv '.cnb/release.yml' || true)"
if [ -n "$_svc_others" ]; then
	bad "services: 出现在自托管节点线文件里（Prepare 会以 -v '.../:undefined' 失败，返回码 125）：$(printf '%s' "$_svc_others" | tr '\n' ' ')"
else
	ok "services: 未扩散到自托管节点线（dev.yml 等）"
fi

# ------------------------------------------------------------
# 6. 镜像门禁脚本必须仍然存在（防止 PR 分支把门禁悄悄删掉/注水）
for f in scripts/cnb/check-posix-sh.sh scripts/cnb/check-yaml-script-posix.sh \
	scripts/cnb/check-dev-multistage.sh \
	scripts/cnb/check-dockerfile-from-args.sh scripts/cnb/sourced-guard.sh; do
	[ -f "$f" ] && ok "门禁脚本在位：$f" || bad "门禁脚本缺失（PR 分支不得削弱门禁）：$f"
done

# 6.1 门禁脚本自身不得被改成「永远绿」：
#     逐文件与基线比「退出码语义」——不得新增只放行不判红的顶层 exit 0。
#     （脚本内的 `|| { echo ...; exit 1; }`、`exit 1` 判红路径必须仍在。）
#     ⚠️ 2026-09-22 修正（ISSUE #204 复查发现）：旧实现把**整段**套在
#       `: <<'PR-SAFEGUARDS-DISABLED'` 里，但这个归档 **对 brace group 完全无效** ——
#       `: <<'X'` 是「给命令 : 做一次 heredoc 重定向」，而它后面的
#       `{ ... } > 日志 2>&1` 是一个**独立命令组**，会照常执行，
#       所以这段「已停用」的比对其实一直在跑（实测就是它打印了
#       `❌ .cnb/dev.yml 与基线不一致`）。
#       现在本段改用**注释行归档**（行首 `# `），语义明确、不会被执行，
#       与 .cnb/pr.yml 的归档方式一致；恢复 PR 线时去掉行首 `# ` 即可。
#     同时把 #204 新增/收口的门禁脚本并进清单，
#       避免后续再出现「新脚本没登记 → 逃离退出口径比对」：
#         · check-mirror-coverage.sh（本次加固：npm 生效面 / .npmrc / apt / pip）
#         · check-pr-branch-safeguards.sh（本文件）
#         · check-posix-sh.sh 的清单同步覆盖（见该脚本）
for f in scripts/cnb/check-posix-sh.sh scripts/cnb/check-yaml-script-posix.sh \
	scripts/cnb/check-dev-multistage.sh \
	scripts/cnb/check-dockerfile-from-args.sh scripts/cnb/check-mirror-coverage.sh \
	scripts/cnb/check-pr-branch-safeguards.sh; do
	[ -f "$f" ] || continue
	if ! git cat-file -e "$BASE_REF:$f" 2>/dev/null; then
		warn "$f 在基线不存在，跳过退出口径比对（新增文件需人工确认）"
		continue
	fi
	# 只看「顶层缩进的 exit 0」（行首无缩进）= 无条件放行；函数/分支内的不算
	_now0="$(grep -cE '^exit[[:space:]]+0[[:space:]]*$' "$f" || true)"
	_base0="$(git show "$BASE_REF:$f" | grep -cE '^exit[[:space:]]+0[[:space:]]*$' || true)"
	if [ "$_now0" = "$_base0" ]; then
		ok "$f 的无条件 exit 0 数量与基线一致（$_now0 处，未新增放行）"
	else
		bad "$f 的无条件 exit 0 数量变化（基线 $_base0 → 现在 $_now0）—— 门禁可能被注水成假绿"
	fi
done

# ============================================================
# PR 线归档段（2026-09-22，ISSUE #195：PR 门禁停用）
#
# 下面是**原口径的历史记录**（PR 线专属的「门禁脚本不得被注水」退出码比对），
# 现以**注释行**归档：不会被 shell 执行，恢复 PR 线时去掉行首 `# ` 即可。
#   · ISSUE #204「检查全部 Dockerfile」实施时使用的就是本段（当时它在跑）。
# ⚠️ 不要再改回 `: <<'PR-SAFEGUARDS-DISABLED'` heredoc 形式：
#    它只对「紧随其后的那一条命令」生效，对后面的 `{ ... } > 日志` 命令组
#    **完全不生效** —— 归档段会照常执行，并让脚本以 bad() 的 fail=1 语义静默
#    失败（实测：报「.cnb/dev.yml 与基线不一致」，退出码 0 但日志里是红的）。
#    详见上方 6.1 的修正说明。
# ============================================================
# # 6.1 门禁脚本自身不得被改成「永远绿」：
# #     逐文件与基线比「退出码语义」——不得新增只放行不判红的顶层 exit 0。
# #     （脚本内的 `|| { echo ...; exit 1; }`、`exit 1` 判红路径必须仍在。）
# for f in scripts/cnb/check-posix-sh.sh scripts/cnb/check-yaml-script-posix.sh \
# 	scripts/cnb/check-dev-multistage.sh \
# 	scripts/cnb/check-dockerfile-from-args.sh; do
# 	[ -f "$f" ] || continue
# 	if ! git cat-file -e "$BASE_REF:$f" 2>/dev/null; then
# 		warn "$f 在基线不存在，跳过退出口径比对（新增文件需人工确认）"
# 		continue
# 	fi
# 	# 只看「顶层缩进的 exit 0」（行首无缩进）= 无条件放行；函数/分支内的不算
# 	_now0="$(grep -cE '^exit[[:space:]]+0[[:space:]]*$' "$f" || true)"
# 	_base0="$(git show "$BASE_REF:$f" | grep -cE '^exit[[:space:]]+0[[:space:]]*$' || true)"
# 	if [ "$_now0" = "$_base0" ]; then
# 		ok "$f 的无条件 exit 0 数量与基线一致（$_now0 处，未新增放行）"
# 	else
# 		bad "$f 的无条件 exit 0 数量变化（基线 $_base0 → 现在 $_now0）—— 门禁可能被注水成假绿"
# 	fi
# done
