#!/usr/bin/env bash
# ============================================================
#  CI 工具链与二进制构建自检（ISSUE #138 → 2026-09-30 收敛）
#
#  背景：本仓库 2026-09-30 起**只以二进制交付**，不再制作 / 推送任何
#  Docker 镜像（原 dev-docker-build.sh 与产品 Dockerfile 系列已删除）。
#  流水线里仍保留的容器形态只有两类，都是 CI 内部机制而非交付物：
#    · 门禁工具链镜像 docker/dev/Dockerfile.lint（lint-check 用它跑 go vet，
#      内置 pnpm + 前端依赖，供 lint-frontend 复用）；
#    · build-binaries.sh 借 go / node 的容器（MODE=docker 分支）。
#  因此本自检聚焦三块：
#    A. 门禁引擎解析（scripts/cnb/host-engine.sh）与 .cnb/checks.yml 的接入；
#    B. 门禁工具链镜像 docker/dev/Dockerfile.lint 的多阶段结构
#       （pnpm 阶段、动态库、构建期断言 —— 历史回归点 7.9 ~ 7.13）；
#    C. 二进制构建（build-binaries.sh 原生交叉编译 + 压缩打包 + install.sh）。
#
#  用法：bash scripts/cnb/check-dev-multistage.sh
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

fail=0
ok() { printf '[check-dev-multistage] ✅ %s\n' "$1"; }
bad() {
	printf '[check-dev-multistage] ❌ %s\n' "$1" >&2
	fail=1
}

# ---- A. 门禁引擎解析（ISSUE #163）----
if [ -f scripts/cnb/host-engine.sh ]; then
	ok "存在门禁引擎解析 scripts/cnb/host-engine.sh"
else
	bad "缺少 scripts/cnb/host-engine.sh —— dev 线门禁拿不到引擎（#163 回归）"
fi
for pat in 'cnb_resolve_engine' 'GATE_ENGINE_SET' '/usr/bin/docker' 'info'; do
	if grep -q -- "$pat" scripts/cnb/host-engine.sh; then
		ok "host-engine.sh 保留关键接口：$pat"
	else
		bad "host-engine.sh 缺少关键接口：$pat"
	fi
done
# 反向断言：门禁引擎解析不得再引用已删除的宿主机 nsenter 方案（只看代码行）
if grep -v '^[[:space:]]*#' scripts/cnb/host-engine.sh | grep -qE 'host-docker-env|nsenter|HOST_DOCKER'; then
	bad "host-engine.sh 代码行仍引用已删除的宿主机方案（host-docker-env / nsenter / HOST_DOCKER）"
else
	ok "host-engine.sh 代码行只走节点直连（无 nsenter 残留）"
fi
# 门禁 stage 必须接入 host-engine.sh（lint-check + lint-frontend 各一处）
_cnt_engine_ref="$(grep -c 'scripts/cnb/host-engine.sh' .cnb/checks.yml || true)"
if [ "$_cnt_engine_ref" -ge 2 ]; then
	ok ".cnb/checks.yml 的两处门禁都接入 host-engine.sh（出现 $_cnt_engine_ref 次）"
else
	bad ".cnb/checks.yml 未接入 host-engine.sh（出现 $_cnt_engine_ref 次，应 ≥2 = lint-check + lint-frontend）"
fi
if grep -q 'cnb_resolve_engine' .cnb/checks.yml; then
	ok ".cnb/checks.yml 用 cnb_resolve_engine 解析引擎（不再只看 /var/run/docker.sock）"
else
	bad ".cnb/checks.yml 未调用 cnb_resolve_engine"
fi

