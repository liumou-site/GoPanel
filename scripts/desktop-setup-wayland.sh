#!/usr/bin/env bash
# ============================================================
#  GoPanel 远程桌面一键安装 —— Wayland 会话适配脚本（多发行版）
#
#  与 X11 脚本（desktop-setup-x11.sh）互补：X11 链路里面板可以按需
#  拉起 x11vnc；Wayland 的画面由合成器独占持有，采集端必须运行在
#  图形会话内部（依赖 XDG_RUNTIME_DIR / WAYLAND_DISPLAY，root fork
#  拿不到），面板只复用、不代拉起 —— 见 internal/service/desktop/wayland.go。
#  因此本脚本只负责「装齐 Wayland 会话 + 会话内采集端」，结束时打印
#  会话内启动命令与 [desktop] 配置提示（auto_start_vnc = false）。
#
#  两种栈（--stack 选择，默认 auto 按可用性自动挑选）：
#    lite — wlroots 系轻量栈：labwc（不可用回落 sway）+ wayvnc + sddm
#    kde  — KDE Plasma (Wayland)：Plasma 桌面 + krfb + sddm
#  GNOME Wayland 不支持：gnome-remote-desktop 只出 RDP、无 VNC 采集通道，
#  面板 waylandHint 对 GNOME 的建议就是改用 Xorg 会话（即 X11 脚本）。
#
#  发行版适配：Debian / Ubuntu（apt）、RHEL 系 / TencentOS / openEuler
#  （dnf / yum，EPEL 引导尽力而为）、openSUSE（zypper pattern）、Arch（pacman）。
#
#  用法:
#    bash scripts/desktop-setup-wayland.sh                    # auto 选栈 + 交互确认
#    bash scripts/desktop-setup-wayland.sh --stack lite -y    # 指定轻量栈
#    bash scripts/desktop-setup-wayland.sh --stack kde        # 指定 KDE 栈
#    bash scripts/desktop-setup-wayland.sh --no-services      # 只装包，不动 systemd
#    bash scripts/desktop-setup-wayland.sh --dry-run          # 演练：只打印将执行的命令
#    curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/desktop-setup-wayland.sh | bash -s -- --stack lite -y
#
#  参数:
#    --stack lite|kde|auto   Wayland 栈选择（默认 auto：lite 全组件可用则优先，
#                            轻量优先与面板口径一致；否则 kde；都不行给出建议）
#    -y, --yes               跳过执行前确认（非交互终端本就不询问）
#    --no-services           只安装软件包，不设置 graphical.target / 不启用 sddm
#    --dry-run               演练：打印全部将要执行的命令，不改动系统
#    -h, --help              帮助
#
#  说明:
#    - 幂等：已安装的组件自动跳过，可重复执行用于补齐缺失组件；
#    - 显示管理器用 sddm（gdm 回落）—— 只有它们能在登录界面列出
#      /usr/share/wayland-sessions 下的 Wayland 会话，lightdm 不行；
#    - 采集端启动命令在「图形会话内」执行才有效；从 SSH / 面板终端启动时
#      必须带 XDG_RUNTIME_DIR / WAYLAND_DISPLAY（脚本结束时按探测结果给出）；
#    - 面板配置不由脚本代写：[desktop] auto_start_vnc = false 与
#      vnc_addr = "127.0.0.1:5900" 需在面板快捷配置 / config.toml 中调整。
# ============================================================
set -euo pipefail

STACK="auto"
ASSUME_YES=0
DRY_RUN=0
NO_SERVICES=0
FAMILY=""
PM=""
DM_CHOSEN=""    # 选定的显示管理器（sddm / gdm3 / gdm），enable_services 用
WAYLAND_SOCK="" # 探测到的会话 socket（等待逻辑填充），指引文案用

FATAL_MISSING=0

info()  { printf '\033[32m[GoPanel]\033[0m %s\n' "$*"; }
warn()  { printf '\033[33m[GoPanel]\033[0m %s\n' "$*" >&2; }
error() { printf '\033[31m[GoPanel]\033[0m %s\n' "$*" >&2; }
die()   { error "$*"; exit 1; }

have() { command -v "$1" >/dev/null 2>&1; }

run() { # run <展示命令> <实际 argv...>：dry-run 只打印，日志与实际执行永远一致
	local display="$1"
	shift
	if [ "$DRY_RUN" = 1 ]; then
		info "$ $display"
		return 0
	fi
	info "$ $display"
	"$@"
}

