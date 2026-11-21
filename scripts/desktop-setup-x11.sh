#!/usr/bin/env bash
# ============================================================
#  GoPanel 远程桌面一键安装 —— X11 会话适配脚本（多发行版）
#
#  面板内置的「快捷配置」（internal/service/desktop/setup_*.go）只覆盖
#  Debian / Ubuntu 的 apt 体系；本脚本把同一条 X11 链路适配到更多发行版：
#    · Debian / Ubuntu 及衍生版（apt）
#    · RHEL / CentOS Stream / Rocky / Alma / TencentOS / openEuler 等
#      EL 系（dnf / yum，自动引导 EPEL，尽力而为）
#    · openSUSE / SLES（zypper，优先 Xfce pattern）
#    · Arch / Manjaro 等（pacman）
#
#  安装内容与面板 pkgDesktop（setup_cmd.go）保持同一链路口径：
#    Xorg + lightdm(+greeter) + XFCE4 + x11-xserver-utils + x11vnc
#    随后 set-default graphical.target 并 enable --now lightdm。
#  与面板一致，脚本不安装 guacd —— 协议网关由「应用商店」的 guacd
#  应用提供（容器化部署、版本可控），脚本结束时只做校验与引导。
#
#  用法:
#    bash scripts/desktop-setup-x11.sh                # 交互确认后安装
#    bash scripts/desktop-setup-x11.sh -y             # 跳过确认（cron / curl | bash）
#    bash scripts/desktop-setup-x11.sh --no-services  # 只装包，不动 systemd
#    bash scripts/desktop-setup-x11.sh --dry-run      # 演练：只打印将执行的命令
#    curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/desktop-setup-x11.sh | bash -s -- -y
#
#  参数:
#    -y, --yes          跳过执行前确认（非交互终端本就不询问）
#    --no-services      只安装软件包，不设置 graphical.target / 不启用 lightdm
#    --no-guacd-check   跳过 guacd 校验（面板快捷配置代执行时用：guacd 由面板
#                       的「校验 guacd 网关」步骤负责，能区分宿主机二进制 /
#                       商店容器两种形态；脚本内置校验只认 127.0.0.1:4822，
#                       保留它会把「待配置」误判为致命缺项使任务提前失败）
#    --dry-run          演练：打印全部将要执行的命令，不改动系统
#    -h, --help         帮助
#
#  说明:
#    - 幂等：已安装的组件自动跳过，可重复执行用于补齐缺失组件；
#    - X11 链路里 x11vnc 由面板按需拉起（随机口令、退出回收），脚本不启动它；
#    - Wayland 会话请改用 desktop-setup-wayland.sh（采集端与约束完全不同）；
#    - 显示 :0 未就绪只告警不失败 —— 可能还需要在 lightdm 登录界面登录一次，
#      登录后回到面板「远程桌面」页点「重新检测」即可；
#    - 面板配置（config.toml [desktop] 段）不由本脚本代写：面板快捷配置 /
#      远程桌面页面负责，脚本只输出下一步指引。
# ============================================================
set -euo pipefail

ASSUME_YES=0
DRY_RUN=0
NO_SERVICES=0
NO_GUACD_CHECK=0
FAMILY=""
PM=""

# 安装结果统计：致命缺失导致链路不可用（结尾非 0 退出），缺项在汇总里点名
FATAL_MISSING=0

info()  { printf '\033[32m[GoPanel]\033[0m %s\n' "$*"; }
warn()  { printf '\033[33m[GoPanel]\033[0m %s\n' "$*" >&2; }
error() { printf '\033[31m[GoPanel]\033[0m %s\n' "$*" >&2; }
die()   { error "$*"; exit 1; }

have() { command -v "$1" >/dev/null 2>&1; }

# run <展示命令> <实际 argv...>
#   dry-run 时只打印展示命令；实际执行时先打印同一条命令再跑，
#   保证「日志里看到的」与「实际跑的」永远一致（与面板 RunStreamed 同思路）。
run() {
	local display="$1"
	shift
	if [ "$DRY_RUN" = 1 ]; then
		info "$ $display"
		return 0
	fi
	info "$ $display"
	"$@"
}

