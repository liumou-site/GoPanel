#!/bin/sh
# ============================================================
#  gopanel 部署自检脚本（前后端分离 / 单体部署通用）
#
#  用途：一键确认「请求能否到达后端」以及「后端有没有日志」，
#  定位前后端分离部署时最常见的两类问题：
#    1. 前端能打开、接口全 404/502（代理指向错误、端口不通、安全入口未放行）
#    2. 后端容器没有任何日志（日志只写文件 / 日志级别过高 / 容器没起来）
#
#  用法：
#    sh scripts/check-deploy.sh                 # 默认 后端12395、前端12396
#    BACKEND_PORT=8080 FRONTEND_PORT=8081 sh scripts/check-deploy.sh
#    sh scripts/check-deploy.sh --logs          # 额外打印后端容器最近日志
# ============================================================
set -u

BACKEND_PORT="${BACKEND_PORT:-12395}"
FRONTEND_PORT="${FRONTEND_PORT:-12396}"
BACKEND_CONTAINER="${BACKEND_CONTAINER:-gopanel-backend}"
FRONTEND_CONTAINER="${FRONTEND_CONTAINER:-gopanel-frontend}"
BACKEND_HOST="${BACKEND_HOST:-127.0.0.1}"
FRONTEND_HOST="${FRONTEND_HOST:-127.0.0.1}"

fail_count=0
ok() { printf '  [OK]   %s\n' "$1"; }
fail() { printf '  [FAIL] %s\n' "$1"; fail_count=$((fail_count + 1)); }
info() { printf '  [INFO] %s\n' "$1"; }

echo "== 1. 后端直连自检（不经前端代理） =="
url="http://${BACKEND_HOST}:${BACKEND_PORT}/api/auth/entry"
code=$(curl -s -o /dev/null -m 5 -w '%{http_code}' "$url" 2>/dev/null)
code="${code:-000}"
case "$code" in *[!0-9]*|'') code=000 ;; esac
case "$code" in
200) ok "后端接口可访问：$url（HTTP 200）" ;;
000) fail "无法连接后端 $url，后端未启动 / 端口未监听 / 防火墙未放行" ;;
404) info "后端返回 404：若已启用安全入口则属正常（直接访问端口会显示引导页，按页面提示执行 ./GoPanel -se 查看 / ./GoPanel -sr 重置）；否则检查接口路由与 /api 前缀转发" ;;
302) info "后端返回 302（正常，通常为未登录跳转）：$url" ;;
*) fail "后端返回 HTTP $code：$url" ;;
esac

echo "== 2. 前端代理自检（前端 -> 后端 /api 反代） =="
furl="http://${FRONTEND_HOST}:${FRONTEND_PORT}/api/auth/entry"
fcode=$(curl -s -o /dev/null -m 5 -w '%{http_code}' "$furl" 2>/dev/null)
fcode="${fcode:-000}"
case "$fcode" in *[!0-9]*|'') fcode=000 ;; esac
case "$fcode" in
200|302) ok "前端 /api 反代可用：$furl（HTTP $fcode）" ;;
000) fail "无法连接前端 $furl，前端容器未启动 / 端口未监听" ;;
*) fail "前端 /api 反代异常（HTTP $fcode）：检查 frontend 容器 BACKEND_URL 是否指向后端" ;;
esac

echo "== 3. 容器状态 =="
if command -v docker >/dev/null 2>&1; then
	for name in "$BACKEND_CONTAINER" "$FRONTEND_CONTAINER"; do
		state=$(docker inspect -f '{{.State.Status}}' "$name" 2>/dev/null || echo missing)
		if [ "$state" = "running" ]; then
			ok "$name 运行中"
		else
			fail "$name 状态异常：$state（docker logs $name 查看原因）"
		fi
	done
else
	info "未检测到 docker 命令，跳过容器状态检查"
fi

echo "== 4. 后端日志自检 =="
if command -v docker >/dev/null 2>&1; then
	if docker ps --format '{{.Names}}' 2>/dev/null | grep -q "^${BACKEND_CONTAINER}$"; then
		self_check=$(docker logs --tail 200 "$BACKEND_CONTAINER" 2>&1 | grep -c '服务启动自检')
		access_log=$(docker logs --tail 200 "$BACKEND_CONTAINER" 2>&1 | grep -c 'HTTP访问')
		if [ "$self_check" -gt 0 ]; then
			ok "存在「服务启动自检」日志（端口 / 配置路径 / 数据库状态已输出）"
		else
			fail "未见「服务启动自检」日志：可能日志只写文件，请设置 GOPANEL_LOG_OUTPUT=stdout 或 all"
		fi
		if [ "$access_log" -gt 0 ]; then
			ok "存在「HTTP访问」日志（请求已到达后端）"
		else
			info "暂无「HTTP访问」日志：触发一次访问后再执行本脚本即可确认请求链路"
		fi
		[ "${1:-}" = "--logs" ] && docker logs --tail 50 "$BACKEND_CONTAINER" 2>&1
	else
		fail "后端容器 $BACKEND_CONTAINER 未运行，无法读取日志"
	fi
else
	info "未检测到 docker 命令，跳过日志检查"
fi

echo
if [ "$fail_count" -eq 0 ]; then
	echo "== 自检通过：请求链路与日志输出均正常 =="
	exit 0
fi
echo "== 自检发现 $fail_count 处问题，请按上面 [FAIL] 提示排查 =="
echo "   常见原因："
echo "     - 前端 BACKEND_URL 指向错误的后端地址 / 端口"
echo "     - 数据库未连通（后端启动日志「数据库尚未就绪」），接口返回 500"
echo "     - 已启用安全入口：直接访问 / 或 /login 会返回 404 并显示引导页（不含随机路径），按页面提示执行 ./GoPanel -se 查看 / ./GoPanel -sr 重置"
echo "     - 后端日志只写文件，容器终端看不到（设置 GOPANEL_LOG_OUTPUT=stdout）"
exit 1
