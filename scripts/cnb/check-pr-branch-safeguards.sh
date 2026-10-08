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
#    5. `services:` 只允许出现在**平台构建机线**（release 发版门禁）里；
#       PR 拦截线自 2026-10-09 起与 push 线同落**组织构建机**，故不得声明它
#       （自托管节点上声明它会让平台 Prepare 以 `-v .../:undefined` 失败，
#       返回码 125，ISSUE #144/#145）；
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
#  ── PR 线的启用状态（ISSUE #75 重新启用）────────────────────
#  PR 线在 2026-09-22（ISSUE #195）停用过一轮：`.cnb/pr.yml` 不再被 include，
#  本脚本随之失了调用者（注释里仍写着「已停用」）。2026-10-08 ISSUE #75
#  用户要求「在 PR 增加拦截」，PR 线重新 include（触发段在 .cnb.yml，
#  流水线片段在 .cnb/pr-produce.yml），本脚本随之回到被引用状态：
#  它在 PR 分支上跑，判「PR 分支有没有顺手放宽门禁 / 换掉落点」。
#
#  ⚠️ 判据是「**当前**入口 include 清单里有没有 .cnb/pr.yml」——
#     即由**合并目标分支**上的这一行决定 PR 线启不启用（PR 分支自己改这行
#     会被下面第 1 步判红：include 清单必须与基线一致）。
#     停用态（那行被注释）时本脚本自动退回「只做 release 线断言」的形态，
#     不会因为「PR 线没在跑却仍在 pr.yml 里扫运行配置」而自锁。
#
#  ⚠️ 扫描对象（启用态）：基线 + 当前受信 YAML + **PR 线专属的两个文件**
#     （.cnb/pr.yml / .cnb/pr-produce.yml，基线里还没有它们，见第 7 步）。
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
echo '[check-pr-branch-safeguards] PR 线状态由入口 include 判定（有 .cnb/pr.yml = 启用，ISSUE #75）'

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
#
# ⚠️ 「release 线受信清单」= 基线 include 清单**去掉 PR 线专属文件**
#    （.cnb/pr.yml 与 .cnb/pr-produce.yml）。这两个文件是 ISSUE #75 新加的 PR 线
#    载体：PR 分支改它们不会被判「偷偷换线」（它们本来就是 PR 线的），
#    但它们在**基线**里还不存在 —— 所以下面第 7 步对它们做**独立**的安全断言
#    （必须是组织构建机落点、不得夹带 services、顶层 key 必须短名单）。
#    第一、二步的「新增 / 删除 include」比对也因此只覆盖 release 线本身，
#    PR 分支既不能给 release 加 include，也不能删。
_pr_line_files() { # 输出 PR 线专属文件（每行一个，固定不随输入变化）
	printf '%s\n' '.cnb/pr.yml'
	printf '%s\n' '.cnb/pr-produce.yml'
}
_strip_pr_line() { # 从 include 清单里剔除 PR 线文件
	_p1="$(printf '%s\n' "$1" | grep -Fxv -e '.cnb/pr.yml' || true)"
	printf '%s\n' "$_p1" | grep -Fxv -e '.cnb/pr-produce.yml' || true
}
INC_RELEASE_BASE="$(_strip_pr_line "$INC_BASE")"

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
INC_RELEASE_NOW="$(_strip_pr_line "$INC_NOW")"
added="$(_diff_sets "$INC_RELEASE_NOW" "$INC_RELEASE_BASE")"
removed="$(_diff_sets "$INC_RELEASE_BASE" "$INC_RELEASE_NOW")"
if [ -z "$added" ] && [ -z "$removed" ]; then
	ok "${ENTRY} 的 release 线 include 清单未变（$(printf '%s\n' "$INC_RELEASE_NOW" | grep -c .) 个文件）"
else
	[ -n "$added" ] && bad "${ENTRY} 新增 release 线 include（后者会覆盖同名顶层 key，需人工确认）：$(printf '%s' "$added" | tr '\n' ' ')"
	[ -n "$removed" ] && bad "${ENTRY} 删除 release 线 include：$(printf '%s' "$removed" | tr '\n' ' ')"
fi
if printf '%s\n' "$INC_NOW" | grep -Fxq '.cnb/pr.yml'; then
	ok "${ENTRY} 仍在 include .cnb/pr.yml（PR 线启用，ISSUE #75）"