# ---- B. 门禁工具链镜像 docker/dev/Dockerfile.lint ----
if [ -f docker/dev/Dockerfile.lint ]; then
	ok "存在门禁工具链镜像 docker/dev/Dockerfile.lint（#163）"
	grep -q 'ARG GOLANG_IMAGE=' docker/dev/Dockerfile.lint \
		&& ok "Dockerfile.lint 走 ARG GOLANG_IMAGE（与 .images-cn.build 同源）" \
		|| bad "Dockerfile.lint 未声明 ARG GOLANG_IMAGE（地址不可由 --build-arg 覆盖）"
	grep -q 'go mod download' docker/dev/Dockerfile.lint \
		&& ok "Dockerfile.lint 预取 Go 依赖（门禁零额外下载）" \
		|| bad "Dockerfile.lint 未预取 Go 依赖（门禁每次都要重新下载）"
	grep -q 'pnpm install' docker/dev/Dockerfile.lint \
		&& ok "Dockerfile.lint 预装前端依赖（供 lint-frontend 复用）" \
		|| bad "Dockerfile.lint 未预装前端依赖（门禁每次都要重新下载）"
	# 7.9 工具链镜像不得依赖 npm（回归构建 cnb-q6s-1k2t2njd3）：
	#   golang:*-alpine 里没有 npm，任何 `npm install -g pnpm` 都会以 exit 127 失败。
	if grep -v '^[[:space:]]*#' docker/dev/Dockerfile.lint | grep -qE '(^|[^a-zA-Z0-9_/.-])npm[[:space:]]+install'; then
		bad "Dockerfile.lint 可执行行依赖 npm —— 基础镜像是 golang:*-alpine，没有 npm（cnb-q6s-1k2t2njd3 红因）"
	else
		ok "Dockerfile.lint 可执行行不使用 npm（golang 镜像无 npm，#163 回归已修）"
	fi
	grep -v '^[[:space:]]*#' docker/dev/Dockerfile.lint | grep -q 'apk add' \
		&& ok "Dockerfile.lint 用 apk 安装 pnpm（独立 alpine 阶段）" \
		|| bad "Dockerfile.lint 未用 apk 安装 pnpm（应走独立 alpine 阶段）"
	# 7.10 apk 不得写死包版本（回归构建 cnb-338-1k2u43apv）
	_pkgs_pin="$(grep -v '^[[:space:]]*#' docker/dev/Dockerfile.lint |
		grep -oE 'apk add[^;|&]*[A-Za-z0-9_.+-]+@[0-9][A-Za-z0-9_.-]*' || true)"
	if [ -n "$_pkgs_pin" ]; then
		bad "Dockerfile.lint 的 apk 安装写死了包版本（apk 侧版本号 = alpine 仓库版本，非 npm 版本；cnb-338 红因）：$(printf '%s' "$_pkgs_pin" | tr '\n' ' ')"
	else
		ok "Dockerfile.lint 的 apk 安装未写死包版本（cnb-338 回归已修）"
	fi
	# 7.11 pnpm 阶段必须用「自带 pnpm 包」的 alpine（回归 cnb-iog-1k2u79k4r）
	if grep -qE '^[[:space:]]*ARG[[:space:]]+PNPM_IMAGE=' docker/dev/Dockerfile.lint; then
		ok "Dockerfile.lint 为 pnpm 阶段单列 ARG PNPM_IMAGE（与运行时底包解耦）"
	else
		bad "Dockerfile.lint 未单列 ARG PNPM_IMAGE —— pnpm 阶段会跟着 ALPINE_IMAGE=3.20 走，而 3.20 没有 pnpm 包（cnb-iog-1k2u79k4r 红因）"
	fi
	grep -qE '^[[:space:]]*FROM[[:space:]]+\$\{PNPM_IMAGE\}[[:space:]]+AS[[:space:]]+pnpm' docker/dev/Dockerfile.lint \
		&& ok "Dockerfile.lint 的 pnpm 阶段 FROM \${PNPM_IMAGE}" \
		|| bad "Dockerfile.lint 的 pnpm 阶段未使用 \${PNPM_IMAGE}（应独立于 ALPINE_IMAGE）"
	_pnpm_img="$(sed -n 's/^[[:space:]]*ARG[[:space:]]\+PNPM_IMAGE=[[:space:]]*//p' docker/dev/Dockerfile.lint | head -1)"
	case "$_pnpm_img" in
	*3.2[1-9]* | *3.[3-9]* | *:latest | '')
		# alpine 3.21+ / 未钉版本：仓库里有 pnpm 包
		ok "Dockerfile.lint 的 PNPM_IMAGE 指向含 pnpm 包的 alpine：${_pnpm_img:-<空>}"
		;;
	*)
		bad "Dockerfile.lint 的 PNPM_IMAGE=$_pnpm_img —— 该 alpine 仓库没有 pnpm 包（3.20 及以下必然失败，cnb-iog-1k2u79k4r 红因）"
		;;
	esac
	grep -qE '^[[:space:]]*ARG[[:space:]]+APK_COMMUNITY_MIRROR=https?://' docker/dev/Dockerfile.lint \
		&& ok "Dockerfile.lint 的兜底 community 源是完整 URL（ARG APK_COMMUNITY_MIRROR，不做路径拼接）" \
		|| bad "Dockerfile.lint 的兜底 community 源不是完整 URL —— 用主机名拼 /alpine/vX.Y/community 会因镜像布局不同而失效（cnb-iog-1k2u79k4r 红因之二）"
	if grep -v '^[[:space:]]*#' docker/dev/Dockerfile.lint | grep -qE '\$\{[A-Z_]+\}/alpine/v[0-9]'; then
		bad "Dockerfile.lint 可执行行仍在用「主机名 + /alpine/vX.Y」拼接 apk 源（变量展开会退化成空/错地址）"
	else
		ok "Dockerfile.lint 可执行行无「主机名 + 路径」拼接的 apk 源"
	fi
	# .cnb/checks.yml 必须把这两项 --build-arg 真的传下去（Dockerfile 默认值只是兜底）
	grep -q 'build-arg "PNPM_IMAGE=' .cnb/checks.yml \
		&& ok ".cnb/checks.yml 会传 --build-arg PNPM_IMAGE（工具链镜像 pnpm 阶段来源可控）" \
		|| bad ".cnb/checks.yml 未传 --build-arg PNPM_IMAGE —— 只能吃 Dockerfile 默认值，排障时无法覆盖"
	grep -q 'build-arg "APK_COMMUNITY_MIRROR=' .cnb/checks.yml \
		&& ok ".cnb/checks.yml 会传 --build-arg APK_COMMUNITY_MIRROR（兜底源可换）" \
		|| bad ".cnb/checks.yml 未传 --build-arg APK_COMMUNITY_MIRROR —— 兜底源写死在 Dockerfile 里，换镜像时无法覆盖"
	if grep -v '^[[:space:]]*#' docker/dev/Dockerfile.lint | grep -q 'PNPM_MIRROR'; then
		bad "Dockerfile.lint 仍引用已废弃的 PNPM_MIRROR（apk 源由 ALPINE_MIRROR + APK_COMMUNITY_MIRROR 决定）"
	else
		ok "Dockerfile.lint 无废弃 PNPM_MIRROR 残留"
	fi
	if grep -q 'build-arg "PNPM_MIRROR=' .cnb/checks.yml; then
		bad ".cnb/checks.yml 仍在传废弃的 --build-arg PNPM_MIRROR（该 ARG 已从 Dockerfile.lint 移除）"
	else
		ok ".cnb/checks.yml 不再传废弃的 PNPM_MIRROR"
	fi
	grep -q 'COPY --from=pnpm' docker/dev/Dockerfile.lint \
		&& ok "Dockerfile.lint 跨阶段拷贝 pnpm（COPY --from=pnpm）" \
		|| bad "Dockerfile.lint 未跨阶段拷贝 pnpm 二进制"
	# 7.12 apk 装出来的 pnpm 不在 /usr/local（回归构建 cnb-bug-1k2ugh4n3，2026-09-20）
	if grep -qE '^[[:space:]]*COPY[[:space:]]+--from=pnpm[[:space:]]+/usr/bin/' docker/dev/Dockerfile.lint; then
		ok "Dockerfile.lint 跨阶段拷贝 /usr/bin 下的入口（node + pnpm/pnpx，cnb-bug-1k2ugh4n3）"
	else
		bad "Dockerfile.lint 未 COPY --from=pnpm /usr/bin/... —— apk 的 pnpm/node 入口都在 /usr/bin，只搬 /usr/local 会得到空的 pnpm（cnb-bug-1k2ugh4n3 红因）"
	fi
	if grep -E '^[[:space:]]*COPY[[:space:]]+--from=pnpm[[:space:]]+/usr/bin/' docker/dev/Dockerfile.lint |
		grep -qE '/usr/bin/(npm|npx)([[:space:]]|$)'; then
		bad "Dockerfile.lint 的 COPY 列了 /usr/bin/npm 或 /usr/bin/npx —— nodejs 包不含它们（独立 npm 包），COPY 会因源不存在直接判红"
	else
		ok "Dockerfile.lint 的 COPY 未列不存在的 npm/npx（nodejs 包只提供 /usr/bin/node）"
	fi
	for _want in '/usr/bin/node' '/usr/bin/pnpm'; do
		if grep -E '^[[:space:]]*COPY[[:space:]]+--from=pnpm[[:space:]]+/usr/bin/' docker/dev/Dockerfile.lint |
			grep -q -- "$_want"; then
			ok "Dockerfile.lint 的 COPY 含 $_want"
		else
			bad "Dockerfile.lint 的 COPY 缺少 $_want —— 少了它最终阶段仍不可用（cnb-bug-1k2ugh4n3）"
		fi
	done
	if grep -qE '^[[:space:]]*COPY[[:space:]]+--from=pnpm[[:space:]]+/usr/share/node_modules' docker/dev/Dockerfile.lint; then
		ok "Dockerfile.lint 跨阶段拷贝 /usr/share/node_modules（pnpm 真实 payload，cnb-bug-1k2ugh4n3）"
	else
		bad "Dockerfile.lint 未 COPY --from=pnpm /usr/share/node_modules —— /usr/bin/pnpm 是指向该目录的符号链接，缺了它就是断链（cnb-bug-1k2ugh4n3 红因）"
	fi
	# 7.13 node 的动态库必须一起搬（回归构建 cnb-508-1k2va5pe9，2026-09-20）
	if grep -qE '^[[:space:]]*COPY[[:space:]]+--from=pnpm[[:space:]]+/usr/lib([[:space:]]|$)' docker/dev/Dockerfile.lint; then
		ok "Dockerfile.lint 跨阶段拷贝 /usr/lib（node 依赖的 so 主目录，cnb-508-1k2va5pe9）"
	else
		bad "Dockerfile.lint 未 COPY --from=pnpm /usr/lib —— node 动态链接依赖 libada/libnghttp2/libicu/libstdc++ 等 so，不搬必 exit 127（cnb-508-1k2va5pe9 红因）"
	fi
	if grep -E '^[[:space:]]*COPY[[:space:]]+--from=pnpm[[:space:]]+/usr/lib/lib' docker/dev/Dockerfile.lint | grep -q '\.so'; then
		bad "Dockerfile.lint 逐个列举了 /usr/lib/lib*.so —— node 的 so 依赖有 18 条且会随 alpine 变化，必然再次断链，应整体 COPY /usr/lib"
	else
		ok "Dockerfile.lint 未逐个列举 so 文件（整体平移 /usr/lib）"
	fi
	if grep -qE '^[[:space:]]*COPY[[:space:]]+--from=pnpm[[:space:]]+/lib([[:space:]]|$)' docker/dev/Dockerfile.lint; then
		bad "Dockerfile.lint 拷贝了 /lib —— alpine 3.x 共享库都在 /usr/lib，/lib 只有 musl 加载器，覆盖它会危及 golang 工具链"
	else
		ok "Dockerfile.lint 未拷贝 /lib（musl 加载器由最终阶段的 golang:*-alpine 提供）"
	fi
	if grep -qE '^[[:space:]]*COPY[[:space:]]+--from=pnpm[[:space:]]+/usr/local' docker/dev/Dockerfile.lint; then
		bad "Dockerfile.lint 仍有 COPY --from=pnpm /usr/local —— apk 不用该前缀，搬的是空目录（cnb-bug-1k2ugh4n3 红因），应删除"
	else
		ok "Dockerfile.lint 已移除误导性的 COPY --from=pnpm /usr/local（apk 不用该前缀）"
	fi
	# 镜像末尾必须有构建期硬断言：node/pnpm 可用（pnpm.cjs 需要 node 解释器 + 完整动态库）
	_lint_run_blocks="$(awk '
		/^[[:space:]]*RUN[[:space:]]/ {
			blk=$0
			if (blk ~ /\\$/) {
				while (1) {
					if ((getline nxt) <= 0) break
					if (nxt ~ /^[[:space:]]*#/) continue
					blk = blk " " nxt
					if (nxt !~ /\\$/) break
				}
			}
			print blk
			next
		}
	' docker/dev/Dockerfile.lint || true)"
	if printf '%s\n' "$_lint_run_blocks" | grep -q 'pnpm.cjs --version'; then
		ok "Dockerfile.lint 断言 pnpm 可用（node 直跑 pnpm.cjs，绕过 alpine 坏 shim；路径口径再变会在镜像构建期暴露）"
	else
		bad "Dockerfile.lint 未在构建期断言 pnpm 可用 —— 路径口径变了只会到门禁运行期才炸（cnb-bug-1k2ugh4n3）"
	fi
	if printf '%s\n' "$_lint_run_blocks" | grep -q 'node --version'; then
		ok "Dockerfile.lint 断言 node 可用（pnpm.cjs 依赖 node 解释器）"
	else
		bad "Dockerfile.lint 未在构建期断言 node 可用 —— pnpm.cjs 的 shebang 需要 node"
	fi
	if grep -q 'ldd' docker/dev/Dockerfile.lint; then
		ok "Dockerfile.lint 用 ldd 检查 node 动态库完整性（缺库时报出具体缺哪个，cnb-508-1k2va5pe9）"
	else
		bad "Dockerfile.lint 未用 ldd 检查动态库 —— 缺库时错误信息离现场较远（cnb-508-1k2va5pe9）"
	fi
	_cnt_lint_from="$(grep -cE '^[[:space:]]*FROM[[:space:]]' docker/dev/Dockerfile.lint || true)"
	if [ "$_cnt_lint_from" -ge 2 ]; then
		ok "Dockerfile.lint 为多阶段（FROM × $_cnt_lint_from）"
	else
		bad "Dockerfile.lint 单阶段（FROM × $_cnt_lint_from）—— pnpm 阶段应独立"
	fi
else
	bad "缺少 docker/dev/Dockerfile.lint —— 门禁无法在无 go/node 的 job 里跑（#163）"
fi

# ---- C. dev 线落点与二进制构建（ISSUE #238 / #258）----
# dev 线必须落在自托管节点，且不声明 services: [docker]（自托管 dind 缺陷 #144/#145）
if grep -qE '^\s*namespace:\s*\S' .cnb/dev.yml; then
	ok ".cnb/dev.yml 声明 runner.namespace（dev 线用自有构建机）"
else
	bad ".cnb/dev.yml 缺少 runner.namespace —— dev 线会落到平台构建机，不符合「用自有构建机」的要求"
fi
if grep -qE '^\s*-\s*arm64\s*$' .cnb/dev.yml; then
	ok ".cnb/dev.yml runner.tags 含 arm64（与二进制产物使用方同架构）"
else
	bad ".cnb/dev.yml runner.tags 缺少 arm64 —— 构建机与使用方架构不一致"
fi
if grep -qE '^\s*-\s*docker\s*$' .cnb/dev.yml; then
	bad ".cnb/dev.yml 声明了 services: [docker] —— 自托管节点上 Prepare 会因 -v '.../:undefined' 失败（返回码 125，ISSUE #144/#145）"
else
	ok ".cnb/dev.yml 未声明 services: [docker]（规避自托管 dind 挂载缺陷）"
fi
# website 线的 docker.image 是「模式自适应」开关（官网线专属例外，见 .cnb/dev.yml 注释）
site_job_image="$(awk '
  /^    - name: /{ nm=$3 }
  /^      docker:[[:space:]]*$/{ injob=1; job=nm }
  /^        image:/{ if (injob && job=="website" && $2 != "") print $2 }
' .cnb/dev.yml)"
if [ -n "$site_job_image" ]; then
	ok ".cnb/dev.yml 的 website 线声明 docker.image（模式自适应开关，官网线专属例外）"
else
	bad ".cnb/dev.yml 的 website 线缺少 docker.image —— 官网线在容器模式节点上将拿不到 node"
fi
case "$site_job_image" in
node:*)
	ok ".cnb/dev.yml 的 website 线用 node 系镜像（$site_job_image，官网线不编译 Go、不构建镜像）"
	;;