# fatal_miss / miss 记录缺失组件。fatal_miss 计入退出码，miss 仅告警。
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
		-y|--yes)          ASSUME_YES=1 ;;
		--dry-run)         DRY_RUN=1 ;;
		--no-services)     NO_SERVICES=1 ;;
		--no-guacd-check)  NO_GUACD_CHECK=1 ;;
		-h|--help)         usage ;;
		*) die "未知参数：$1（-h 查看帮助）" ;;
	esac
	shift
done

# ---------- 前置检查 ----------
[ "$(id -u)" = 0 ] || die "请以 root 运行（桌面与显示管理器的安装需要 root）"

systemd_present() { [ -d /run/systemd/system ] && have systemctl; }

port_listening() { # port_listening <host:port>，bash /dev/tcp 内建探测，零依赖
	local host="${1%%:*}" port="${1##*:}"
	(exec 3<>"/dev/tcp/${host}/${port}") 2>/dev/null || return 1
	return 0
}

wait_display() { # wait_display <socket 路径> <最长秒数>
	local sock="$1" timeout="$2" waited=0
	while [ "$waited" -lt "$timeout" ]; do
		[ -S "$sock" ] && return 0
		sleep 2
		waited=$((waited + 2))
	done
	return 1
}

# ---------- 发行版判定 ----------
# 逐词匹配 ID / ID_LIKE（子串匹配会把 "ol" 之类短名误伤无关发行版），
# 认不出时按可用包管理器兜底 —— 容器与小众衍生版也能落到正确分支。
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

# ---------- 包管理器封装 ----------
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

pm_refresh() { # 刷新软件源索引；失败仅告警（多数场景本地缓存仍可安装）
	case "$FAMILY" in
		debian) run "apt-get update" env DEBIAN_FRONTEND=noninteractive apt-get update || warn "apt-get update 失败（可忽略，若随后安装报 404 请手动更新索引）" ;;
		rhel)   : ;; # dnf 元数据过期自动刷新，无需显式 makecache
		suse)   run "zypper refresh" zypper --non-interactive refresh || warn "zypper refresh 失败（可忽略）" ;;
		arch)   run "pacman -Sy" pacman -Sy --noconfirm || warn "pacman -Sy 失败（可忽略）" ;;
	esac
}

pm_installed() { # pm_installed <包名>
	case "$FAMILY" in
		debian) dpkg-query -W -f='${Status}' "$1" 2>/dev/null | grep -q "install ok installed" ;;
		rhel|suse) rpm -q "$1" >/dev/null 2>&1 ;;
		arch) pacman -Qi "$1" >/dev/null 2>&1 ;;
		*) return 1 ;;
	esac
}

pm_available() { # pm_available <包名>（含 pacman 组名）
	case "$FAMILY" in
		debian) apt-cache show "$1" >/dev/null 2>&1 ;;
		rhel)   "$PM" -q list available "$1" >/dev/null 2>&1 ;;
		suse)   zypper --quiet info "$1" >/dev/null 2>&1 ;;
		arch)   pacman -Si "$1" >/dev/null 2>&1 || pacman -Sg "$1" >/dev/null 2>&1 ;;
		*)      return 1 ;;
	esac
}

