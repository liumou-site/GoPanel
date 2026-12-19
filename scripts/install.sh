#!/usr/bin/env bash
# ============================================================
#  GoPanel 二进制安装脚本（仅二进制宿主机安装形态）
#
#  功能：判断本机架构 → 下载对应 Release 压缩包 → SHA256 校验 →
#        解压安装 → 生成默认配置（sqlite）→ 创建 /usr/bin/gopanel 命令软链
#        → 调用主程序注册 systemd 服务（默认动作，无需传参）。
#
#  用法:
#    # 在线安装并注册 systemd 服务（推荐：开机自启 + 自动拉起；安装是默认动作，
#    # 无需 -install；默认解析仓库最新正式 tag，仓库尚无 v* tag 时须显式 -v 指定）
#    curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/install.sh | bash
#
#    # 指定开发版安装（master 每次 push 构建并覆盖发布到 dev）
#    curl -fsSL ... | bash -s -- -v dev
#
#    # 指定正式版本安装
#    curl -fsSL ... | bash -s -- -v v5.4.0
#
#    # 仅下载安装、不注册服务、不启动
#    curl -fsSL ... | bash -s -- --no-start
#
#    # 安装到自定义目录
#    curl -fsSL ... | bash -s -- -d /data/gopanel
#
#    # 指定面板监听端口（写入配置；默认 12395）
#    curl -fsSL ... | bash -s -- -p 8080
#
#    # 本地运行
#    bash scripts/install.sh                 # 安装并注册服务（默认动作）
#    bash scripts/install.sh -uninstall      # 卸载（停服务 + 删 unit；交互终端
#                                               #  会询问是否完全清理，见 --purge）
#    bash scripts/install.sh -service status # 查看服务状态
#    bash scripts/install.sh -service restart # 重启服务
#    bash scripts/install.sh --check         # 检查已安装状态
#    bash scripts/install.sh --dry-run       # 只打印将执行的命令
#    bash scripts/install.sh -upgrade        # 检查更新并下载升级包（由安装目录里的主程序执行）
#    bash scripts/install.sh -upgrade=check  # 只检查、不下载
#    bash scripts/install.sh -upgrade=cancel # 取消待生效的升级包
#
#  参数:
#    （默认动作）        不传任何动作参数即下载安装并注册 systemd 服务（开机自启）
#                        并启动——安装是脚本的本职，无需显式 -install；
#                        -install 仍兼容接受，等价于默认
#    -uninstall          卸载：停服务 + 删 unit + 删软链；交互终端会询问是否
#                        完全清理（面板自身文件全删，应用商店安装的应用不动）
#    -service <action>   调用主程序执行服务操作：status / start / stop / restart
#    -upgrade[=取值]     调用已安装主程序检查更新；`-upgrade=check` 只检查、
#                        `-upgrade=cancel` 取消待生效升级包，不带值时检查并下载
#    --check             检查已安装状态（版本 + 服务 + 端口），不安装
#    -v, --version <tag> 指定版本；默认 latest（自动解析仓库最新正式 tag，
#                        仓库尚无 v* tag 时需显式指定，如 -v dev）
#    -p, --port <port>   面板监听端口，默认 12395（1-65535）。全新安装写入生成的
#                        config.toml；已有配置时仅显式指定 -p 才覆盖旧端口
#                        （升级/重装也能改端口）；并透传给主程序使本次安装的
#                        防火墙放行与访问地址打印取到正确端口
#    -d, --dir <path>    安装目录，默认 /opt/gopanel
#    --source <cnb|gitee> 下载源，默认 cnb
#    --no-start          仅下载安装，不注册服务、不启动
#    --dry-run           只输出下载链接与将要执行的命令
#    --purge             与 -uninstall 连用：完全清理面板自身文件（安装目录含
#                       数据库与证书、/etc/gopanel、日志目录、PID；不删应用商店
#                       安装的应用；数据不可恢复）
#    --keep              与 -uninstall 连用：跳过询问、保留全部数据（CI / 脚本用）
#
#  说明:
#    - Release 附件命名：GoPanel-linux-<arch>.tar.gz（包内同名裸二进制），
#      同 tag 另附 SHA256SUMS 用于下载完整性校验；
#    - 下载地址: <源>/-/releases/download/<tag>/<文件名>
#    - 安装后自动生成 /etc/gopanel/config.toml（默认 sqlite，无需外部数据库），
#      数据文件写**绝对路径**（安装目录 data/gopanel.db），任意工作目录下
#      执行主程序（含 gopanel -se 等排障命令）都能读到同一个库；
#      配置缺失时主程序也会在启动前按同一份默认模板自动生成（HTTPS 默认开启）；
#      /etc 不可写时配置回退到安装目录 config/（主程序按「/etc 优先」解析）；
#      data/ 存放 sqlite、证书、上传等运行期数据；
#    - systemd 服务注册 / 卸载 / 启停由**主程序内置 glsm** 完成：
#      ./GoPanel -install 注册 gopanel.service 并启动（开机自启），
#      -uninstall 卸载，-service status|start|stop|restart 日常管理；
#      脚本只负责下载、校验、解压、生成配置，再调用主程序对应参数；
#    - 安装后创建全局命令软链 /usr/bin/gopanel -> 安装目录/GoPanel
#      （可用环境变量 GOPANEL_LINK 覆盖），可直接执行 gopanel -service status
#      等命令；/usr/bin 需要 root，创建失败仅告警不阻塞安装；
#    - 非 root 或缺少 systemd 时主程序会明确报错，可改用前台运行
#      （cd /opt/gopanel && ./GoPanel）。
# ============================================================
set -euo pipefail

