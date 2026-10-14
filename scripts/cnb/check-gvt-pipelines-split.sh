#!/usr/bin/env sh
# ============================================================
#  门禁辅助：断言 gvt 规范检查**前后端各是一条独立流水线**
#
#  为什么单独一个脚本：文本断言分不出「一条流水线」还是「一个 stage 里的
#  两个 job」—— 两者在 YAML 里都是缩进块。而这恰好就是 ISSUE #59
#  「各自独立、不要放在一起」的技术落点，必须真的判出来。
#  放单独文件的另一个好处：本地跑一次就能看清结论。
#
#  ⚠️ 只用 POSIX sh + awk，**不引入 python / node / jq**：
#     本门禁所在 stage 镜像（golang:1.26）不一定有它们，硬依赖会以
#     「找不到命令」判红（ISSUE #155 的回归点）。
#
#  ── 判定五件事（全部通过才 PARALLEL_OK）─────────────────────
#    ① push 数组里有两条引用 gvt 后/前端片段的项（各自 = 一条流水线）；
#    ② 这两条片段**各自**有 ifModify（各自按自己的输入触发）；
#    ③ 两条片段**各自**有 script（不是只声明了 name 就完事）；
#    ④ 两条片段的 script 分别指定 GVT_CHECK_MODULES=backend /
#       frontend/management（一条流水线只跑一个模块）；
#    ⑤ 两条片段**各自**声明了 `runner:` 与 `env:`（ISSUE #63 补上）。
#
#  ── 为什么 ⑤ 是必需的（ISSUE #63 现场）──────────────────────
#  这两条流水线的检查方式不是「就地跑 gvt」，而是**用 docker 跑 gvt 官方检查镜像**
#  （scripts/cnb/gvt-hook-check.sh + host-engine.sh）。它成立的前提是「任务落在
#  自带 docker 的节点上」—— 即 dev 线的 `runner: {namespace: group, tags: ...}`
#  把它派到根组织 ARM64 自托管节点。
#  759b07c 拆成两条流水线时把 `runner` / `env` 一起漏掉了：片段只剩
#  name / ifModify / stages，平台于是回落到**默认构建机**（容器模式、amd64、
#  镜像 cnbcool/default-build-env、useDocker=true）。那里没有 docker.sock，
#  本线又按自托管形态刻意不声明 `services: [docker]`（没有 dind），
#  引擎探测必然落空，两条流水线各在 ~0.2s 判红：
#      [gvt-hook] ❌ 无可用容器引擎（docker/podman/nerdctl 均不可用）
#  构建 cnb-86k-1k4bi4u40 现场：gvt-backend / gvt-frontend 双双 error，
#  selfHosted=false、labels ARCH=amd64。
#  ⚠️ 这类「注释还写着口径一致、代码已把字段丢掉」的漂移，肉眼 review 极难发现
#     （头部注释当时确实仍写着「runner / env / docker 口径与 ① 二进制线完全一致」），
#     所以必须由门禁断言钉住 —— 判据是**代码里的字段**，不是注释里的承诺。
#  ⚠️ 这里只断言「声明了 runner 与 env」，不断言具体 tags：
#     tags 的取值属于节点的运维事实，写死会让换节点时门禁无语义地判红。
#  另判一条**反向红线**（由调用方检查，见 check-dev-multistage.sh）：
#  `.gvt-hook-check-cnb`（二轮那套「同一 stage 两个 job」）不得复活 ——
#  它只拆了任务粒度、没拆执行边界，现场已证伪（前端判红连带终止后端 job）。
#
#  输出（供调用方 grep）：
#     PARALLEL_OK
#     JOBS gvt-backend,gvt-frontend          ← 引用到的片段名
#     MODS backend,frontend
#   失败形态：NO_SPLIT / JOBS_INCOMPLETE / STILL_SAME_JOB / RUNNER_MISSING
#
#  退出码恒为 0：结论由 stdout 表达，避免「脚本挂了」与「断言不通过」混淆。
# ============================================================
set -eu

