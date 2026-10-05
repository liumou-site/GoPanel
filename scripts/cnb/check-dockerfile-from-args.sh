#!/usr/bin/env bash
# ============================================================
#  基础镜像 ARG 作用域自检（2026-09-18，回归构建 cnb-v32-1k2q0ru2l）
#
#  背景：dev 线构建失败，报错
#      WARN:  UndefinedArgInFrom: FROM argument 'GOLANG_IMAGE' is not declared (line 54)
#      ERROR: failed to solve: base name (${GOLANG_IMAGE}) should not be blank
#        exit status 1
#   根因：Docker/BuildKit 只在**第一个 FROM 之前**声明的 ARG 属于「全局作用域」，
#        只有全局作用域的 ARG 才能被 FROM 引用（--build-arg 也只能覆盖到它）。
#        多阶段 Dockerfile 里第 2 个及以后的 `ARG xxx_IMAGE=...` 写在中间 stage 内，
#        作用域仅限该 stage，不进入全局作用域，导致其后的 `FROM ${xxx_IMAGE}`
#        展开为空 → `base name should not be blank`。
#        （第 1 个 FROM 之所以正常，是因为它的 ARG 恰好写在第一个 FROM 之前。）
#
#  本脚本用纯 grep 把这条约束钉住，成本 <1s，接入 dev / pr / release 三条线门禁：
#    1. 每个涉及 `FROM ${VAR}` 的 Dockerfile 必须在使用前声明同名 ARG；
#    2. 每个被 FROM 引用的 ARG 必须在第一个 FROM 之前（全局作用域）声明过；
#    3. FROM 里不得出现未声明的变量；
#    4. `COPY --from=<镜像地址>` 不得硬编码镜像仓库（ISSUE #157）：
#       这种字面量既不能用 ARG 变量、也不能被 --build-arg 覆盖，
#       地址一旦调整它仍然是老地址，构建会直接报 `not found`。
#       正确做法：单独一个
#       `FROM ${GOLANG_IMAGE} AS <stage>`，再 `COPY --from=<stage>`
#       （多阶段构建的 stage 名，不受此限制）。
#
#  用法：bash scripts/cnb/check-dockerfile-from-args.sh
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

fail=0
ok() { printf '[check-dockerfile-from-args] ✅ %s\n' "$1"; }
bad() {
	printf '[check-dockerfile-from-args] ❌ %s\n' "$1" >&2
	fail=1
}

# 覆盖仓库内全部 Dockerfile（新增目录时同步这里，或用 find 动态枚举）
FILES=$(
	find . -type f \( -name 'Dockerfile' -o -name 'Dockerfile.*' -o -name '*.Dockerfile' \) \
		-not -path './.git/*' -not -path '*/node_modules/*' -not -path './store/*' \
		| sort
)
#  2026-10-06（ISSUE #38）：门禁改用 gvt 官方检查镜像后，仓库内已无任何
#  Dockerfile（自建工具链镜像 docker/dev/Dockerfile.lint 已删除）。
#  没有 Dockerfile 就没有 ARG 作用域可查 —— 直接通过（不是 skip，是「无对象」）。
[ -n "$FILES" ] || {
	ok '仓库内无 Dockerfile（改用 gvt 官方检查镜像，工具链 Dockerfile 已删除）'
	exit 0
}

for f in $FILES; do
	# 只检查真的用 `FROM ${VAR}` 的文件（本缺陷只在这个形态下触发）
	used="$(grep -oE '^\s*FROM\s+\$\{[A-Za-z_][A-Za-z0-9_]*\}' "$f" 2>/dev/null |
		sed -E 's/.*\$\{([A-Za-z_][A-Za-z0-9_]*)\}.*/\1/' | sort -u || true)"
	[ -n "$used" ] || continue

	first_from="$(grep -nE '^\s*FROM\s' "$f" | head -1 | cut -d: -f1)"
	# 全局作用域 = 第一个 FROM 之前的 ARG 声明
	global_args="$(head -n "$((first_from - 1))" "$f" 2>/dev/null |
		grep -oE '^\s*ARG\s+[A-Za-z_][A-Za-z0-9_]*' |
		sed -E 's/^\s*ARG\s+//' | sort -u || true)"

	# 文件内声明过的全部 ARG（用于第 1 条：使用前是否声明）
	all_args="$(grep -oE '^\s*ARG\s+[A-Za-z_][A-Za-z0-9_]*' "$f" |
		sed -E 's/^\s*ARG\s+//' | sort -u || true)"

	for v in $used; do
		if ! printf '%s\n' "$all_args" | grep -qx "$v"; then
			bad "$f: FROM 引用了 \${$v}，但全文未声明该 ARG（使用前必须先声明）"
			continue
		fi
		if printf '%s\n' "$global_args" | grep -qx "$v"; then
			ok "$f: \${$v} 已在第一个 FROM（第 $first_from 行）之前进入全局作用域"
		else
			bad "$f: \${$v} 未在第一个 FROM（第 $first_from 行）之前声明 —— 中间 stage 内的 ARG 不进入全局作用域，FROM 会展开为空 → 'base name (\${$v}) should not be blank'"
		fi
	done
done