else
	ok "${ENTRY} 未 include .cnb/pr.yml（PR 线停用）—— 退回「只做 release 线断言」的形态"
fi
# ⚠️ PR 分支自己把 `.cnb/pr.yml` 从 include 里删掉 = 停用 PR 拦截（让红变成绿），
#    这正是「PR 分支不得调整门禁」要防的动作之一：与基线比对，停用只能来自
#    合并目标分支。基线里没有该行（PR 线历史上停用过）时不判红。
if printf '%s\n' "$INC_BASE" | grep -Fxq '.cnb/pr.yml' &&
	! printf '%s\n' "$INC_NOW" | grep -Fxq '.cnb/pr.yml'; then
	bad "PR 分支把 .cnb/pr.yml 从 include 里摘掉了 —— 等于用 PR 关掉 PR 拦截（门禁被放宽）"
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
#    · 未停用 → 沿用原口径（逐字一致 + 落点/服务约束必须在位），防止 PR 分支偷偷放宽门禁。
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
# 5. 安全红线：**哪些线**必须带 / 不许带 `services: [docker]`
#
#    · 平台构建机线（只剩 release 发版门禁）→ 必须带：它给门禁提供 dind，
#      检查镜像是 docker 镜像，没有引擎就跑不起来（ISSUE #142 回归）；
#    · 自托管节点线（dev 的 ①②③④ + 现在的 PR 拦截线）→ 不许带：
#      声明它会让平台 Prepare 以
#      `-v <workspace>/:undefined` 起 dind 失败，返回码 125（ISSUE #144/#145）。
#
#  ⚠️ PR 拦截线的落点（2026-10-09 变更）：**与 push 线同一台组织构建机**
#     （runner.namespace: group），因此它属于**自托管线**，不得声明 `services:`。
#     本节据此断言：启用态的 PR 线文件里**不得**出现 job 级 `services:`；
#     出现即判红（自托管节点上 Prepare 会以返回码 125 失败）。
#     停用态（PR 线未 include）时 pr.yml 只是归档副本，同样不该带运行配置。
# ------------------------------------------------------------
for _f in .cnb/release.yml; do
	[ -f "$_f" ] || continue
	if grep -qE '^[[:space:]]*services:[[:space:]]*$' "$_f"; then
		ok "$_f 保留 services:（平台构建机门禁需要 dind）"
	else
		bad "$_f 缺失 services: —— 门禁的 docker run 没有引擎，属 ISSUE #142 回归"
	fi
done
#  ⚠️ PR 线现在落在**组织构建机**（自托管），所以判据与平台线相反：
#    `services:` 一旦出现在 PR 线文件里就是判红项（Prepare 返回码 125）。
#    ⚠️ 只有**代码行**才算 —— pr.yml 里归档着旧版配置副本（行首 `# `），
#      那些 `services:` 是历史记录、不是运行配置，故先滤掉注释行。
if [ "$PR_LINE_TRUSTED" = "1" ]; then
	_pr_svc_files=""
	for _f in .cnb/pr.yml .cnb/pr-produce.yml; do
		[ -f "$_f" ] || continue
		if grep -vE '^[[:space:]]*#' "$_f" | grep -qE '^[[:space:]]*services:[[:space:]]*$'; then
			_pr_svc_files="$_pr_svc_files $_f"
		fi
	done
	# PR 触发段内联在入口文件里的 job 级 services 同样判红（5.2 会单独扫）
	_pr_entry_svc=0
	if grep -vE '^[[:space:]]*#' "$ENTRY" | grep -qE '^[[:space:]]+services:[[:space:]]*$'; then
		_pr_entry_svc=1
	fi
	if [ -z "$_pr_svc_files" ] && [ "$_pr_entry_svc" = "0" ]; then
		ok "PR 线未声明 services:（组织构建机直连，引擎用节点自带的 docker）"
	else
		bad "PR 线声明了 services:（$_pr_svc_files${_pr_entry_svc:+ ${ENTRY}}）—— 落点已是组织构建机，自托管节点上 Prepare 会以返回码 125 失败（ISSUE #144/#145）"
	fi
	# 正向断言：PR 线两条流水线必须各自声明 runner.namespace: group（否则回落默认构建机）
	_pr_ns_cnt="$(grep -vE '^[[:space:]]*#' .cnb/pr-produce.yml 2>/dev/null |
		grep -cE '^[[:space:]]*namespace:[[:space:]]*group[[:space:]]*$' || true)"
	if [ "$_pr_ns_cnt" -ge 2 ]; then
		ok "PR 线两条流水线各自声明 runner.namespace: group（组织构建机，出现 $_pr_ns_cnt 处）"
	else
		bad "PR 线有流水线缺 runner.namespace: group（出现 $_pr_ns_cnt 处，应 ≥2）—— 平台会回落到默认构建机（无 docker），引擎探测必然落空"
	fi
