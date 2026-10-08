#!/usr/bin/env bash
# ============================================================
#  门禁侧的「docker 引擎」解析
#
#  ── 为什么需要 ──────────────────────────────────────────────
#  .cnb/checks.yml 的 lint-check / lint-frontend 以及 dev 线的 gvt 规范检查
#  都要跑容器（gvt 官方检查镜像 check-backend / check-frontend），因此需要一个
#  可用的 docker。
#    · release 线跑在平台构建机上，job 自带 dind（Pipeline 级
#      `services: [docker]` 注入 daemon + CLI），docker 直接可用；
#    · PR 线（pull_request）与 dev 线（master push）都跑在**根组织自托管
#      构建机**上（runner.namespace: group），按 CNB 官方文档《构建节点》：
#      「自定义 Runner 默认不开启 Docker 能力，构建脚本直接运行在宿主机上」，
#      因此 docker 就是**节点自己的 docker**，探测即可。
#
#  ── 解析顺序（2026-09-19：节点直连，删除 nsenter 分支）───────
#    1. GATE_ENGINE 显式指定（仅排障用，跳过自动探测）；
#    2. 硬编码 /usr/bin/docker → /usr/local/bin/docker（**不看 PATH**：
#       自托管 Runner 上 PATH 可能被改写，command -v 会落空）；
#    3. PATH 上的 docker → podman → nerdctl。
#  候选必须通过 socket 判定与 `info` 探活才被采用；都不行时 cnb_resolve_engine
#  返回 1，由调用方**明确报错**（不静默假绿）。
#  ⚠️ 旧版的「先试宿主机 nsenter（host-docker-env.sh）」分支已删除：
#     该方案要求平台把宿主机根目录挂进任务容器，实测不存在 /host
#     （`[cnb-host-docker] 未发现宿主机根目录 /host`），且与官方
#     「脚本直跑宿主机」形态相互矛盾。
#
#  ── 用法（**需 source**，必须从仓库根目录 source）────────────
#    set -e
#    . scripts/cnb/mirror-env.sh
#    . scripts/cnb/image-env.sh
#    . scripts/cnb/host-engine.sh
#    if cnb_resolve_engine; then
#      ...
#    fi
#
#  ── 调用姿势（关键，踩过坑）─────────────────────────────────
#    cnb_engine run --rm --entrypoint= "$IMG" sh -c '...'
#  即引擎是**普通命令**，用位置参数调用：
#    · GATE_ENGINE_SET 是**换行分隔的位参序列**（本场景下就是单个可执行文件路径），
#      调用方必须用内联片段还原成本层位置参数：
#        _cb_old_ifs="$IFS"; IFS="$SH_NEWLINE"; set -- $GATE_ENGINE_SET; IFS="$_cb_old_ifs"
#        "$@" run --rm --entrypoint= "$IMG" sh -c '...'
#      （`set --` 只影响当前层，包成函数带不出来 —— 见 sourced-guard.sh 说明）
#    ⚠️ **反向的坑（ISSUE #38 实测）**：也不要包成 `engine() { set -- ...; "$@"; }`。
#       `set --` 在函数内改的是**该函数自己的**位置参数，会把调用方传进来的
#       `run --rm -v ...` 整批覆盖 —— 于是实际执行的是**裸引擎**：docker 打一屏
#       usage、返回 0，调用方判「✅ 通过」，检查一项没跑却全绿。
#       需要复用就包**子 shell**（`( set -- $GATE_ENGINE_SET; "$@" run ... )`），
#       绝不能包普通函数。
#
#  可选环境变量：
#    GATE_ENGINE             显式指定引擎（跳过自动探测；指定即「我确认它能用」，
#                            仍会过 `info` 探活，socket 检查跳过）
#
#  注意：平台保留 `CNB_` 前缀（语义校验会拦「非内置 CNB_ 变量」），
#  故本脚本导出的变量一律不带 CNB_ 前缀：GATE_ENGINE_SET / GATE_ENGINE_DESC / GATE_ENGINE_KIND。
#  为避免与调用方变量撞名，内部变量统一用 _cbe_ 前缀。
# ============================================================
set -u

# 需 source 才有效（「是否被 source」判定走共享工具，POSIX sh 兼容）
_cbe_self="${BASH_SOURCE:-$0}"
_cbe_guard="$(dirname "$_cbe_self")/sourced-guard.sh"
if [ ! -f "$_cbe_guard" ] && [ -f "scripts/cnb/sourced-guard.sh" ]; then
	_cbe_guard="scripts/cnb/sourced-guard.sh"
