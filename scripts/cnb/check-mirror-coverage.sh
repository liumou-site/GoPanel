#!/usr/bin/env bash
# ============================================================
#  Dockerfile 国内镜像加速覆盖自检
#
#  目的（用户诉求：检查所有 Dockerfile，确保系统源 / npm / go 等
#  都完成国内镜像加速配置）：
#    纯 grep 把「三类下载动作必须先挂国内镜像」钉住，逐文件逐 stage 检查，
#    防止后续改动（改基础镜像、加 RUN 层、复制粘贴新 Dockerfile）把加速配置
#    悄悄漏掉 —— 这类遗漏不会在静态检查里报错，只会在构建时以「网络超时」的
#    形式暴露，排查成本高（历史同类回归：ISSUE #159 基础镜像缺失、
#    cnb-iog-1k2u79k4r pnpm 源缺失）。
#
#  ── 2026-09-22（ISSUE #204）加固：从「只看变量出现」到「真的被用上」──────
#  老版本只断言「本 stage 出现过 NPM_REGISTRY / GOPROXY / sed /etc/apk/repositories」
#  这几行**变量声明**，于是下面这些**静默失效**的写法全都能拿到绿灯：
#    · `ENV npm_config_registry=${NPM_REGISTRY}` 写了，但 npm ci 行是
#      `RUN npm ci`，构建命令没带 `--registry` —— 一旦 npm 不认该环境变量
#      （或容器里已有 .npmrc 指向官方源、或收窄成 registry.npmjs.org），
#      依赖会**逐个按 lockfile 里的 resolved 地址**去拉，加速形同虚设；
#    · `ENV GOPROXY=...` 只写在别的 stage，本 stage 的 `RUN go build` 直连
#      proxy.golang.org；变量写错名字（GOPROXY_MIRROR 之类）也不会被发现；
#    · 用了 Debian/Ubuntu 底座（apt-get）或 pip install，仓库根本没有对应检查项；
#    · `apk update && apk add x && apk add y` 只有第一段之前配了源。
#  本次把检查项扩成 7 条（见下），并且**逐条给出可执行的修复指引**。
#
#  检查项（每个 Dockerfile 的每个 stage 内，逐条判定）：
#    1. apk：`RUN apk add/update` 之前，本 stage 必须出现过
#       `/etc/apk/repositories` 的 sed 替换（系统源加速）；
#    2. npm：`RUN npm ci/install` 之前，本 stage 必须出现过
#       `npm_config_registry` / `NPM_REGISTRY`（npm 加速）；
#    2.5 npm 生效面（ISSUE #204 新增）：`RUN npm ci|install` **必须**带
#       `--registry=`（或同 stage 写出 .npmrc / 用 `npm_config_registry` 前缀形式），
#       否则「变量声明」这层壳可能根本没被 npm 读到；
#    2.6 `.npmrc` 落盘（ISSUE #204 新增）：凡有 `RUN npm ci` 的 Dockerfile，
#       必须有一处把 registry 写进 `.npmrc`（幂等追加），覆盖 npm 子进程 /
#       镜像内其它工具读 .npmrc 的场景；
#    3. go：`RUN go mod download/go install/go build` 之前，本 stage 必须出现过
#       `GOPROXY`（Go module 加速）；
#    3.5 apt（ISSUE #204 新增）：`RUN apt-get install/update` 之前，本 stage 必须
#       出现过 `/etc/apt/sources.list` 的替换（仓库出现过 apt 系底座即适用）；
#    4. pip（ISSUE #204 新增）：`RUN pip install` 之前，本 stage 必须出现过
#       `PIP_INDEX_URL` / `-i https://`（PyPI 加速）；
#    5. 反例：可执行行里不得直接出现官方源域名
#       （dl-cdn.alpinelinux.org / registry.npmjs.org / proxy.golang.org /
#        dl.google.com）—— 注释与 sed 的替换目标不算。
#
#  ── 另外：Dockerfile 隐式引用的宿主机侧下载 ──────────────────────────
#  历史上工具链镜像（docker/dev/Dockerfile.lint）的构建上下文不含仓库根，
#  由 .cnb/checks.yml 临时拼出。2026-10-06（ISSUE #38）起门禁改用 gvt 官方
#  检查镜像，该自建工具链已删除 —— 仓库内暂无 Dockerfile，本脚本识别「无对象」
#  后直接通过；`mirror-env.sh` 的接入断言（下方）仍对 .cnb/checks.yml 生效。
#
#  用法：bash scripts/cnb/check-mirror-coverage.sh
#  退出码：0 = 全部覆盖；1 = 存在缺失（打印文件名 + 行号）
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