# 仓库路径**按源分开**：CNB 已迁到 liumou178/GoPanel，
# Gitee 仍是 liumou_site/GoPanel（不含 Panel 段），共用一个变量会把 gitee 源拼错。
CNB_REPO_PATH="${GOPANEL_CNB_REPO:-liumou178/GoPanel}"
GITEE_REPO_PATH="${GOPANEL_GITEE_REPO:-liumou_site/GoPanel}"
# 兼容旧变量名：显式设置 GOPANEL_REPO 时两个源都用它（迁移前的行为）
if [ -n "${GOPANEL_REPO:-}" ]; then
	CNB_REPO_PATH="$GOPANEL_REPO"
	GITEE_REPO_PATH="$GOPANEL_REPO"
fi
CNB_HOST="${GOPANEL_CNB_HOST:-https://cnb.cool}"
GITEE_HOST="${GOPANEL_GITEE_HOST:-https://gitee.com}"

INSTALL_DIR="${GOPANEL_DIR:-/opt/gopanel}"
VERSION="${GOPANEL_VERSION:-latest}"
# 面板监听端口：默认 12395（与主程序 config.DefaultPort 一致）；
# 环境变量 GOPANEL_SERVER_PORT 可作默认值，显式 -p/--port 再覆盖之（PANEL_PORT_SET 标记）
PANEL_PORT="${GOPANEL_SERVER_PORT:-12395}"
PANEL_PORT_SET=0
SOURCE="cnb"
DRY_RUN=0
NO_START=0
DO_INSTALL=0
DO_UNINSTALL=0
DO_PURGE=0
DO_KEEP=0
SERVICE_ACTION=""
CHECK_ONLY=0
APP_ARGS=()

BIN_NAME=""
SERVICE_NAME="gopanel"
# 安装完成后创建的全局命令软链（指向 $TARGET），可用 GOPANEL_LINK 覆盖
LINK_NAME="${GOPANEL_LINK:-/usr/bin/gopanel}"

info()  { printf '\033[32m[GoPanel]\033[0m %s\n' "$*"; }
warn()  { printf '\033[33m[GoPanel]\033[0m %s\n' "$*" >&2; }
error() { printf '\033[31m[GoPanel]\033[0m %s\n' "$*" >&2; }

# make_link 创建全局命令软链（如 /usr/bin/gopanel -> /opt/gopanel/GoPanel），
# 使 gopanel -service status / gopanel -version 等可直接在任意目录执行。
# /usr/bin 通常需要 root；失败仅告警，不阻塞安装（仍可前台运行）。
make_link() {
	if [ -e "$LINK_NAME" ] && [ ! -L "$LINK_NAME" ]; then
		warn "${LINK_NAME} 已存在且不是符号链接，跳过软链（如需覆盖请先手动处理）"
		return 0
	fi
	if ln -sf "$TARGET" "$LINK_NAME" 2>/dev/null; then
		info "已创建命令软链：${LINK_NAME} -> ${TARGET}"
	else
		warn "创建命令软链失败：${LINK_NAME}（/usr/bin 需要 root；可改用：alias gopanel=${TARGET}）"
	fi
}

# remove_link 删除软链（仅当它确实指向我们的安装二进制，避免误删其他文件）
remove_link() {
	if [ -L "$LINK_NAME" ] && [ "$(readlink "$LINK_NAME")" = "$TARGET" ]; then
		rm -f "$LINK_NAME"
		info "已删除命令软链：${LINK_NAME}"
	fi
}

usage() {
	# 优先从脚本自身头部提取用法（bash scripts/install.sh -h）；
	# curl | bash 管道场景 $0 不是脚本文件，退化为一行摘要
	if [ -r "$0" ]; then
		sed -n '2,40p' "$0" | sed 's/^# \{0,1\}//'
	else
		echo "GoPanel 安装脚本（默认即安装，无需 -install）：bash scripts/install.sh [安装参数] | -uninstall | -service <status|start|stop|restart> | -upgrade[=check|cancel] | --check | -h"
	fi
	exit 0
}

# ---------- 1. 解析参数 ----------
# 安装是默认动作：不传任何动作参数即下载安装并注册服务（无需 -install，
# -install 仍兼容接受）。服务相关参数由脚本转发给主程序（主程序内置 glsm
# 完成服务管理）；其余参数原样透传给主程序（-c=... / -se 等）
while [ $# -gt 0 ]; do
	case "$1" in
		-h|--help) usage ;;
		-install) DO_INSTALL=1; shift ;; # 兼容旧传参：等价于默认安装，可省略
		-uninstall) DO_UNINSTALL=1; shift ;;
		--purge) DO_PURGE=1; shift ;;
		--keep) DO_KEEP=1; shift ;;
		-service) SERVICE_ACTION="${2:?-service 需要参数: status/start/stop/restart}"; shift 2 ;;
		--check) CHECK_ONLY=1; shift ;;
		-v|--version) VERSION="${2:?-v 需要版本号}"; shift 2 ;;
		-p|--port)
			PANEL_PORT="${2:?-p 需要端口（1-65535）}"
			case "$PANEL_PORT" in
				''|*[!0-9]*) error "非法端口: ${PANEL_PORT}（需 1-65535 的整数）"; exit 1 ;;
			esac
			if [ "$PANEL_PORT" -lt 1 ] || [ "$PANEL_PORT" -gt 65535 ]; then
				error "非法端口: ${PANEL_PORT}（需 1-65535 的整数）"
				exit 1
			fi
			PANEL_PORT_SET=1
			shift 2 ;;
		-d|--dir) INSTALL_DIR="${2:?-d 需要目录}"; shift 2 ;;
		--source) SOURCE="${2:?--source 需要取值}"; shift 2 ;;
		--no-start) NO_START=1; shift ;;
		--dry-run) DRY_RUN=1; shift ;;
		*) APP_ARGS+=("$1"); shift ;;
	esac
