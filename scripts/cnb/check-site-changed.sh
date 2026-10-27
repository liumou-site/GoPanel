#!/usr/bin/env bash
# ============================================================
#  官网真改动判据的自检（ISSUE #196）
#
#  判据本体在 scripts/cnb/site-changed.sh：只有「站点产物指纹」变化时
#  才构建并部署官网。它把「是否部署」的结论交到哈希手里，写错一次就是
#  **官网静默停更**或**每次都白部署**，两种都很难在事后发现。
#  因此这里不重复实现判据，只用**真实文件操作 + 真实 git 历史**验三条不变量：
#
#    ① 站内内容改动      → 有改动（否则官网静默停更 = 假绿）
#    ② 站点不吃的改动    → 无改动（README/CHANGELOG/LICENSE/未引用资源/
#                          构建脚本……否则「判断」等于没做，还是每次都部署）
#    ③ 被引用的资源改动  → 有改动（public/ 里的 logo、根 logo.png 都算）
#     ③' brand/ 源改了但没重新导出 → 无改动（站点位图没变）
#
#  ⚠️ 自检**必须在临时工作区**里做：判据的基准来自 git 历史里的部署指纹，
#     直接改工作区会污染调用方的仓库。故每个用例都在 `git worktree` 里
#     从 HEAD 起一份干净树，跑完即删。
#  ⚠️ 判据默认只读；这里显式清掉 SITE_FINGERPRINT_STICKY 等环境变量，
#     避免外层流水线的设置把用例带跑偏。
#
#  用法：bash scripts/cnb/check-site-changed.sh   # 非 0 退出 = 判据坏了
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

fail=0
ok() { printf '[check-site-changed] ✅ %s\n' "$1"; }
bad() {
	printf '[check-site-changed] ❌ %s\n' "$1" >&2
	fail=1
}

# ------------------------------------------------------------
# 0. 静态断言：判据脚本还在，关键接口没被改写
# ------------------------------------------------------------
if [ -f scripts/cnb/site-changed.sh ]; then
	ok "存在判据脚本 scripts/cnb/site-changed.sh"
else
	bad "缺少 scripts/cnb/site-changed.sh —— 官网真改动判据（ISSUE #196）失效"
	printf '[check-site-changed] 判据脚本缺失，后续用例无法执行\n' >&2
	exit 1
fi
for _pat in 'site-fingerprint:' 'site-fingerprint-current:' 'SITE_FINGERPRINT_STICKY' \
	'SITE_FORCE_DEPLOY' 'sha256sum'; do
	if grep -qF -- "$_pat" scripts/cnb/site-changed.sh; then
		ok "site-changed.sh 保留关键接口：$_pat"
	else
		bad "site-changed.sh 缺少关键接口：$_pat"
	fi
done

# 反向红线：结论必须由 **内容哈希** 决定，不许退回「看文件名 / 看路径」
if grep -v '^[[:space:]]*#' scripts/cnb/site-changed.sh | grep -qE 'git diff --name-only|git status --porcelain'; then
	bad "site-changed.sh 代码行又用「文件名单」判断改动 —— 那只等于路径粗筛（ifModify 已经做过），不算真改动"
else
	ok "site-changed.sh 不用文件名单判断（只看站点产物指纹）"
fi

# ------------------------------------------------------------
# 1. 准备：临时工作区（从 HEAD 起一份干净树）
# ------------------------------------------------------------
if ! git rev-parse --git-dir >/dev/null 2>&1; then
	printf '[check-site-changed] ⚠ 当前不是 git 工作区，跳过用例（无法验证历史基准）\n'
	[ "$fail" -eq 0 ] && printf '[check-site-changed] 静态断言全部通过\n'
	exit "$fail"
fi

_tmp_root="$(mktemp -d)"
_cleanup() {
	# worktree 必须先 remove，否则 .git/worktrees 残留会让仓库状态变脏
	[ -n "${_wt:-}" ] && git worktree remove --force "$_wt" >/dev/null 2>&1 || true
	rm -rf "$_tmp_root"
}
trap _cleanup EXIT HUP INT TERM

_wt="$_tmp_root/wt"
if ! git worktree add --detach --quiet "$_wt" HEAD >/dev/null 2>&1; then
	printf '[check-site-changed] ⚠ 无法创建临时 worktree（可能只读检出），跳过用例\n'
	_cleanup
	trap - EXIT HUP INT TERM
	exit "$fail"
fi

_wt_abs="$(cd "$_wt" && pwd)"