fail=0
ok() { printf '[check-mirror-coverage] ✅ %s\n' "$1"; }
warn() { printf '[check-mirror-coverage] ⚠️  %s\n' "$1"; }
bad() {
	printf '[check-mirror-coverage] ❌ %s\n' "$1" >&2
	fail=1
}

FILES=$(
	find . -type f \( -name 'Dockerfile' -o -name 'Dockerfile.*' -o -name '*.Dockerfile' \) \
		-not -path './.git/*' -not -path '*/node_modules/*' -not -path './store/*' \
		| sort
)
#  2026-10-06（ISSUE #38）：门禁改用 gvt 官方检查镜像后，仓库内已无任何
#  Dockerfile（自建工具链镜像 docker/dev/Dockerfile.lint 已删除）。
#  没有 Dockerfile 就没有「构建期下载加速」可查 —— 打印说明后通过。
[ -n "$FILES" ] || {
	ok '仓库内无 Dockerfile（改用 gvt 官方检查镜像，工具链 Dockerfile 已删除）'
	exit 0
}

# ------------------------------------------------------------
#  逐 stage 检查（awk 实现）
#    · 每遇 `FROM` 重置本 stage 的标记位（ARG/ENV 不跨 stage 继承）；
#    · 遇对应的镜像配置行记「已配」；
#    · 遇下载动作行时校验，未配则打印 `<类型> <文件>:<行号> <该行>`。
#  说明：
#    · npm 的「生效面」（--registry= / .npmrc）单独在 awk 之外按文件判定，
#      因为它允许出现在任意 stage（同一 Dockerfile 里配一次即可）；
#    · 反例扫描（RAW）跳过 sed 的替换目标行，避免把 `sed -i ... |registry.npmjs.org|`
#      这种加速写法误判成直连。
# ------------------------------------------------------------
scan_file() { # scan_file <文件>
	awk -v F="$1" '
      function reset() { seen_apk=0; seen_npm=0; seen_go=0; seen_apt=0; seen_pip=0; }
      BEGIN { reset() }
      /^[[:space:]]*#/ { next }
      /^[[:space:]]*FROM[[:space:]]/ { reset(); next }
      # 配置出现即标记
      /\/etc\/apk\/repositories/ { seen_apk=1 }
      /npm_config_registry|NPM_REGISTRY|--registry[[:space:]]*=/ { seen_npm=1 }
      /GOPROXY|GOSUMDB/ { seen_go=1 }
      /\/etc\/apt\/sources\.list|sources\.list\.d/ { seen_apt=1 }
      /PIP_INDEX_URL|pip[[:space:]]+install[^|]*(-i|--index-url)[[:space:]]+https?:\/\// { seen_pip=1 }
      # 下载动作：校验
      /^[[:space:]]*RUN[[:space:]].*apk[[:space:]]+(add|update)/ {
        if (!seen_apk) printf "APK  %s:%d  %s\n", F, NR, $0
      }
      /^[[:space:]]*RUN[[:space:]].*npm[[:space:]]+(ci|install)/ {
        if (!seen_npm) printf "NPM  %s:%d  %s\n", F, NR, $0
      }
      /^[[:space:]]*RUN[[:space:]].*go[[:space:]]+(mod[[:space:]]+download|install|build)/ {
        if (!seen_go) printf "GO   %s:%d  %s\n", F, NR, $0
      }
      /^[[:space:]]*RUN[[:space:]].*apt(-get)?[[:space:]]+(update|install)/ {
        if (!seen_apt) printf "APT  %s:%d  %s\n", F, NR, $0
      }
      /^[[:space:]]*RUN[[:space:]].*pip[3]?[[:space:]]+install/ {
        if (!seen_pip) printf "PIP  %s:%d  %s\n", F, NR, $0
      }
      # 反例：可执行行直连官方源（注释已在上面 next 掉）
      /^[[:space:]]*RUN[[:space:]].*(dl-cdn\.alpinelinux\.org|registry\.npmjs\.org|proxy\.golang\.org|dl\.google\.com)/ {
        line=$0
        # sed 的替换目标（`sed -i "s|官方源|镜像源|g"`）属**加速写法**，不算直连
        if (line !~ /sed[[:space:]]+-i/) printf "RAW  %s:%d  %s\n", F, NR, $0
      }
    ' "$1"
}