done

# 默认动作 = 安装：未显式给出其他动作、未透传主程序参数、未要求跳过启动时，
# 直接走「下载安装 + 注册服务」，用户不必再传 -install。
# --no-start（仅下载安装）与透传参数（如 -upgrade / -se 交主程序执行）时保持不注册。
if [ "$DO_INSTALL" = "0" ] && [ "$NO_START" = "0" ] && [ ${#APP_ARGS[@]} -eq 0 ]; then
	DO_INSTALL=1
fi

# 已安装二进制路径（-uninstall / -service 在下载前就要用它）
TARGET="${INSTALL_DIR}/GoPanel"

unit_file() { printf '%s\n' "/etc/systemd/system/${SERVICE_NAME}.service"; }

# ---------- 2. 服务操作（-service / -uninstall / --check，转发主程序） ----------
case "$SERVICE_ACTION" in
	status|start|stop|restart) ;;
	"") ;;
	*) error "未知服务操作: $SERVICE_ACTION（可选 status/start/stop/restart）"; exit 1 ;;
esac

if [ "$DO_UNINSTALL" = "1" ]; then
	# 完全清理的确认：--purge / --keep 显式指定；交互终端（本地 bash 运行）
	# 逐项列出将删什么、不删什么后询问；管道场景（curl | bash）无法交互，
	# 默认保留数据并提示加 --purge 重跑。
	#
	# 清理范围（只覆盖面板自身产物）：
	#   删除：安装目录（含面板数据库 / 证书）、/etc/gopanel 配置、日志目录、
	#         /run/gopanel.pid、systemd unit、/usr/bin/gopanel 软链
	#   不动：应用商店安装的应用（程序 / 数据 / 容器 / 镜像 / 其 systemd 服务 /
	#         防火墙规则等系统内产物）——它们由各自安装链路落盘，卸载面板不代删
	if [ "$DO_PURGE" = "1" ] && [ "$DO_KEEP" = "1" ]; then
		error "--purge 与 --keep 互斥，请只保留一个"
		exit 1
	fi
	if [ "$DO_PURGE" = "1" ]; then
		PURGE=1
	elif [ "$DO_KEEP" = "1" ]; then
		PURGE=0
	elif [ -t 0 ]; then
		echo "将删除（面板自身文件，数据不可恢复）："
		echo "  - 安装目录 ${INSTALL_DIR}（含面板数据库、自建 CA 证书）"
		echo "  - 配置目录 /etc/gopanel"
		echo "  - 面板日志目录（默认 /var/log/gopanel）"
		echo "  - /run/gopanel.pid、gopanel.service、${LINK_NAME} 软链"
		echo "不会删除：应用商店安装的应用（程序 / 数据 / 容器 / 防火墙规则等）"
		read -r -p "确认完全清理？[y/N]: " PURGE_ANS
		case "$PURGE_ANS" in
			y|Y|yes|Yes|YES) PURGE=1 ;;
			*) PURGE=0 ;;
		esac
	else
		PURGE=0
		warn "非交互环境且未指定 --purge / --keep：按保留数据处理（完全清理请重跑并加 --purge）"
	fi

	# 1) 停服务 + 禁用 + 删 unit：优先经主程序（顺带清理 PID 文件）；
	#    二进制已被手动删掉时手工兜底，不留 unit 残留
	if [ -x "$TARGET" ]; then
		info "调用主程序卸载服务（停止 + 禁用 + 删除 unit）…"
		if ! "$TARGET" -uninstall; then
			error "卸载服务失败（详见上方输出）；可先停止服务：$TARGET -service stop"
			exit 1
		fi
	else
		warn "未找到已安装的二进制：${TARGET}（手工清理服务残留）"
		systemctl stop gopanel.service 2>/dev/null || true
		systemctl disable gopanel.service 2>/dev/null || true
		rm -f /etc/systemd/system/gopanel.service
		systemctl daemon-reload 2>/dev/null || true
	fi
	remove_link
	rm -f /run/gopanel.pid

	# 2) 完全清理：面板自身文件逐一移除并回显（配置目录含 /etc 与安装目录两个落位）
	if [ "$PURGE" = "1" ]; then
		UNINSTALL_LOG_DIR="$(sed -n 's/^[[:space:]]*dir[[:space:]]*=[[:space:]]*"\(.*\)"[[:space:]]*$//p' /etc/gopanel/config.toml 2>/dev/null | head -n1 | tr -d '
')"
		[ -z "$UNINSTALL_LOG_DIR" ] && UNINSTALL_LOG_DIR="/var/log/gopanel"
		for CLEAN_PATH in "$INSTALL_DIR" /etc/gopanel "${INSTALL_DIR}/config" "$UNINSTALL_LOG_DIR"; do
			if [ -e "$CLEAN_PATH" ]; then
				info "删除：${CLEAN_PATH}"
				rm -rf "$CLEAN_PATH"
			fi
		done
		info "完全清理完成：面板自身文件已全部移除；应用商店安装的应用保持原样"
	else
		info "卸载完成（已保留安装目录 ${INSTALL_DIR} 与配置；完全清理请重跑并加 --purge）"
	fi
	exit 0
fi

if [ -n "$SERVICE_ACTION" ]; then
	if [ ! -x "$TARGET" ]; then
		error "未找到已安装的二进制：${TARGET}（请先运行 install.sh -install）"
		exit 1
	fi
	info "调用主程序：GoPanel -service ${SERVICE_ACTION}"
	exec "$TARGET" -service "$SERVICE_ACTION"
fi