try_install() { # try_install <包...>：单次事务安装；失败返回 1，由调用方决定致命性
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

# install_missing <步骤标题> <fatal|optional> <候选包...>
#   已装跳过 → 源里没有记录的点名（致命性决定是否计入退出码）→
#   其余合并成一次事务安装（与面板 setup_cmd.go 单命令口径一致）；
#   事务失败时逐包重试定位坏包，避免一个坏包拖垮整批。
install_missing() {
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

# ---------- EL 系 EPEL 引导（尽力而为） ----------
# x11vnc / lightdm 在 EL 系普遍来自 EPEL；但 TencentOS / openEuler 等
# 自带软件源往往已包含同名包 —— EPEL 引导失败只告警，后续可用性探测
# 会给出真实结论，不能让引导失败打断整个流程。
ensure_epel() {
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
	info "→ EL 系需要 EPEL 源（x11vnc / lightdm / 字体所在），尝试启用…"
	if try_install epel-release; then
		info "✓ epel-release 安装成功"
	else
		warn "✗ epel-release 安装失败：若随后组件报「源不可用」，请手动启用 EPEL"
		warn "  （RHEL 需订阅源；Rocky/Alma/CentOS Stream/TencentOS 一般直接可用）"
	fi
}

# ---------- 发行版包名映射 ----------
# 同一链路在各家的包名差异都在这里收口；新发行版只需扩充这里。
de_group_install() { # de_group_install：优先用发行版自带组/pattern 一次装齐 Xfce；不可用返回 1
	case "$FAMILY" in
		rhel)
			"$PM" -q group info xfce-desktop-environment >/dev/null 2>&1 || return 1
			run "$PM group install -y xfce-desktop-environment" "$PM" group install -y xfce-desktop-environment
			;;
		suse)
			zypper --quiet info -t pattern xfce >/dev/null 2>&1 || return 1
			run "zypper install -t pattern xfce" zypper --non-interactive install -y -t pattern xfce
			;;
		arch)
			pacman -Sg xfce4 >/dev/null 2>&1 || return 1
			run "pacman -S --noconfirm --needed xfce4" pacman -S --noconfirm --needed xfce4
			;;
		*) return 1 ;; # Debian 系逐包清单即面板原版口径，无需走组
	esac
}

install_desktop() {
	info "── 步骤 3/4：安装 XFCE4 桌面环境 ──"
	if de_group_install; then
		info "✓ 桌面环境组安装成功"
	else
		case "$FAMILY" in
			debian) install_missing "XFCE4 桌面" fatal xfce4 xfce4-terminal ;;
			rhel)   install_missing "XFCE4 桌面" fatal xfce4-session xfwm4 xfce4-panel xfce4-settings xfce4-terminal ;;
			suse)   install_missing "XFCE4 桌面" fatal xfce4-session xfwm4 xfce4-panel xfce4-settings xfce4-terminal ;;
			arch)   install_missing "XFCE4 桌面" fatal xfce4 xfce4-terminal ;;
		esac
	fi
}

# ---------- 服务启用（与面板 stepEnableServices 同口径） ----------
enable_services() {
	info "── 步骤 4/4：启用显示管理器 ──"
	if [ "$NO_SERVICES" = 1 ]; then
		warn "已指定 --no-services，跳过 systemd 配置（请自行 set-default graphical.target 并启用 lightdm）"
		return 0
	fi
	if ! systemd_present; then
		warn "未检测到 systemd（容器 / chroot 环境？），跳过服务配置"
		return 0
	fi
	if [ "$DRY_RUN" = 1 ]; then
		run "systemctl set-default graphical.target" systemctl set-default graphical.target
		run "systemctl enable --now lightdm" systemctl enable --now lightdm
		return 0
	fi
	if ! have lightdm; then
		warn "未检测到 lightdm 命令：请自行安装并启用显示管理器，否则无图形会话可供接管（缺项已在上方计入）"
		return 0
	fi
	if ! run "systemctl set-default graphical.target" systemctl set-default graphical.target; then
		warn "设置图形启动目标失败（可忽略，不影响本次会话）" # 与面板同口径：容忍
	fi
	if ! systemctl enable --now lightdm; then
		die "启用 lightdm 失败：请检查 'systemctl status lightdm'（常见原因：greeter 缺失 / 已有其它 DM）"
	fi
	info "✓ lightdm 已启用并启动，等待显示 :0 就绪（最长 90s）…"
	if wait_display "/tmp/.X11-unix/X0" 90; then
		info "✓ 显示 :0 已就绪"
	else
		warn "等待显示 :0 超时（可忽略）：可能需在 lightdm 登录界面登录一次，"
		warn "  或本机没有接入显示器 —— 登录后回面板「远程桌面」页点「重新检测」。"
	fi
}

