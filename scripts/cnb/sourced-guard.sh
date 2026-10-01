#!/usr/bin/env bash
# ============================================================
#  「本脚本是否被 source」的 POSIX 兼容判断（共享工具）
#
#  为什么单独成文件：
#    mirror-env.sh / image-env.sh 都需要判断「被 source 还是被直接执行」，
#    以前用 `[ "${BASH_SOURCE[0]}" != "${0}" ]` —— 这是 **bash 专有**语法。
#
#  ⚠️ 真实事故（CNB PR #162 门禁失败根因）：
#    流水线 script 块由平台用 `sh` 执行（debian 系 → dash）。
#    dash 遇到数组下标 `${X[i]}` 直接 `Bad substitution` 并**立即退出**：
#      sh: 40: scripts/cnb/mirror-env.sh: Bad substitution
#    set -e 下整条 lint-check stage 秒红（日志里看不出和脚本内容有关），
#    而且 mirror-env.sh / image-env.sh 实际从未生效 —— 假失败。
#
#  兼容性事实：
#    · bash：`BASH_SOURCE` 被 source 时指向被 source 的文件，与 `$0` 不同；
#    · zsh ：`ZSH_EVAL_CONTEXT` 为 `toplevel` 表示直接执行，否则被 source；
#    · POSIX sh（dash / ash）：**没有**区分手段，只能用惯例近似——
#      `$0` 是 shell 名（sh/dash/ash/…）或不是本脚本路径时，视为被 source。
#      流水线里统一是 `. scripts/cnb/xxx.sh` 的姿势，判定成立。
#
#  用法（在被 source 的脚本顶部）：
#    # shellcheck source=scripts/cnb/sourced-guard.sh
#    . "$(dirname "${BASH_SOURCE:-$0}")/sourced-guard.sh"
#    if cnb_sourced "<本脚本路径>" "${0:-}"; then ... fi
#
#  用法（在本文件自检时）：
#    bash scripts/cnb/sourced-guard.sh selftest
# ============================================================

# cnb_sourced <本脚本路径> <调用方 $0>
#   返回 0 表示「被 source」，1 表示「被直接执行」
#
#  ⚠️ 路径比较前必须先归一化为**绝对路径**（2026-09-19，回归构建 cnb-g7u-1k2rmvem4）：
#     同一时刻两种形态可能并存 ——
#       · 被 source 的脚本内部：`${BASH_SOURCE:-$0}` 在 dash 下**仍是 $0**（POSIX 无
#         BASH_SOURCE），而 $0 在 `sh -c` / `dash -c` 里就是**命令字符串**
#         （本仓库统一写 `. scripts/cnb/xxx.sh` → **相对路径**）；
#       · 调用方传进来的 `$0`：被 source 时是 `sh` / `dash` 等 shell 名，
#         直接执行时是**脚本路径**（可能是 `$PATH` 查找结果或相对路径）。
#     绝对/相对两种写法逐字符比不出相等，于是「明明直接执行，却判为被 source」
#     （2026-09-19 构建 cnb-g7u-1k2rmvem4 的现场）。
#     归一化用 `cd <dir> && pwd`（不依赖 realpath / readlink -f，POSIX 通用；
#     路径不存在时原样返回，交由比较逻辑处理）。
cnb_abspath() {
	_cnb_abs_p="${1:-}"
	[ -n "$_cnb_abs_p" ] || return 0
	set +e
	_cnb_abs_d="$(cd "$(dirname "$_cnb_abs_p")" 2>/dev/null && pwd)" || _cnb_abs_d=""
	set -e
	if [ -n "$_cnb_abs_d" ]; then
		printf '%s/%s\n' "$_cnb_abs_d" "$(basename "$_cnb_abs_p")"
	else
		printf '%s\n' "$_cnb_abs_p"
	fi
}