if [ "$CHECK_ONLY" = "1" ]; then
	if [ -x "$TARGET" ]; then
		info "已安装版本: $("$TARGET" -version 2>/dev/null | head -n1 || echo '<未知>')"
		info "安装目录   : ${INSTALL_DIR}"
	else
		error "未安装（${TARGET} 不存在）"
		exit 1
	fi
	if [ -f "$(unit_file)" ]; then
		info "服务状态   : $(systemctl is-active "${SERVICE_NAME}.service" 2>/dev/null || echo '<无 systemd>')（$(systemctl is-enabled "${SERVICE_NAME}.service" 2>/dev/null || echo '未知')）"
	else
		info "服务状态   : 未注册 systemd 服务"
	fi
	if [ -L "$LINK_NAME" ]; then
		info "命令软链   : ${LINK_NAME} -> $(readlink "$LINK_NAME")"
	else
		info "命令软链   : 未创建（${LINK_NAME}）"
	fi
	exit 0
fi

# ---------- 3. 架构判断 ----------
# 约定：GoPanel-linux-<arch>。32 位 ARM 已下线（2026-11-14）：依赖链里的
# bytedance/sonic 不支持 32 位架构，官方不再产出 arm-softfloat 包。
detect_arch() {
	case "$(uname -m)" in
		x86_64|amd64) echo "amd64" ;;
		aarch64|arm64) echo "arm64" ;;
		armv7l|armv7|armhf|arm) return 2 ;;
		*) return 1 ;;
	esac
}

if [ -z "${GOPANEL_ARCH:-}" ]; then
	ARCH="$(detect_arch)"
	_arch_rc="$?"
	if [ "$_arch_rc" = "2" ]; then
		error "32 位 ARM（$(uname -m)）已不再提供官方包：依赖链（eino→bytedance/sonic）不支持 32 位架构，仅提供 linux-amd64 / linux-arm64"
		exit 1
	fi
	if [ "$_arch_rc" != "0" ]; then
		error "不支持的 CPU 架构：$(uname -m)，目前仅提供 linux-amd64 / linux-arm64"
		exit 1
	fi
else
	ARCH="${GOPANEL_ARCH}"
fi
case "$ARCH" in
	amd64|arm64) ;;
	*) error "不支持的架构：$ARCH（32 位 ARM 已下线，仅提供 amd64 / arm64）"; exit 1 ;;
esac

# ---------- 4. 拼接下载链接 ----------
BIN_NAME="GoPanel-linux-${ARCH}"
# Release 附件自 v5.x 起为压缩包（先压缩再上传，ISSUE #238）：
#   文件名 GoPanel-linux-<arch>.tar.gz，包内是同名裸二进制；同 tag 附 SHA256SUMS。
# 只认压缩包，裸文件旧格式不再回退。
PKG_NAME="${BIN_NAME}.tar.gz"
SUMS_NAME="SHA256SUMS"
base_url() {
	case "$SOURCE" in
		cnb) echo "${CNB_HOST}/${CNB_REPO_PATH}/-/releases/download" ;;
		gitee) echo "${GITEE_HOST}/${GITEE_REPO_PATH}/releases/download" ;;
		*) error "未知下载源：$SOURCE（可选 cnb/gitee）"; exit 1 ;;
	esac
}

# ---------- 安装摘要 ----------
# 安装 / 升级完成后统一输出落点信息，避免在多条流水账日志里翻找关键事实。
# 版本取**二进制实际值**（-version 首行），不是本次请求下载的 tag；
# 日志目录读取配置文件 [log].dir（缺省 /var/log/gopanel）。
print_summary() {
	local bin_version log_dir svc_state svc_enabled
	bin_version="$("$TARGET" -version 2>/dev/null | head -n1)"
	info "---------- 安装摘要 ----------"
	info "版本       : ${bin_version:-<未知>}"
	print_access_urls
	info "安装目录   : ${INSTALL_DIR}"
	info "配置目录   : ${CFG_DIR}（配置文件 ${CFG_FILE}）"
	info "数据目录   : ${INSTALL_DIR}/data"
	log_dir="$(sed -n 's/^[[:space:]]*dir[[:space:]]*=[[:space:]]*"\(.*\)"[[:space:]]*$/\1/p' "$CFG_FILE" 2>/dev/null | head -n1 | tr -d '\r')"
	info "日志目录   : ${log_dir:-/var/log/gopanel}"
	if [ -f "$(unit_file)" ]; then
		svc_state="$(systemctl is-active "${SERVICE_NAME}.service" 2>/dev/null || echo 未知)"
		svc_enabled="$(systemctl is-enabled "${SERVICE_NAME}.service" 2>/dev/null || echo 未知)"
		info "服务       : ${SERVICE_NAME}.service（${svc_state} / 开机自启 ${svc_enabled}）"
	else
		info "服务       : 未注册 systemd 服务（可执行 ${TARGET} -install 注册）"
	fi
	if [ -L "$LINK_NAME" ]; then
		info "命令软链   : ${LINK_NAME} -> $(readlink "$LINK_NAME")"
	else
		info "命令软链   : 未创建"
	fi
}

# panel_tls 面板是否 HTTPS 直出：显式 tls_enable = false 视为关闭；
# 显式 true 或**未写该键**（主程序默认开启）均视为开启。
panel_tls() {
	if grep -qE '^[[:space:]]*tls_enable[[:space:]]*=[[:space:]]*false[[:space:]]*$' "$CFG_FILE" 2>/dev/null; then
		return 1
	fi
	return 0
}

# panel_proto 访问协议头（打印地址与 CA 提示用）。
panel_proto() {
	if panel_tls; then echo https; else echo http; fi
}

