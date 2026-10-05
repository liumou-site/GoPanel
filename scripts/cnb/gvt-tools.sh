#!/usr/bin/env bash
# ============================================================
#  gvt 检查工具链安装（golangci-lint / goimports / gosec / govulncheck）
#
#  诉求（ISSUE #29）：CI 里这四项一直打印
#    「跳过：golangci-lint 未安装，请执行 go install ...」
#  等于**开着检查开关却没有检查**——.gvt/hook/backend/backend.toml 里
#  它们的 enabled 都是 true，跳过的原因只是环境里没有二进制。
#  本脚本负责「让环境里有」，把跳过变成真跑。
#
#  ── 版本从哪来：钉死在本文件，不跟 @latest ────────────────────
#  镜像里必须可复现：`@latest` 会把「今天能过、明天换一版就红」的不确定性
#  引进来，而且工具编译要联网（构建节点未必通外网）。所以：
#    · 默认版本写在下方的 GVT_TOOL_*_VERSION（可用同名环境变量覆盖）；
#    · 优先用**工具链镜像里已带的二进制**（golangci-lint / gosec 官方镜像
#      已随包提供），省一次 go install；装了才用 go install 兜底。
#  ⚠️ 换版本时同步改 scripts/cnb/check-dev-multistage.sh 的断言
#     （它按包路径钉这几个模块），否则 CI 与本地又不同源。
#
#  ── 为什么用 go install 而不是 apk/curl 下载 ─────────────────
#  · 工具都是 Go 程序，`go install pkg@version` 一条命令搞定，不引入
#    curl/wget/tar 这些镜像里未必有的依赖；
#  · CGO_ENABLED=0 → 静态二进制，可被 golang / node 两种 alpine 容器共用
#    （与 gvt 本体的做法一致，见 gvt-hook-check.sh 的同名注释）。
#  ⚠️ golangci-lint v2 的模块路径多了 /v2，装错包名会得到
#     `package ... is not a main package` 之类的费解报错。
#
#  ── 被谁调用 ────────────────────────────────────────────────
#    scripts/cnb/gvt-hook-check.sh（CI 的 gvt 规范检查流水线）
#  该脚本负责「在哪个容器里跑、PATH 怎么给」，本脚本只管「怎么装、装到哪」。
#
#  ── ⚠️ 安装时的校验库：不能依赖 sum.golang.google.cn（回归 cnb-q54-1k46c8d7v）──
#  2026-10-06 构建 cnb-q54-1k46c8d7v 判红现场（gvt 规范检查线，最后的收尾工步）：
#    go: golang.org/x/vuln/cmd/govulncheck@v1.8.0: golang.org/x/vuln@v1.8.0:
#      verifying module: golang.org/x/vuln@v1.8.0:
#      Get "https://sum.golang.google.cn/lookup/golang.org/x/vuln@v1.8.0":
#        dial tcp 180.163.151.171:443: i/o timeout
#  三个工具（golangci-lint / goimports / gosec）都装成了，卡在**最后一个**
#  govulncheck 上，于是 92s 的成果全丢、整条流水线判红。
#
#  为什么会走 sum.golang.google.cn：mirror-env.sh 把 GOSUMDB 指到了
#  sum.golang.google.cn（本意是绕开被墙的 sum.golang.org）—— 这是**单点**，
#  它的 IP 一旦不通，所有 go 下载立刻全挂。而 GOPROXY 是**多级逗号列表**
#  （goproxy.cn,direct），主源故障时还能回退，两者抗故障能力不对等。
#
#  修复：安装时**显式把校验库指到 goproxy.cn**（与 GOPROXY 主源同一个站，
#  由七牛同时提供模块与校验，国内可达性最好）。go 的默认行为是
#  `GOSUMDB=<name> <GOSUMDB 的 URL>`，把 GOSUMDB 写成完整的 `name <url>`
#  形式即可换掉那个死掉的域名：
#    GOSUMDB="sum.golang.org https://goproxy.cn/sumdb/sum.golang.org"
#
#  ── ⚠️⚠️ 分隔符必须是**空格**，不能用 `+`（回归 cnb-1nc-1k46hps6p）──
#  2026-10-06 构建 cnb-1nc-1k46hps6p 判红现场（还是 gvt 规范检查线）：
#    go: golang.org/x/vuln/cmd/govulncheck@v1.8.0: golang.org/x/vuln@v1.8.0:
#      verifying module: invalid GOSUMDB: malformed verifier id
#  「网络问题」变成了「语法问题」——上一版修复为了「值里不出现空格、免得
#  docker -e / 少加引号时被拆成两个词」，自作主张把分隔符写成 `+`：
#    GOSUMDB="sum.golang.google.cn+https://goproxy.cn/sumdb/sum.golang.org"
#  但 Go 根本不认 `+` 作分隔符。看 cmd/go/internal/modfetch/sumdb.go：
#    gosumdb := cfg.GOSUMDB
#    key := strings.Fields(gosumdb)        // ← 只按**空白**切分
#    if k := knownGOSUMDB[key[0]]; k != "" { key[0] = k }
#    vkey, err := note.NewVerifier(key[0]) // ← key[0] 得是合法 verifier key
#  整串被当成**一个** field（`Fields` 按空白切，`+` 不切），于是
#  key[0] = "sum.golang.google.cn+https://goproxy.cn/..."，
#  既不在 knownGOSUMDB 里，也不是 verifier key → NewVerifier 报
#  `malformed verifier id`。**不联网就会失败**，跟源通不通完全无关。
#
#  结论：官方只认 `<name> <url>`（空白分隔）这一种两段式。
#  dbname 还必须写成 `sum.golang.org`（即 knownGOSUMDB 的键）：写
#  `sum.golang.google.cn` 虽然也命中别名映射（Go 源码里对此有专门特判），
#  但 alias 会被改写成 `sum.golang.org https://sum.golang.google.cn` ——
#  把 URL 又指回那个会超时的域名，等于白改。故 name 直接用 `sum.golang.org`，
#  校验请求走 goproxy.cn（与 mirror-env.sh 的 GOSUMDB_MIRROR 完全同值）。
#  ⚠️ 值里含空格，故引用处**必须加引号**：`GOSUMDB="$GVT_TOOLS_GOSUMDB"`，
#     以及 docker 侧 `-e GOSUMDB="$GOSUMDB"`。本仓各处均已用双引号。
#  ⚠️ 仅覆盖**本脚本的安装动作**：gvt 跑检查时的环境由 gvt-hook-check.sh
#     的 -e GOSUMDB 决定，那是另一层口径，本脚本不动它。
#  ⚠️ 这是「备用地址」而非「关闭校验」：GONOSUMDB / GOFLAGS=-mod=mod 之类
#     会顺手把供应链校验一起关掉，本项目不接受（门禁的意义就在于此）。
#
#  ── 可覆盖的环境变量 ────────────────────────────────────────
#    GVT_TOOLS=        逗号分隔，只装其中几个（排障用）
#    GVT_TOOLS_GOSUMDB    覆盖安装时用的校验库（默认见上方，指到 GOPROXY 主源）
#    GVT_TOOL_DIR      gvt 与各检查工具共用的安装目录（必须已在 PATH 上）
#    GVT_TOOL_*_VERSION  覆盖单个工具的版本（见下方默认值）
#    GVT_TOOLS_DRY_RUN=1  只打印将执行的命令
# ============================================================
set -eu

