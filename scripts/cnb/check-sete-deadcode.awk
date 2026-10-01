# ============================================================
#  set -e 下「命令替换 + 取返回码」死代码检测（被 check-yaml-script-posix.sh 调用）
#
#  命中形态（同一 script 块内）：
#      set -e
#      _run_out="$(docker run ... 2>&1)"     ← cmd 失败时这一行即被 set -e 终止
#      _run_rc=$?                             ← 永远执行不到（死代码）
#      if [ "$_run_rc" != 0 ]; then ...回退... fi   ← 同样死代码
#  已被写对的形态：`... )" || _run_rc=$?`（用 `||` 收口），不命中。
#
#  为什么单独成文件（而不是内联进 shell 的 awk 单引号）：
#    真实 script 块里这条命令必然写成**多行 + 行尾反斜杠续行**：
#      _run_out="$(docker run ... \
#        -e CI=true -e FOO="$BAR" \
#        "$LINT_IMAGE" bash -c "$LINT_CMD" 2>&1)"
#    单行正则只能看到第 1 个物理行，而该行不以 `)"` 收尾 → **永远漏报**
#    （实测：去掉 `|| _run_rc=$?` 后单行版仍判绿）。
#    正确处理要先把物理行按行尾反斜杠拼成逻辑行；而 `\` 在 shell 单引号里
#    还有多层转义，内联极易写错，故独立成 .awk，逻辑可读可测。
#
#  用法：awk -f scripts/cnb/check-sete-deadcode.awk <script 块文件>
#  输出：命中的**赋值起始物理行号**（多个以空格分隔，末尾换行）；无命中输出空行。
#  只用 POSIX awk 语法（gawk / mawk 实测一致）。
# ============================================================
function check() {
	# 上一个逻辑行是「未用 || 收口的赋值命令替换」，本逻辑行恰好是取 $? → 命中
	if (state == 1 && line ~ /^[[:space:]]*[A-Za-z_][A-Za-z0-9_]*=\$[?][[:space:]]*$/) {
		printf "%d ", assign
	}
	state = 0
}
{
	# 行尾反斜杠 → 续行，拼成逻辑行
	line = (cont ? line " " $0 : $0)
	cont = 0
	if (line ~ /\\[[:space:]]*$/) {
		cont = 1
		next
	}
	check()
	if (line ~ /^[[:space:]]*$/ || line ~ /^[[:space:]]*#/) {
		next
	}
	# `X="$(...` 开头、且本逻辑行内没有 `||`（有 `||` 就是已写对的形态）
	if (line ~ /^[[:space:]]*[A-Za-z_][A-Za-z0-9_]*="\$\(/ && line !~ /\|\|/) {
		state = 1
		assign = FNR
	}
}
END {
	check()
	print ""
}
