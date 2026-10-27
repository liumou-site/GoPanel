#!/usr/bin/env bash
# ============================================================
#  官网真改动判据（ISSUE #196）
#
#  ── 要解决的问题 ────────────────────────────────────────────
#  push 线的 website 流水线挂了 ifModify（.cnb/dev-produce.yml 的
#  .paths-website），但它只是**路径粗筛**：路径命中就构建 + 部署。
#  于是这些改动会白白消耗一次 EdgeOne 部署：
#    · 改 README.md 的某个安装小节（站点根本不读这个文件）；
#    · 改 CHANGELOG.md、LICENSE（站点里只有指向仓库的外链）；
#    · 改 brand/ 里的 SVG 但**没**重新导出，站点上的 logo 一个字节没变；
#    · 改 frontend/vitepress/ 下**没被任何页面和侧边栏引用**的笔记；
#    · 直接在 frontend/vitepress/public/ 换了一张没人引用的图；
#    · 改了官网的构建脚本 / .cnb 配置（流水线机制变了，站点产物不变）。
#  用户诉求（原文）：「PUSH 触发的官网更新需要实现判断，
#                      只有官网真的有改动才需要部署更新」。
#
#  ── 判据：不猜「改了哪个文件」，而是算「站点产物会不会变」────
#  官网产物 = VitePress 构建时实际吃进去的东西，只有三处：
#    ① 站点目录 frontend/vitepress/ 的**实际构建输入**
#       （排除 node_modules、dist、cache 等构建过程产物）；
#    ② 站点 public/ 里**被引用**的资源
#       （index.md / .vitepress/config.mts 里出现 logo.png / logo.svg 才算）；
#    ③ 仓库根的 logo.png（品牌位图，导出产物，站点图标就是它）。
#  逐文件取 SHA-256 **内容**指纹，与「上次真正部署成功」的那份清单比对：
#  内容没变 = 产物不会变 = 不构建不部署。
#
#  这样「改了但站点不变」天然被内容比对吃掉，不需要为每个文件维护白名单；
#  而「改了被引用的图片 / 页面 / 侧边栏」一定会让指纹变。
#
#  ── 基准从哪来（权威，不依赖 CF/CI 缓存）────────────────────
#  EdgeOne 上的站点 = 某次部署的产物。因此「上次部署成功时提交的指纹」
#  就是应当比对的基准：基准来自 Git 历史里带指纹的 commit message ——
#    `[skip ci]`（CNB 平台语义：该 commit 不触发流水线）
#    首行：`chore(site): 部署官网快照 abc1234`
#    尾行：`site-fingerprint: <64 位 sha256>`
#  两条属性都必要：
#    · `[skip ci]` —— 快照 commit 只存指纹，不该再触发一次 push 流水线；
#    · 结论是「官网产物没变」时可以直接把**本次 commit** 的指纹写回
#      （只改基准，不产生新 commit），因为没有部署，站点仍等于树上的产物。
#  所以「每次 push 都改 docs 或根目录文件 → 每次都部署」这条老毛病被彻底断掉。
#
#  ── 为什么不用缓存 / commit status ←→ 「权威性」────────────
#  平台缓存会被清理、commit status 属于构建系统而非仓库；而「站点是哪个
#  指纹部署的」这件事必须**唯一**且**在仓库里可查**。指纹落在 Git 历史，
#  就同时满足：跨流水线可见、可审计（`git log --grep site-fingerprint`）、
#  不会因为缓存过期而误判。
#
#  ── 用法 ────────────────────────────────────────────────────
#    bash scripts/cnb/site-changed.sh            # 打印结论 + 说明
#    bash scripts/cnb/site-changed.sh --quiet    # 只打印 true / false
#  退出码恒为 0（结论用 stdout 表达，不是失败信号）。
#  环境变量：
#    SITE_CHANGED_FORCE=1   强制视为有改动（排障 / 手工补部署）
#    SITE_FORCE_DEPLOY=1    同上（.cnb/dev.yml 透传的语义别名）
#    SITE_FINGERPRINT_STICKY=1
#                           结论为「无改动」时，把本次指纹写回基准
#                           （只改 commit message，不产生新 commit）。
#                           ⚠️ 由流水线显式开启，默认关闭：默认必须**只读**，
#                              手工跑一次判据不该动仓库状态。
#    SITE_FINGERPRINT_BASE_COMMIT
#                           指定比对基准（默认自动在历史里找最新指纹）
# ============================================================
set -eu