# 按类型给出「怎么修」的指引：报错后直接照着改，不用翻文档
fix_hint() { # fix_hint <类型>
	case "$1" in
	APK) echo '     修复：本 stage 内、任何 apk add/update 之前加
       ARG ALPINE_MIRROR=mirrors.tuna.tsinghua.edu.cn
       RUN if [ -n "${ALPINE_MIRROR}" ]; then sed -i "s|dl-cdn.alpinelinux.org|${ALPINE_MIRROR}|g" /etc/apk/repositories; fi' ;;
	NPM) echo '     修复：本 stage 内声明 ARG NPM_REGISTRY=https://registry.npmmirror.com
       并 ENV npm_config_registry=${NPM_REGISTRY}（必须在 npm ci 之前）' ;;
	NPMFLAG) echo '     修复：把 `RUN npm ci` 写成
       RUN npm ci --registry="${NPM_REGISTRY}" --no-audit --no-fund（或同 stage 写出 .npmrc）
       —— 只声明 ENV 而不显式传 --registry，命令侧一旦不吃该变量就静默回退官方源' ;;
	NPMRC) echo '     修复：在 npm ci 之前把源写进 .npmrc（幂等追加），例如
       RUN printf "registry=%s\\nfetch-timeout=600000\\nfetch-retries=5\\n" "${NPM_REGISTRY}" >> /root/.npmrc
       —— 覆盖 npm 子进程、以及镜像内其它读 .npmrc 的工具' ;;
	GO) echo '     修复：本 stage 内声明 ARG GOPROXY=https://goproxy.cn,direct 与
       ARG GOSUMDB="sum.golang.org https://goproxy.cn/sumdb/sum.golang.org"，
       并 ENV GOPROXY / GOSUMDB（必须在 go build 之前）
       ⚠️ GOSUMDB 必须带 URL（不要只写主机名），否则校验会走第二个域名的 DNS，
          与 GOPROXY 是否可用无关地单独超时（ISSUE #35）' ;;
	APT) echo '     修复：本 stage 内、任何 apt-get 之前替换 /etc/apt/sources.list（如 mirrors.ustc.edu.cn），
       或改用 alpine 底座 + ALPINE_MIRROR' ;;
	PIP) echo '     修复：pip install 加 `-i ${PIP_INDEX_URL:-https://pypi.tuna.tsinghua.edu.cn/simple}`' ;;
	RAW) echo '     修复：把官方源换成本仓库统一的国内镜像（见 .cnb/env.yml 的 .env-cn）' ;;
	esac
}