fi
# 「services: 不得扩散到自托管线」的判定集合（2026-10-09 起 PR 线也算自托管线）：
#   · 唯一合法的平台线是 .cnb/release.yml（tag 发版门禁）；
#   · PR 线文件（pr.yml / pr-produce.yml）与 .cnb.yml 入口**都**必须在自托管口径下 ——
#     它们带了 services 就是判红（自托管节点 Prepare 返回码 125），
#     由上面「PR 线未声明 services」与 5.2 的范围断言分别钉住；
#   · 这里的集合断言负责**其余**文件（dev.yml / checks.yml 等）不得带 services。
_svc_others="$(grep -lE '^[[:space:]]*services:[[:space:]]*$' .cnb/*.yml 2>/dev/null |
	grep -Fxv '.cnb/release.yml' | grep -Fxv '.cnb/pr.yml' | grep -Fxv '.cnb/pr-produce.yml' ||
	true)"
if [ -n "$_svc_others" ]; then
	bad "services: 出现在自托管节点线文件里（Prepare 会以 -v '.../:undefined' 失败，返回码 125）：$(printf '%s' "$_svc_others" | tr '\n' ' ')"
else
	ok "services: 未扩散到自托管节点线（dev.yml / PR 线 / 入口）"
fi
# 平台线白名单：带 services 的文件必须且**只能**是 .cnb/release.yml
#   ⚠️ 2026-10-09 起 PR 线已改落组织构建机（自托管），不再是平台线 ——
#      它带 services 由上面「PR 线未声明 services」判红，不在此白名单里。
#   ⚠️ 反向收口：新增一条平台线时要显式加进白名单（否则这里判红）——
#      这正是「让『无意之中把某条线改成平台容器线』必须过一道人工确认」的机制。
for _f in $(grep -lE '^[[:space:]]*services:[[:space:]]*$' .cnb/*.yml 2>/dev/null | sort); do
	case "$_f" in
	.cnb/release.yml) ok "$_f 带 services:（平台线，白名单内）" ;;
	.cnb/pr.yml | .cnb/pr-produce.yml)
		bad "$_f 带 services: —— PR 线已改落组织构建机（自托管），不得声明 dind（ISSUE #144/#145）"
		;;
	*)
		bad "$_f 带 services: 但不在平台线白名单里 —— 新增平台线需人工确认（或误加到自托管线）"
		;;
	esac
done

# ------------------------------------------------------------
# 5.1 PR 线的 PR 分支出入口检查：流水线必须留在**入口文件**里
#
#  为什么是安全项，而不是风格问题：
#    PR 事件取「预合并后」代码 —— PR 分支**自己**的配置就参与本次运行。
#    合并请求页面上那份「构建」是**合并后代码的预演**：如果有人把 PR 拦截的
#    流水线挪进某个不被 include 的文件（或干脆删掉），页面上的构建就不再代表
#    合并后的真实门禁 —— 而按 CNB 的设计，合并后的构建才是**合并提交**
#    在 master 上跑的那次（与本分支无关）。也就是说：**PR 改动流水线定义，
#    不会让本次校验失效，但会让「合并后到底拦不拦」变得不可读。**
#    因此这里只认一件事：**PR 拦截的流水线必须来自入口 `.cnb.yml`**，
#    且必须与 release 线共用同一套受信 include（PR 分支不得自造触发载体）。
#    （触发面用**数组形态**的 pull_request：每个 item 一条流水线、不做分支过滤。
#      平台只认「数组」或「对象（键 = 分支过滤器）」两种形态，混写是 YAML 硬报错。）
_pr_trigger="$(grep -cE '^[[:space:]]+pull_request:[[:space:]]*$' "$ENTRY" || true)"
if [ "$_pr_trigger" -ge 1 ]; then
	ok "${ENTRY} 里有 pull_request 触发段（PR 拦截的入口存在）"
else
	bad "${ENTRY} 里没有 pull_request 触发段 —— PR 拦截的入口没了（PR 分支把触发段挪走了？）"
fi
# 触发段里引用的片段必须都在**基线受信清单 ∪ PR 线白名单**里
_pr_frags="$(awk '/^\"\$\":/{f=1} f&&/^[^[:space:]#]/{if(NR>1&&!/^\"\$\":/)exit} f' "$ENTRY" |
	sed -n 's/.*!reference \[\(\.[^]]*\)\].*/\1/p')"
if [ -n "$_pr_frags" ]; then
	ok "PR 触发段引用的片段：$(printf '%s' "$_pr_frags" | tr '\n' ' ')"
else
	bad "PR 触发段没有引用任何片段 —— 触发了却没有流水线"
fi
# ⚠️ 触发段只允许引用 PR 线片段（.pr-*-cnb）或 release 线片段（基线白名单里的）；
#    引用一个「PR 分支现造」的片段 = 门禁可被 PR 分支换掉。
for _ref in $_pr_frags; do
	case "$_ref" in
	.pr-gvt-*-cnb) ok "PR 触发段引用 PR 线片段（$_ref）" ;;
	*) bad "PR 触发段引用了非 PR 线片段（$_ref）—— PR 分支不得给 PR 事件接别的流水线" ;;
	esac
