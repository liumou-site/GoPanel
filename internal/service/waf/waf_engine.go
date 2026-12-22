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

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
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
// 返回（已安装, 版本, Web 服务类型）；先查原生形态（宿主机主配置），
// 再查容器形态（容器内主配置），原生优先与既有行为一致。
func (s *Service) DetectEngine() (installed bool, version string, kind string) {
	version = s.engineVersion()
	// 1) 原生形态：主配置已注入 load_module（动态模块加载）
	if bin := nginxBinary(); strings.Compare(bin, ``) != 0 {
		kind = `nginx`
		if strings.Contains(bin, `openresty`) {
			kind = `openresty`
		}
		for _, conf := range nginxConfCandidates() {
			if data, err := os.ReadFile(conf); err == nil { // #nosec G304 -- conf 来自 nginxConfCandidates() 固定候选清单，不含用户输入
				if strings.Contains(string(data), `coraza`) {
					return true, version, kind
				}
			}
		}
		return false, version, kind
	}
	// 2) 容器形态：默认容器的主配置含 coraza 即已加载（专用镜像构建期注入）
	t := resolveEngineTarget()
	if t == nil {
		return false, version, ``
	}
	if !detectContainerCoraza(t.container) {
		return false, version, t.kind
	}
	// 版本记录缺省补一条容器形态说明（原生由安装脚本写入）
	if strings.Compare(version, ``) == 0 {
		version = `coraza-nginx（容器镜像内置）`
		_ = os.WriteFile(engineVersionFile(), []byte(version+"\n"), 0o640) // #nosec G306 -- coraza 版本标记文件，不含敏感信息，0640 与 data/waf 其余文件同口径
	}
	return true, version, t.kind
}

// engineVersion 读取引擎版本记录（未安装 / 未记录返回空）。
func (s *Service) engineVersion() string {
	if data, err := os.ReadFile(engineVersionFile()); err == nil {
		return strings.TrimSpace(string(data))
	}
	return ``
}

// EngineRunMode 当前生效目标的运行形态与容器名（状态页展示用）。
// 未检测到任何 Web 服务返回空形态。
func (s *Service) EngineRunMode() (servicemgrdata.RunMode, string) {
	t := resolveEngineTarget()
	if t == nil {
		return ``, ``
	}
	return t.runMode, t.container
}

// installScriptPath 安装脚本落盘路径。
func installScriptPath() string { return filepath.Join(dataDir(), `install-engine.sh`) }

// InstallEngine 落盘并执行引擎安装脚本（Linux 原生 nginx / openresty）；
// 容器形态转为识别 + 引导（见 installEngineInContainer）。
func (s *Service) InstallEngine() (string, error) {
	if err := ensureDirs(); err != nil {
		return ``, err
	}
	if strings.Compare(nginxBinary(), ``) == 0 {
		return s.installEngineInContainer()
	}
	script := buildEngineScript()
	path := installScriptPath()
	if err := os.WriteFile(path, []byte(script), 0o750); err != nil { // #nosec G306 -- 面板生成的安装脚本需保留可执行位，目录 0750 仅 root/同组可达
		return ``, err
	}
	res := gcsexec.RunScript(600, gcsexec.ScriptSpec{Script: script})
	output := strings.TrimSpace(res.Output)
	if res.Err != nil {
		return output, gcsexec.ErrorWithOutput(
			fmt.Errorf(`引擎安装失败（详见任务日志）：%w`, res.Err), output)
	}
	_ = os.WriteFile(engineVersionFile(), []byte(`coraza-nginx (nginx dynamic module)`+"\n"), 0o640) // #nosec G306 -- coraza 版本标记文件，不含敏感信息
	return output, nil
}

// installEngineInContainer 容器形态的引擎接入（识别 + 引导，不编译）。
func (s *Service) installEngineInContainer() (string, error) {
	t := resolveEngineTarget()
	if t == nil {
		return ``, errInvalid(`未检测到 nginx/openresty（原生或容器）：请先安装 Web 服务，或在商店安装 nginx 应用（需自带 coraza 模块的专用镜像）`)
	}
	if detectContainerCoraza(t.container) {
		_ = os.WriteFile(engineVersionFile(), []byte("coraza-nginx（容器镜像内置）\n"), 0o640) // #nosec G306 -- coraza 版本标记文件，不含敏感信息
		return `容器 ` + t.container + ` 已内置 coraza-nginx 模块，无需安装`, nil
	}
	return ``, errInvalid(`容器 ` + t.container + ` 的镜像未内置 coraza-nginx 模块。请改用制品库专用镜像` +
		` docker.cnb.cool/liumou_site/docker/nginx-waf（WAF 专用版，模块已在镜像构建期编译并注入 load_module；` +
		`注意别用同仓库的 nginx-clean，那个是干净的官方同步版、没有模块），` +
		`或改用原生安装由面板自动编译。动态模块与 nginx 版本 ABI 耦合，面板不对运行中的容器注入 .so`)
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