# ⚠️ worktree 是 HEAD 的一份检出，**不含本次未提交的改动** ——
#    而自检要验的判据脚本（以及它引用的脚本）此刻往往正是「未提交」状态
#    （本地跑门禁、PR 门禁里都是这样）。故先把它们拷进临时树，
#    否则会在临时树里跑到**旧版**判据，甚至找不到文件。
for _s in scripts/cnb/site-changed.sh scripts/cnb/check-site-changed.sh; do
	[ -f "$_s" ] || continue
	mkdir -p "$_wt_abs/$(dirname "$_s")"
	cp "$_s" "$_wt_abs/$_s"
done

# 判据在临时树里跑：清掉可能影响结论的外层环境变量
_run_probe() {
	(
		cd "$_wt_abs" || exit 1
		env -u SITE_CHANGED_FORCE -u SITE_FORCE_DEPLOY -u SITE_FINGERPRINT_STICKY \
			-u SITE_FINGERPRINT_BASE_COMMIT \
			bash scripts/cnb/site-changed.sh --quiet
	)
}

# 写基准：把「当前指纹」写成历史里的一条部署标记（= 站点已是这份产物）
# ⚠️ 用 --allow-empty：只改 message，不产生内容变更；--no-verify 避免钩子插手
_set_baseline() { # _set_baseline <指纹>
	(
		cd "$_wt_abs" || exit 1
		[ -n "${1:-}" ] || exit 1
		git -c user.name=check-site-changed -c user.email=check@local \
			-c commit.gpgsign=false -c gpg.format=openpgp \
			commit --allow-empty --no-verify -q \
			-m "[skip ci] chore(site): 部署官网快照" \
			-m "site-fingerprint: $1"
	)
}

# 结论为「无改动」时写回基准（流水线的真实姿势，用来验证写回链路本身）
_run_probe_sticky() {
	(
		cd "$_wt_abs" || exit 1
		env -u SITE_CHANGED_FORCE -u SITE_FORCE_DEPLOY -u SITE_FINGERPRINT_BASE_COMMIT \
			SITE_FINGERPRINT_STICKY=1 bash scripts/cnb/site-changed.sh --quiet
	)
}

# 取「当前指纹」：无基准时判据的非 quiet 输出里带着它
_run_probe_fp() {
	(
		cd "$_wt_abs" || exit 1
		env -u SITE_CHANGED_FORCE -u SITE_FORCE_DEPLOY -u SITE_FINGERPRINT_STICKY \
			-u SITE_FINGERPRINT_BASE_COMMIT \
			bash scripts/cnb/site-changed.sh 2>/dev/null |
			sed -n 's/^[[:space:]]*site-fingerprint-current:[[:space:]]*\([0-9a-f]\{64\}\).*/\1/p' | head -1
	)
}

_expect() { # _expect <用例名> <期望话术> <实际>
	if [ "$2" = "$3" ]; then
		ok "$1（判据给出 $3）"
	else
		bad "$1：期望判据给出「$2」，实际「$3」"
	fi
}

# ------------------------------------------------------------
# 2. 用例
# ------------------------------------------------------------
# 基线：挑一个真实存在的站点页面改动
_page_rel="$(git -C "$_wt_abs" ls-files 'frontend/vitepress/*.md' | head -1)"
if [ -z "$_page_rel" ]; then
	bad "站点目录里没有任何 .md 页面 —— 无法验证判据（frontend/vitepress 被搬走或清空？）"
	_cleanup
	trap - EXIT HUP INT TERM
	exit "$fail"
fi

# 基线建立前的第一次调用 = 没有基准 → 必须判「有改动」
# ⚠️ 全新 worktree 的 git 历史里没有部署指纹，所以这里**一定**走「无基准」分支：
#    `git commit --amend` 只作用于本地 commit，不会污染调用方的仓库历史。
#   ⚠️ 取指纹必须在「还没有基准」的时候取：一旦写回基准，判据会直接判
#      no-change，就不再打印当前指纹了（顺序错了会拿到空串）。
_probe_fp="$(_run_probe_fp)"
_expect "首次接入（历史里无部署指纹）" true "$(SITE_FINGERPRINT_STICKY=1 _run_probe_sticky)"

if ! _set_baseline "$_probe_fp"; then
	bad "无法在临时树里写入部署指纹基准 —— 后续用例无法验证"
	_cleanup
	trap - EXIT HUP INT TERM
	exit "$fail"
fi
ok "已在临时树写入部署指纹基准（模拟「站点已是这份产物」）"

# 基线刚落：什么都没改 → 无改动
_expect "与基准同指纹（无任何改动）" false "$(_run_probe)"