#  ── 两处调用（同一份判据，push 线与 PR 线各自断言）────────────
#    · push 线：`sh $0 .cnb/dev-produce.yml .cnb/dev.yml`      → .gvt-hook-*-cnb
#    · PR 线  ：`sh $0 .cnb/pr-produce.yml  .cnb.yml pr`       → .pr-gvt-*-cnb
#  ISSUE #75 起 PR 线也要「前后端各一条独立流水线」，两条线的 YAML 形态相同、
#  只有片段名前缀不同（`.gvt-hook-` / `.pr-gvt-`）；**落点也已统一**
#  （2026-10-09 起两线都是根组织自托管构建机）。与其复制一份判定逻辑
#  （两份迟早漂移），不如把前缀参数化：
#
#  参数：$1 = 片段定义所在文件（片段文件，主输入）
#        $2 = 流水线声明所在文件（触发线，用 getline 读它的行号）
#        $3 = 片段名前缀：`hook`（默认，push 线）或 `pr`（PR 线）
#
#  该判据按线分档（同一份逻辑，两档严度）：
#    · push 线（prefix=hook）：runner + env + ifModify + script 四项都要 ——
#      缺 runner 会回落默认构建机（容器模式、无 docker → 检查镜像跑不起来）；
#      缺 ifModify 会让「只改前端」时后端那条也启动（过滤精度丢失）；
#    · PR 线（prefix=pr）：runner + script 两项要 ——
#      2026-10-09 起 PR 线落点改为**与 push 线同一台组织构建机**，
#      故 runner 同样是在场条件（缺了回落默认构建机、无 docker，必然判红）；
#      仍**刻意不挂 ifModify**（`hook -m` 是模块全量检查，按改动裁剪输入
#      = 放过旧问题），也**不需要 env 之外的平台线字段**。
#      落点细节（namespace 取值、不得有 services）由 check-dev-multistage.sh 判。
PREFIX="${3:-hook}"
case "$PREFIX" in
hook | pr) ;;
*)
	printf 'NO_SPLIT 未知的片段名前缀：%s（预期 hook 或 pr）\n' "$PREFIX"
	exit 0
	;;
esac
FILE="${1:-.cnb/dev-produce.yml}"
DEV="${2:-.cnb/dev.yml}"