# panel_port 面板监听端口：配置文件 server.port 优先，缺失用内置默认值 12395。
# 只认「独立一行、形如 port = 12395」的写法（install.sh 生成的就是这条），
# 不做完整 TOML 解析——这里是安装脚本的最后一行输出，不该为它引入依赖。
panel_port() {
	local port
	port="$(sed -n 's/^[[:space:]]*port[[:space:]]*=[[:space:]]*\([0-9]\{1,5\}\).*/\1/p' "$CFG_FILE" 2>/dev/null | head -n1)"
	case "$port" in
		''|*[!0-9]*) echo 12395 ;;
		*) [ "$port" -ge 1 ] && [ "$port" -le 65535 ] && echo "$port" || echo 12395 ;;
	esac
}

# site_url 显式站点地址（域名 / 反代部署）：GOPANEL_BASE_URL 环境变量优先，
# 其次配置文件 server.site_url。反代场景下网卡 IP 拼出的地址一律不通，
# 给出它们只会误导，故命中时只打印这一条。
site_url() {
	local site
	site="${GOPANEL_BASE_URL:-}"
	if [ -z "$site" ]; then
		site="$(sed -n 's/^[[:space:]]*site_url[[:space:]]*=[[:space:]]*"\(.*\)"[[:space:]]*$/\1/p' "$CFG_FILE" 2>/dev/null | head -n1 | tr -d '\r')"
	fi
	printf '%s' "$site"
}

# print_access_urls 打印面板访问地址：遍历本机所有非回环网卡的 IPv4，
# 逐个拼成可直接粘贴的完整 URL（多网卡机器不必再猜该用哪个 IP），
# 回环地址单列一条（SSH 端口转发 / 本机反代场景用）。
#
# 与主程序 -install 的输出同源、同一份逻辑（internal/netaddr）：
# 脚本侧只在 print_summary 里为「--no-start / 未注册服务」形态补齐。
print_access_urls() {
	local port site ip ips
	port="$(panel_port)"
	site="$(site_url)"
	if [ -n "$site" ]; then
		info "访问面板   : ${site}（首次访问按向导初始化管理员）"
		return 0
	fi
	# 只看 IPv4：`ip -4` 在部分精简发行版上仍会输出 IPv6 行，再按形态过滤一次（排除 fe80:: 这类链路本地地址）
	ips="$(ip -o -4 addr show 2>/dev/null \
		| awk '{ split($4, a, "/"); if ($2 == "lo" || a[1] !~ /^[0-9]+[.][0-9]+[.][0-9]+[.][0-9]+$/) next; print $2" "a[1] }' \
		| sort -k1,1 -k2,2 | awk '{ print $2 }' | tr '\n' ' ')"
	if [ -z "$ips" ]; then
		# 无 ip 命令 / 无可用网卡：回环地址兜底，至少给出一条能粘贴的地址
		info "访问面板   : $(panel_proto)://127.0.0.1:${port}（首次访问按向导初始化管理员）"
		return 0
	fi
	local proto
	proto="$(panel_proto)"
	info "访问面板   :"
	# ⚠️ 不要写成 `[ -n "$ip" ] && info ...` 的短路形式：
	# 空行会让整条命令返回 1，在脚本的 set -e 下直接中断输出（安装其实已成功）。
	for ip in $ips; do
		info "  ${proto}://${ip}:${port}"
	done
	info "  ${proto}://127.0.0.1:${port}"
	if [ "$proto" = "https" ]; then
		info "  （HTTPS 由自建 CA 签发：浏览器首次访问提示不受信任属预期，将 ${INSTALL_DIR}/data/tls/ca.crt 导入系统/浏览器信任后消除；证书可在面板「系统设置 → HTTPS」切换）"
	else
		info "  （首次访问按向导初始化管理员；域名 / 反代部署请用 GOPANEL_BASE_URL 指定站点地址）"
	fi
}
if [ "$VERSION" = "latest" ]; then
	# CNB Release 下载地址**不支持 latest 别名**（实测 /-/releases/download/latest/* 404），
	# 默认 latest 时解析仓库最新正式 tag（vX.Y.Z）：
	#   git ls-remote --tags 优先；无 git 客户端时走 smart-HTTP info/refs 端点
	#   （取法与 gvt install.sh 一致）。
	# 仓库尚无正式 tag 时解析失败 → 明确报错并提示可用版本（当前唯一发布版本为 dev）。
	REPO_GIT_URL() {
		case "$SOURCE" in
			cnb) echo "${CNB_HOST}/${CNB_REPO_PATH}.git" ;;
			gitee) echo "${GITEE_HOST}/${GITEE_REPO_PATH}.git" ;;
		esac
	}
	resolve_latest_tag() {
		_tag=""
		if command -v git >/dev/null 2>&1; then
			_tag="$(git ls-remote --tags "$(REPO_GIT_URL)" 2>/dev/null \
				| grep -oE 'refs/tags/v[0-9]+\.[0-9]+\.[0-9]+$' \
				| sed -E 's#.*refs/tags/##' | sort -V | tail -1)"
		fi
		if [ -z "$_tag" ]; then
			_tag="$(curl -fsSL --connect-timeout 15 "$(REPO_GIT_URL)/info/refs?service=git-upload-pack" 2>/dev/null \
				| grep -aoE 'refs/tags/v[0-9]+\.[0-9]+\.[0-9]+' \
				| sed -E 's#.*refs/tags/##' | sort -V | tail -1)"
		fi
		if [ -n "$_tag" ]; then echo "$_tag"; return 0; fi
		return 1
	}
	if LATEST_TAG="$(resolve_latest_tag)"; then
		VERSION="$LATEST_TAG"
		info "已解析最新正式版本：${VERSION}"
	else
		error "仓库还没有已发布的正式版本（暂无 v* tag Release），无法解析 latest"
		error "请显式指定版本：-v dev（开发版，master 每次 push 构建）或 -v vX.Y.Z（已发布 tag）"
		exit 1
	fi
fi
PKG_URL="$(base_url)/${VERSION}/${PKG_NAME}"
SUMS_URL="$(base_url)/${VERSION}/${SUMS_NAME}"