log() { printf '[gvt-tools] %s\n' "$*"; }
warn() { printf '[gvt-tools] ⚠️  %s\n' "$*" >&2; }
die() {
	printf '[gvt-tools] ❌ %s\n' "$*" >&2
	exit 1
}

# 国内镜像加速（Go 模块下载必须走 goproxy.cn，否则节点侧极易超时）
_here="$(cd "$(dirname "$0")" && pwd)"
if [ -f "$_here/mirror-env.sh" ]; then
	CNB_MIRROR_QUIET=1
	export CNB_MIRROR_QUIET
	# shellcheck disable=SC1091
	. "$_here/mirror-env.sh"
fi

# ------------------------------------------------------------
# 工具清单：名称 | 模块路径@版本
#
#  顺序即安装顺序；golangci-lint 最大（编译约 1~2 分钟），放在最前，
#  失败时尽早暴露，不浪费后面几个的安装时间。
# ------------------------------------------------------------
GOLANGCI_LINT_VERSION="${GVT_TOOL_GOLANGCI_LINT_VERSION:-v2.14.0}"
GOIMPORTS_VERSION="${GVT_TOOL_GOIMPORTS_VERSION:-v0.51.0}"
GOSEC_VERSION="${GVT_TOOL_GOSEC_VERSION:-v2.29.0}"
GOVULNCHECK_VERSION="${GVT_TOOL_GOVULNCHECK_VERSION:-v1.8.0}"

TOOL_NAMES="golangci-lint goimports gosec govulncheck"

# 安装时用的校验库：`<name> <url>` 两段式，**空格分隔**（不是 `+`）。
#  · name 用 `sum.golang.org`：它是 knownGOSUMDB 的键，签名身份即官方 sumdb
#    （校验策略不变，只是换个可达的入口去取记录）。**不能写
#    `sum.golang.google.cn`** —— 那是别名，Go 会把它改写成
#    `sum.golang.org https://sum.golang.google.cn`，URL 又被指回会超时的域名；
#  · url 指到 goproxy.cn 的 sumdb 反代 —— 与 GOPROXY 主源同一个站，
#    国内可达性最好，且不再依赖 sum.golang.google.cn 那个单点 IP。
#  排障时可覆盖：GVT_TOOLS_GOSUMDB="sum.golang.org"（回到官方库）等。
#  ⚠️ 覆盖时同样必须是 `<name> <url>` 或裸 `<name>`：写成 `name+url` 会
#     直接报 `invalid GOSUMDB: malformed verifier id`（见文件头 cnb-1nc-1k46hps6p）。
GVT_TOOLS_GOSUMDB="${GVT_TOOLS_GOSUMDB:-sum.golang.org https://goproxy.cn/sumdb/sum.golang.org}"
export GVT_TOOLS_GOSUMDB

