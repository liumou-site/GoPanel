#!/usr/bin/env bash
# ============================================================
#  流水线步骤耗时（CNB 阶段计时）—— 「看不到每步耗时」的解法
#
#  ── 为什么要这个文件（ISSUE #3 用户诉求）────────────────────
#  平台只显示**整个 stage** 的耗时，而一个 stage 里往往串了好几件事
#  （装依赖 + 编译 + 打包 + 上传）。想优化时只能看到「构建花了 12 分钟」，
#  不知道钱花在哪一步，动刀全靠猜。
#
#  做法：把一段**被计时的命令**交给本脚本执行，用**单调时钟**（不可回拨）
#  计时，输出两行：
#    · `[t] <名称>` —— 步骤开始（同一行，便于在日志里按行搜索 / 折叠）
#    · `[t] <名称> 用时 <秒>s（<人类可读>）`
#    · `[t] <名称> 失败（退出码 N，用时 ...s）` —— 失败步骤同样有耗时
#  耗时行**恒为绿 / 恒为警告**（不进 stderr、不改退出码），
#  只有被计时命令本身的退出码被原样透传 —— 「计时器不许影响构建语义」。
#
#  ── 为什么单独成脚本（而不是 YAML 内联）──────────────────────
#  平台 script 块由 `sh`（debian → dash）执行，用 bash 数组 / `date +%s%N`
#  之类会踩 POSIX 坑（本仓库已有两轮真实事故，见 check-posix-sh.sh 头部）；
#  且 `sh -c` 在这种带引号的片段上会导致 dash 运行期 Bad substitution
#  （check-posix-sh.sh 头部有完整现场）。所以：**计时逻辑只此一份**，
#  用 `bash scripts/cnb/stage-time.sh <名称> <命令...>` 从 YAML 调用，
#  于是 YAML 里只剩一行纯 ASCII 命令，dash 解析零风险。
#
#  ── 为什么不用 cnb 的插件 / 分 stage ────────────────────────
#  分 stage 只能看到 stage 粒度、且切分本身有代价（构建/发布曾因跨 stage
#  共享产物出现过假失败，见 .cnb/dev-produce.yml 头部）。本方案对**已有**
#  流水线零侵入：想量哪一段就把它交给本脚本；需要更细的 YAML 级 stage
#  （例如前端装依赖 vs 编译）再在 YAML 里拆，两处配合。
#
#  用法：
#    bash scripts/cnb/stage-time.sh "前端依赖安装" bash scripts/cnb/frontend-install.sh
#    bash scripts/cnb/stage-time.sh "后端交叉编译" bash scripts/cnb/backend-build.sh amd64
#  名称里可含空格 / 冒号 / 括号；`|` 为 YAML 折叠块保留字符，不要用。
#  ⚠️ 名称必须是**字面量**（不要 `$VAR`）：平台日志把命令原样打印，
#    字面量的耗时行可读性最好，也便于按名称 grep。
#
#  环境变量：
#    CNB_STAGE_TIME_QUIET=1   只打印耗时行（不打印开始行）—— 需要极简日志时用
# ============================================================
set -eu

if [ "$#" -lt 2 ]; then
	echo "用法: bash scripts/cnb/stage-time.sh <步骤名称> <命令...>" >&2
	exit 2
fi

_step_name="$1"
shift

# 单调时钟：优先 GNU coreutils 的 %s%N（纳秒），回退 %s（秒）。
# ⚠️ 不用 `date +%s.%N`（busybox 不支持 %N，会原样输出 N）。
# ⚠️ 平台宿主机若两者都返回空，计时退化为 0s —— 但**绝不因此判红**。
_time_now_ns() {
	_t="$(date +%s%N 2>/dev/null || true)"
	case "$_t" in
	'' | *[!0-9]*) _t="" ;;
	esac
	if [ -n "$_t" ]; then
		printf '%s\n' "$_t"
		return 0
	fi
	_t="$(date +%s 2>/dev/null || true)"
	case "$_t" in
	'' | *[!0-9]*) _t="0" ;;
	esac
	printf '%s000000000\n' "$_t"
}

_time_fmt() { # _time_fmt <毫秒>
	_ms="$1"
	_s=$((_ms / 1000))
	_r=$((_ms % 1000))
	if [ "$_s" -ge 60 ]; then
		printf '%dm%02ds（%d.%03ds）' $((_s / 60)) $((_s % 60)) "$_s" "$_r"
	else
		printf '%ds（%d.%03ds）' "$_s" "$_s" "$_r"
	fi
}

if [ "${CNB_STAGE_TIME_QUIET:-0}" != "1" ]; then
	printf '[t] ▶ %s\n' "$_step_name"
fi

_start_ns="$(_time_now_ns)"
_rc=0
("$@") || _rc=$?
_end_ns="$(_time_now_ns)"
_elapsed_ms=$(( (_end_ns - _start_ns) / 1000000 ))
[ "$_elapsed_ms" -ge 0 ] || _elapsed_ms=0

if [ "$_rc" = "0" ]; then
	printf '[t] ✔ %s 用时 %s\n' "$_step_name" "$(_time_fmt "$_elapsed_ms")"
else
	printf '[t] ✘ %s 失败（退出码 %s，已耗时 %s）\n' "$_step_name" "$_rc" "$(_time_fmt "$_elapsed_ms")" >&2
fi
exit "$_rc"