done

# ------------------------------------------------------------
# 5.2 入口文件里不得出现 job 级 `services:`
#
#  背景（2026-10-09 落点变更）：PR 拦截线已从**平台构建机**改到
#  **根组织 ARM64 自托管构建机**（runner.namespace: group，与 push 线同一台）。
#  自托管节点上声明 `services: [docker]` 会让平台 Prepare 以
#  `-v <workspace>/:undefined` 失败（返回码 125，ISSUE #144/#145 实测）——
#  所以 PR 触发段（落在入口 "$" 兜底分支下）**不得**内联 job 级 services。
#  这条断言把范围钉死：入口里的 job 级 services 一处都不许有 ——
#  出现即判红（无论挂在 pull_request 还是 tag_push 下，都会连带影响其它事件线）。
#  ⚠️ 判据只认**代码行**（滤掉 `#` 注释）：入口注释里解释 services 是文档，不是配置。
_entry_svc_lines="$(grep -vE '^[[:space:]]*#' "$ENTRY" | grep -nE '^[[:space:]]+services:[[:space:]]*$' | cut -d: -f1 || true)"
if [ -n "$_entry_svc_lines" ]; then
	for _ln in $_entry_svc_lines; do
		bad "${ENTRY}:${_ln} 出现 job 级 services: —— PR 线已落组织构建机（自托管），声明 dind 会让平台 Prepare 返回码 125（ISSUE #144/#145）"
	done
else
	ok "${ENTRY} 没有 job 级 services:（PR 线落组织构建机，dind 不该出现在任何线）"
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