info "架构        : ${ARCH}（$(uname -m)）"
info "版本        : ${VERSION}"
info "下载链接    : ${PKG_URL}"
info "安装目录    : ${INSTALL_DIR}"
info "监听端口    : ${PANEL_PORT}$([ "$PANEL_PORT_SET" = "1" ] && echo '（显式指定）' || echo '（默认）')"
if [ "$DRY_RUN" = "1" ]; then
	info "[dry-run] 将执行：下载 ${PKG_NAME} → SHA256 校验 → 解压 → chmod +x ${TARGET}"
	info "[dry-run] 校验文件：${SUMS_URL}"
	if [ "$DO_INSTALL" = "1" ]; then
		info "[dry-run] 将调用 ${TARGET} -install（主程序 glsm 注册 systemd 服务并启动）"
	fi
	info "[dry-run] 将创建命令软链：${LINK_NAME} -> ${TARGET}"
	exit 0
fi

# ---------- 5. 下载、校验并解压 ----------
command -v curl > /dev/null 2>&1 || { error "缺少 curl，请先安装：apt install curl / yum install curl"; exit 1; }
command -v tar > /dev/null 2>&1 || { error "缺少 tar，请先安装：apt install tar / yum install tar"; exit 1; }
mkdir -p "$INSTALL_DIR"
# 解压暂存目录：与安装目录同一父级，保证 mv 是「同文件系统重命名」（原子且不跨盘拷贝）
WORK_DIR="$(mktemp -d "${INSTALL_DIR}/.gopanel-install.XXXXXX")" \
	|| { error "无法在 ${INSTALL_DIR} 下创建临时目录"; exit 1; }
cleanup() { rm -rf "$WORK_DIR"; }
trap cleanup EXIT

PKG_FILE="${WORK_DIR}/${PKG_NAME}"

download() { # download <url> <output>
	curl -fL --connect-timeout 20 --retry 3 --retry-delay 2 -o "$2" "$1"
}

info "开始下载…"
if ! download "$PKG_URL" "$PKG_FILE"; then
	error "下载失败：${PKG_URL}"
	error "请确认该版本已发布对应架构的二进制压缩包（发布流水线会上传 Release 附件）"
	exit 1
fi

# SHA256 校验（fail-closed：取不到校验清单 / 清单缺条目 / 缺少校验工具一律中止安装，
# 与面板内升级下载口径一致，避免「校验悄悄被跳过」）
if command -v sha256sum >/dev/null 2>&1 || command -v openssl >/dev/null 2>&1; then
	SUMS_FILE="${WORK_DIR}/${SUMS_NAME}"
	if download "$SUMS_URL" "$SUMS_FILE" 2>/dev/null; then
		EXPECTED="$(awk -v n="$PKG_NAME" '$2 == n { print $1 }' "$SUMS_FILE" | head -1)"
		if [ -z "$EXPECTED" ]; then
			# SHA256SUMS 行序兼容：文件名可能带 ./ 前缀或缺失（平台差异）
			EXPECTED="$(awk -v n="$PKG_NAME" '$2 == "./" n || $2 ~ /(^|\/)'"$PKG_NAME"'$/ { print $1 }' "$SUMS_FILE" | head -1)"
		fi
		if [ -z "$EXPECTED" ]; then
			error "SHA256SUMS 中未找到 ${PKG_NAME} 条目，无法校验升级包完整性，已中止安装"
			error "请确认该版本发布产物是否完整，或稍后重试"
			exit 1
		fi
		if command -v sha256sum >/dev/null 2>&1; then
			ACTUAL="$(sha256sum "$PKG_FILE" | awk '{ print $1 }')"
		else
			ACTUAL="$(openssl dgst -sha256 -r "$PKG_FILE" | awk '{ print $1 }')"
		fi
		if [ "$ACTUAL" != "$EXPECTED" ]; then
			error "SHA256 校验失败：期望 ${EXPECTED}，实际 ${ACTUAL}"
			error "下载可能被篡改或损坏，已中止安装（可删除后重试）"
			exit 1
		fi
		info "SHA256 校验通过（${ACTUAL:0:16}…）"
	else
		error "SHA256SUMS 下载失败，无法校验升级包完整性，已中止安装"
		error "该 tag 应随发布产物一并提供 ${SUMS_NAME}；请稍后重试"
		exit 1
	fi
else
	error "缺少 sha256sum / openssl，无法校验升级包完整性，已中止安装"
	error "请先安装 coreutils 或 openssl 后重试"
	exit 1
fi

info "解压 ${PKG_NAME}…"
# ⚠️ 只解出包内的裸二进制：包顶层就是 GoPanel-linux-<arch>，不带目录前缀。
#    直接解到暂存目录，再作为整体 mv 到 TARGET。
if ! tar -xzf "$PKG_FILE" -C "$WORK_DIR"; then
	error "解压失败：${PKG_FILE}（文件可能损坏，可删除后重试）"
	exit 1
fi
EXTRACTED="${WORK_DIR}/${BIN_NAME}"
if [ ! -f "$EXTRACTED" ]; then
	error "压缩包内未找到 ${BIN_NAME}（包内容与架构不匹配？）"
	exit 1
fi
chmod +x "$EXTRACTED"
mv -f "$EXTRACTED" "$TARGET"

