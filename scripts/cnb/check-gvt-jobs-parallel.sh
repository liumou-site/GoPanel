#!/usr/bin/env sh
# ============================================================
#  门禁辅助：断言 .gvt-hook-check-cnb 用**并行 Job**（jobs 是对象）
#            且两个 job 各自「有 ifModify + 有 script + 各跑一个模块」
#
#  为什么单独一个脚本：文本断言分不出「对象还是数组」—— YAML 里
#  `jobs:` 后面跟 `- xxx` 是数组（串行）、跟 `键: 值` 是对象（并行），
#  两者都是缩进块。这一条恰好就是 ISUSE #59「实际拆分」的技术落点，
#  必须真的判出来。放单独文件的另一个好处：本地跑一次就能看清结论。
#
#  ⚠️ 只用 POSIX sh + awk，**不引入 python / node / jq**：
#     本门禁所在 stage 镜像（golang:1.26）不一定有它们，硬依赖会以
#     「找不到命令」判红（ISSUE #155 的回归点）。
#
#  判定三件事：
#    ① jobs 是**对象**（并行）而非数组（串行）；
#    ② ≥2 个 job，且每个 job 引用的片段里都有 ifModify 与 script；
#    ③ 两个 job 分别指定 GVT_CHECK_MODULES=backend / frontend/management。
#  这里对「锚点引用」（`后端规范检查: *gvt-hook-backend-cnb`）做**二级查找**：
#  job 名在 jobs 块里，而 ifModify / script / GVT_CHECK_MODULES 在片段定义里
#  —— 只看 jobs 块会误判成「job 缺 ifModify」（本地实测过），
#  所以要把两处合起来看。
#
#  输出（供调用方 grep）：
#     PARALLEL_OK
#     JOBS <名字,逗号分隔>
#     MODS backend,frontend
#   失败形态：NO_JOBS / NOT_OBJECT / JOBS_INCOMPLETE
#
#  退出码恒为 0：结论由 stdout 表达，避免「脚本挂了」与「断言不通过」混淆。
# ============================================================
set -eu

FILE="${1:-.cnb/dev-produce.yml}"

awk -v file="$FILE" '
	# ── 第一趟：把 jobs 块里的「别名 → 实际片段名」收下来 ──────────
	/^\.gvt-hook-check-cnb:/ { f = 1; next }
	f && /^[^[:space:]#]/ { f = 0 }

	f && /^[[:space:]]+jobs:[[:space:]]*$/ {
		seen_jobs = 1
		match($0, /^[[:space:]]+/)
		jobs_indent = RLENGTH
		next
	}
	f && seen_jobs {
		if ($0 ~ /^[[:space:]]*#/ || $0 ~ /^[[:space:]]*$/) next
		match($0, /^[[:space:]]+/)
		ind = RLENGTH
		if (ind <= jobs_indent) next
		# 形态判定：jobs 下第一条更深行以 `- ` 开头 → 数组（串行）
		if (!shape) {
			shape = ($0 ~ /^[[:space:]]*-[[:space:]]/) ? "ARRAY" : "OBJECT"
			job_indent = ind
		}
		if (shape != "OBJECT") next
		if (ind == job_indent && $0 ~ /^[[:space:]]*[^[:space:]-][^:]*:/) {
			cur = n + 1
			line = $0
			sub(/^[[:space:]]+/, "", line)
			jobname = line
			sub(/:.*$/, "", jobname)
			names[cur] = jobname
			n = cur
			# 值可能是锚点别名 `*gvt-hook-backend-cnb`，也可能是内联块
			val = line
			sub(/^[^:]*:[[:space:]]*/, "", val)
			if (val ~ /^\*/) {
				alias = val
				sub(/^\*/, "", alias)
				alias_of[n] = alias
			} else {
				inline[n] = 1
				job_indent_of[n] = ind
			}
			next
		}
		# 内联形态：job 名之后、更深一级的属性行直接归它 ——
		# 锚点形态的属性在片段定义里（第二趟扫），内联形态就在这里收
		if (n > 0 && (n in inline) && ind > job_indent_of[n]) {
			if ($0 ~ /^[[:space:]]*ifModify:/) has_if[n] = 1
			if ($0 ~ /^[[:space:]]*script:/) has_script[n] = 1
			if ($0 ~ /GVT_CHECK_MODULES=backend/) mod_backend = 1
			if ($0 ~ /GVT_CHECK_MODULES=frontend\/management/) mod_frontend = 1
		}
	}

	# ── 第二趟：按行扫描整个文件的片段定义，给每个别名打属性 ────────
	{
		lines[NR] = $0
	}
	END {
		if (!seen_jobs) { print "NO_JOBS"; exit 0 }
		if (!shape) { print "NO_JOBS"; exit 0 }
		if (shape == "ARRAY") { print "NOT_OBJECT array"; exit 0 }
		if (n < 2) { printf "JOBS_INCOMPLETE jobs=%d\n", n; exit 0 }

		# 片段属性：以 `^<alias>:` 起的块（到下一个顶层键止）
		for (i = 1; i <= n; i++) {
			key = (i in alias_of) ? alias_of[i] : names[i]
			start = 0
			for (r = 1; r <= NR; r++) {
				if (lines[r] ~ "^\\." key ":[[:space:]]*&") { start = r; break }
				if (lines[r] ~ "^\\." key ":[[:space:]]*$") { start = r; break }
				if (lines[r] == key ":") { start = r; break }
			}
			if (!start && (i in inline)) continue
			if (!start) continue
			for (r = (start ? start + 1 : 1); start && r <= NR; r++) {
				if (lines[r] ~ /^[^[:space:]#]/) break
				if (lines[r] ~ /^[[:space:]]*ifModify:/) has_if[i] = 1
				if (lines[r] ~ /^[[:space:]]*script:/) has_script[i] = 1
				if (lines[r] ~ /GVT_CHECK_MODULES=backend/) mod_backend = 1
				if (lines[r] ~ /GVT_CHECK_MODULES=frontend\/management/) mod_frontend = 1
			}
		}

		complete = 1
		for (i = 1; i <= n; i++) {
			if (!has_if[i] || !has_script[i]) complete = 0
		}
		print (complete ? "PARALLEL_OK" : "JOBS_INCOMPLETE missing=ifModify/script")
		printf "JOBS "
		for (i = 1; i <= n; i++) printf "%s%s", (i > 1 ? "," : ""), names[i]
		printf "\n"
		printf "MODS "
		sep = ""
		if (mod_backend) { printf "backend"; sep = "," }
		if (mod_frontend) { printf "%sfrontend", sep }
		printf "\n"
	}
' "$FILE"