fatal_miss() {
	FATAL_MISSING=$((FATAL_MISSING + 1))
	warn "✗ $*（链路必需，缺失则远程桌面不可用）"
}
miss() { warn "✗ $*"; }

usage() {
	sed -n '2,/^# =====/p' "$0" | grep -E '^#( |$)' | sed 's/^# \{0,1\}//'
	exit 0
}

# ---------- 参数 ----------
while [ $# -gt 0 ]; do
	case "$1" in
		--stack)
			[ $# -ge 2 ] || die "--stack 需要取值：lite / kde / auto"
			STACK="$2"
			shift
			;;
		--stack=*) STACK="${1#--stack=}" ;;
		-y|--yes)       ASSUME_YES=1 ;;
		--dry-run)      DRY_RUN=1 ;;
		--no-services)  NO_SERVICES=1 ;;
		-h|--help)      usage ;;
		*) die "未知参数：$1（-h 查看帮助）" ;;
	esac
	shift
done
case "$STACK" in
	lite|kde|auto) : ;;
	*) die "未知 --stack 取值：$STACK（可选 lite / kde / auto）" ;;
esac

# ---------- 前置检查 ----------
[ "$(id -u)" = 0 ] || die "请以 root 运行（桌面与显示管理器的安装需要 root）"

systemd_present() { [ -d /run/systemd/system ] && have systemctl; }

port_listening() { # port_listening <host:port>
	local host="${1%%:*}" port="${1##*:}"
	(exec 3<>"/dev/tcp/${host}/${port}") 2>/dev/null || return 1
	return 0
}