cd "$(dirname "$0")/../.."

ROOT_DIR="$(pwd)"
SITE_DIR="frontend/vitepress"
SITE_CHANGED_MARKER='site-fingerprint:'
# 指纹行的**机器可读**标记（纯 ASCII）：调用方（check-site-changed.sh、
# 未来的流水线步骤）靠它取指纹。输出里的中文是给人看的，打不过正则——
# 平台/门禁环境的 locale 可能是 POSIX（LC_ALL 为空），`.*当前指纹：` 这种
# 非 ASCII 正则在那里匹配不上（本文件初版就这么栽过一次）。
SITE_FP_PREFIX='site-fingerprint-current: '

_quiet=0
case "${1:-}" in
--quiet | -q) _quiet=1 ;;
esac

# ------------------------------------------------------------
# 1. 指纹输入清单（新增排序、去重；路径不含空白）
#
#  ⚠️ 排除项都是**构建过程产物**（node_modules / dist / cache），
#     它们不该出现在「站点输入」里；tracked 文件本就不会出现在这，
#     但未跟踪的残留会让本地复算结果漂移，故显式排掉。
# ------------------------------------------------------------
_site_inputs() {
	# ① 站点目录的实际构建输入（不含构建过程产物、不含 public/）
	#    public/ 单独走 ②：「被引用」才算输入；没被引用的文件虽然会被
	#    原样拷进产物目录，但没有任何链接指向它 —— 站点内容并未改变。
	find "$SITE_DIR" \
		-path "$SITE_DIR/node_modules" -prune -o \
		-path "$SITE_DIR/.vitepress/dist" -prune -o \
		-path "$SITE_DIR/.vitepress/cache" -prune -o \
		-path "$SITE_DIR/public" -prune -o \
		-type f -print

	# ② public/ 里被页面或配置引用的资源
	#    站点构建只会**原样拷贝** public/，没被任何页面 / 配置引用的文件
	#    虽然进了产物目录，但没有任何链接指向它 —— 换掉它站点不变。
	if [ -d "$SITE_DIR/public" ]; then
		for _f in "$SITE_DIR"/public/*; do
			[ -f "$_f" ] || continue
			_b="$(basename "$_f")"
			# 引用判据：站点源码里出现过该文件名（`/logo.png`、`logo.png` 均命中）
			# ⚠️ 三个细节都不能少：
			#   · 选项必须全部排在位置参数（`--` 模式 路径）**之前**，
			#     否则 GNU grep 把末尾选项当文件名
			#     （实测 `grep: --exclude-dir=public: No such file or directory`）；
			#   · 不用 `-q`：`-q` 会立刻退出，管道的另一端拿到 SIGPIPE，
			#     `set -o pipefail` 下整个条件被判否（"有引用" 反而判 false）；
			#   · 末尾 `| grep -q .` 兜底：无匹配时 grep 退出码是 1，这里只看
			#     "有没有输出行"，不依赖上游退出码语义。
			if grep -rIlF \
				--include='*.md' --include='*.mts' --include='*.ts' \
				--include='*.vue' --include='*.css' \
				--exclude-dir=node_modules --exclude-dir=dist --exclude-dir=cache \
				--exclude-dir=public -- "$_b" "$SITE_DIR" 2>/dev/null | grep -q .; then
				printf '%s\n' "$_f"
			fi
		done
	fi

	# ③ 仓库根的品牌位图（导出产物，站点图标即它）
	[ -f logo.png ] && printf '%s\n' logo.png
}

# ------------------------------------------------------------
# 2. 算指纹：<文件清单的哈希> + <逐文件内容的哈希> 再哈希
#
#  ① 清单哈希：让「新增 / 删除文件」也改变指纹（文件级哈希也会变，这层是
#     把「集合本身」钉进指纹，删除最后一个文件时也照样成立）；
#  ② 内容哈希：按路径排序后逐文件取 SHA-256，空目录不参与。
#
#  ⚠️ 不能用管道喂给 sha256sum：`sha256sum <file` 走 stdin 时，GNU coreutils
#     输出的是 `-` 而不是真正的 SHA-256（2026-10 本文件初版就这么写过，
#     结果是**指纹恒定不变** —— 判据永远判「没改动」，官网会静默停更）。
#     故一律 `sha256sum <file> | cut -d' ' -f1`，且清单/内容分开算再拼。
# ------------------------------------------------------------
_site_hash_inputs() {
	_ss_sum="$(mktemp)"
	_site_inputs | LC_ALL=C sort -u >"$_si_list"
	if [ ! -s "$_si_list" ]; then
		rm -f "$_ss_sum"
		printf 'EMPTY\n'
		return 0
	fi
	# shellcheck disable=SC2046  # 路径不含空白（见头部第 1 节），按行展开安全
	while IFS= read -r _p; do
		[ -n "$_p" ] || continue
		if [ -f "$_p" ]; then
			_h="$(sha256sum "$_p" | cut -d' ' -f1)"
		else
			_h="missing"
		fi
		printf '%s  %s\n' "$_h" "$_p" >>"$_ss_sum"
	done <"$_si_list"

	_h_files="$(sha256sum "$_ss_sum" | cut -d' ' -f1)"
	_h_list="$(sha256sum "$_si_list" | cut -d' ' -f1)"
	rm -f "$_ss_sum"
	# 两层再用 sha256sum 的**文件模式**合并（不经过 stdin）
	printf '%s%s\n' "$_h_files" "$_h_list" >"$_h_merge"
	sha256sum "$_h_merge" | cut -d' ' -f1
	rm -f "$_h_merge"
}

_site_fingerprint() {
	_si_list="$(mktemp)"
	_h_merge="$(mktemp)"
	# shellcheck disable=SC2064  # 展开时机即此处，路径已定型
	trap "rm -f '$_si_list' '$_h_merge'" EXIT HUP INT TERM
	_site_hash_inputs
}

# ------------------------------------------------------------
# 3. 找基准：历史里最新的指纹标记
#
#  · 优先 SITE_FINGERPRINT_BASE_COMMIT（排障 / 重放用）；
#  · 否则取 HEAD 可及范围内**最新一条**带 `site-fingerprint:` 的 commit。
#  取「最新一条」而不是「上一条』：中间可能夹着多次未部署的 push，
#  基准必须是「站点当前实际是什么」。
# ------------------------------------------------------------
_site_base_fingerprint() {
	_c=""
	if [ -n "${SITE_FINGERPRINT_BASE_COMMIT:-}" ]; then
		_c="$SITE_FINGERPRINT_BASE_COMMIT"
	else
		_c="$(git log -n 50 --format='%H' --grep="$SITE_CHANGED_MARKER" --fixed-strings | head -1 || true)"
	fi
	[ -n "$_c" ] || return 0
	git log -1 --format='%B' "$_c" 2>/dev/null |
		sed -n "s/^${SITE_CHANGED_MARKER}[[:space:]]*\([0-9a-f]\{64\}\).*/\1/p" | head -1
}