# relabel_binary 把主程序标记为 SELinux 标准可执行文件类型 bin_t。
# 背景：安装包先解到临时目录再 mv 到安装目录，mv 是 rename，会保留临时目录的
# SELinux 上下文（实测为 unlabeled_t）；管理员 shell（unconfined_t）能直接运行，
# 但 systemd（init_t）会因 execute 被 AVC 拒绝而报 203/EXEC，且 unit 日志里
# 看不到具体 errno。只有 getenforce 存在且非 Disabled 时才处理。
relabel_binary() {
	local target="$1" mode label
	command -v restorecon >/dev/null 2>&1 || return 0
	mode=$(getenforce 2>/dev/null || true)
	case "$mode" in
		Enforcing|Permissive) ;;
		*) return 0 ;;
	esac
	# 持久化规则：升级 / 重装 / 手动 restorecon -R 之后仍能保持 bin_t。
	# 已存在同名规则时 -a 会失败，回退 -m 更新；两者都失败也不阻断安装。
	if command -v semanage >/dev/null 2>&1; then
		if ! semanage fcontext -a -t bin_t "$target" >/dev/null 2>&1; then
			semanage fcontext -m -t bin_t "$target" >/dev/null 2>&1 || true
		fi
	fi
	restorecon -v "$target" >/dev/null 2>&1 || true
	label=$(ls -Z "$target" 2>/dev/null | awk '{print $1}')
	case "$label" in
		*:bin_t:*) return 0 ;;
	esac
	# semanage 不可用 / 策略里没有 /opt 规则时的立即生效兜底
	if command -v chcon >/dev/null 2>&1 && chcon -t bin_t "$target" >/dev/null 2>&1; then
		info "已修正 ${target} 的 SELinux 标签为 bin_t"
		return 0
	fi
	warn "无法把 ${target} 标记为 bin_t（当前标签 ${label:-未知}）；SELinux 开启时服务可能报 203/EXEC"
}
relabel_binary "$TARGET"
info "已安装：${TARGET}"

# ---------- 5.5 初始化运行时目录与默认配置（默认 sqlite，无需外部数据库） ----------
# 安装目录结构：
#   /opt/gopanel/
#     ├── GoPanel                 # 二进制（内嵌前端 SPA）
#     └── data/                   # 运行期数据（sqlite db、证书、上传等）
# 配置文件（数据库等）：/etc/gopanel/config.toml（不存在则按 sqlite 默认生成，
# sqlite 数据文件写绝对路径，不受工作目录影响；
# /etc 不可写时回退安装目录 config/，主程序按「/etc/gopanel 优先」解析）
CFG_DIR="/etc/gopanel"
CFG_FILE="${CFG_DIR}/config.toml"
FALLBACK_CFG_DIR="${INSTALL_DIR}/config"
if ! mkdir -p "$CFG_DIR" 2>/dev/null; then
    warn "无法创建 ${CFG_DIR}（需要 root），配置回退到安装目录：${FALLBACK_CFG_DIR}"
    mkdir -p "$FALLBACK_CFG_DIR"
    CFG_DIR="$FALLBACK_CFG_DIR"
    CFG_FILE="${CFG_DIR}/config.toml"
fi
mkdir -p "${INSTALL_DIR}/data"

# apply_port_to_config 把监听端口落进配置文件 [server].port。
# 仅在显式指定 -p/--port 时调用（PANEL_PORT_SET=1）：
#   - [server] 段已有 port 键 → 原位更新数值（保留行内注释，不新增重复键）；
#   - 有 [server] 段但无 port 键 → 段头后补一行；
#   - 没有 [server] 段 → 文件末尾追加该段。
# 未显式指定时绝不触碰已有配置（沿用「保留已有配置」原则）。
apply_port_to_config() {
	local cfg="$1"
	if grep -qE '^[[:space:]]*\[server\]' "$cfg" 2>/dev/null; then
		local in_server
		in_server="$(sed -n '/^[[:space:]]*\[server\]/,/^[[:space:]]*\[/p' "$cfg" 2>/dev/null)"
		if printf '%s' "$in_server" | grep -qE '^[[:space:]]*port[[:space:]]*='; then
			sed -i "/^[[:space:]]*\[server\]/,/^[[:space:]]*\[/ s/^\([[:space:]]*port[[:space:]]*=[[:space:]]*\)[0-9]\{1,5\}/\1${PANEL_PORT}/" "$cfg"
		else
			sed -i "/^[[:space:]]*\[server\]/a\\port = ${PANEL_PORT}" "$cfg"
		fi
	else
		printf '\n[server]\nport = %s\n' "$PANEL_PORT" >> "$cfg"
	fi
	info "监听端口已写入配置：port = ${PANEL_PORT}（${cfg}）"
}

# apply_install_dir_to_config 把本次安装目录落到顶层 install_dir 键：
#   - 已有 install_dir → 原位更新（重装换了 -d 时跟着变）；
#   - 没有该键 → 插到第一个 [section] 之前（保持顶层键位置）；
#   - 文件里没有任何段 → 追加到末尾。
# 主程序启动时按该键切换工作目录，所有 data/... 相对路径都以此为准，
# 因此从任意目录执行 gopanel 都读写同一份数据。
apply_install_dir_to_config() {
	local cfg="$1" escaped section_line
	escaped=$(printf '%s' "$INSTALL_DIR" | sed 's/[\\&|]/\\&/g')
	if grep -qE '^[[:space:]]*install_dir[[:space:]]*=' "$cfg" 2>/dev/null; then
		sed -i "s|^[[:space:]]*install_dir[[:space:]]*=.*|install_dir = \"${escaped}\"|" "$cfg"
	else
		section_line=$(grep -nE '^[[:space:]]*\[' "$cfg" 2>/dev/null | head -1 | cut -d: -f1)
		if [ -n "$section_line" ]; then
			sed -i "${section_line}i install_dir = \"${escaped}\"\n" "$cfg"
		else
			printf '\ninstall_dir = "%s"\n' "$INSTALL_DIR" >> "$cfg"
		fi
	fi
	info "安装目录已写入配置：install_dir = ${INSTALL_DIR}（${cfg}）"
}

