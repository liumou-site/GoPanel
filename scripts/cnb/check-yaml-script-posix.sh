#!/usr/bin/env bash
# ============================================================
#  YAML script 块的 POSIX sh 语法门禁（回归 CNB PR #162）
#
#  真实事故（第二处坑）：
#    .cnb/checks.yml 的 lint-check / lint-frontend script 里有 bash 数组：
#      EXTRA_ARGS=()
#      EXTRA_ARGS=(--security-opt label=disable)
#      "$ENGINE_BIN" run --rm "${EXTRA_ARGS[@]}" ...
#    `.cnb/release-stages.yml` 里也有 `tags=(...)` / `"${tags[@]}"`。
#    平台的 script 块由 `sh`（debian → dash）执行，dash 直接：
#      sh: 37: Syntax error: "(" unexpected
#    整条 stage 判红。改掉 mirror-env.sh 的 Bad substitution 后，
#    这一处就是下一个报错——属于同一类问题（bash 语法混进 sh）。
#
#  真实事故（第三处坑，本脚本新增的语义检查）：
#    script 块顶部的 `set -e` 与「命令替换 + 取返回码」组合会让**后续逻辑变成死代码**：
#      _run_out="$(docker run ... 2>&1)"
#      _run_rc=$?            # ← 永远执行不到
#      if [ "$_run_rc" != 0 ]; then ...回退... fi   # ← 死代码
#    set -e 下命令替换失败会**立刻以该返回码退出**，于是：
#      · PR #162 lint-frontend 直接返回 125（docker 的返回码原样泄漏）；
#      · 已捕获的输出从未 printf —— 日志里看不到任何 docker 报错；
#      · 「镜像拉不到就回退公网」的分支从未执行。
#    正确写法：`_run_out="$(cmd 2>&1)" || _run_rc=$?`（另需先 `_run_rc=0`）。
#    ⚠️ dash -n 抓不到这类问题（语法合法、语义错），故这里**额外做一遍文本检查**。
#
#  本门禁做什么：
#    1. 枚举 .cnb.yml + **.cnb/ 下全部 *.yml/*.yaml**，把每个 `script: |` 块
#       抽出来交给 `dash -n` 做语法检查；任一块不是合法 POSIX sh 即判红。
#    2. 文本扫描 `VAR="$(...)"; VAR2=$?` 这种 set -e 死代码写法（见上）。
#
#  ⚠️ 文件清单用**通配枚举**而不是手写（2026-09-19 构建 cnb-nu8-1k2rngp76 的顺手修复）：
#    原实现手写 9 个文件名，新增 YAML（如 `.cnb/tools/` 下引入的、或以后再加的片段文件）
#    会**静默漏检**。本仓库已有「新加脚本忘登记 → 它的 bash 专有语法没人查」的前车之鉴
#    （见 check-posix-sh.sh 里 check-pr-branch-safeguards.sh 的教训），统一改通配。
#
#  ⚠️ 本次事故（构建 cnb-nu8-1k2rngp76）的报错**不在 YAML 块里，而在门禁脚本自身**：
#    `scripts/cnb/check-posix-sh.sh` 的 run_case 在 dash 下运行期报 Bad substitution。
#    那类问题 `dash -n` 抓不到（语法合法、运行期才炸），只能靠
#    「门禁脚本自己也要用 dash 跑一遍」来兜 —— 见 scripts/cnb/sh-selftest.sh
#    与 check-posix-sh.sh 对该工具的强制使用。
#
#  ⚠️ 只做语法检查（dash -n）：这些块里大量依赖运行时变量（$CNB_* / $ENGINE_BIN），
#    无法真实执行；语法错误正是 PR #162 这类问题的表征，已足够兜住。
#
#  用法：bash scripts/cnb/check-yaml-script-posix.sh   # 非 0 退出 = 有块不兼容
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

if command -v dash >/dev/null 2>&1; then
	SH_BIN="dash"
elif command -v sh >/dev/null 2>&1; then
	SH_BIN="sh"
else
	printf '[check-yaml-script-posix] ⚠️  未找到 dash / sh，跳过\n'
	exit 0
fi

# 逐个 YAML：用 awk 抽出 script: | 块体（缩进更深/非空的行），
# 每个块写临时文件后 dash -n。纯 awk，不依赖 python/yq（门禁镜像里不一定有）。
# ⚠️ 清单改为**通配枚举**（2026-09-19，回归构建 cnb-nu8-1k2rngp76）：
#    原来手写 9 个文件名，`.cnb/tools/*` 新增的 YAML 或以后再加的片段文件
#    都会静默漏检（本仓库已有「新加脚本忘登记」的前车之鉴，见 check-posix-sh.sh）。
FILES=".cnb.yml $(ls -1 .cnb/*.yml .cnb/*.yaml 2>/dev/null | tr '\n' ' ')"

fail=0
count=0
TMP_DIR="${TMPDIR:-/tmp}/cnb-yaml-posix.$$"
mkdir -p "$TMP_DIR"
# shellcheck disable=SC2064
trap "rm -rf '$TMP_DIR'" EXIT INT TERM
# 累积「所有文件中所有 script 块」的路径：语义检查在 for f 之外，
# 只读 TMP_DIR/list.$$ 会只看得到**最后一个 YAML 文件**（实测确实如此）。
: > "$TMP_DIR/all-blocks.$$"