*)
	bad ".cnb/dev.yml 的 website 线 docker.image 不是 node 系（实际: ${site_job_image:-空}）—— 官网线只需要 Node 工具链"
	;;
esac
# 二进制构建 stage 本体（.cnb/release-stages.yml 的 .release-build-binaries-cnb）
# 必须走 build-binaries.sh，且不得再出现 buildx 调用。
if grep -q 'build-binaries.sh' .cnb/release-stages.yml; then
	ok ".cnb/release-stages.yml 二进制 build stage 走 build-binaries.sh（ISSUE #238）"
else
	bad ".cnb/release-stages.yml 二进制 build stage 未走 build-binaries.sh"
fi
if awk '/^\.release-build-binaries-cnb:/{f=1} f&&/^[^\.]/{if(NR>1)exit} f' .cnb/release-stages.yml 2>/dev/null | grep -q 'buildx build'; then
	bad ".release-build-binaries-cnb 仍调用 buildx —— 二进制线禁止 buildx / QEMU（ISSUE #238）"
else
	ok ".release-build-binaries-cnb 不调用 buildx（原生交叉编译，ISSUE #238）"
fi
# 正面断言：交叉编译三要素必须在场（GOARCH + GOARM + CGO_ENABLED=0）
BB=scripts/cnb/build-binaries.sh
if [ -f "$BB" ]; then
	for pat in 'GOARCH' 'GOARM' 'CGO_ENABLED=0' 'GOOS=linux'; do
		if grep -q -- "$pat" "$BB"; then
			ok "build-binaries.sh 具备交叉编译要素：$pat"
		else
			bad "build-binaries.sh 缺少交叉编译要素：$pat"
		fi
	done
	if grep -q 'softfloat' "$BB"; then
		ok "build-binaries.sh 产出 arm 软浮点后缀（-arm-softfloat）"
	else
		bad "build-binaries.sh 缺少 arm-softfloat 产物名"
	fi
	# 压缩打包（ISSUE #238）：tar.gz + SHA256SUMS + 默认删裸二进制
	for pat in 'tar -czf' 'GoPanel-linux-' 'SHA256SUMS' 'BINARY_KEEP_RAW' 'BINARY_PACK'; do
		if grep -q -- "$pat" "$BB"; then
			ok "build-binaries.sh 具备压缩打包要素：$pat（ISSUE #238）"
		else
			bad "build-binaries.sh 缺少压缩打包要素：$pat —— 二进制会以裸文件直传 Release（ISSUE #238）"
		fi
	done
	if grep -qE 'tar -czf "\$_arc" -C "\$BINARY_DIST"' "$BB"; then
		ok "build-binaries.sh 打包时 -C 进产物目录（归档内无 dist/ 前缀）"
	else
		bad "build-binaries.sh 打包未 -C 进产物目录 —— 归档内会带 dist/ 前缀，文档里的解压路径对不上（ISSUE #238）"
	fi
	if grep -v '^[[:space:]]*#' "$BB" | grep -qE 'tar -c.*-J|tar -c.*--xz|zstd '; then
		bad "build-binaries.sh 用了 xz/zstd 归档 —— 最小化系统（busybox/alpine）解压工具不一定有，兼容优先用 gzip"
	else
		ok "build-binaries.sh 用 gzip 归档（tar -czf，兼容 busybox/alpine）"
	fi
	# 二进制线禁止回到 buildx 多平台（ISSUE #238 / #244）
	if grep -v '^[[:space:]]*#' "$BB" | grep -qE 'buildx build|--platform linux/amd64'; then
		bad "$BB 仍用 buildx 多平台构建二进制 —— Go 交叉编译即可，禁止回到 buildx / QEMU（ISSUE #238）"
	else
		ok "$BB 二进制构建不用 buildx（原生交叉编译，ISSUE #238）"
	fi