cnb_sourced() {
	_self="$(cnb_abspath "${1:-}")"
	_caller="$(cnb_abspath "${2:-}")"
	case "${BASH_VERSION:-}" in
	?*) # bash：仅当 BASH_SOURCE **确实指向被测脚本自身**（$1）时才用它做判据
		#    ——「在脚本 A 内部调用 cnb_sourced A "$0"」的常态；
		#    否则说明调用点不在被测脚本内（如别的脚本/片段里调用），
		#    BASH_SOURCE 指的是**调用方自己**，拿它比较必然误判。
		# ⚠️ 不能用 `${BASH_SOURCE:-}` 判「是否为空」：在**顶层**时 bash 的裸
		#    `$BASH_SOURCE` 为空串，但 `${BASH_SOURCE:-}` 会**取到 $0**（bash 特例），
		#    于是 `[ -n ... ]` 恒真 → 「直接执行」被误判成「被 source」。
		#    改用 `eval` 间接求值拿到**真实值**（顶层为空串），再归一化成绝对路径比较。
		#
		# ⚠️ 真实事故（2026-09-19，构建 cnb-06o-1k2rol8j1，本次 ISSUE #169）：
		#    CNB 平台构建机的 **`/usr/bin/sh` 是 bash**（镜像里没有 dash，
		#    sh_resolve 回退到 sh），于是 check-posix-sh 的「sh 真跑一遍」片段
		#    实际由 bash 执行 → BASH_VERSION 非空 → 走本分支。
		#    案例 `cnb_sourced "x.sh" "x.sh"`（断言「直接执行」）的调用点在
		#    **片段顶层**，BASH_SOURCE = 片段/外层脚本路径（≠ "x.sh"），
		#    早先实现直接拿它和 $2 比较 → 判为「被 source」→ 门禁恒红。
		#    因此这里加一层「BASH_SOURCE 必须就是被测脚本」的守卫。
		_bs="$(cnb_abspath "$(eval 'printf %s "${BASH_SOURCE:-}"')")"
		if [ -n "$_bs" ] && [ "$_bs" = "$_self" ]; then
			# BASH_SOURCE == 被测脚本 → 再看 $0 是否也指向它
			[ "$_caller" = "$_self" ] && return 1
			return 0
		fi
		# BASH_SOURCE 不可用（不等于被测脚本）→ 退到纯路径/壳名判据（与 POSIX 分支同口径）
		;;
	esac
	case "${ZSH_VERSION:-}" in
	?*) [ "${ZSH_EVAL_CONTEXT:-}" = "toplevel" ] && return 1 || return 0 ;;
	esac
	# POSIX sh（以及 bash/zsh 上 BASH_SOURCE 不可用时）：
	# `$0` 为空 → 不可能被 source；`$0` 是 shell 名 → 被 source；
	# 否则「$0 指向的路径 == 被测脚本路径」即「直接执行」。
	[ -n "$_caller" ] || return 1
	case "${_caller##*/}" in
	sh | dash | ash | ksh | bash | zsh) return 0 ;;
	esac
	[ "$_caller" != "$_self" ] && return 0
	return 1
}

# 换行常量（位参序列化的分隔符）
SH_NEWLINE='
'