pkg_of() {
	case "$1" in
	golangci-lint) printf '%s' "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$GOLANGCI_LINT_VERSION" ;;
	goimports) printf '%s' "golang.org/x/tools/cmd/goimports@$GOIMPORTS_VERSION" ;;
	gosec) printf '%s' "github.com/securego/gosec/v2/cmd/gosec@$GOSEC_VERSION" ;;
	govulncheck) printf '%s' "golang.org/x/vuln/cmd/govulncheck@$GOVULNCHECK_VERSION" ;;
	*) die "未知工具：$1" ;;
	esac
}

# 已装且可用 → 复用。只做「能跑」这一条判定：
# 精确比对版本需要各自解析 `--version` 的输出格式（四家都不一样），
# 收益却只是省一次 go install；而本目录是共享缓存，跨构建本来就复用。
installed() {
	command -v "$1" >/dev/null 2>&1
}

# ------------------------------------------------------------
# 安装目录：必须已在 PATH 上（调用方负责，见文件头「被谁调用」）
# ------------------------------------------------------------
[ -n "${GVT_TOOL_DIR:-}" ] || die "未设置 GVT_TOOL_DIR（调用方必须给出 gvt 与检查工具共用的安装目录）"
mkdir -p "$GVT_TOOL_DIR"

INSTALLED_LIST=""
FAILED_LIST=""

for _t in $TOOL_NAMES; do
	# GVT_TOOLS 白名单（排障时只装某几个）
	if [ -n "${GVT_TOOLS:-}" ]; then
		case ",$(printf '%s' "$GVT_TOOLS" | tr -d ' ')," in
		*",$_t,"*) ;;
		*) continue ;;
		esac
	fi
	_pkg="$(pkg_of "$_t")"
	if installed "$_t"; then
		_where="$(command -v "$_t")"
		log "复用已安装的 $_t（$_where）"
		INSTALLED_LIST="$INSTALLED_LIST $_t"
		continue
	fi
	if [ "${GVT_TOOLS_DRY_RUN:-0}" = "1" ]; then
		log "[dry-run] go install $_pkg（GOBIN=$GVT_TOOL_DIR）"
		continue
	fi
	log "---- 安装 $_t（$_pkg）----"
	# 校验库显式指到 GOPROXY 的主源（goproxy.cn）：sum.golang.google.cn 单点
	# 不可达时（cnb-q54-1k46c8d7v）会让「校验已下好的包」变成致命错误，
	# 哪怕模块本身早就从 goproxy.cn 拉完了。见文件头「安装时的校验库」。
	if GOBIN="$GVT_TOOL_DIR" CGO_ENABLED=0 GOSUMDB="$GVT_TOOLS_GOSUMDB" go install "$_pkg"; then
		if installed "$_t"; then
			INSTALLED_LIST="$INSTALLED_LIST $_t"
			log "✅ $_t 就绪（$GVT_TOOL_DIR/$_t）"
		else
			FAILED_LIST="$FAILED_LIST $_t"
			warn "$_t 安装后未在 PATH 上找到（GOBIN=$GVT_TOOL_DIR，PATH=$PATH）"
		fi
	else
		FAILED_LIST="$FAILED_LIST $_t"
		warn "$_t 安装失败（$_pkg）"
		# 网络类失败（校验库/代理超时）与「代码问题」的处置完全不同：
		# 前者重试或换源即可，后者得改包名/版本。这里把生效中的源打出来，
		# 省掉一轮「到底走的哪个源」的猜测（cnb-q54-1k46c8d7v 现场就只有
		# 一句 dial tcp ... i/o timeout，看不出是 sumdb 还是 proxy）。
		warn "  当前源：GOPROXY=${GOPROXY:-<未设置>} GOSUMDB=${GOSUMDB:-<未设置>}"
		warn "  本次安装用：GOSUMDB=$GVT_TOOLS_GOSUMDB（可用同名变量覆盖）"
	fi
done

printf '\n[gvt-tools] ================= 汇总 =================\n'
printf '[gvt-tools] 可用：%s\n' "${INSTALLED_LIST# }"
if [ -n "$FAILED_LIST" ]; then
	printf '[gvt-tools] ❌ 安装失败：%s\n' "${FAILED_LIST# }" >&2
	# 为什么这里直接失败、而不是「装不上就让它继续被跳过」：
	# 门禁的 .gvt 配置里这些检查是 enabled 的，装不上等于**静默降级为不检查**，
	# 正是 ISSUE #29 要修的病。修不了环境就该红，让人看见。
	printf '[gvt-tools]    这些检查在 .gvt/hook/ 里是启用的，缺工具会被 gvt 静默跳过；\n' >&2
	printf '[gvt-tools]    装不上等于「开着开关却不检查」，故此处直接判红。\n' >&2
	exit 1
fi
printf '[gvt-tools] ✅ 检查工具齐备\n'