for f in $FILES; do
	out="$(scan_file "$f")"

	# ---- npm 生效面：npm ci/install 行是否显式带注册源 ----
	npm_lines="$(grep -nE '^[[:space:]]*RUN[[:space:]].*npm[[:space:]]+(ci|install)' "$f" 2>/dev/null || true)"
	if [ -n "$npm_lines" ]; then
		if printf '%s\n' "$npm_lines" | grep -qE 'npm_config_registry=|--registry[[:space:]]*='; then
			ok "$f: npm ci/install 显式带注册源（--registry / npm_config_registry 前缀）"
		else
			bad "$f: npm ci/install 行未显式带注册源（只有 ENV 声明不算生效）"
			fix_hint NPMFLAG | while IFS= read -r _l; do printf '%s\n' "$_l" >&2; done
			printf '%s\n' "$npm_lines" | while IFS= read -r _l; do printf '     %s\n' "$_l" >&2; done
			fail=1
		fi
		# ---- .npmrc 落盘：同一 Dockerfile 里出现过一次即可 ----
		if grep -qE '\.npmrc' "$f"; then
			ok "$f: 有 .npmrc 落盘（npm 子进程 / 其它工具也能读到镜像源）"
		else
			bad "$f: 有 npm ci 但没有任何 .npmrc 落盘 —— 命令侧一旦不吃环境变量就静默回退官方源"
			fix_hint NPMRC | while IFS= read -r _l; do printf '%s\n' "$_l" >&2; done
			fail=1
		fi
	fi

	if [ -z "$out" ]; then
		ok "$f: apk/npm/go 加速覆盖完整"
	else
		printf '%s\n' "$out" | while IFS= read -r line; do
			kind="${line%% *}"
			rest="${line#*  }"
			case "$kind" in
			APK) bad "${rest} —— apk 安装前未替换 /etc/apk/repositories（系统源未加速）" ;;
			NPM) bad "${rest} —— npm 安装前未配置 NPM_REGISTRY/npm_config_registry" ;;
			GO) bad "${rest} —— go 下载前未配置 GOPROXY" ;;
			APT) bad "${rest} —— apt 安装前未替换 /etc/apt/sources.list（系统源未加速）" ;;
			PIP) bad "${rest} —— pip 安装前未配置 PIP_INDEX_URL / -i 国内源" ;;
			RAW) bad "${rest} —— 可执行行直连官方源（应用国内镜像）" ;;
			esac
			fix_hint "$kind" | while IFS= read -r _l; do printf '%s\n' "$_l" >&2; done
		done
		fail=1
	fi
done

# ------------------------------------------------------------
#  宿主机侧：.cnb/checks.yml 里的 npm/pnpm 安装源（ISSUE #204）
#  checks.yml 的 stage 内会 npm ci / pnpm install（lint-frontend；门禁改用
#  gvt 官方镜像后仍在镜像内跑 npm ci），源只来自 mirror-env.sh 与显式
#  --registry，所以这里断言：出现 npm/pnpm 安装动作时，必须先 sourced mirror-env.sh。
# ------------------------------------------------------------
if [ -f .cnb/checks.yml ]; then
	_ck_first_npm="$(grep -nE '^[[:space:]]*(npm|pnpm)[[:space:]]+(ci|install)' .cnb/checks.yml | head -1 | cut -d: -f1 || true)"
	_ck_mirror="$(grep -n 'mirror-env.sh' .cnb/checks.yml | head -1 | cut -d: -f1 || true)"
	if [ -z "$_ck_first_npm" ]; then
		ok '.cnb/checks.yml 无 npm/pnpm 安装动作（无需断言镜像源顺序）'
	elif [ -n "$_ck_mirror" ] && [ "$_ck_mirror" -lt "$_ck_first_npm" ]; then
		ok ".cnb/checks.yml 在首个 npm/pnpm 安装动作（第 $_ck_first_npm 行）之前就 sourced mirror-env.sh（第 $_ck_mirror 行）"
	else
		bad ".cnb/checks.yml 的 npm/pnpm 安装动作（第 ${_ck_first_npm:-?} 行）之前未 sourced mirror-env.sh —— 宿主机会直连 registry.npmjs.org"
		fail=1
	fi
else
	warn '.cnb/checks.yml 不存在，跳过宿主机侧镜像源顺序断言'
fi

# ------------------------------------------------------------
#  GOSUMDB 必须带校验 URL（ISSUE #35，2026-10-05）
#
#  为什么单列一条（这是一次真实构建失败的根因，不是洁癖）：
#    Go 的模块校验库地址有两种写法：
#      · 只写主机名 —— Go 去那个域名自寻校验库；
#      · `<dbname> <url>` —— 校验请求走给定 URL。
#    历史上只写了主机名 `sum.golang.google.cn`。那个域名是国内 CDN，按网络
#    解析到不同 IP，构建节点恰好吃到 180.163.151.171，握手超时：
#        verifying module: Get "https://sum.golang.google.cn/lookup/...":
#            dial tcp 180.163.151.171:443: i/o timeout
#    govulncheck 装不上 → 检查环境装配失败 → 整条 gvt-hook 流水线失败。
#    （2026-10-06 ISSUE #38 起工具链由 gvt 官方检查镜像提供，此坑对镜像构建同样成立。）
#    要害是「校验通道成了与 GOPROXY 无关的单点」：GOPROXY 明明通，校验照样挂。
#
#  规则：唯一的**取值来源**是 scripts/cnb/mirror-env.sh 的 GOSUMDB_MIRROR，
#    它必须带 URL；其余文件只做「透传 / 引用」，因此本检查只看两件事：
#      ① 仓库里**不得再出现**只写主机名的旧值 sum.golang.google.cn；
#      ② mirror-env.sh 的 GOSUMDB_MIRROR 默认值里必须有 https:// URL。
#    这样既钉住根因，又不靠 grep 猜各处千奇百怪的赋值写法。
# ------------------------------------------------------------
_gosumdb_src='scripts/cnb/mirror-env.sh'