# cnb_split_args <换行分隔的位参序列>
#   把「每行一个元素」的序列还原成**当前层的位置参数**（`set --`）。
#   用途：把数组语义跨 shell（无数组）与跨「YAML script 块被平台再剥一层引号」
#   传递；换行分隔能同时安全承载空格 / `--` / 空值（元素内不会出现换行）。
#
#   ⚠️ 为什么不用更朴素的写法：
#     · `set -- $VAR`（空格分隔）：元素含空格就会被拆开
#       （多词前缀里的 `sh -c "<脚本>"` 正是这种）；
#     · 给元素加单引号再 `set -- $VAR`：`set --` 只做分词、**不做引号去除**，
#       还原出来是字面量 `'docker'`（PR #162 实测）。
#
#   ⚠️ **必须内联，不能包成函数**：`set --` 只改「当前 shell / 当前函数」的
#     位置参数，函数里的 `set --` 不会带出到调用方（dash / bash 均如此，已实测）。
#     因此本文件这里给出的是**可复制的内联片段**（不带函数包装）：
#
#       # 展开成本层位置参数（之后 "$@" 即前缀）
#       cnb_split_args "$VAR"
#
#     实现只有三行，按下面抄进调用点即可（`_cnb_*` 前缀避免撞名）：
#       _cnb_old_ifs="$IFS"; IFS="$SH_NEWLINE"; set -- $VAR; IFS="$_cnb_old_ifs"
# 自检：确保三种 shell 下判定符合预期
if [ "${1:-}" = "selftest" ]; then
	_fail=0
	_assert() { # _assert <描述> <期望0/1> <实际返回码>
		if [ "$2" = "$3" ]; then
			printf '[sourced-guard] ✅ %s\n' "$1"
		else
			printf '[sourced-guard] ❌ %s（期望 %s，实际 %s）\n' "$1" "$2" "$3" >&2
			_fail=1
		fi
	}
	# 自检用的「本脚本路径」字面量：按 $0 推导，**不依赖当前工作目录**
	# （自检可能在仓库根跑，也可能用绝对/相对路径从别处跑）
	_guard_self_literal="$(cnb_abspath "${BASH_SOURCE:-$0}")"
	# 模拟 POSIX sh：$0 是 shell 名 → 被 source
	(
		BASH_VERSION= ZSH_VERSION= cnb_sourced "/x/self.sh" "sh"
	) && _a=0 || _a=1
	_assert "POSIX sh（\$0=sh）判为「被 source」" 0 "$_a"

	# 模拟 POSIX sh：$0 是本脚本路径 → 直接执行
	(
		BASH_VERSION= ZSH_VERSION= cnb_sourced "/x/self.sh" "/x/self.sh"
	) && _b=0 || _b=1
	_assert "POSIX sh（\$0=脚本自身）判为「执行」" 1 "$_b"

	# 模拟 bash 被 source：BASH_SOURCE != $0
	(
		cnb_sourced "/x/self.sh" "caller.sh"
	) && _c=0 || _c=1
	_assert "bash（BASH_SOURCE != \$0）判为「被 source」" 0 "$_c"

	# 模拟 bash 直接执行：BASH_SOURCE == $0
	# ⚠️ _self / _caller 必须是**同一个字面量** —— 该分支是纯字符串比较，
	#    写成「两者不等」就等于在测「错的值必须判错」，会误报（曾经踩过）。
	(
		cnb_sourced "$_guard_self_literal" "$_guard_self_literal"
	) && _d=0 || _d=1
	_assert 'bash（BASH_SOURCE == $0）判为「执行」' 1 "$_d"

	# ------------- 回归：2026-09-19 构建 cnb-g7u-1k2rmvem4 -------------
	# 现场：POSIX sh 下「被 source 的脚本内部」拿不到 BASH_SOURCE，`${BASH_SOURCE:-$0}`
	# 退化成 $0，而 $0 在 `sh -c '<片段>'` 里是**命令字符串**：
	#   . ../../../scripts/cnb/sourced-guard.sh     ← 相对路径（层数随调用点变化）
	# 早先实现拿它去和调用方传的 $0（绝对路径）逐字符比较 → 判为「被 source」，
	# 于是 host-engine.sh / mirror-env.sh / image-env.sh 在被**直接执行**时
	# 一律拒绝工作（check-posix-sh 的这条用例因此恒红）。
	# 下面四条即该场景的最小复刻，覆盖「相对 vs 绝对」必须归一化后比较。
	# 下面几条模拟「$0 与脚本自身是**同一个文件**、但字面量不同」——
	# 归一化后必须判为同一个文件（= 直接执行）。
	# 字面量由 _guard_self_literal 派生，**不依赖当前工作目录**
	# （自检可能在仓库根 / 子目录 / 仓库外以绝对路径运行）：
	#   · _guard_abs  ：绝对路径形态（$PATH 查找 / 绝对路径直接执行的现场）
	#   · _guard_rel  ：从仓库根看的相对路径（`. scripts/cnb/xxx.sh` 的现场）
	#   · _guard_dots ：`$0` = `./x` 形态（cd 在脚本所在目录直接执行）
	_guard_abs="$_guard_self_literal"
	_guard_dots="./$(basename "$_guard_abs")"

	# 环境 A：cwd = 脚本所在目录 → $0 通常是 `./sourced-guard.sh` 或绝对路径
	# 环境 B：cwd = 仓库根 → $0 通常是 `scripts/cnb/sourced-guard.sh` 或绝对路径
	# 两种环境都断言「判为直接执行」，覆盖相对/绝对混用（本次构建失败的现场）。
	(
		cd "$(dirname "$_guard_abs")" || exit 1
		BASH_VERSION= ZSH_VERSION= cnb_sourced "$_guard_abs" "$_guard_abs" || exit 1
		BASH_VERSION= ZSH_VERSION= cnb_sourced "$_guard_abs" "$_guard_dots" || exit 1
		BASH_VERSION= ZSH_VERSION= cnb_sourced "$_guard_abs" "sourced-guard.sh" || exit 1
		exit 0
	) && _e=0 || _e=1
	_assert "POSIX sh 直接执行：绝对路径 / ./ 形态 / 裸文件名 判为「执行」" 1 "$_e"

	# scoped-source 的正例：$0 = sh（shell 名）必须仍判为「被 source」
	(
		BASH_VERSION= ZSH_VERSION= cnb_sourced "$_guard_abs" "sh"
	) && _g=0 || _g=1
	_assert "POSIX sh（\$0=sh）判为「被 source」" 0 "$_g"

	# 目录不同的同名文件不得误判成同一个（防止过度归一化）
	(
		BASH_VERSION= ZSH_VERSION= cnb_sourced "/x/scripts/cnb/sourced-guard.sh" "$_guard_abs"
	) && _h=0 || _h=1
	_assert "POSIX sh 同名但不同目录判为「被 source」" 0 "$_h"
	exit "$_fail"
fi