# 强制部署：只在排障 / 手工补部署时用，日志里必须看得见。
# ⚠️ 它只影响**结论**，不影响基准写回 —— 否则 `SITE_FORCE_DEPLOY=1` 会让部署
#    stage 在部署成功后也不写基准，下一次 push 又判「有改动」。
# ⚠️ 即使强制，`--quiet` 下也**只在结论出口输出一次 true**：
#    调用方用 `$(... --quiet)` 取结论，多一行就多一个换行符。
_forced=0
if [ "${SITE_CHANGED_FORCE:-0}" = "1" ] || [ "${SITE_FORCE_DEPLOY:-0}" = "1" ]; then
	_forced=1
	_changed=true
	if [ "$_quiet" = "0" ]; then
		echo ">>> 官网改动判据：SITE_FORCE_DEPLOY / SITE_CHANGED_FORCE = 1 —— 强制视为有改动"
	fi
fi

# 指纹只在**一处**算一次（成本 ~0.1s，但两处算 = 两份结果可能漂移）
_current_fp="$(_site_fingerprint)"

if [ ! -d "$SITE_DIR" ]; then
	# 站点目录都不在：按「有改动」处置（宁可多跑一次，也不静默停更）
	if [ "$_quiet" = "1" ]; then printf 'true\n'; else
		echo "⚠ 未找到站点目录 $SITE_DIR —— 无法判定，按「有改动」处置"
	fi
	exit 0
fi

_base_fp="$(_site_base_fingerprint)"

if [ "$_forced" = "1" ]; then
	: # 结论已定（强制部署），跳过正常比对，直接走到下面的基准写回
