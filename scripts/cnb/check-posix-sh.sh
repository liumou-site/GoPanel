#!/usr/bin/env bash
# ============================================================
#  POSIX sh 兼容性门禁（回归 CNB PR #162 门禁失败）
#
#  真实事故：
#    流水线 script 块由平台用 `sh` 执行（debian 系 → dash）。脚本里若有
#    bash 专有语法，dash 会在那一行直接报错退出，set -e 下整条 stage 秒红；
#    报错行号与真正原因常常对不上。
#    PR #162 的 lint-check 就是这么挂的：
#      sh: 40: scripts/cnb/mirror-env.sh: Bad substitution
#    根因是 `[ "${BASH_SOURCE[0]}" != "${0}" ]` —— 数组下标 `${X[i]}` 是
#    bash 专有；dash 里直接 Bad substitution，脚本一进来就死，
#    mirror-env.sh / image-env.sh 实际从未生效（与脚本内容无关的假失败）。
#
#  ⚠️ 为什么用「真实执行」而不是 `dash -n` / grep：
#    · `dash -n` 只做语法解析，**抓不到** Bad substitution ——
#      它是**运行时**的参数展开错误，语法树本身合法；
#    · 纯 grep 扫描 bashism 误报太多（注释、grep -E 的正则、字符串内容），
#      反而会催生一堆 `# shellcheck disable` 噪声。
#    因此这里用最贴近 CI 的方式验证：**用 sh 真的 source 一遍**，
#    报错即失败。既精准又不误伤。
#
#  验证方式（与 .cnb/checks.yml 的调用姿势一致）：
#    sh -c 'set -e; . scripts/cnb/mirror-env.sh; . scripts/cnb/image-env.sh'
#    断言：退出码为 0，且关键变量确实被设置（证明脚本真的跑到了末尾）。
#
#  ⚠️ 本脚本自身必须能同时在 bash 与 dash 下解析 + 运行（2026-09-19，回归构建
#    cnb-nu8-1k2rngp76）。
#
#    本次失败现场（流水线 check-posix-sh 阶段 568ms 判红，后续 stage 全 skipped）：
#      [check-posix-sh] ✅ sourced-guard.sh 相对 self vs 绝对 $0 判为「执行」
#      [check-posix-sh] ✅ mirror-env.sh 直接执行不被误拒（退出码 0）
#      [check-posix-sh] ✅ …（其余全绿）
#      [check-posix-sh] ❌ 存在 sh 不兼容 —— 门禁失败      ← 没有任何一条用例真红
#      sh: 1: Bad substitution                            ← 且不带脚本名/行号
#    即：**报错来自本脚本自身**，不是来自它检查的对象。定位结论：
#      · dash 在**运行期**执行 `out="$("$SH_BIN" -c "$code" 2>&1)"` 这一类
#        「双引号内嵌套命令替换、且被展开的片段自身再含引号」时，
#        会把 `$( ... )` 交给内层解释器的时机搞错 → Bad substitution；
#        bash 下同样写法完全正常（这正是它一直没被发现的原因）。
#      · 触发与否取决于**运行期 `$code` 的实际内容**（片段里有没有引号/换行），
#        所以它不是 `dash -n` 能抓的语法错误 —— 语法检查永远全绿。
#    处置：**片段不再走 `-c`，一律经 stdin 交给解释器**（见
#      scripts/cnb/sh-selftest.sh 头部，含两种安全写法与实测对比）；
#      并把解释器解析、断言执行收敛到该共享文件，避免同类写法再渗回来。
#
#    ⚠️ 判据（本项目实测确认）：`-c` 的**片段内容**含引号或换行时危险；
#      单纯变量（`"$x"` / `"$@"` / `"${x:-}"`）与多词字符串（`"a b"`）都安全。
#      因此本文件保留的 `-c` 调用（若有）只传「无引号、无换行」的短片段。
#
#  用法：bash scripts/cnb/check-posix-sh.sh   # 非 0 退出 = 有 sh 不兼容
#        dash scripts/cnb/check-posix-sh.sh   # 同样必须能跑（本门禁的自我要求）
# ============================================================
set -eu