wait_wayland_socket() { # wait_wayland_socket <最长秒数>；命中时填充 WAYLAND_SOCK
	local timeout="$1" waited=0 sock
	while [ "$waited" -lt "$timeout" ]; do
		for sock in /run/user/*/wayland-*; do
			if [ -S "$sock" ]; then
				WAYLAND_SOCK="$sock"
				return 0
			fi
		done
		sleep 2
		waited=$((waited + 2))
	done
	return 1
}

# ---------- 发行版判定（与 X11 脚本同一套口径） ----------
detect_family() {
	local id like w
	id="$(sed -n 's/^ID=//p' /etc/os-release 2>/dev/null | tr -d '"' | tr '[:upper:]' '[:lower:]')"
	like="$(sed -n 's/^ID_LIKE=//p' /etc/os-release 2>/dev/null | tr -d '"' | tr '[:upper:]' '[:lower:]')"
	for w in $id $like; do
		case "$w" in
			debian|ubuntu|linuxmint|devuan|kali|deepin|uos) FAMILY=debian; return 0 ;;
			rhel|fedora|centos|rocky|almalinux|ol|oracle|tencentos|openeuler|anolis|euleros) FAMILY=rhel; return 0 ;;
			opensuse-leap|opensuse-tumbleweed|opensuse|suse|sled|sles) FAMILY=suse; return 0 ;;
			arch|archarm|manjaro|endeavouros|garuda|cachyos) FAMILY=arch; return 0 ;;
		esac
	done
	if have apt-get; then FAMILY=debian
	elif have dnf || have yum; then FAMILY=rhel
	elif have zypper; then FAMILY=suse
	elif have pacman; then FAMILY=arch
	else FAMILY=unknown
	fi
}

# ---------- 包管理器封装（与 X11 脚本同一套口径） ----------
set_pkg_manager() {
	case "$FAMILY" in
		debian) PM="apt-get" ;;
		rhel)   PM="dnf"; have "$PM" || PM="yum" ;;
		suse)   PM="zypper" ;;
		arch)   PM="pacman" ;;
		*)      PM="" ;;
	esac
	[ -n "$PM" ] && have "$PM" || die "未识别出可用的包管理器（支持 apt-get / dnf / yum / zypper / pacman），当前发行版判定：${FAMILY:-unknown}"
}

pm_refresh() {
	case "$FAMILY" in
		debian) run "apt-get update" env DEBIAN_FRONTEND=noninteractive apt-get update || warn "apt-get update 失败（可忽略，若随后安装报 404 请手动更新索引）" ;;
		rhel)   : ;;
		suse)   run "zypper refresh" zypper --non-interactive refresh || warn "zypper refresh 失败（可忽略）" ;;
		arch)   run "pacman -Sy" pacman -Sy --noconfirm || warn "pacman -Sy 失败（可忽略）" ;;
	esac
}

pm_installed() {
	case "$FAMILY" in
		debian) dpkg-query -W -f='${Status}' "$1" 2>/dev/null | grep -q "install ok installed" ;;
		rhel|suse) rpm -q "$1" >/dev/null 2>&1 ;;
		arch) pacman -Qi "$1" >/dev/null 2>&1 ;;
		*) return 1 ;;
	esac
}

pm_available() {
	case "$FAMILY" in
		debian) apt-cache show "$1" >/dev/null 2>&1 ;;
		rhel)   "$PM" -q list available "$1" >/dev/null 2>&1 ;;
		suse)   zypper --quiet info "$1" >/dev/null 2>&1 ;;
		arch)   pacman -Si "$1" >/dev/null 2>&1 || pacman -Sg "$1" >/dev/null 2>&1 ;;
		*)      return 1 ;;
	esac
}

try_install() {
	local display
	case "$FAMILY" in
		debian)
			display="apt-get install -y -o Dpkg::Options::=--force-confold --no-install-recommends $*"
			run "$display" env DEBIAN_FRONTEND=noninteractive apt-get install -y \
				-o Dpkg::Options::=--force-confold --no-install-recommends "$@"
			;;
		rhel)
			display="$PM install -y $*"
			run "$display" "$PM" install -y "$@"
			;;
		suse)
			display="zypper install -y --no-recommends --auto-agree-with-licenses $*"
			run "$display" zypper --non-interactive install -y --no-recommends --auto-agree-with-licenses "$@"
			;;
		arch)
			display="pacman -S --noconfirm --needed $*"
			run "$display" pacman -S --noconfirm --needed "$@"
			;;
	esac
}

install_missing() { # install_missing <步骤标题> <fatal|optional> <候选包...>
	local title="$1" fatal="$2"
	shift 2
	local want=() p
	for p in "$@"; do
		if pm_installed "$p"; then
			info "✓ $p 已安装，跳过"
		elif pm_available "$p"; then
			want+=("$p")
		elif [ "$fatal" = fatal ]; then
			fatal_miss "$title 缺少 $p（当前源不可用）"
		else
			miss "$title 缺少 $p（当前源不可用，跳过）"
		fi
	done
	if [ "${#want[@]}" -eq 0 ]; then
		info "✓ $title 无需安装"
		return 0
	fi
	info "→ $title：安装 ${want[*]}"
	if try_install "${want[@]}"; then
		return 0
	fi
	warn "  批量安装失败，逐包重试以定位问题包…"
	for p in "${want[@]}"; do
		if try_install "$p"; then
			info "✓ $p 安装成功"
		elif [ "$fatal" = fatal ]; then
			fatal_miss "$p 安装失败"
		else
			miss "$p 安装失败（跳过）"
		fi
	done
}

ensure_epel() { # EL 系 EPEL 引导（尽力而为，失败不阻断，详见 X11 脚本同名函数）
	[ "$FAMILY" = rhel ] || return 0
	local id
	id="$(sed -n 's/^ID=//p' /etc/os-release 2>/dev/null | tr -d '"')"
	if [ "$id" = fedora ] || [ "$PM" != dnf ]; then
		return 0
	fi
	if dnf -q repolist enabled 2>/dev/null | grep -qi epel; then
		info "✓ EPEL 源已启用"
		return 0
	fi
	info "→ EL 系尝试启用 EPEL 源…"
	if try_install epel-release; then
		info "✓ epel-release 安装成功"
	else
		warn "✗ epel-release 安装失败：若随后组件报「源不可用」，请手动启用 EPEL"
	fi
}

# ---------- 栈可用性与安装 ----------
lite_available() { # lite 栈：合成器（labwc 或 sway）+ 采集端 wayvnc 都在源里
	pm_available wayvnc && { pm_available labwc || pm_available sway; }
}

kde_available() { # kde 栈：Plasma 桌面（组/pattern/核心包）+ 采集端 krfb 都在源里
	local desktop_ok=0
	case "$FAMILY" in
		debian) pm_available kde-plasma-desktop && desktop_ok=1 ;;
		rhel)   { "$PM" -q group info kde-desktop-environment >/dev/null 2>&1 || pm_available plasma-workspace; } && desktop_ok=1 ;;
		suse)   zypper --quiet info -t pattern kde_plasma >/dev/null 2>&1 && desktop_ok=1 ;;
		arch)   pacman -Sg plasma >/dev/null 2>&1 && desktop_ok=1 ;;
	esac
	[ "$desktop_ok" = 1 ] && pm_available krfb
}

pick_stack() {
	case "$STACK" in
		lite|kde) return 0 ;; # 显式指定：按所选执行，缺项在安装阶段逐一点名
	esac
	if lite_available; then
		STACK=lite
	elif kde_available; then
		STACK=kde
	else
		warn "两种 Wayland 栈在当前发行版均不可用："
		pm_available wayvnc || warn "  · lite 栈缺 wayvnc"
		pm_available labwc || pm_available sway || warn "  · lite 栈缺合成器（labwc / sway）"
		kde_available || warn "  · kde 栈缺 Plasma 桌面或 krfb"
		warn "建议改用 X11 脚本（scripts/desktop-setup-x11.sh）：链路等价（XFCE4 + x11vnc）且覆盖面更广"
		die "当前发行版（${FAMILY:-unknown}）暂无可用 Wayland 栈"
	fi
}

# pick_first <默认名(仅日志用)> <候选包...>：已装/可用即选中（dry-run 视为选中），
# 否则尝试安装并回检。命中写 CHOSEN 并返回 0。
pick_first() {
	local p
	shift
	for p in "$@"; do
		if pm_installed "$p"; then
			CHOSEN="$p"
			return 0
		fi
		pm_available "$p" || continue
		if [ "$DRY_RUN" = 1 ]; then
			CHOSEN="$p"
			return 0
		fi
		if try_install "$p" && pm_installed "$p"; then
			CHOSEN="$p"
			return 0
		fi
	done
	return 1
}

install_dm() { # Wayland 会话需要能列出 wayland-sessions 的 DM：sddm 优先，gdm 回落
	local candidates
	case "$FAMILY" in
		debian) candidates="sddm gdm3" ;;
		*)      candidates="sddm gdm" ;;
	esac
	if pick_first "显示管理器" $candidates; then
		DM_CHOSEN="$CHOSEN"
		info "✓ 显示管理器：$DM_CHOSEN"
		if [ "$DM_CHOSEN" = gdm3 ] || [ "$DM_CHOSEN" = gdm ]; then
			warn "显示管理器回落到 gdm（sddm 不可用）：gdm 默认进入 GNOME，登录界面需手动选择 Wayland 会话"
		fi
		if have lightdm; then
			warn "检测到 lightdm 同时存在：display-manager.service 只会指向其中之一，"
			warn "  如已有会话使用 lightdm，请注意 enable 切换的影响（systemctl enable ${DM_CHOSEN:-<dm>} 会替换软链）"
		fi
		return 0
	fi
	fatal_miss "Wayland 显示管理器（sddm / gdm 均不可用）"
	return 0
}

install_lite() {
	info "── 安装 lite 栈（wlroots 合成器 + wayvnc）──"
	if pick_first "Wayland 合成器" labwc sway; then
		info "✓ Wayland 合成器：$CHOSEN（wlroots 系，采集端用 wayvnc）"
	else
		fatal_miss "Wayland 合成器（labwc / sway 均不可用）"
	fi
	install_missing "采集端 wayvnc" fatal wayvnc
	install_missing "终端 foot（会话内基本可用性）" optional foot
	case "$FAMILY" in
		debian) install_missing "中文字体" optional fonts-noto-cjk fonts-wqy-microhei ;;
		rhel)   install_missing "中文字体" optional google-noto-sans-cjk-ttc-fonts wqy-microhei-fonts ;;
		suse)   install_missing "中文字体" optional google-noto-sans-cjk-fonts wqy-microhei-fonts ;;
		arch)   install_missing "中文字体" optional noto-fonts-cjk wqy-microhei ;;
	esac
	install_dm || true # 缺项已由 fatal_miss 计入，不让非零返回打断后续汇总
}

kde_group_install() { # 发行版自带 KDE 组/pattern 一次装齐；不可用返回 1
	case "$FAMILY" in
		rhel)
			"$PM" -q group info kde-desktop-environment >/dev/null 2>&1 || return 1
			run "$PM group install -y kde-desktop-environment" "$PM" group install -y kde-desktop-environment
			;;
		suse)
			zypper --quiet info -t pattern kde_plasma >/dev/null 2>&1 || return 1
			run "zypper install -t pattern kde_plasma" zypper --non-interactive install -y -t pattern kde_plasma
			;;
		arch)
			pacman -Sg plasma >/dev/null 2>&1 || return 1
			run "pacman -S --noconfirm --needed plasma" pacman -S --noconfirm --needed plasma
			;;
		*) return 1 ;; # Debian 系用 kde-plasma-desktop 元包，无需走组
	esac
}

install_kde() {
	info "── 安装 kde 栈（Plasma (Wayland) + krfb）──"
	case "$FAMILY" in
		debian)
			install_missing "KDE Plasma 桌面" fatal kde-plasma-desktop
			install_missing "Plasma Wayland 会话（新版本拆分出的包）" optional plasma-workspace-wayland
			install_missing "中文字体" optional fonts-noto-cjk
			;;
		rhel)
			if kde_group_install; then
				info "✓ KDE 桌面组安装成功"
			else
				install_missing "KDE Plasma 桌面" fatal plasma-workspace kwin
			fi
			install_missing "Plasma Wayland 会话（新版本拆分出的包）" optional plasma-workspace-wayland
			install_missing "中文字体" optional google-noto-sans-cjk-ttc-fonts
			;;
		suse)
			if kde_group_install; then
				info "✓ KDE 桌面 pattern 安装成功"
			else
				fatal_miss "KDE Plasma 桌面（openSUSE 需要 kde_plasma pattern）"
			fi
			install_missing "中文字体" optional google-noto-sans-cjk-fonts
			;;
		arch)
			if kde_group_install; then
				info "✓ KDE 桌面组安装成功"
			else
				fatal_miss "KDE Plasma 桌面（Arch plasma 组不可用）"
			fi
			install_missing "中文字体" optional noto-fonts-cjk
			;;
	esac
	install_missing "采集端 krfb" fatal krfb
	install_dm || true # 缺项已由 fatal_miss 计入，不让非零返回打断后续汇总
}

# ---------- 服务启用 ----------
# Wayland 的就绪判据是 /run/user/<uid>/wayland-* socket（与面板
# waylandSocket() 同口径）：sddm/gdm 的 greeter 默认仍跑在 X11 上，
# 只有真正登录 Wayland 会话后 socket 才出现，因此超时只告警。
enable_services() {
	info "── 步骤 4/4：启用显示管理器 ──"
	if [ "$NO_SERVICES" = 1 ]; then
		warn "已指定 --no-services，跳过 systemd 配置（请自行 set-default graphical.target 并启用显示管理器）"
		return 0
	fi
	if ! systemd_present; then
		warn "未检测到 systemd（容器 / chroot 环境？），跳过服务配置"
		return 0
	fi
	if [ "$DRY_RUN" = 1 ]; then
		run "systemctl set-default graphical.target" systemctl set-default graphical.target
		run "systemctl enable --now ${DM_CHOSEN:-sddm}" systemctl enable --now "${DM_CHOSEN:-sddm}"
		return 0
	fi
	if [ -z "$DM_CHOSEN" ]; then
		warn "未选定显示管理器，跳过服务启用（请自行配置 DM 或从 TTY 手动进入 Wayland 会话；缺项已在上方计入）"
		return 0
	fi
	if ! run "systemctl set-default graphical.target" systemctl set-default graphical.target; then
		warn "设置图形启动目标失败（可忽略，不影响本次会话）"
	fi
	if ! systemctl enable --now "$DM_CHOSEN"; then
		die "启用 $DM_CHOSEN 失败：请检查 'systemctl status ${DM_CHOSEN}'（常见原因：已有其它 DM 冲突）"
	fi
	info "✓ $DM_CHOSEN 已启用并启动，等待 Wayland 会话 socket（最长 90s）…"
	if wait_wayland_socket 90; then
		info "✓ Wayland 会话 socket：$WAYLAND_SOCK"
	else
		warn "未检测到 Wayland socket（可忽略）：需在登录界面选择 Wayland 会话并登录一次，"
		warn "  登录后回面板「远程桌面」页点「重新检测」。"
	fi
}

# ---------- 采集端使用说明（与面板 waylandHint 同口径） ----------
print_session_instructions() {
	info "── Wayland 采集端使用说明 ──"
	case "$STACK" in
		lite)
			if [ -n "$WAYLAND_SOCK" ]; then
				info "在图形会话内执行：wayvnc 127.0.0.1 5900"
				info "若从 SSH / 面板终端启动（不在会话里），需带会话环境变量："
				info "  XDG_RUNTIME_DIR=$(dirname "$WAYLAND_SOCK") WAYLAND_DISPLAY=$(basename "$WAYLAND_SOCK") wayvnc 127.0.0.1 5900"
			else
				info "登录 Wayland 会话（labwc / sway）后，在会话内执行：wayvnc 127.0.0.1 5900"
				info "若从 SSH / 面板终端启动（不在会话里）：XDG_RUNTIME_DIR=/run/user/<uid> WAYLAND_DISPLAY=wayland-0 wayvnc 127.0.0.1 5900"
			fi
			;;
		kde)
			info "登录 Plasma (Wayland) 会话后，在会话内启动 krfb（GUI），确认监听 127.0.0.1:5900"
			;;
	esac
	info "面板配置提示（config.toml [desktop]，Wayland 下面板不代拉起采集端）："
	info "  auto_start_vnc = false"
	info "  vnc_addr = \"127.0.0.1:5900\"（指向采集端实际监听地址）"
}

check_guacd() {
	if have guacd; then
		info "✓ 检测到宿主机 guacd（$(guacd -v 2>&1 | head -n1)）"
		return 0
	fi
	if port_listening 127.0.0.1:4822; then
		info "✓ 127.0.0.1:4822 已有 guacd 监听（应用商店容器形态）"
		return 0
	fi
	warn "✗ 未检测到 guacd 协议网关：请到面板「应用商店」安装 guacd 应用"
	warn "  （远程桌面页自检卡片有直达入口；脚本与面板都不直接安装它）"
	FATAL_MISSING=$((FATAL_MISSING + 1))
}

print_next_steps() {
	info "── 完成：Wayland 桌面链路组件就绪（栈：$STACK）──"
	info "下一步："
	info "  1. 在登录界面选择 Wayland 会话并登录（Wayland socket 只有登录后才出现）；"
	info "  2. 按「Wayland 采集端使用说明」在会话内启动采集端；"
	info "  3. 回到 GoPanel → 远程桌面 页面点「重新检测」；guacd 缺失时先到「应用商店」安装。"
	if [ "$FATAL_MISSING" -gt 0 ]; then
		die "存在 $FATAL_MISSING 个致命缺项（见上方 ✗），请补齐后重新执行本脚本"
	fi
}

# ---------- 主流程 ----------
detect_family
set_pkg_manager
info "发行版：$(sed -n 's/^PRETTY_NAME=//p' /etc/os-release 2>/dev/null | tr -d '"')"
info "家族：$FAMILY  包管理器：$PM  栈：$STACK"

confirm() {
	[ "$ASSUME_YES" = 1 ] && return 0
	[ -t 0 ] || return 0 # 非交互（curl | bash）不询问
	printf '\033[33m[GoPanel]\033[0m 将安装 Wayland 桌面（栈：%s，数百 MB ~ 1GB+）并启用显示管理器，继续？[y/N] ' "$STACK"
	read -r ans
	case "$ans" in
		y|Y|yes|YES) return 0 ;;
		*) die "已取消" ;;
	esac
}

info "── 步骤 1/4：刷新软件源并检查 EPEL ──"
pm_refresh
ensure_epel

pick_stack
info "选定栈：$STACK"
confirm

info "── 步骤 2/4：安装 Wayland 桌面与采集端 ──"
case "$STACK" in
	lite) install_lite ;;
	kde)  install_kde ;;
esac

info "── 步骤 3/4：核对采集端 ──"
# 安装后以可执行文件做最终核对（安装可用性已在步骤 2 逐项点名，这里只兜底）；
# dry-run 没有真实安装，have 必然为假，跳过避免误报
if [ "$DRY_RUN" = 1 ]; then
	info "（dry-run：真实执行时在安装完成后核对）"
elif [ "$STACK" = lite ]; then
	if have wayvnc; then
		info "✓ wayvnc 已就绪"
	else
		fatal_miss "wayvnc 命令不可用（安装可能未成功）"
	fi
else
	if have krfb; then
		info "✓ krfb 已就绪"
	else
		fatal_miss "krfb 命令不可用（安装可能未成功）"
	fi
fi

enable_services
check_guacd
print_session_instructions
print_next_steps