# ---- 4. COPY --from=<镜像地址> 硬编码检查（ISSUE #157）----
# 允许的 COPY --from 取值：多阶段 stage 名、外部 stage 引用（如 0 / 前面定义的名字）。
# 只要出现「仓库地址」形态（含 / 且带 :tag，或首段含点号的域名），即判失败。
printf '[check-dockerfile-from-args] 附加检查：COPY --from 不得硬编码镜像地址\n'
for f in $FILES; do
	# 硬编码判定：--from 值里带 `/`（仓库路径）或 `.`（域名 / tag 首段）
	# 例：--from=harbor.liumou.site/arm64/caddy:2.11.4 / --from=nginx:1.29-alpine
	hard="$(grep -nE -- '^[[:space:]]*COPY[[:space:]]+--from=[^[:space:]]*[/.]' "$f" 2>/dev/null || true)"
	if [ -n "$hard" ]; then
		printf '%s\n' "$hard" | while IFS= read -r line; do
			bad "$f: COPY --from 硬编码了镜像地址（无法被 --build-arg 覆盖 / 随地址调整而变）：$line"
		done
		fail=1
	else
		ok "$f: COPY --from 未硬编码镜像地址"
	fi
done

# ---- 5. 多阶段 stage 时序检查（ISSUE #189）----
# 缺陷形态：把 `FROM <image> AS <stage>` 插在**别的 stage 中间**，其后所有指令
#   （WORKDIR/COPY/RUN/ENV/ENTRYPOINT…）都会归属到这个新 stage；原本的运行 stage
#   反而变成「含有 `COPY --from=<新 stage>` 的前一个 stage」，
#   buildkit 报：`circular dependency detected on stage: <stage>`。
#
# 判定（对每个 `COPY --from=<name>`，name 为文件内定义过的 stage 名）：
#   - 求出该 COPY 所在 stage：取它**最靠近的前一个 FROM 行的行号**（无论该 FROM
#     是否带 AS 名字）；
#   - 被引用 stage `<name>` 的定义行必须**早于**该 COPY 所在 stage 的 FROM 行，
#     否则引用跨到了后面的 stage → 循环；
#   - `<name>` 不能等于该 COPY 所在 stage 自身的名字（自引用必然循环）。
printf '[check-dockerfile-from-args] 附加检查：多阶段 stage 时序（禁止 COPY --from 反向/自引用）\n'
for f in $FILES; do
	# 全部 FROM 行（行号 + `AS name` 可选）与已定义 stage 名
	froms="$(grep -nE '^[[:space:]]*FROM[[:space:]]' "$f" 2>/dev/null || true)"
	[ -n "$froms" ] || continue

	grep -nE '^[[:space:]]*COPY[[:space:]]+--from=' "$f" 2>/dev/null > /tmp/_cdfa_copy.$$ || true
	[ -s /tmp/_cdfa_copy.$$ ] || { rm -f /tmp/_cdfa_copy.$$; continue; }

	while IFS= read -r entry; do
		cl="${entry%%:*}"
		ref="$(printf '%s' "$entry" | sed -E 's/^[0-9]+:[[:space:]]*COPY[[:space:]]+--from=([^[:space:]]+).*/\1/')"
		# 只校验「文件内定义过的 stage 名」（纯名字，不含 / 或 .）
		case "$ref" in */*|*.*) continue ;; esac
		# 被引用 stage 的定义行（必须带 AS 名）
		def_line="$(printf '%s\n' "$froms" | grep -E "[[:space:]][Aa][Ss][[:space:]]+${ref}([[:space:]]|$)" | head -1 | cut -d: -f1)"
		[ -n "$def_line" ] || continue
		# 该 COPY 所在 stage 的起始行 = 最后一个 <= cl 的 FROM 行
		stage_from_line="$(printf '%s\n' "$froms" | awk -F: -v c="$cl" '$1<=c {l=$1} END{print l}')"
		[ -n "$stage_from_line" ] || continue
		# 该所在 stage 自身的名字（若该 FROM 带 AS）
		owner_name="$(printf '%s\n' "$froms" | awk -F: -v c="$cl" '$1<=c {line=$0} END{print line}' \
			| sed -nE 's/^[0-9]:[[:space:]]*[Ff][Rr][Oo][Mm][[:space:]].*[[:space:]][Aa][Ss][[:space:]]+([A-Za-z_][A-Za-z0-9_-]*)[[:space:]]*$/\1/p')"

		if [ "$def_line" -ge "$stage_from_line" ] && [ "$owner_name" != "$ref" ]; then
			# 被引用 stage 定义在当前 stage 起点之后 → 引用的是后面的 stage（跨 stage 反向/自包含）
			bad "$f: 第 $cl 行 COPY --from=$ref 引用的 stage 定义在第 $def_line 行，晚于它所在 stage 的起始行（第 $stage_from_line 行）—— 该 FROM 把后续指令全部划给了新 stage，构成循环依赖（circular dependency detected on stage: $ref）"
		elif [ "$owner_name" = "$ref" ]; then
			bad "$f: 第 $cl 行 COPY --from=$ref 与其所在 stage（$owner_name）同名 —— 自引用构成循环依赖（circular dependency detected on stage: $ref）"
		else
			ok "$f: 第 $cl 行 COPY --from=$ref 时序正确（被引用 stage 定义于第 $def_line 行）"
		fi
	done < /tmp/_cdfa_copy.$$
	rm -f /tmp/_cdfa_copy.$$
done

if [ "$fail" -eq 0 ]; then
	echo '[check-dockerfile-from-args] ✅ 基础镜像 ARG 作用域自检通过'

else
	echo '[check-dockerfile-from-args] ❌ 基础镜像 ARG 作用域自检未通过' >&2
	exit 1
fi