else
	bad "缺少 scripts/cnb/build-binaries.sh —— 二进制构建入口（ISSUE #238）"
fi
# install.sh：必须下载压缩包 + 解压 + 保留旧版裸文件回退
INSTALL_SH=scripts/install.sh
if [ -f "$INSTALL_SH" ]; then
	for pat in 'PKG_NAME=' '.tar.gz' 'tar -xzf' 'RAW_URL' '回退'; do
		if grep -q -- "$pat" "$INSTALL_SH"; then
			ok "install.sh 具备压缩包下载/解压要素：$pat（ISSUE #238）"
		else
			bad "install.sh 缺少压缩包下载/解压要素：$pat —— 用户会下到压缩包却当裸二进制执行（ISSUE #238）"
		fi
	done
	if grep -q 'EXTRACTED=' "$INSTALL_SH"; then
		ok "install.sh 有解压后的产物变量（EXTRACTED），与裸文件回退分支区分"
	else
		bad "install.sh 缺少解压产物变量 —— 压缩包与裸文件两条路径没有区分"
	fi
else
	bad "缺少 scripts/install.sh —— 用户侧安装入口"
fi

# ---- D. 反引号文案门禁（ISSUE #155，纯 awk 实现，不依赖 node）----
backtick_hits() {
	awk -v file="$1" '
		/^[[:space:]]*#/ { next }
		{
			line = $0
			n = length(line)
			for (i = 1; i <= n; i++) {
				c = substr(line, i, 1)
				if (esc) { esc = 0; continue }
				if (c == "\\") { esc = 1; continue }
				if (c == "\"") { inD = !inD; continue }
				if (c == "`" && inD) {
					if (substr(line, i + 1, 1) == "`") { i++; continue }
					printf "%s:%d: %s\n", file, NR, line
					break
				}
			}
		}
	' "$1"
}
for _f in scripts/cnb/host-engine.sh scripts/cnb/release-prepare.sh scripts/cnb/build-binaries.sh; do
	if [ -f "$_f" ]; then
		if bt_out="$(backtick_hits "$_f")" && [ -z "$bt_out" ]; then
			ok "$_f 双引号文本无反引号命令替换隐患（ISSUE #155）"
		else
			bad "$_f 双引号文本里出现未转义反引号 —— shell 会当命令替换执行（ISSUE #155）"
			printf '%s\n' "$bt_out" >&2
		fi
	fi
