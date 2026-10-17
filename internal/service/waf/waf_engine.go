// waf_engine.go coraza-nginx 引擎检测与安装。
//
// coraza-nginx 是 Coraza 官方 nginx 连接器：nginx 动态模块（.so，load_module
// 加载）+ libcoraza（Go 编译的共享库，运行时 dlopen）。引擎安装涉及本机构建
// （nginx 源码 + coraza-nginx + Go toolchain + gcc），仅支持 Linux 原生部署；
// 面板落盘安装脚本并后台执行，逐步输出日志。
package waf

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/gcsexec"
)

// engineVersionFile 引擎版本记录文件。
func engineVersionFile() string { return filepath.Join(dataDir(), `engine.version`) }

// nginxConfCandidates nginx 主配置文件候选路径（用于 load_module 探测）。
func nginxConfCandidates() []string {
	return []string{
		`/etc/nginx/nginx.conf`,
		`/usr/local/nginx/conf/nginx.conf`,
		`/usr/local/openresty/nginx/conf/nginx.conf`,
		`/opt/nginx/conf/nginx.conf`,
	}
}

// DetectEngine 检测 coraza-nginx 引擎是否已安装并加载。
// 返回（已安装, 版本, Web 服务类型）；服务类型取本机存在的 nginx/openresty。
func (s *Service) DetectEngine() (installed bool, version string, kind string) {
	bin := nginxBinary()
	if bin == `` {
		return false, ``, ``
	}
	kind = `nginx`
	if strings.Contains(bin, `openresty`) {
		kind = `openresty`
	}
	// 1) 主配置已注入 load_module（动态模块加载）
	for _, conf := range nginxConfCandidates() {
		if data, err := os.ReadFile(conf); err == nil {
			if strings.Contains(string(data), `coraza`) {
				installed = true
				break
			}
		}
	}
	// 2) 版本记录（安装脚本写入）
	if data, err := os.ReadFile(engineVersionFile()); err == nil {
		version = strings.TrimSpace(string(data))
	}
	return installed, version, kind
}

// installScriptPath 安装脚本落盘路径。
func installScriptPath() string { return filepath.Join(dataDir(), `install-engine.sh`) }

// InstallEngine 落盘并执行引擎安装脚本（Linux 原生 nginx / openresty）。
// 返回脚本输出日志；Windows / 容器部署目标不支持（报错说明）。
func (s *Service) InstallEngine() (string, error) {
	if gcsexec.LookPath(`nginx`) == `` && gcsexec.LookPath(`/usr/sbin/nginx`) == `` {
		return ``, errInvalid(`未检测到本机 nginx/openresty：引擎安装仅支持 Linux 原生 Web 服务部署`)
	}
	if err := ensureDirs(); err != nil {
		return ``, err
	}
	script := buildEngineScript()
	path := installScriptPath()
	if err := os.WriteFile(path, []byte(script), 0o750); err != nil {
		return ``, err
	}
	res := gcsexec.RunScript(600, gcsexec.ScriptSpec{Script: script})
	output := strings.TrimSpace(res.Output)
	if res.Err != nil {
		return output, fmt.Errorf(`引擎安装失败（详见日志）：%s`, res.Err)
	}
	_ = os.WriteFile(engineVersionFile(), []byte(`coraza-nginx (nginx dynamic module)`+"\n"), 0o640)
	return output, nil
}

// buildEngineScript 渲染引擎安装脚本（bash）。
//
// 构建链路：下载 coraza-nginx → 构建 libcoraza 共享库与头文件 → 下载与
// 本机 nginx 同版本的源码 → configure --with-compat --add-dynamic-module →
// make modules → 安装 .so 与 libcoraza → 注入 nginx.conf load_module →
// nginx -t 并重载。各步骤失败即中止并保留日志便于排查。
func buildEngineScript() string {
	var sb strings.Builder
	sb.WriteString(`#!/usr/bin/env bash
# GoPanel WAF 引擎安装（coraza-nginx + libcoraza），由面板生成
set -euo pipefail
echo "==> 检测构建环境"
command -v go >/dev/null || { echo "缺少 Go toolchain（需 Go 1.22+）"; exit 1; }
command -v gcc >/dev/null || { echo "缺少 gcc（libcoraza 需要 CGO）"; exit 1; }
NGINX_BIN=$(command -v nginx || echo /usr/sbin/nginx)
[ -x "$NGINX_BIN" ] || { echo "未检测到 nginx"; exit 1; }
NGINX_VERSION=$($NGINX_BIN -v 2>&1 | grep -oE 'nginx/[0-9.]+' | cut -d/ -f2)
[ -n "$NGINX_VERSION" ] || { echo "无法识别 nginx 版本"; exit 1; }
echo "    nginx: $NGINX_VERSION ($NGINX_BIN)"

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
echo "==> 下载 coraza-nginx"
git clone --depth 1 https://github.com/corazawaf/coraza-nginx.git "$TMP/coraza-nginx" || { echo "下载 coraza-nginx 失败"; exit 1; }

echo "==> 构建 libcoraza（CGO 共享库）"
(cd "$TMP/coraza-nginx/coraza" && go build -buildmode=c-shared -o /usr/local/lib/libcoraza.so .) || { echo "libcoraza 构建失败"; exit 1; }
cp "$TMP/coraza-nginx/coraza/coraza.h" /usr/local/include/ 2>/dev/null || true

echo "==> 下载 nginx $NGINX_VERSION 源码"
curl -fsSL "https://nginx.org/download/nginx-$NGINX_VERSION.tar.gz" | tar xz -C "$TMP" || { echo "nginx 源码下载失败"; exit 1; }

echo "==> 编译 coraza-nginx 动态模块"
MODULES_DIR=$($NGINX_BIN -V 2>&1 | grep -oE -- '--modules-path=[^ ]+' | cut -d= -f2 || true)
[ -n "$MODULES_DIR" ] || MODULES_DIR=/etc/nginx/modules
mkdir -p "$MODULES_DIR"
(cd "$TMP/nginx-$NGINX_VERSION" \
  && ./configure --with-compat --add-dynamic-module="$TMP/coraza-nginx" --modules-path="$MODULES_DIR" \
  && make modules) || { echo "模块编译失败"; exit 1; }
cp "$TMP/nginx-$NGINX_VERSION/objs/ngx_http_coraza_module.so" "$MODULES_DIR/"

echo "==> 注入 load_module"
NGINX_CONF=${NGINX_CONF:-/etc/nginx/nginx.conf}
grep -q 'coraza' "$NGINX_CONF" 2>/dev/null || sed -i "1i load_module $MODULES_DIR/ngx_http_coraza_module.so;" "$NGINX_CONF"

echo "==> 校验并重载"
"$NGINX_BIN" -t || { echo "nginx 配置校验失败"; exit 1; }
"$NGINX_BIN" -s reload || systemctl reload nginx 2>/dev/null || true
echo "==> coraza-nginx 安装完成"
`)
	return sb.String()
}