for f in $FILES; do
	[ -f "$f" ] || continue
	# awk 输出：每遇到一个 script 块，写一个文件；最后打印文件名列表
	# 文件名扁平化（awk 的 print ... >> file 不能建目录），同时记录映射，报错时还原
	_flat="$(printf '%s' "$f" | tr '/.' '__')"
	printf '%s\t%s\n' "$_flat" "$f" >> "$TMP_DIR/namemap.$$"
	awk -v outdir="$TMP_DIR" -v src="$f" -v flat="$_flat" '
		function flush() {
			if (idx != "" ) { print outdir "/" idx }
			idx = ""
		}
		/^[[:space:]]*script:[[:space:]]*\|[[:space:]]*$/ {
			flush()
			n++
			idx = flat "_" n
			# 取 script: 的缩进
			match($0, /^[[:space:]]*/)
			base = RLENGTH
			body = outdir "/" idx
			open = 1
			next
		}
		{
			if (open) {
				if ($0 ~ /^[[:space:]]*$/) { print "" >> body; next }
				match($0, /^[[:space:]]*/)
				ind = RLENGTH
				if (ind > base) {
					# 去掉比 base 多出的两格缩进
					print substr($0, base + 3) >> body
					next
				}
				open = 0
				close(body)
			}
		}
		END { flush() }
	' "$f" > "$TMP_DIR/list.$$"

	while IFS= read -r blk; do
		[ -n "$blk" ] || continue
		printf '%s\n' "$blk" >> "$TMP_DIR/all-blocks.$$"
		count=$((count + 1))
		if "$SH_BIN" -n "$blk" 2>/dev/null; then
			:
		else
			# blk = <沙盒目录>/<扁平文件名>_<序号>；用 namemap 还原原始 YAML 名
			_leaf="$(basename "$blk")"
			_seq="${_leaf##*_}"
			_flat="${_leaf%_*}"
			_orig="$(awk -F'\t' -v k="$_flat" '$1 == k { print $2; found=1 } END { if (!found) print k }' "$TMP_DIR/namemap.$$")"
			printf '[check-yaml-script-posix] ❌ %s 的第 %s 个 script 块非合法 POSIX sh：\n' "$_orig" "$_seq" >&2
			"$SH_BIN" -n "$blk" >&2 || true
			fail=1
		fi
	done < "$TMP_DIR/list.$$"
done

# ------------------------------------------------------------
# 语义检查：set -e 下「命令替换 + 取返回码」= 死代码
#
#   命中形态（同一 script 块内）：
#     - 出现 `set -e`（或 `set -eu` / `set -euo` 等含 e 的组合）
#     - 且存在 `xxx="$( ... )"` 之后紧邻一行 `yyy=$?`（中间允许空行）
#       —— 这种写法在 set -e 下 yyy 那行不会被执行
#   已被写对的形态是 `... )" || _run_rc=$?`，行尾带 `|| ... $?`，不命中。
#   ⚠️ 必须按「行尾反斜杠续行」拼成逻辑行再判断：真实块里这条命令几乎必然是多行
#      （`X="$(docker run ... \` / `  -e A=1 \` / `  "$IMG" ... 2>&1)"`），
#      只看单个物理行会漏报 —— 那正是 PR #162 这次的真实形态。
#      检测逻辑单独放在 scripts/cnb/check-sete-deadcode.awk
#      （续行 + 反斜杠多层转义内联进 shell 单引号太易写错，本次维修已踩过）。
# ------------------------------------------------------------
_e_blocks=0
while IFS= read -r blk; do
	[ -n "$blk" ] || continue
	grep -qE '^[[:space:]]*set -[a-z]*e' "$blk" || continue
	# 检测逻辑见 check-sete-deadcode.awk：先按行尾反斜杠拼逻辑行，
	# 再判断「未用 || 收口的赋值命令替换」的下一个逻辑行是否为取 $?。
	# 命中时输出赋值起始的物理行号（便于直接定位）。
	_hits="$(awk -f scripts/cnb/check-sete-deadcode.awk "$blk")"
	if [ -n "${_hits% }" ]; then
		_leaf="$(basename "$blk")"
		_seq="${_leaf##*_}"
		_flat="${_leaf%_*}"
		_orig="$(awk -F'\t' -v k="$_flat" '$1 == k { print $2; found=1 } END { if (!found) print k }' "$TMP_DIR/namemap.$$")"
		printf '[check-yaml-script-posix] ❌ %s 的第 %s 个 script 块：set -e 下 `VAR="$(cmd)"; rc=$?` 是死代码（行：%s）\n' "$_orig" "$_seq" "$_hits" >&2
		printf '    cmd 失败会立刻退出（返回码原样泄漏、输出不打印、回退分支不执行）。\n' >&2
		printf '    改为：`VAR="$(cmd)" || rc=$?`（先 `rc=0`）。\n' >&2
		_e_blocks=$((_e_blocks + 1))
		fail=1
	fi
done < "$TMP_DIR/all-blocks.$$"

if [ "$fail" != "0" ]; then
	printf '\n[check-yaml-script-posix] ❌ 存在 sh 不兼容的 script 块\n' >&2
	printf '[check-yaml-script-posix] 提示：平台用 sh 执行 script；不要用 bash 数组\n' >&2
	printf '[check-yaml-script-posix] （EXTRA_ARGS=() / "${x[@]}"），改用字符串 + 有意不加引号展开\n' >&2
	exit 1
fi

printf '[check-yaml-script-posix] ✅ 全部通过（共检查 %s 个 script 块）\n' "$count"