done

# ---- E. 相关脚本语法检查 + 本门禁不自锁 ----
for f in scripts/cnb/check-dev-multistage.sh \
	scripts/cnb/host-engine.sh scripts/cnb/release-prepare.sh scripts/cnb/prepare-diag.sh \
	scripts/cnb/build-binaries.sh scripts/cnb/dev-binary-build.sh scripts/cnb/dev-binary-publish.sh; do
	if [ -f "$f" ] && bash -n "$f"; then
		ok "bash -n 语法检查通过：$f"
	elif [ -f "$f" ]; then
		bad "bash -n 语法检查失败：$f"
	fi
done
# 本门禁不得硬依赖 CI 镜像里没有的工具（回归 cnb-5kg-1k2q3i027）
for _tool in node python python3 jq perl ruby; do
	if grep -qE "^[[:space:]]*${_tool}[[:space:]]" scripts/cnb/check-dev-multistage.sh; then
		bad "门禁脚本直接调用 ${_tool} —— 该 stage 镜像（golang:1.26）不一定有，会以「找不到命令」判红（ISSUE #155 回归）"
	else
		ok "门禁脚本未硬依赖 ${_tool}（与 golang:1.26 镜像解耦）"
	fi
done

if [ "$fail" -eq 0 ]; then
	echo '[check-dev-multistage] ✅ 门禁工具链与二进制构建自检通过'
else
	echo '[check-dev-multistage] ❌ 门禁工具链与二进制构建自检未通过' >&2
	exit 1
fi