if [ ! -f "$CFG_FILE" ]; then
	# 数据文件写绝对路径：sqlite 的相对路径相对「工作目录」解析，
	# systemd 服务有 WorkingDirectory 兜底，但手动在任意目录执行
	# gopanel -se 等排障命令时会读错位置（SQLITE_CANTOPEN）
	DB_FILE="${INSTALL_DIR}/data/gopanel.db"
	cat > "$CFG_FILE" <<EOF
# GoPanel 安装配置（由 install.sh 生成）
# 取值优先级：环境变量 > 命令行参数 > 本文件 > 内置默认值
# （例外：端口为 显式传参 > 环境变量 > 本文件，命令行 -p/--port 用于临时调试）

# 应用安装目录：所有 data/... 相对路径的基准，主程序启动时自动切到该目录
install_dir = "${INSTALL_DIR}"

[server]
port = ${PANEL_PORT}         # 监听端口（默认 12395，可由 install.sh -p/--port 指定）
# HTTPS 直出（新装默认开启）：首次启动自动生成自建 CA 并签发服务端证书，
# 证书源可在后台「系统设置 → HTTPS」切换为自定义证书；不需要 HTTPS 时改为 false
tls_enable = true
# HTTPS 下会话 Cookie 仅经加密通道传输
cookie_secure = true

[db]
# 默认 sqlite，数据文件在安装目录 data/gopanel.db（绝对路径，不受工作目录影响）
# 如需改用 mysql / postgres，改为对应类型并填写 user/password/host/database
type = "sqlite"
database = "${DB_FILE}"
prefix = ""
debug = false

[db.options]
charset = "utf8mb4"

[sys]
env = "prod"
EOF
	info "已生成默认配置（sqlite，数据文件 ${DB_FILE}，HTTPS 默认开启，监听端口 ${PANEL_PORT}）：${CFG_FILE}"
else
	info "保留已有配置：${CFG_FILE}"
	# 安装目录是本次安装的客观事实：重装换了 -d 必须同步更新，否则主程序
	# 会切到旧目录读写数据。其余业务配置保持不变。
	apply_install_dir_to_config "$CFG_FILE"
	# 升级/重装改端口：仅在用户显式指定 -p/--port 时覆盖旧端口；
	# 未显式指定时保持「保留已有配置」原则，绝不改写
	if [ "$PANEL_PORT_SET" = "1" ]; then
		apply_port_to_config "$CFG_FILE"
	fi
	# 旧配置没有 tls_enable 键时提示：新版本主程序对该键默认**开启**（HTTPS 强制默认），
	# 升级后原本的 HTTP 部署会切到 HTTPS——需要保持 HTTP 的必须显式写 false。
	# 刻意不在脚本侧改写用户配置文件：改哪个方向（开 / 关）都是用户的显式决定。
	if ! grep -qE '^[[:space:]]*tls_enable[[:space:]]*=' "$CFG_FILE" 2>/dev/null; then
		warn "当前配置未显式配置 HTTPS：升级后的主程序默认启用 HTTPS（首次启动自动生成自建 CA 证书）"
		info "浏览器首次访问将提示证书不受信任（导入 ${INSTALL_DIR}/data/tls/ca.crt 后消除）"
		info "如需保持 HTTP：在 ${CFG_FILE} 的 [server] 段加入以下两行，然后 gopanel -service restart"
		info "  tls_enable = false"
		info "  cookie_secure = false"
		info "（主节点启用 HTTPS 后，子节点「本机接入」的主节点地址需同步改为 https://）"
	fi
fi

# ---------- 6. 注册 systemd 服务（默认动作，由主程序内置 glsm 完成） ----------
# 服务注册 / 启动 / 卸载 / 启停全部由主程序 -install / -uninstall / -service
# 承担（基于 cnb.cool/liuyi178/library/glsm，unit 名 gopanel.service，
# WorkingDirectory=安装目录）；root 与 systemd 环境校验由主程序完成，
# 非 Linux root 时主程序会明确报错，脚本只负责把安装好的二进制调起来。
# 端口透传：显式指定 -p/--port 时向主程序传 -p=<端口>，使本次安装的防火墙
# 放行与访问地址打印取到正确端口（主程序参数优先级：CLI > 环境变量）；
# 未显式指定时不传，端口由 config.toml（可能已 apply_port_to_config 更新）
# 与环境变量照常决定——避免把未显式要求的 12395 强行盖掉已有自定义端口。
PORT_ARG=()
if [ "$PANEL_PORT_SET" = "1" ]; then
	PORT_ARG=(-p="$PANEL_PORT")
fi
if [ "$DO_INSTALL" = "1" ]; then
	info "调用主程序注册并启动 systemd 服务…"
	if ! "$TARGET" -install ${PORT_ARG[@]+"${PORT_ARG[@]}"}; then
		error "服务注册失败（详见上方输出）"
		error "可改用前台运行：cd ${INSTALL_DIR} && ./GoPanel"
		exit 1
	fi
	make_link
	print_summary
	exit 0
fi

# ---------- 7. --no-start 仅安装，或透传参数交主程序执行 ----------
if [ "$NO_START" = "1" ] && [ ${#APP_ARGS[@]} -eq 0 ]; then
	info "已跳过启动（--no-start）；如需注册为系统服务请去掉 --no-start 重跑（或加 -install）"
	make_link
	print_summary
	exit 0
fi

make_link

# 工作目录切到安装目录：缺省配置源为 /etc/gopanel/config.toml（存在才读取），
# 生成的配置里 sqlite 已是绝对路径；运行期数据（data/）均落在安装目录内
cd "$INSTALL_DIR"
info "执行：cd ${INSTALL_DIR} && ./GoPanel ${APP_ARGS[*]}"
exec "./GoPanel" "${APP_ARGS[@]}"