# 共享的 sh 断言工具：sh 下安全地「把片段交给 sh 跑一遍」
# （本脚本可能被 dash 直接执行，路径推导必须 POSIX 安全）
_cps_self="${BASH_SOURCE:-$0}"
# shellcheck source=scripts/cnb/sh-selftest.sh
. "$(dirname "$_cps_self")/sh-selftest.sh"

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

fail=0

# 解释器解析（dash 优先）交给共享工具，避免各处口径漂移
if ! sh_resolve; then
	printf '[check-posix-sh] ⚠️  未找到 dash / sh，跳过（本机无法验证）\n'
	exit 0
fi
SH_BIN="$_SH_BIN"

# run_case <描述> <脚本片段>：片段交给 sh 真跑一遍（stdout/stderr 原样透传）
#   ⚠️ 不再用 `"$SH_BIN" -c "$code"`（本次构建 cnb-nu8-1k2rngp76 的失败点，
#      见文件头）：`-c` 的片段内容一旦含引号/换行，dash 运行期就 Bad substitution。
#      改经 **stdin** 送入，命令行里不出现嵌套引号。
run_case() { # run_case <描述> <脚本片段>
	desc="$1"
	code="$2"
	if printf '%s\n' "$code" | "$SH_BIN"; then
		printf '[check-posix-sh] ✅ %s\n' "$desc"
	else
		printf '[check-posix-sh] ❌ %s（退出码非 0）：\n' "$desc" >&2
		printf '%s\n' "$code" | "$SH_BIN" 2>&1 | sed 's/^/      /' >&2 || true
		fail=1
	fi
}

printf '[check-posix-sh] 1/3 被 source 的脚本：sh 实际加载（探针 = 变量已生效）\n'

# mirror-env.sh：加载后 GOPROXY / npm_config_registry 必须被设置
run_case "mirror-env.sh 可被 sh source 且变量生效" '
set -e
. scripts/cnb/mirror-env.sh
[ -n "${GOPROXY:-}" ] || { echo "GOPROXY 未设置——脚本没跑到末尾"; exit 1; }
[ -n "${npm_config_registry:-}" ] || { echo "npm_config_registry 未设置"; exit 1; }
'

# image-env.sh：加载后 *_IMAGE 必须被设置
run_case "image-env.sh 可被 sh source 且变量生效" '
set -e
. scripts/cnb/image-env.sh
[ -n "${NODE_IMAGE:-}" ] || { echo "NODE_IMAGE 未设置——脚本没跑到末尾"; exit 1; }
[ -n "${GOLANG_IMAGE:-}" ] || { echo "GOLANG_IMAGE 未设置"; exit 1; }
'

# 二者串联：与 .cnb/checks.yml 里连续 source 的姿势完全一致
run_case "mirror-env.sh + image-env.sh 串联 source（复刻 CI 调用姿势）" '
set -e
. scripts/cnb/mirror-env.sh
. scripts/cnb/image-env.sh
'

# 共享的 sourced-guard.sh：sh 下必须能加载并给出正确判定
run_case "sourced-guard.sh 在 sh 下可加载且判定正确" '
set -e
. scripts/cnb/sourced-guard.sh
cnb_sourced "x.sh" "sh" || { echo "期望「被 source」却判为「执行」"; exit 1; }
cnb_sourced "x.sh" "x.sh" && { echo "期望「执行」却判为「被 source」"; exit 1; }
exit 0
'

# ⚠️ 回归（2026-09-19，构建 cnb-g7u-1k2rmvem4）：上面那条用的是**同名相对路径**，
#    恰好绕过了真实误判 —— 真实场景里 `$0` 是**绝对路径**（或带 `../` 的深路径），
#    而被 source 的脚本内部拿到的 self 是**相对路径**（POSIX sh 下 BASH_SOURCE 退化
#    成 $0，而 $0 在 `sh -c '<片段>'` 里就是命令字符串）。
#    逐字符比较 → 把「直接执行」误判成「被 source」→ lint-check 秒红。
#    因此这里补两条：① 相对 self vs 绝对 $0 必须判为「执行」；
#    ② host-engine.sh / mirror-env.sh / image-env.sh 被**直接执行**时必须肯干活
#    （source 场景下它们本应拒绝，这条专门钉住不让它反过来误拒）。
run_case "sourced-guard.sh 相对 self vs 绝对 \$0 判为「执行」" '
set -e
. scripts/cnb/sourced-guard.sh
_root="$(pwd)"
cnb_sourced "scripts/cnb/sourced-guard.sh" "$_root/scripts/cnb/sourced-guard.sh" && \
	{ echo "期望「执行」却判为「被 source」"; exit 1; }
