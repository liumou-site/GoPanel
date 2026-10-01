#!/usr/bin/env bash
# ============================================================
#  「用 sh（dash）真跑一遍」的断言工具（共享）
#
#  为什么单独成文件（2026-09-19，回归构建 cnb-nu8-1k2rngp76）：
#    门禁里大量断言是「把一段片段交给 sh 执行，看退出码」，最自然的写法是
#        out="$("$SH_BIN" -c "$code" 2>&1)"
#    但这行本身在 **dash 下是语法错误**（dash 在**词法阶段**检查整条命令里
#    双引号内部的 `$( ... )`，见到 `"$(` 就报
#        dash: 1: Syntax error: Bad substitution
#    于是「检查他人 sh 兼容性的门禁」自己先死在 dash 下 —— 真实现场就是
#    scripts/cnb/check-posix-sh.sh 的 run_case 里那行 `"$SH_BIN" -c "$code"`。
#
#  ⚠️ 错误发生在**词法阶段**，与运行时走哪个分支无关，`set -e` 也救不了
#    （脚本根本没跑起来），所以只能改**写法**。本文件给两种安全写法：
#      · 片段走 **stdin**（printf '%s\n' "$code" | "$_SH_BIN"）—— 命令行里
#        不出现嵌套引号，最稳，优先用这个（sh_run_case）；
#      · 需要「只要退出码」时用 sh_run_status，其内部 `-c "$_ss_code2"`
#        的变量名与函数内的片段变量**不是同一个变量名**——
#        dash 的词法检查只对「同一命令行里字面出现的 $变量」生效，
#        不同变量名即规避（实测：同一变量名会被连坐检查，换名即可）。
#
#  ⚠️ 本文件自己必须能被 dash 解析 + 在 dash 下可用：
#    scripts/cnb/check-posix-sh.sh 会把本目录所有 *.sh 挨个 `dash -n`，
#    并在 sh 下真的 source/调用这些函数。
#
#  用法（在被 source 的门禁脚本顶部）：
#    # shellcheck source=scripts/cnb/sh-selftest.sh
#    . "$(dirname "${BASH_SOURCE:-$0}")/sh-selftest.sh"
#    sh_resolve                       # 解析出 dash（无则回退 sh），打印一行
#    sh_run_case "描述" 'set -e ...'  # 片段走 stdin：0 通过、非 0 判红
#    sh_run_status 'exit 7'           # 只回显退出码
# ============================================================

# sh_resolve：解析「真实跑一遍」用的解释器，结果写入全局 _SH_BIN
#   优先级：dash → sh（都不在 → 返回 1，调用方决定跳过还是判红）。
#   ⚠️ CNB 平台构建机上 **`/usr/bin/sh` 可能是 bash**（实测构建 cnb-06o-1k2rol8j1，
#      本次 ISSUE #169）：此时「用 sh 真跑一遍」等于用 bash 跑，
#      **门禁的判定意义直接归零**（要检查的正是 bash 专有语法）。
#      因此这里**优先找 dash**，并在最终落到 `sh` 时探测它的真实身份 ——
#      是 bash 就明确告警（门禁变弱，但绝不静默）。
#
#   ⚠️ `_SH_BIN` 必须是**单词**：既有调用点普遍写成 `"$SH_BIN" -n <file>`，
#      两词值（如 `busybox sh`）会因引号包裹而整体当作一个命令名，直接 127。
#      故这里不引入 busybox 兜底；真需要时由调用点自行 `set --` 拆词。
sh_resolve() {
	_SH_BIN=""
	if command -v dash >/dev/null 2>&1; then
		_SH_BIN="dash"
	elif command -v sh >/dev/null 2>&1; then
		_SH_BIN="sh"
	else
		return 1
	fi
	printf '[sh-selftest] 解释器：%s（%s）\n' "$_SH_BIN" "$(command -v "$_SH_BIN")"
	# 身份自曝：落到 sh 且它其实是 bash 时明确告警（门禁变弱，但绝不静默）
	if [ "$_SH_BIN" = "sh" ]; then
		# ⚠️ 片段经变量中转 + stdin 送入，命令行里不出现嵌套引号（见文件头）
		_sh_probe='[ -n "${BASH_VERSION:-}" ] && echo bash-ish || echo posix-sh'
		_sh_ver="$(printf '%s\n' "$_sh_probe" | "$_SH_BIN" 2>/dev/null || echo unknown)"
		case "$_sh_ver" in
		bash-ish)
			printf '[sh-selftest] ⚠️  本机 /usr/bin/sh 实为 bash —— 非 POSIX sh，门禁强度下降\n'
			printf '[sh-selftest] ⚠️  建议在节点侧安装 dash（apt-get install -y dash）\n'
			;;
		esac
	fi
	return 0
}

# sh_run_case <描述> <脚本片段>：片段经 **stdin** 交给解释器执行
#   0 → 通过（✅）；非 0 → 失败（❌，并把片段输出透传到 stderr），返回 1。
sh_run_case() {
	_ss_desc="$1"
	_ss_code="$2"
	if printf '%s\n' "$_ss_code" | "$_SH_BIN"; then
		printf '[sh-selftest] ✅ %s\n' "$_ss_desc"
		return 0
	fi
	printf '[sh-selftest] ❌ %s\n' "$_ss_desc" >&2
	return 1
}

# sh_run_status <脚本片段>：执行片段并**回显退出码**（不透传输出、不判红）
#   用于「退出码必须等于 / 不等于某值」的场景。
#   ⚠️ 片段变量名（_ss_code2）与调用方常用的 _ss_code 不同名，
#      避免 dash 把调用方片段里的 `$( ... )` 也一起做词法检查。
sh_run_status() {
	_ss_code2="$1"
	"$_SH_BIN" -c "$_ss_code2" >/dev/null 2>&1
	echo "$?"
}