fi
if [ -f "$_cbe_guard" ]; then
	# shellcheck source=scripts/cnb/sourced-guard.sh
	. "$_cbe_guard"
	if ! cnb_sourced "scripts/cnb/host-engine.sh" "${0:-}"; then
		echo "[cnb-engine] 本脚本需 source 使用：. scripts/cnb/host-engine.sh" >&2
		return 1 2>/dev/null || exit 1
	fi
else
	echo "[cnb-engine] 找不到 sourced-guard.sh（预期与 %s 同目录，或从仓库根目录 source）" "$_cbe_self" >&2
	GATE_ENGINE_SET=""
	return 1 2>/dev/null || exit 1
fi

GATE_ENGINE_SET=""
GATE_ENGINE_DESC=""
GATE_ENGINE_KIND=""

# cnb_resolve_engine：解析引擎 → GATE_ENGINE_SET（换行分隔位参）/ GATE_ENGINE_DESC
#   返回 0 = 可用；非 0 = 无可用引擎（调用方须明确报错）
cnb_resolve_engine() {
	_cbe_bin=""

	# 1. 候选引擎：显式指定 > 硬编码绝对路径 > PATH
	if [ -n "${GATE_ENGINE:-}" ]; then
		_cbe_bin="$GATE_ENGINE"
	elif [ -x /usr/bin/docker ]; then
		_cbe_bin="/usr/bin/docker"
	elif [ -x /usr/local/bin/docker ]; then
		_cbe_bin="/usr/local/bin/docker"
	else
		_cbe_bin="$(command -v docker || command -v podman || command -v nerdctl || true)"
	fi

	# socket 可达性：docker / nerdctl 需要 docker.sock，podman 用自身 socket
	#   ⚠️ 显式 GATE_ENGINE= 指定时跳过 socket 检查：指定即「我确认它能用」，
	#      并按要求仍会过下面的 `info` 探活（socket 不在时 info 必然失败）。
	if [ -n "${GATE_ENGINE:-}" ]; then
		:
	else
		case "$(basename "${_cbe_bin:-none}")" in
		docker | nerdctl)
			[ -n "$_cbe_bin" ] && [ -S /var/run/docker.sock ] || _cbe_bin=""
			;;
		podman)
			[ -n "$_cbe_bin" ] && { [ -S /run/podman/podman.sock ] || [ -S /var/run/podman/podman.sock ] || [ -w "${XDG_RUNTIME_DIR:-/run}/podman" ]; } || _cbe_bin=""
			;;
		esac
	fi

	# 探活：`info` 不通的引擎一律不采用（socket 不在时 run 只会以 125/127 收场，
	#       并且会盖掉后面的回退分支）
	if [ -n "$_cbe_bin" ] && ! "$_cbe_bin" info >/dev/null 2>&1; then
		echo "[cnb-engine] $_cbe_bin 存在但 daemon 不可达 —— 不采用该引擎" >&2
		_cbe_bin=""
	fi
	if [ -n "$_cbe_bin" ]; then
		GATE_ENGINE_SET="$_cbe_bin"
		GATE_ENGINE_DESC="docker $_cbe_bin"
		GATE_ENGINE_KIND="$(basename "$_cbe_bin")"
		return 0
	fi

	GATE_ENGINE_SET=""
	GATE_ENGINE_DESC=""
	GATE_ENGINE_KIND=""
	return 1
}

# cnb_engine_args：把 GATE_ENGINE_SET 还原成本层位置参数（调用方随后追加参数即可）
#   ⚠️ `set --` 是「当前函数/当前 shell」的局部状态，故做成**可复制内联片段**：
#      `cnb_engine_args` 只用于「已在同一层」的调用场景（本脚本自检用），
#      业务调用点请直接内联下面三行（见 .cnb/checks.yml）。
cnb_engine_args() {
	_cbe_old_ifs="$IFS"
	IFS="$SH_NEWLINE"
	# shellcheck disable=SC2086
	set -- $GATE_ENGINE_SET
	IFS="$_cbe_old_ifs"
}

export GATE_ENGINE_SET GATE_ENGINE_DESC GATE_ENGINE_KIND
return 0
