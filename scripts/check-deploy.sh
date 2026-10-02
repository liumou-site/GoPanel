#!/bin/sh
# ============================================================
#  gopanel 部署自检脚本（二进制宿主机安装）
#
#  用途：一键确认「请求能否到达面板」以及「面板有没有日志」。
#  面板以单个二进制直接运行在宿主机上（必须 root），前端页面由
#  面板自身提供，不再存在前后端分离的容器部署形态。
#
#  用法：
#    sh scripts/check-deploy.sh                 # 默认面板端口 12395
#    PANEL_PORT=8080 sh scripts/check-deploy.sh
#    sh scripts/check-deploy.sh --logs          # 额外打印面板最近日志
# ============================================================
set -u

PANEL_PORT="${PANEL_PORT:-12395}"
PANEL_HOST="${PANEL_HOST:-127.0.0.1}"
PANEL_BIN="${PANEL_BIN:-GoPanel}"

fail_count=0
ok() { printf '  [OK]   %s\n' "$1"; }
fail() { printf '  [FAIL] %s\n' "$1"; fail_count=$((fail_count + 1)); }
info() { printf '  [INFO] %s\n' "$1"; }

echo "== 1. 面板直连自检 =="
url="http://${PANEL_HOST}:${PANEL_PORT}/api/auth/entry"
code=$(curl -s -o /dev/null -m 5 -w '%{http_code}' "$url" 2>/dev/null)
code="${code:-000}"
case "$code" in *[!0-9]*|'') code=000 ;; esac
case "$code" in
200) ok "面板接口可访问：$url（HTTP 200）" ;;
000) fail "无法连接面板 $url，面板未启动 / 端口未监听 / 防火墙未放行" ;;
404) info "面板返回 404：若已启用安全入口则属正常（直接访问端口会显示引导页，按页面提示执行 ./GoPanel -se 查看 / ./GoPanel -sr 重置）；否则检查接口路由" ;;
302) info "面板返回 302（正常，通常为未登录跳转）：$url" ;;
*) fail "面板返回 HTTP $code：$url" ;;
esac

echo "== 2. 进程状态 =="
if command -v pgrep >/dev/null 2>&1 && pgrep -x "$PANEL_BIN" >/dev/null 2>&1; then
	ok "$PANEL_BIN 进程运行中"
else
	fail "未检测到 $PANEL_BIN 进程（请确认面板已启动且进程名未被修改）"
fi

echo "== 3. 面板日志自检 =="
if [ "${1:-}" = "--logs" ]; then
	info "请查看面板日志输出位置：GOPANEL_LOG_OUTPUT=stdout 时日志在进程终端；否则在配置的日志文件中"
fi
info "常见定位方式：journalctl -u gopanel -f（systemd 部署）或直接查看启动终端输出"

echo
if [ "$fail_count" -eq 0 ]; then
	echo "== 自检通过：请求链路与进程状态均正常 =="
	exit 0
fi
echo "== 自检发现 $fail_count 处问题，请按上面 [FAIL] 提示排查 =="
echo "   常见原因："
echo "     - 面板未启动或端口未监听（./GoPanel 启动后确认端口）"
echo "     - 数据库未连通（面板启动日志「数据库尚未就绪」），接口返回 500"
echo "     - 已启用安全入口：直接访问 / 或 /login 会返回 404 并显示引导页（不含随机路径），按页面提示执行 ./GoPanel -se 查看 / ./GoPanel -sr 重置"
echo "     - 非 root 运行导致权限不足（面板要求以 root 运行）"
exit 1