# ① 旧值（只写主机名）不得回潮 —— 全仓扫（排除 .git 与本文档自身的举例）
#
#  ⚠️ 只认「当成取值在用的那一行」，不能见到域名就判红（2026-10-06）：
#     上游的 ⑤.8/⑤.9 断言与各种排障提示里，会**引用**这个域名作为反例
#     （`bad "... sum.golang.google.cn 不通即整条红"`、注释里的 `举例：`），
#     早期的裸 grep 于是把「提醒别人的话」判成了「自己又犯错」——
#     红灯指向一行说明文字，真正的坏值反而被淹没。
#     故收窄为：行里出现 `sum.golang.google.cn`，且该行是**赋值或 -e/--build-arg
#     传入**（含 GOSUMDB/GOPROXY/SUMDB 等变量名或用等号赋值），才算回潮。
#     注释行本就排除；纯粹出现在引号文本里的引用不再误伤。
_scan_old_gosumdb() {
	grep -rn 'sum\.golang\.google\.cn' . \
		--exclude-dir=.git --exclude-dir=node_modules \
		--exclude=CHANGELOG.md --exclude=check-mirror-coverage.sh 2>/dev/null \
		| grep -v '^[^:]*:[0-9]*:[[:space:]]*#' \
		| grep -E 'GOSUMDB[[:space:]]*=|--build-arg[[:space:]]+GOSUMDB|^[^:]*:[0-9]*:[[:space:]]*[A-Za-z_]*SUMDB[A-Za-z_]*[[:space:]]*='
}

if _scan_old_gosumdb | grep -q .; then
	bad '仓库出现旧值 sum.golang.google.cn（只写主机名的 GOSUMDB）—— 校验会走第二个域名，可能单独超时'
	_scan_old_gosumdb | sed 's/^/     /' >&2
	cat >&2 <<'HINT'
     修复：GOSUMDB 写成 `<dbname> <url>`，URL 复用 GOPROXY 的主机：
       GOSUMDB="sum.golang.org https://goproxy.cn/sumdb/sum.golang.org"
     ⚠️ 分隔符必须是**空格**：写 `name+url` 会报
       `invalid GOSUMDB: malformed verifier id`（Go 只按空白切分，见 cnb-1nc-1k46hps6p）
HINT
	fail=1
else
	ok '仓库无旧的 GOSUMDB 主机名写法（sum.golang.google.cn）'
fi

# ② 唯一取值来源必须带 URL
if [ -f "$_gosumdb_src" ]; then
	_line="$(grep -nE 'GOSUMDB_MIRROR[[:space:]]*:=' "$_gosumdb_src" | head -1 || true)"
	if [ -z "$_line" ]; then
		bad "$_gosumdb_src 未定义 GOSUMDB_MIRROR（唯一取值来源缺失）"
		fail=1
	elif printf '%s' "$_line" | grep -qE 'https?://'; then
		ok "$_gosumdb_src: GOSUMDB_MIRROR 带校验 URL（校验与 GOPROXY 同主机）"
	else
		bad "$_gosumdb_src: GOSUMDB_MIRROR 只有主机名，未指定校验 URL"
		printf '     %s\n' "$_line" >&2
		fail=1
	fi
else
	bad "缺少 $_gosumdb_src（GOSUMDB 唯一取值来源）"
	fail=1
fi

if [ "$fail" -eq 0 ]; then
	echo '[check-mirror-coverage] ✅ 全部 Dockerfile 国内镜像加速覆盖完整'
else
	echo '[check-mirror-coverage] ❌ 存在未完成国内镜像加速配置的 Dockerfile' >&2
	exit 1
fi