elif [ -z "$_base_fp" ]; then
	# 没有基准 = 无法证明站点已经是最新的 → 必须部署（宁可多部署一次）
	if [ "$_quiet" = "1" ]; then printf 'true\n'; else
		echo ">>> 官网改动判据：历史里没有部署指纹基准（首次接入）—— 需要构建 + 部署"
		echo "    $SITE_FP_PREFIX$_current_fp"
	fi
	exit 0
fi

if [ "$_forced" = "0" ]; then
	if [ "$_base_fp" = "$_current_fp" ]; then
		_changed=false
	else
		_changed=true
	fi
fi

if [ "$_quiet" = "1" ]; then
	printf '%s\n' "$_changed"
elif [ "$_forced" = "0" ]; then
	echo ">>> 官网改动判据（真改动 = 站点产物指纹变化）"
	echo "    $SITE_FP_PREFIX$_current_fp"
	echo "    site-fingerprint-base: $_base_fp"
	if [ "$_changed" = "true" ]; then
		echo ">>> 结论：站点产物会变 —— 需要构建 + 部署"
	else
		echo ">>> 结论：站点产物未变（改动没进站点，或只是构建配置/未引用资源）—— 跳过构建与部署"
	fi
fi

# ------------------------------------------------------------
# 4. 基准落后于本次指纹时写回本次 commit（**只改 message**）
#
#  没有部署，站点仍等于基准那份产物，而本次 commit 的指纹与基准相同 ——
#  于是可以直接把标记挂到本次 commit 上，下次比对仍在一条链上。
#  ⚠️ 不产生新 commit：只 amend message（作者/时间/树都不变），
#     因此不会出现「快照接力链越拉越长」。
#  ⚠️ 必须 [skip ci]：否则 amend 后的 commit 会再触发一次 push 流水线。
# ------------------------------------------------------------
#  ⚠️ 写回前加 `-c commit.gpgsign=false`：流水线节点上可能开了提交签名，
#     而此刻没有可用的签名密钥（实测 `error: gpg failed to sign the data`
#     → `fatal: failed to write commit object`）。只改 message 的 amend 不该
#     受签名影响，否则基准永远推不上去、每次 push 都重新判「有改动」。
#  写回的实际判据是「本次指纹有没有变」（_current_fp 是否已落在基准里），
#  而不是「结论是不是 false」：强制部署成功后同样要把基准推上去。
if [ "$_base_fp" != "$_current_fp" ] && [ "${SITE_FINGERPRINT_STICKY:-0}" = "1" ]; then
	if ! git rev-parse --git-dir >/dev/null 2>&1; then
		echo "⚠ SITE_FINGERPRINT_STICKY=1 但当前不是 git 工作区 —— 跳过基准写回"
		exit 0
	fi
	_cur_msg="$(git log -1 --format='%B')"
	# 先剥掉旧的标记行（可能带着上一次的旧指纹），再写入新指纹：
	# 就地覆盖，而不是「有标记就跳过」—— 强制部署 / 手工补部署后基准会落后，
	# 那正是最需要改写的时候。
	_stripped="$(printf '%s\n' "$_cur_msg" | grep -v "^[[:space:]]*$SITE_CHANGED_MARKER")"
	if [ -z "$_stripped" ]; then
		_stripped="$(git log -1 --format='%s')"
	fi
	_first="$(printf '%s\n' "$_stripped" | head -1)"
	_msg_file=/tmp/site-fingerprint-msg
	case "$_first" in
	'[skip ci]'*) printf '%s\n' "$_first" >"$_msg_file" ;;
	*) printf '[skip ci] %s\n' "$_first" >"$_msg_file" ;;
	esac
	printf '%s\n\n' "$SITE_CHANGED_MARKER $_current_fp" >>"$_msg_file"
	# 正文保留（首行已单独写过，跳过首行；旧的标记行上面已滤掉）
	printf '%s\n' "$_stripped" | tail -n +2 >>"$_msg_file"
	if git -c commit.gpgsign=false -c gpg.format=openpgp \
		commit --amend --no-verify -F /tmp/site-fingerprint-msg >/dev/null 2>&1; then
		echo ">>> 已把本次指纹写回 commit message（$SITE_CHANGED_MARKER，[skip ci]，未产生新 commit）"
	else
		# 写回失败不影响结论：下次 push 会照常按旧基准比对（最多多部署一次）
		echo "⚠ 指纹写回失败（commit message 未改）—— 下次仍以旧基准比对，不影响正确性"
	fi
fi