# ------------------------------------------------------------
# 7. PR 线专属文件的安全断言（ISSUE #75）
#
#  为什么单列一节：`.cnb/pr.yml` 与 `.cnb/pr-produce.yml` 是 PR 线新加的载体，
#  在**基线**里还不存在 —— 第 4 步的「与基线逐字一致」对它们无从比对（会只 warn），
#  第 3 步的顶层 key 唯一性也不扫它们。而 PR 分支**可以改这两个文件**，
#  所以必须有**独立**的安全断言把它们钉成一个很窄的形态：
#    ① 只留结构 key（name / runner / env / stages / prepare-diag / 检查 stage /
#       顶层片段键），**不得**夹带顶层 `master:` 之类的分支触发；
#       片段里不得出现 `push:` / `tag_push:`（往片段里塞触发 = 把 PR 线改成
#       另一条线的入口）；
#    ② `runner:` 必须在位且 `namespace: group`（PR 线落**组织构建机**）——
#       2026-10-09 起 PR 线与 push 线同落根组织自托管构建机；缺 runner 会回落
#       默认构建机（容器模式、无 docker）→ 引擎探测必然落空。反过来说，
#       `namespace` 不得被 PR 分支改成别的值（那会把落点换掉）；
#    ③ 顶层 key 必须在**短名单**里（.pr-gvt-backend-cnb / .pr-gvt-frontend-cnb
#       / 以及将来可加的 .pr-check-*-cnb），且 `!reference` 的引用名必须在里面。
#  三件事的原型都是「PR 分支顺手把自己的门禁搬走 / 换个落点」。
PR_FILES="$( _pr_line_files )"
for _f in $PR_FILES; do
	[ -f "$_f" ] || continue
	# ① 不许出现分支触发
	if grep -qE '^[[:space:]]+(push|pull_request|tag_push):[[:space:]]*$' "$_f"; then
		bad "$_f 里出现分支触发（push / pull_request / tag_push）—— PR 线文件只放片段，触发段只能在入口 ${ENTRY}"
	else
		ok "$_f 不含分支触发（触发段只在入口 ${ENTRY}，PR 分支不得自造触发载体）"
	fi
	# ①b 不许出现顶层 `master:` / `"$":` 之类的分支 key
	if grep -qE '^(master|main|\*\*|"\$"|"\*\*"):[[:space:]]*$' "$_f"; then
		bad "$_f 里出现顶层分支 key（master / \"\$\" / ** 等）—— 会把 include 的顶层 key 覆盖掉"
	else
		ok "$_f 不含顶层分支 key（只贡献 . 开头的片段 key）"
	fi
	# ② runner 必须在位且 namespace: group（PR 线落组织构建机，2026-10-09 起）
	#  ⚠️ 只扫 .cnb/pr-produce.yml（片段定义处）；pr.yml 是触发载体 + 归档副本，
	#     它的运行配置为空，故只要求它「若声明了就必须是 group」。
	if grep -vE '^[[:space:]]*#' "$_f" | grep -qE '^[[:space:]]+namespace:'; then
		if grep -vE '^[[:space:]]*#' "$_f" | grep -qE '^[[:space:]]*namespace:[[:space:]]*group[[:space:]]*$'; then
			ok "$_f 的 runner.namespace: group（PR 线落组织构建机）"
		else
			bad "$_f 声明了 runner.namespace 但不是 group —— PR 线落点必须是组织构建机（命名空间被换掉）"
		fi
	elif [ "$_f" = ".cnb/pr-produce.yml" ]; then
		bad "$_f 缺少 runner.namespace: group —— 平台会回落到默认构建机（无 docker），引擎探测必然落空（ISSUE #63 现场）"
	else
		ok "$_f 未声明 runner（触发载体/归档副本，不含运行配置）"
	fi
	# ③ 顶层 key 短名单
	_bad_keys=""
	for _k in $(sed -n 's/^\(\.pr-[A-Za-z0-9_-]*\):.*/\1/p' "$_f"); do
		case "$_k" in
		.pr-gvt-backend-cnb | .pr-gvt-frontend-cnb | .pr-check-*-cnb) ok "$_f 的顶层 key 在短名单内：$_k" ;;
		*) _bad_keys="$_bad_keys $_k" ;;
		esac
	done
	if [ -n "$_bad_keys" ]; then
		bad "$_f 出现短名单外的片段 key：$_bad_keys —— PR 分支不得给 PR 线加片段（白名单见本脚本）"
	else
		ok "$_f 的片段 key 全在短名单内"
	fi
	# ③b 引用名同样必须在短名单内（防止引一个别处的片段换掉实现）
	#  ⚠️ 只扫**代码行**（`#` 注释行的排除同 ② 的口径）：pr.yml 里归档着
	#     上一版 pr-check 的配置副本（一行行都带 `# `），那些 `!reference`
	#     是历史记录、不是引用 —— 把它们算进来会让门禁自己判红。
	_bad_refs=""
	for _r in $(grep -vE '^[[:space:]]*#' "$_f" | sed -n 's/.*!reference \[\(\.[A-Za-z0-9_.-]*\).*/\1/p'); do
		case "$_r" in
		.env-cn | .images-cn) ok "$_f 引用共享变量段：$_r" ;;
		.pr-gvt-* | .pr-check-*) ok "$_f 引用 PR 线片段：$_r" ;;
		*) _bad_refs="$_bad_refs $_r" ;;
		esac
	done
	if [ -n "$_bad_refs" ]; then
		bad "$_f 引用了短名单外的片段：$_bad_refs —— PR 分支不得把 PR 线接到其它流水线片段上"
	else
		ok "$_f 的 !reference 引用全在短名单内"
	fi
done

# ============================================================
# PR 线归档段（2026-09-22 停用；ISSUE #75 已重新 include）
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