# ---------- guacd 校验与收尾指引（与面板 stepEnsureGuacd 同口径） ----------
# 面板快捷配置代执行时传 --no-guacd-check 跳过：guacd 的就绪校验由面板任务
# 的「校验 guacd 网关」步骤负责（能区分宿主机二进制 / 商店容器两种形态），
# 脚本内置校验只认 127.0.0.1:4822，会把「尚未配置」误判为致命缺项。
check_guacd() {
	if [ "$NO_GUACD_CHECK" = 1 ]; then
		info "已指定 --no-guacd-check，跳过 guacd 校验（由面板负责）"
		return 0
	fi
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
	info "── 完成：X11 桌面链路组件就绪 ──"
	info "下一步："
	info "  1. 回到 GoPanel → 远程桌面 页面，点「重新检测」；"
	info "  2. guacd 缺失时先到「应用商店」安装 guacd 应用（≥ 1.5.0）；"
	info "  3. 面板尚未开启远程桌面时，用「快捷配置」写入 [desktop] 配置（enabled / display / vnc_addr / auto_start_vnc / guacd_addr）。"
	if [ "$FATAL_MISSING" -gt 0 ]; then
		die "存在 $FATAL_MISSING 个致命缺项（见上方 ✗），请补齐后重新执行本脚本"
	fi
}

# ---------- 主流程 ----------
detect_family
set_pkg_manager
info "发行版：$(sed -n 's/^PRETTY_NAME=//p' /etc/os-release 2>/dev/null | tr -d '"')"
info "家族：$FAMILY  包管理器：$PM"

confirm() {
	[ "$ASSUME_YES" = 1 ] && return 0
	[ -t 0 ] || return 0 # 非交互（curl | bash）不询问
	printf '\033[33m[GoPanel]\033[0m 将安装完整 X11 桌面（约数百 MB）并启用 lightdm，继续？[y/N] '
	read -r ans
	case "$ans" in
		y|Y|yes|YES) return 0 ;;
		*) die "已取消" ;;
	esac
}
confirm

info "── 步骤 1/4：刷新软件源并检查 EPEL ──"
pm_refresh
ensure_epel

info "── 步骤 2/4：安装 Xorg / lightdm / 采集端 ──"
case "$FAMILY" in
	debian)
		install_missing "X11 显示服务" fatal xorg
		install_missing "显示管理器"   fatal lightdm
		install_missing "greeter 登录器" optional lightdm-gtk-greeter
		install_missing "X11 工具"     optional x11-xserver-utils
		install_missing "中文字体"     optional fonts-noto-cjk fonts-wqy-microhei
		install_missing "屏幕采集端"   fatal x11vnc
		;;
	rhel)
		install_missing "X11 显示服务" fatal xorg-x11-server-Xorg
		install_missing "显示管理器"   fatal lightdm
		install_missing "greeter 登录器" optional lightdm-gtk-greeter
		install_missing "X11 工具"     optional xrandr
		install_missing "基础字体"     optional xorg-x11-fonts-misc xorg-x11-fonts-Type1
		install_missing "中文字体"     optional google-noto-sans-cjk-ttc-fonts wqy-microhei-fonts
		install_missing "屏幕采集端"   fatal x11vnc
		;;
	suse)
		install_missing "X11 显示服务" fatal xorg-x11-server
		install_missing "显示管理器"   fatal lightdm
		install_missing "greeter 登录器" optional lightdm-gtk-greeter
		install_missing "X11 工具"     optional xrandr
		install_missing "中文字体"     optional google-noto-sans-cjk-fonts wqy-microhei-fonts
		install_missing "屏幕采集端"   fatal x11vnc
		;;
	arch)
		install_missing "X11 显示服务" fatal xorg-server
		install_missing "显示管理器"   fatal lightdm
		install_missing "greeter 登录器" optional lightdm-gtk-greeter
		install_missing "X11 工具"     optional xorg-xrandr
		install_missing "中文字体"     optional noto-fonts-cjk wqy-microhei
		install_missing "屏幕采集端"   fatal x11vnc
		;;
esac
install_desktop

enable_services
check_guacd
print_next_steps