exit 0
'

# ⚠️ 回归（2026-09-19，构建 cnb-06o-1k2rol8j1，ISSUE #169）——本次 CI 失败的直接根因：
#    平台构建机上**没有 dash**，`sh_resolve` 回退到 `sh`，而该机的 `/usr/bin/sh` 是
#    **bash**。于是本文件里「用 sh 真跑一遍」的片段实际由 bash 执行，
#    `BASH_VERSION` 非空 → `cnb_sourced` 走 bash 分支；
#    而**调用点在片段顶层**（不是在 sourced-guard.sh 内部），
#    bash 的 `BASH_SOURCE` 指向的是**片段/外层脚本自己**，不是被测脚本，
#    拿它和 `$2` 逐字符比较必然不等 → 「直接执行」被判成「被 source」→
#    门禁恒红（日志：`期望「执行」却判为「被 source」`，且前后用例全绿）。
#    下面这条专门钉住该姿势：**从片段顶层调用 cnb_sourced**，
#    无论解释器是 dash、bash-as-sh 还是 busybox ash，都必须给出「执行」判定。
run_case "sourced-guard.sh 在\"顶部调用\"也判为「执行」（回归 ISSUE #169）" '
set -e
. scripts/cnb/sourced-guard.sh
# 调用点就是本片段顶层：BASH_SOURCE（若为 bash）指向本片段，而非被测脚本
cnb_sourced "some-target.sh" "some-target.sh" && \
	{ echo "期望「执行」却判为「被 source」"; exit 1; }
# 反向：$0 是 shell 名时仍必须判为「被 source」
cnb_sourced "some-target.sh" "sh" || \
	{ echo "期望「被 source」却判为「执行」"; exit 1; }
exit 0
'

# 被 source 的三个「库」在**直接执行**时必须肯干活（不被 sourced-guard 误拒）：
# host-engine.sh / mirror-env.sh / image-env.sh 的入口都有
# `cnb_sourced "<本脚本>" "${0:-}"` → 判定为「直接执行」时应继续执行，
# 判定为「被 source」才要求必须 source（host-engine.sh 会 return 1）。
# 断言方式：用 sh **直接执行**该脚本，退出码不得是「被误拒」。
# ⚠️ mirror-env.sh / image-env.sh 直接执行时本就按设计 `exit 0`（提示需 source），
#    因此这里只看**退出码 0**（误拒会走 `exit 1` 路径）。
# ⚠️ 这里**不再嵌套 `"$0" -c "...内部再带引号..."`**：外层片段本身就在单引号里，
#    内层再套双引号 + 命令替换会让 dash 的多行片段解析出问题
#    （本次构建 cnb-nu8-1k2rngp76 的现场之一）。改法：片段里只写不带引号嵌套的
#    直接调用，路径用相对仓库根的写法（片段经 stdin 送入，$0 即解释器名）。
run_case "mirror-env.sh 直接执行不被误拒（退出码 0）" '
set -e
"$0" scripts/cnb/mirror-env.sh >/dev/null 2>&1 || exit 1
'