# ① 站内内容改动 → 有改动
printf '\n自检用例占位：站内页面改动\n' >>"$_wt_abs/$_page_rel"
_expect "站内页面内容改动" true "$(_run_probe)"
git -C "$_wt_abs" checkout -- "$_page_rel"

# ② 站点不吃的改动 → 无改动
#   · CHANGELOG.md / LICENSE：站点里只有指向仓库的外链，构建不读它
#   · 未被任何页面引用的 public 资源：站点构建只拷贝，没有链接指向它
#   · scripts/cnb/*.sh：构建脚本改了，产物不变（流水线机制变更不算站点改动）
for _f in CHANGELOG.md LICENSE; do
	if [ -f "$_wt_abs/$_f" ]; then
		printf '\n自检用例占位\n' >>"$_wt_abs/$_f"
		_expect "改 $_f（站点不读，只有外链）" false "$(_run_probe)"
		git -C "$_wt_abs" checkout -- "$_f"
	fi
done
_unref=frontend/vitepress/public/__selfcheck_unreferenced__.txt
	printf 'unused\n' >"$_wt_abs/$_unref"
	_expect "新增未被引用的 public 资源" false "$(_run_probe)"
	rm -f "$_wt_abs/$_unref"

printf '\n# 自检用例占位\n' >>"$_wt_abs/scripts/cnb/site-deploy.sh"
_expect "改构建脚本 scripts/cnb/site-deploy.sh（产物不变）" false "$(_run_probe)"
git -C "$_wt_abs" checkout -- scripts/cnb/site-deploy.sh

# ③ 被引用的资源改动 → 有改动
#   public/ 里的资源要「被引用」才算站点输入：按配置里的实际文件名取一个
_ref_pub=""
for _cand in logo.svg logo.png; do
	if [ -f "$_wt_abs/frontend/vitepress/public/$_cand" ]; then
		_ref_pub="frontend/vitepress/public/$_cand"
		break
	fi
done
if [ -n "$_ref_pub" ]; then
	printf 'selfcheck\n' >>"$_wt_abs/$_ref_pub"
	_expect "改被引用的站点资源 $_ref_pub" true "$(_run_probe)"
	git -C "$_wt_abs" checkout -- "$_ref_pub"
else
	bad "frontend/vitepress/public 里找不到被配置引用的图标（logo.svg / logo.png）—— 无法验证「被引用资源」用例"
fi
if [ -f "$_wt_abs/logo.png" ]; then
	printf 'selfcheck\n' >>"$_wt_abs/logo.png"
	_expect "改仓库根 logo.png（站点图标来源）" true "$(_run_probe)"
	git -C "$_wt_abs" checkout -- logo.png
fi

# ③' brand/ 源改了但没重新导出 → 无改动（站点位图一个字节没变）
_brand_svg="$(git -C "$_wt_abs" ls-files 'brand/*.svg' | head -1)"
if [ -n "$_brand_svg" ]; then
	printf '\n自检用例占位\n' >>"$_wt_abs/$_brand_svg"
	_expect "改 brand 源 SVG 但未重新导出" false "$(_run_probe)"
	git -C "$_wt_abs" checkout -- "$_brand_svg"
else
	ok "仓库无 brand/*.svg（跳过「设计源改动」用例）"
fi

# ④ 强制部署开关必须压过一切判据（排障 / 手工补部署的底线）
_expect "SITE_FORCE_DEPLOY=1 强制部署" true "$(
	cd "$_wt_abs" || exit 1
	SITE_FORCE_DEPLOY=1 bash scripts/cnb/site-changed.sh --quiet
)"

# ⑤ 基准只在带指纹的 commit 上：普通 commit 不得被误当成基准
(
	cd "$_wt_abs" || exit 1
	git -c user.name=check-site-changed -c user.email=check@local \
		-c commit.gpgsign=false -c gpg.format=openpgp \
		commit --allow-empty --no-verify -q -m "chore: 普通提交（无指纹）"
)
_expect "新增普通 commit（无指纹）不改变基准" false "$(_run_probe)"

# ------------------------------------------------------------
# 3. 结论
# ------------------------------------------------------------
_cleanup
trap - EXIT HUP INT TERM

if [ "$fail" -eq 0 ]; then
	printf '[check-site-changed] ✅ 官网真改动判据全部用例通过\n'
else
	printf '[check-site-changed] ❌ 官网真改动判据存在不成立的用例 —— 修 scripts/cnb/site-changed.sh 再提交\n' >&2
fi
exit "$fail"
