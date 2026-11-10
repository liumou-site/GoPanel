#!/usr/bin/env bash
# ============================================================
#  依赖缓存根目录（唯一计算处，供三条流水线共用）
#
#  ── 为什么必须共享一处 ──────────────────────────────────────
#  「下过的依赖」有两个消费者，都要落到**同一个** <缓存根>：
#    · scripts/cnb/build-binaries.sh  二进制线（编译读 GOMODCACHE / GOCACHE）
#    · scripts/cnb/gvt-hook-check.sh  规范检查线（目录存在时挂进检查镜像）
#  口径漂移的症状很隐蔽：「写进去了，读它的那方读的却是另一个目录」——
#  缓存白取，还不报错。故落点只有这一处函数，两处都调它。
#  （原第三条消费者是缓存镜像线 base-image.sh；该流水线 2026-11-10 已整条移除，
#    缓存根改为「同节点的二进制线写、规范检查线读」，仍是同一个目录。）
#
#  ── 2026-10-14 的根因修正（构建 cnb-709-1k4s01fdm 现场）─────
#  原先三处各自内联「优先节点共享目录，取不到退回 $ROOT_DIR/.build-cache」。
#  自托管节点上 CNB_RUNNER_SHARED / /data/orange-ci/cache 都取不到时，
#  缓存就落进了**工作区**里；而规范检查的 gvt 后端模块 dir="."，
#  `gvt hook -m` 会走遍全仓**且不读 .gitignore** ——
#  于是那份依赖缓存（modernc.org/sqlite、golang.org/x/tools … 几千个
#  第三方 .go 文件）被当成业务源码扫描：
#    goimports / gosec / line_count / forbid_panic / logging / format 全红，
#  报的全是**依赖自己**的文件，与本次改动毫无关系。
#  所以：**缓存根绝不能落在仓库里**，这一条现在是硬约束（下面的断言）。
#
#  ── 解析顺序 ────────────────────────────────────────────────
#    1. GO_CACHE_ROOT 显式指定（本地排障 / 调用方覆盖）；
#    2. CNB_RUNNER_SHARED/gopanel-build-cache（节点共享目录，可写时）；
#    3. /data/orange-ci/cache/gopanel-build-cache（同上的固定路径）；
#    4. /tmp/gopanel-build-cache（**在仓外**的兜底）。
#  第 4 条不再退回工作区：跨构建持久性本来就靠 1~3 拿，
#  兜底只需满足「在仓外、同一节点上三条线算得出同一个值」。
#
#  ── 用法（**需 source**，从仓库根 source）───────────────────
#    . scripts/cnb/cache-root.sh
#    root="$(cnb_cache_root)"
#
#  可选环境变量：GO_CACHE_ROOT（显式覆盖，两个消费者必须一致）
# ============================================================

# cnb_cache_root [仓库根目录]
#   打印缓存根目录（绝对路径）。仓库根缺省取调用方的 $ROOT_DIR。
#   ⚠️ 结果**永不在仓库内**：若某一分支算出了仓内路径，直接报错退出 ——
#      这正是 2026-10-14 那次失败的原因，宁可红也不要「悄悄扫到依赖」。
cnb_cache_root() {
	_cnc_root_repo="${1:-${ROOT_DIR:-$(pwd)}}"
	_cnc_root_tmp="${TMPDIR:-/tmp}/gopanel-build-cache"

	if [ -n "${GO_CACHE_ROOT:-}" ]; then
		_cnc_root="$GO_CACHE_ROOT"
	elif [ -n "${CNB_RUNNER_SHARED:-}" ] && [ -d "$CNB_RUNNER_SHARED" ] && [ -w "$CNB_RUNNER_SHARED" ]; then
		_cnc_root="$CNB_RUNNER_SHARED/gopanel-build-cache"
	elif [ -d /data/orange-ci/cache ] && [ -w /data/orange-ci/cache ]; then
		_cnc_root="/data/orange-ci/cache/gopanel-build-cache"
	else
		_cnc_root="$_cnc_root_tmp"
	fi

	# 硬约束：缓存根必须在仓库之外（见头部 2026-10-14 根因修正）
	case "$_cnc_root/" in
	"$_cnc_root_repo"/*)
		printf '[cache-root] ❌ 缓存根落在仓库内：%s（仓库根 %s）\n' "$_cnc_root" "$_cnc_root_repo" >&2
		printf '[cache-root]    缓存会被 gvt 全仓扫描（dir="."），产生与本次改动无关的红项。\n' >&2
		printf '[cache-root]    请用 GO_CACHE_ROOT 指定一个仓外目录，或修 cnb_cache_root 的解析分支。\n' >&2
		return 1
		;;
	esac
	printf '%s\n' "$_cnc_root"
}