printf '[check-posix-sh] 2/3 被 sh 直接执行的脚本：dash -n 语法检查\n'
# ⚠️ 清单用通配枚举（scripts/cnb/*.sh），不再手写文件名：
#    ISSUE #163 的教训是「新加脚本忘了登记 → 它的 bash 专有语法没人查」
#    （check-pr-branch-safeguards.sh 就带着 `mapfile -t` / `<( )` 逃过了门禁）。
#    本目录下所有脚本都必须能被 dash 解析（解析失败即由调用方显式选择 shell）。
#
# ⚠️ 缺省是「一律 dash 可解析」；确需 bash 的脚本走下面的**显式清单**豁免，
#    且必须同时满足两条：它自带 bash shebang，且调用方用 `bash` 调它。
#    豁免而不是「把 bash 语法改掉」的理由：#212 这一轮的上传积木要用数组收集
#    任意数量的产物、要用 `PIPESTATUS` 取真实退出码 —— 这两件事在 POSIX sh 里
#    要么写不出、要么只能写出「看着对、跑起来静默失败」的版本（本轮已经踩过
#    `-e K=V` 在不同 sh 下行为不一致这一条，代价是一整个晚上的排错）。
#    所以口径改成：**可以在 bash 里写，但必须声明是 bash，并且调用方真的用 bash。**
POSIX_SH_NEEDS_BASH="scripts/cnb/release-plugin.sh scripts/cnb/release-upload-assets.sh scripts/cnb/selftest-release-plugin.sh"
for f in scripts/cnb/*.sh; do
	if [ ! -f "$f" ]; then
		printf '[check-posix-sh] ❌ 缺少脚本：%s\n' "$f" >&2
		fail=1
		continue
	fi
	case " $POSIX_SH_NEEDS_BASH " in
	*" $f "*)
		# 豁免前的两道自证：shebang 必须是 bash、调用方必须用 bash
		if ! head -n 1 "$f" | grep -qE '^#!/usr/bin/env bash$|^#!/bin/bash$'; then
			printf '[check-posix-sh] ❌ %s 声明为 bash 专用，但 shebang 不是 bash\n' "$f" >&2
			fail=1
		else
			# 调用方两种姿势都算：`bash <路径>` 直接调，或 `. <路径>` 被 bash 脚本 source
			#  （source 的合法性由**调用方**那道检查保证 —— 调用方自己也在豁免清单里，
			#   它可以被 `bash xxx.sh` 调；一层套一层，链条末端一定是 `bash`）
			if grep -rqF -- "bash $f" .cnb .cnb.yml scripts 2>/dev/null; then
				printf '[check-posix-sh] ✅ %s（bash 专用：shebang 为 bash，调用方 `bash %s`）\n' "$f" "$f"
			elif grep -rqF -- ". $f" scripts 2>/dev/null; then
				printf '[check-posix-sh] ✅ %s（bash 专用：被 bash 脚本 source）\n' "$f"
			else
				printf '[check-posix-sh] ❌ %s 声明为 bash 专用，但没有任何调用方用 `bash %s` 调它 / 用 `. %s` source 它（被 sh 调就会炸）\n' "$f" "$f" "$f" >&2
				fail=1
			fi
		fi
		continue
		;;
	esac
	if "$SH_BIN" -n "$f" 2>/dev/null; then
		printf '[check-posix-sh] ✅ %s\n' "$f"
	else
		printf '[check-posix-sh] ❌ %s 非合法 POSIX sh 语法：\n' "$f" >&2
		"$SH_BIN" -n "$f" >&2 || true
		fail=1
	fi
done

printf '[check-posix-sh] 3/3 YAML script 块：dash -n 语法检查\n'
# 平台的 script 块同样由 sh 执行，块内的 bash 数组（EXTRA_ARGS=() / "${x[@]}"）
# 会以 `Syntax error: "(" unexpected` 直接判红（PR #162 的第二处坑）。
# 这里把每个 script 块抽出来交给 dash -n，钉住这类回归。
bash scripts/cnb/check-yaml-script-posix.sh || fail=1

if [ "$fail" != "0" ]; then
	printf '\n[check-posix-sh] ❌ 存在 sh 不兼容 —— 门禁失败\n' >&2
	printf '[check-posix-sh] 提示：判断「是否被 source」勿用 ${BASH_SOURCE[0]}（bash 专有），\n' >&2
	printf '[check-posix-sh] 参考 scripts/cnb/mirror-env.sh 顶部的 _cnb_sourced（POSIX 兼容）\n' >&2
	exit 1
fi

printf '\n[check-posix-sh] ✅ 全部通过（被 sh 执行的脚本均可在 dash 下正常加载/解析）\n'