awk -v file="$FILE" -v dev="$DEV" -v prefix="$PREFIX" '
	# ── 第一趟：把 dev-produce.yml 全文收进来，便于按片段名回看 ──────
	{ lines[NR] = $0 }

	END {
		# ── ① 从 dev.yml 收集「gvt 流水线」的项 ───────────────────
		#  两种形态都算**一条独立流水线**（文档《配置文件》正文：「一个事件下可
		#  包含多条 pipeline……多条 pipeline 会并发执行」）：
		#    a) `- !reference [.gvt-hook-xxx-cnb]` —— 整块挂片段（缩进 + 短横线）；
		#    b) `- name: gvt-backend` —— **展开写法**：字段逐一照抄，只是多一个
		#       stages 前置项（例如「等依赖缓存就绪」的 await stage，ISSUE #160 二轮）。
		#  ⚠️ 两种都要认：只认 ①a 时，任何展开写法都会判成 `NO_SPLIT refs=0` ——
		#     报的是「没拆开」，实际是「判定脚本没跟上写法」。那种红比不判还坏，
		#     它会逼下一轮的人把 await 拆掉来迁就门禁。
		ntop = 0
		depth = 0
		while ((getline line < dev) > 0) {
			ntop++
			devlines[ntop] = line
			# 维护「当前缩进深度」：顶层项（`- xxx`，行首-紧跟短横线）深度为 0；
			# 缩进块里的行把深度抬起来，回到行首即归零。
			if (line ~ /^[[:space:]]*-[[:space:]]+[^[:space:]]/) {
				ind = match(line, /[^ ]/) - 1
				if (ind <= 4) depth = 0
				else depth = 1
			}
			if (line ~ "^[[:space:]]*-[[:space:]]*!reference[[:space:]]*\\[\\.(gvt-hook|pr-gvt)-[a-z-]+-cnb\\][[:space:]]*$") {
				v = line
				sub(/.*\[\./, "", v)  # 去掉前缀（含 `- !reference [.`）
				sub(/\].*/, "", v)    # 去掉 `]` 及之后
				gsub(/^[[:space:]]+|[[:space:]]+$/, "", v)
				nref++
				refname[nref] = v
				refline[nref] = ntop
			} else if (depth == 0 && line ~ "^[[:space:]]*-[[:space:]]+name:[[:space:]]*(gvt-)?(backend|frontend)[[:space:]]*$" ||
				depth == 0 && line ~ "^[[:space:]]*-[[:space:]]+name:[[:space:]]*pr-(gvt-)?(backend|frontend)[[:space:]]*$") {
				v = line
				sub(/^[[:space:]]*-[[:space:]]*name:[[:space:]]*/, "", v)
				gsub(/^[[:space:]]+|[[:space:]]+$/, "", v)
				nref++
				refname[nref] = v
				refline[nref] = ntop
				inline[nref] = 1
			}
		}
		close(dev)

		if (nref < 2) {
			printf "NO_SPLIT refs=%d（%s 数组里引用 gvt 片段（.gvt-%s-* / .pr-%s-*）的项不足 2 条）\n", nref, dev, prefix, prefix
			exit 0
		}
		if (nref > 2) {
			printf "NO_SPLIT refs=%d（多于 2 条——gvt 拆分只该有后端 / 前端两条）\n", nref
			exit 0
		}

		# ── ② 按片段名扫 dev-produce.yml，判 ifModify / script / 模块 ──
		#  引用写法：片段定义在 produce 文件里（lines[]）；
		#  展开写法：字段就在 dev.yml 自己身上（devlines[]，范围 = 声明行到下一个顶层项）。
		complete = 1
		for (i = 1; i <= nref; i++) {
			key = refname[i]
			start = 0
			if (i in inline) {
				start = refline[i]
			} else {
				for (r = 1; r <= NR; r++) {
					if (lines[r] ~ "^\\." key ":[[:space:]]*&") { start = r; break }
					if (lines[r] ~ "^\\." key ":[[:space:]]*$") { start = r; break }
				}
			}
			if (!start) { complete = 0; continue }
			# 片段块 = 从声明行到下一个顶层 key / 下一个顶层数组项为止。
			# ⚠️ 不能只收「到第一个 script: 为止」：runner / env 与 stages 是
			#    同级字段，若把收集范围截在 stages 之前，就永远看不到 runner ——
			#    那正是 ISSUE #63 要判的东西。
			for (r = start + 1; r <= NR; r++) {
				if (i in inline) l = devlines[r]; else l = lines[r]
				# 展开写法：下一个顶层数组项（顶层项缩进 4 空格）即本流水线结束
				if (i in inline && l ~ /^    -[[:space:]]+/) break
				if (l ~ /^[^[:space:]#]/) break
				# 缩进 2 空格的字段行（name / ifModify / runner / env / stages …）
				# 是本片段自身的字段；更深缩进属于它们的子项。
				if (l ~ /^[[:space:]]*runner:[[:space:]]*$/) has_runner[i] = 1
				if (l ~ /^[[:space:]]*env:/) has_env[i] = 1
				if (l ~ /^[[:space:]]*ifModify:/) has_if[i] = 1
				if (l ~ /^[[:space:]]*script:/) has_script[i] = 1
				if (l ~ /GVT_CHECK_MODULES=backend/) mod_backend = 1
				if (l ~ /GVT_CHECK_MODULES=frontend\/management/) mod_frontend = 1
			}
			if (!has_if[i]) no_if[i] = 1
			if (!has_script[i]) no_script[i] = 1
			if (!has_if[i] || !has_script[i]) complete = 0
			#  两线都要求 runner 在场（ISSUE #63 的判红项）；PR 线自 2026-10-09
			#  起落点也改到组织构建机，runner 同样是「能不能跑起来」的前提。
			if (!has_runner[i]) missing_runner[i] = 1
			#  env：push 线必须有；PR 线可省（.env-cn.pr 与 dev 同值，缺了不判红）。
			if (!has_env[i] && prefix == "hook") missing_runner[i] = 1
		}

		#  缺失字段按线分档（严度见头部）：
		#  · hook 线缺 ifModify 或 script 即判红；
		#  · pr 线缺 script 即判红（ifModify 本就不该有 —— 见下方反向红线）。
		if (prefix == "hook") {
			if (!complete) {
				printf "JOBS_INCOMPLETE missing=ifModify/script\n"
				exit 0
			}
		} else {
			sc_missing = ""
			for (i = 1; i <= nref; i++) if (no_script[i]) sc_missing = sc_missing (sc_missing == "" ? "" : ",") refname[i]
			if (sc_missing != "") {
				printf "JOBS_INCOMPLETE missing=script %s\n", sc_missing
				exit 0
			}
		}
		if (!mod_backend || !mod_frontend) {
			printf "JOBS_INCOMPLETE missing=GVT_CHECK_MODULES（后端/前端各需一处）\n"
			exit 0
		}

		# ── ④ 两条片段必须各自声明 runner（ISSUE #63）──────────────
		#  缺 runner = 回落到默认构建机（容器模式）→ 没有 docker → 检查镜像跑不起来。
		#  这是**判红**项，不是提醒：缺了它这条流水线必然失败，只是失败在
		#  「无可用容器引擎」那句上，看起来像环境问题而非配置问题。
		#  ⚠️ 2026-10-09 起**两线同档**：PR 线也落组织构建机，runner 同样在场条件。
		rn = ""
		for (i = 1; i <= nref; i++) {
			if (missing_runner[i]) rn = rn (rn == "" ? "" : ",") refname[i]
		}
		if (rn != "") {
			printf "RUNNER_MISSING %s\n", rn
			exit 0
		}

		# ── ③ 反向红线：两条 gvt 项之间不得夹着**同一条流水线的字段行** ────
		#  夹了字段行 = 这两项其实挂在**同一条 pipeline** 的字段下（多为误粘），
		#  那就不是「两条独立流水线」，一方判红仍会连带另一方。
		#  只允许：空行、注释行、数组项自带的行（`-` 开头）、以及**顶层数组项**
		#  自己的字段行（缩进 4 空格，如 `    name:` / `    ifModify:` —— 那是
		#  「展开写法」的流水线，它的字段本来就写在数组项下面）。
		#  ⚠️ 行号来自 dev.yml，必须用 devlines[] 索引
		#     （拿 lines[] 索引是另一个文件的行号，会误判 —— 已踩过）。
		#  ⚠️ 反例形状（真错）：`    - !reference [.gvt-hook-backend-cnb]` 与
		#     `      ifModify: ...` 同级缩进不对时，两项会挂进同一个 stages 下 ——
		#     那种情况下字段行缩进 >= 6，下面的判据照样抓得住。
		#  ⚠️ 两条都是「展开写法」时**不做**这项反向检查：它们的字段行本来就写在
		#     数组项下面（runner / env / stages），按缩进逐行判必然误报。
		#     展开写法的「是不是两条独立流水线」由 ①（顶层项计数）保证 ——
		#     缩进不对时它们根本不会被 ① 数成两个顶层项。
		if (!((1 in inline) && (2 in inline)))
		for (r = refline[1] + 1; r < refline[2]; r++) {
			l = devlines[r]
			if (l ~ /^[[:space:]]*$/) continue
			if (l ~ /^[[:space:]]*#/) continue
			if (l ~ /^-/) continue
			if (l ~ /^    -/) continue
			#  展开写法（`    - name: gvt-*`）的字段行缩进 6：`runner:` 之下的
			#  `namespace:` / `tags:` 也是 6 —— 它们属于**本该在那个位置**的流水线，
			#  不是「两条引用之间夹了字段」。真正的误粘是 `- !reference` 形态下
			#  出现 6 缩进字段（那种写法片段自带 stages，字段本该是 2/0 缩进）。
			if (l ~ /^      [a-zA-Z_-]+:/) {
				_inline_between = 0
				for (j = 1; j <= 2; j++) if (j in inline) _inline_between = 1
				if (_inline_between) continue
				printf "STILL_SAME_JOB dev.yml:%d 两条 gvt 项之间夹了字段行：%s\n", r, l
				exit 0
			}
			printf "STILL_SAME_JOB dev.yml:%d 两条 gvt 项之间夹了字段行：%s\n", r, l
			exit 0
		}

		print "PARALLEL_OK"
		printf "JOBS "
		for (i = 1; i <= nref; i++) printf "%s%s", (i > 1 ? "," : ""), refname[i]
		printf "\n"
		printf "MODS backend,frontend\n"
	}
' "$FILE"
