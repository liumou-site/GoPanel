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
# ---- C.2 二进制线「明细步骤拆分」门禁（2026-10-03，ISSUE #3）----
#  用户诉求：看不到每步耗时 → 无法针对性优化。落地方案 = dev 二进制线拆 5 个 stage，
#  每步再包一层 scripts/cnb/stage-time.sh。下面把「拆了、且没拆错」钉住：
#  这一节的价值在于**防止静默退化**：
#    · 有人把 5 步合回 1 步 → 耗时又回到不可见（诉求回归）；
#    · 有人给 ④（后端编译）误加 SKIP_COMPILE → 全绿但 dist/ 为空、⑤ 判红；
#    · 有人只给部分步骤挂 ifModify → 出现「构建 skip、上传照跑」的假失败。
#  全部是**文本断言**（零网络、零依赖，符合本门禁的工具约束）。
STAGE_TIME=scripts/cnb/stage-time.sh
if [ -f "$STAGE_TIME" ]; then
	ok "存在步骤计时工具 $STAGE_TIME（ISSUE #3）"
else
	bad "缺少 $STAGE_TIME —— 明细步骤耗时会回到「只有 stage 总时长」（ISSUE #3 回归）"
fi
if [ -f "$STAGE_TIME" ]; then
	for pat in '[t] ✔' 'date +%s%N' 'CNB_STAGE_TIME_QUIET' 'exit "$_rc"'; do
		if grep -qF -- "$pat" "$STAGE_TIME"; then
			ok "stage-time.sh 保留关键行为：$pat"
		else
			bad "stage-time.sh 缺少关键行为：$pat —— 计时会退化成不打印/吞掉退出码"
		fi
	done
	# 计时器不得吞掉被测命令的退出码（这是它唯一允许影响构建语义的地方）
	if grep -qE '^exit "\$_rc"' "$STAGE_TIME"; then
		ok "stage-time.sh 透传被测命令的退出码（失败不会被计时器吞成 0）"
	else
		bad "stage-time.sh 未透传退出码 —— 被计时的步骤失败会被静默吞掉（假绿）"
	fi
fi
# 二进制线的五步必须都在 dev-produce.yml 里定义，且都挂同一份 ifModify
for _step in dev-build-frontend-install-cnb dev-build-frontend-compile-cnb \
	dev-build-backend-deps-cnb dev-build-backend-compile-cnb dev-publish-binary-cnb; do
	if grep -q "^\.$_step:" .cnb/dev-produce.yml; then
		ok ".cnb/dev-produce.yml 定义了 $_step（ISSUE #3 明细步骤）"
	else
		bad ".cnb/dev-produce.yml 缺少 $_step —— 二进制线会被合回粗粒度 stage，耗时不可见"
	fi
done
# 五步必须都挂 .paths-binary（同生共死：②③④⑤ 吃前一步的产物）
for _step in dev-build-frontend-install-cnb dev-build-frontend-compile-cnb \
	dev-build-backend-deps-cnb dev-build-backend-compile-cnb dev-publish-binary-cnb; do
	_blk="$(awk -v k=".$_step:" 'index($0,k)==1{f=1} f&&/^[^[:space:]]/{if(NR>1&&index($0,k)!=1)exit} f' .cnb/dev-produce.yml)"
	if printf '%s' "$_blk" | grep -q 'ifModify: !reference \[.paths-binary\]'; then
		ok "$_step 挂了 .paths-binary（与 Pipeline 级同源，避免「构建 skip、上传照跑」）"
	else
		bad "$_step 未挂 .paths-binary —— 命中条件漂移会造成「产物缺失却照跑下一步」的假失败"
	fi
	if printf '%s' "$_blk" | grep -q 'stage-time.sh'; then
		ok "$_step 用 stage-time.sh 计步（日志可 grep 每步耗时）"
	else
		bad "$_step 未用 stage-time.sh —— 该步内部耗时不可见（ISSUE #3 回归）"
	fi
done
# 反向断言：dev.yml 必须真的把这五步挂进 stages（定义了却没人引用 = 白拆）
for _step in dev-build-frontend-install-cnb dev-build-frontend-compile-cnb \
	dev-build-backend-deps-cnb dev-build-backend-compile-cnb dev-publish-binary-cnb; do
	if grep -qF "!reference [.$_step]" .cnb/dev.yml; then
		ok ".cnb/dev.yml 挂载了 $_step"
	else
		bad ".cnb/dev.yml 未挂载 $_step（片段定义了却没人引用，构建会缺步骤）"
	fi
done
# 拆步开关的**语义红线**（本地实测过，写在这里防回归）：
#   · BINARY_SKIP_COMPILE 是「只下依赖、不编译」，误加到「后端编译」步 = 全绿但 dist/ 空；
#   · BINARY_SKIP_FRONTEND 只跳前端段，Go 段照跑，用它做「只编前端」会让耗时全糊在一起。
_deps_blk="$(awk '/^\.dev-build-backend-deps-cnb:/{f=1} f&&/^[^[:space:]]/{if(NR>1&&!/^\.dev-build-backend-deps-cnb:/)exit} f' .cnb/dev-produce.yml)"
_compile_blk="$(awk '/^\.dev-build-backend-compile-cnb:/{f=1} f&&/^[^[:space:]]/{if(NR>1&&!/^\.dev-build-backend-compile-cnb:/)exit} f' .cnb/dev-produce.yml)"
_front_blk="$(awk '/^\.dev-build-frontend-compile-cnb:/{f=1} f&&/^[^[:space:]]/{if(NR>1&&!/^\.dev-build-frontend-compile-cnb:/)exit} f' .cnb/dev-produce.yml)"
if printf '%s' "$_deps_blk" | grep -q 'BINARY_SKIP_COMPILE=1'; then
	ok "「后端依赖安装」步带 BINARY_SKIP_COMPILE=1（只下依赖，语义正确）"
else
	bad "「后端依赖安装」步缺少 BINARY_SKIP_COMPILE=1 —— 该步会顺带把二进制也编了，耗时不再独立"
fi
if printf '%s' "$_compile_blk" | grep -q 'BINARY_SKIP_COMPILE=1'; then
	bad "「后端编译」步带了 BINARY_SKIP_COMPILE=1 —— 它会让该步**只下依赖不编译**，产出空 dist/ 后再由上传步判红"
else
	ok "「后端编译」步未带 BINARY_SKIP_COMPILE（会真的编译，产出 dist/）"
fi
if printf '%s' "$_compile_blk" | grep -q 'BINARY_SKIP_DEPS=1'; then
	ok "「后端编译」步带 BINARY_SKIP_DEPS=1（依赖由上一步装好，不重复下载）"
else
	bad "「后端编译」步未带 BINARY_SKIP_DEPS=1 —— 依赖会被下载两遍"
fi
if printf '%s' "$_front_blk" | grep -q 'BINARY_SKIP_BACKEND=1'; then
	ok "「前端编译」步带 BINARY_SKIP_BACKEND=1（只做前端段，不跑 Go）"
else
	bad "「前端编译」步缺少 BINARY_SKIP_BACKEND=1 —— Go 依赖下载与交叉编译会混进前端耗时（ISSUE #3 实测复现）"
fi
# 拆步开关必须在 build-binaries.sh 里真的被消费（定义了开关但脚本不认 = 空开关）
for _sw in BINARY_SKIP_BACKEND BINARY_SKIP_COMPILE BINARY_SKIP_DEPS BINARY_SKIP_FRONTEND; do
	if grep -q -- "$_sw" scripts/cnb/build-binaries.sh; then
		ok "build-binaries.sh 消费 $_sw"
	else
		bad "build-binaries.sh 未消费 $_sw —— 流水线传了但脚本没接，拆步名存实亡"
	fi
done
# go mod download 不得带 -mod（Go 1.26 实测 flag provided but not defined: -mod）
if grep -v '^[[:space:]]*#' scripts/cnb/build-binaries.sh | grep -qE 'go mod download[[:space:]]+-mod'; then
	bad "build-binaries.sh 的 go mod download 带 -mod —— Go 1.26 不认该 flag（返回码 2 判红）"
else
	ok "build-binaries.sh 的 go mod download 未带 -mod（Go 1.26 兼容）"
fi

# ---- C.2.1 gvt 规范检查线门禁（2026-10-05，ISSUE #14；当日订正为直接调 gvt）----
#  诉求：「push 触发独立的规范检查……不要影响构建发布，作为平行任务实现」
#        + 订正：「要直接调用 gvt 且使用 -m 语义，如果前端变更就检查前端，
#                 如果后端变动就检查后端」。
#  这一节钉住四件事，防的都是「看起来还在、其实已经失效」的静默退化：
#    · 平行性：gvt-hook 必须是 dev.yml 里**并列的一条流水线**，
#      而不是被塞回 ①/② 的 stages（塞回去 = 一红就 skipped，正是诉求要避免的）；
#    · 直接调 gvt：必须真的执行 `gvt hook -m`，且 gvt 由 go install 获得；
#      不得退回「把 .gvt 配置读进 shell 逐项重放」那种 CI 里养第二套口径的做法；
#    · 模块标识稳定：后端必须是 `-m backend`（配置文件须叫 backend.toml），
#      不得依赖随检出目录名漂移的模块名（曾实测：CI 里叫 workspace，静默解析失败）；
#    · 不阻断交付：这条线的判红不得影响 ①② 的状态（由平台并行语义保证，
#      这里断言「没有把它写进 ①② 的 stages」）。
GVT_CHECK=scripts/cnb/gvt-hook-check.sh
if [ -f "$GVT_CHECK" ]; then
	ok "存在 gvt 规范检查脚本 $GVT_CHECK（ISSUE #14）"
else
	bad "缺少 $GVT_CHECK —— push 线的规范检查失去实现（ISSUE #14 回归）"
fi
if [ -f "$GVT_CHECK" ]; then
	# ① 必须直接调用 gvt 本体的 `-m`（订正诉求的落点）
	if grep -qF "'\$GVT_BIN' hook -m" "$GVT_CHECK" || grep -qF 'hook -m' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 直接调用 gvt 的 \`hook -m\`（订正诉求：-m 语义）"
	else
		bad "gvt-hook-check.sh 没有调用 \`gvt hook -m\` —— 退回逐项重放就不是「直接调用 gvt」了"
	fi
	# ② gvt 必须由 go install 获得（版本来自 .gvt 配置，不硬编码）
	for pat in 'go install' 'gvt_version' 'GVT_MODULE_VERSION' 'cnb.cool/liumou_site/gvt/cmd/gvt'; do
		if grep -qF -- "$pat" "$GVT_CHECK"; then
			ok "gvt-hook-check.sh 依赖 $pat（gvt 由 go install 获得，版本取自 .gvt 配置）"
		else
			bad "gvt-hook-check.sh 缺少 $pat —— gvt 的取得方式或版本来源不明确"
		fi
	done
	# ③ 后端标识必须用稳定写法 `backend`，且后端配置文件名必须是 backend.toml。
	#    ⚠️ 这是实测踩过的坑：后端 dir="." 时 gvt 派生的模块名是检出目录基名
	#    （CI=workspace、本地=仓库名），文件名不匹配则 ResolveModuleTOMLPath
	#    直接报错，gvt 只打一行「检查失败」并 exit 1，看不出是模块没找到。
	if grep -qF 'BACKEND_ID="backend"' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 后端标识用稳定的 \`backend\`（不随检出目录名漂移）"
	else
		bad "gvt-hook-check.sh 后端标识不是 \`backend\` —— 会随检出目录名漂移，CI 静默失败"
	fi
	if [ -f .gvt/hook/backend/backend.toml ]; then
		ok "后端钩子配置名为 backend.toml（命中 gvt 内置模块分支，标识恒为 backend）"
	else
		bad "缺少 .gvt/hook/backend/backend.toml —— \`-m backend\` 解析不到（gvt 会静默失败）"
	fi
	# ④ 前端标识必须用目录路径 frontend/management（同样与检出目录名无关）
	if grep -qF 'FRONTEND_ID="frontend/management"' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 前端标识用目录路径 frontend/management"
	else
		bad "gvt-hook-check.sh 前端标识不是目录路径 —— 可能随文件名漂移"
	fi
	# ⑤ 缓存必须落在仓库之外：后端模块 dir="."，`-m` 会 filepath.Walk 全仓，
	#    且只认 gvt 硬编码的跳过目录（不读 .gitignore）—— 缓存在仓内会被当源码扫。
	#    只看**非注释行**：注释里提到 .build-cache 是在解释「为什么不能用它」。
	if grep -qF 'GVT_HOOK_CACHE_BASE' "$GVT_CHECK" && 		! grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qF '.build-cache'; then
		ok "gvt-hook-check.sh 的缓存落在仓库之外（避免 -m 全仓扫描把 module cache 当源码）"
	else
		bad "gvt-hook-check.sh 可能把缓存放在仓内 —— gofmt/行数/TODO 检查会扫到依赖源码，必红"
	fi
	# ⑤.5 缓存根必须**挂进容器**（2026-10-05 修复，构建 cnb-kkg-1k463rkgt-003）：
	#    docker 模式只挂了 "$PWD:$PWD"，而缓存根在仓外 —— 容器内 go install 写出的
	#    gvt 二进制随 --rm 一起消失，宿主机再检查必然「未找到」。注入 PATH（PR #24）
	#    治不了这个病：产物压根不在宿主机上。必须显式 bind 缓存根。
	if grep -qF -- '-v "$GVT_HOOK_CACHE_BASE:$GVT_HOOK_CACHE_BASE"' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 把缓存根挂进容器（gvt 二进制才能从容器落到宿主机）"
	else
		bad "gvt-hook-check.sh 未挂载缓存根 —— 容器内 go install 的产物会随 --rm 消失，必然判红"
	fi
	# ⑥ 不许静默跳过：缺工具链必须明确报错
	if grep -q '不静默跳过' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 缺工具链时明确报错（不静默假绿）"
	else
		bad "gvt-hook-check.sh 缺工具链时可能静默跳过 —— 门禁会变成假绿"
	fi
	# ⑤.7 检查工具必须真的装上（ISSUE #29）：
	#    golangci_lint / goimports / gosec / govulncheck 在 .gvt 配置里是启用的，
	#    但 gvt 找不到二进制时**静默跳过**并打印「跳过：xx 未安装」——
	#    于是 18 项检查「全部通过」里有 4 项根本没跑。这条断言钉住
	#    「跑检查前先把工具装上」，防止有人把这段优化掉，静默退回假绿。
	GVT_TOOLS=scripts/cnb/gvt-tools.sh
	if [ -f "$GVT_TOOLS" ]; then
		ok "存在检查工具安装脚本 $GVT_TOOLS（ISSUE #29）"
	else
		bad "缺少 $GVT_TOOLS —— gvt 的 4 项工具检查会退回「未安装即跳过」的假绿"
	fi
	if [ -f "$GVT_TOOLS" ]; then
		# 四个工具的 go install 目标包路径；写错包名会得到费解的
		# 「不是 main package」报错，所以在这里钉住模块路径（含 v2 后缀）。
		for pat in 'github.com/golangci/golangci-lint/v2/cmd/golangci-lint@' \
			'golang.org/x/tools/cmd/goimports@' \
			'github.com/securego/gosec/v2/cmd/gosec@' \
			'golang.org/x/vuln/cmd/govulncheck@'; do
			if grep -qF -- "$pat" "$GVT_TOOLS"; then
				ok "gvt-tools.sh 覆盖工具包：$pat"
			else
				bad "gvt-tools.sh 缺少工具包：$pat —— 对应的检查会被跳过（ISSUE #29）"
			fi
		done
		# 版本必须钉死，不能 @latest：镜像要可复现，且构建节点未必通外网。
		if grep -v '^[[:space:]]*#' "$GVT_TOOLS" | grep -q '@latest'; then
			bad "gvt-tools.sh 用 @latest 装工具 —— 版本不可复现（今天是绿的，明天未必）"
		else
			ok "gvt-tools.sh 工具版本钉死（不跟 @latest）"
		fi
		# 静态二进制：同一份文件要被 golang / node 两种 alpine 容器共用
		# ⚠️ 判定放宽到「同一行里同时有 CGO_ENABLED=0 与 go install」：
		#    2026-10-06 起该行还前置注入了 GOSUMDB（见 ⑤.8），字面串已不再连续。
		#    这里要钉的是「装的时候关了 CGO」，不是环境变量的排列顺序。
		if grep -v '^[[:space:]]*#' "$GVT_TOOLS" | grep -qE 'CGO_ENABLED=0.*go install'; then
			ok "gvt-tools.sh 用 CGO_ENABLED=0 装（静态二进制，两种容器共用）"
		else
			bad "gvt-tools.sh 未强制 CGO_ENABLED=0 —— 动态链接的产物换容器就起不来"
		fi
		# 装不上必须报错：那正是 ISSUE #29 要修的「静默降级为不检查」
		if grep -q '缺工具会被 gvt 静默跳过' "$GVT_TOOLS"; then
			ok "gvt-tools.sh 装不上时明确报错（不静默降级为不检查）"
		else
			bad "gvt-tools.sh 装不上可能静默放过 —— 门禁又变成假绿（ISSUE #29）"
		fi
	fi
	# ⑤.8 安装时的校验库必须指到与 GOPROXY 同源的地址（回归构建 cnb-q54-1k46c8d7v）：
	#    现场：三个工具都装成了，最后一个 govulncheck 卡在
	#      verifying module: ... Get "https://sum.golang.google.cn/lookup/...": i/o timeout
	#    根因是 mirror-env.sh 把 GOSUMDB 指到了 sum.golang.google.cn 这个**单点**域名，
	#    IP 一不通，所有 go 下载立刻全挂；而 GOPROXY 是逗号列表（goproxy.cn,direct）
	#    还有回退。故安装动作必须显式把校验库指到 goproxy.cn 的 sumdb 反代：
	#      · 不许把 GOSUMDB 留成裸域名（就是本次红因）；
	#      · 不许用 GONOSUMDB / GOFLAGS=-mod=mod / GONOSUMCHECK 关掉校验
	#        —— 那是「把门禁关掉换绿灯」，比红更坏。
	if grep -qF 'GVT_TOOLS_GOSUMDB' "$GVT_TOOLS"; then
		ok "gvt-tools.sh 有 GVT_TOOLS_GOSUMDB（安装时的校验库可覆盖）"
	else
		bad "gvt-tools.sh 缺 GVT_TOOLS_GOSUMDB —— 校验库又被绑死在单点域名上（cnb-q54-1k46c8d7v 回归）"
	fi
	if grep -qF 'https://goproxy.cn/sumdb/sum.golang.org' "$GVT_TOOLS"; then
		ok "gvt-tools.sh 的校验库指到 goproxy.cn 的 sumdb 反代（与 GOPROXY 主源同源）"
	else
		bad "gvt-tools.sh 的校验库不是 goproxy.cn 反代 —— sum.golang.google.cn 不通即整条红"
	fi
	# ⚠️ 拆成两条 `grep -qF`（判断「这两个字面串在不在文件里」），
	#    不用 `grep -v '^#' 文件 | grep -E '...'` 这种管线 —— 后者要求两个串在**同一行**，
	#    而 GOSUMDB 注入在 go install 那一行，注释里的字面串又会被 `-v '^#'` 影响，
	#    写法一改断言就误红（本次改 GOSUMDB 值时就踩到）。断言要钉语义，别钉排版。
	if grep -qF 'GOSUMDB="$GVT_TOOLS_GOSUMDB"' "$GVT_TOOLS" \
		&& grep -qF 'go install "$_pkg"' "$GVT_TOOLS"; then
		ok "gvt-tools.sh 在 go install 上显式注入 GOSUMDB（不受调用方环境漂移影响）"
	else
		bad "gvt-tools.sh 的 go install 未显式注入 GOSUMDB —— 沿用调用方的单点域名，仍会红"
	fi
	# ⑤.9 GOSUMDB 的**语法**必须是 `<name> <url>`（空格分隔），不能是 `name+url`
	#    （回归构建 cnb-1nc-1k46hps6p，2026-10-06）：
	#    现场：`verifying module: invalid GOSUMDB: malformed verifier id`
	#    —— 不联网就失败，跟源通不通无关：Go 用 `strings.Fields` 按空白切分，
	#    `+` 不切，整串成了一个 field，note.NewVerifier 认不出 → 报错。
	#    ⚠️ ⑤.8 的几条断言**只查「子串在不在」**，`name+url` 一样能全过：
	#       含 GVT_TOOLS_GOSUMDB ✅ / 含 goproxy.cn URL ✅ / 引用加了引号 ✅
	#       —— 门禁看不见这个新病。所以这里**真去解析取值**，钉住语义：
	#       ① 取值不含 `+`（官方只认空白分隔）；
	#       ② 去掉 `<name>` 后剩的 URL 以 https:// 开头（⑤.8 已覆盖「带 URL」）。
	if grep -E '^GVT_TOOLS_GOSUMDB=.*\+' "$GVT_TOOLS"; then
		bad "gvt-tools.sh 的 GOSUMDB 用了 '+' 分隔（应为空格）—— Go 只按空白切分，会报 malformed verifier id（cnb-1nc-1k46hps6p）"
	else
		ok "gvt-tools.sh 的 GOSUMDB 未用 '+' 分隔（符合 Go 的 <name> <url> 语法）"
	fi
	# 取值必须能从注释里被解析出来，且形如 `<name> <url>`
	if _gosumdb_line="$(grep -E '^GVT_TOOLS_GOSUMDB=' "$GVT_TOOLS" | head -1)"; then
		# 提取 ${GVT_TOOLS_GOSUMDB:-<默认值>} 里的默认值。
		# ⚠️ 末位那个 `}` 是 `${...}` 的闭合符号、不是取值的一部分：
		#    先剥掉结尾的引号与 `}`，再去掉包裹的引号。
		_default="${_gosumdb_line#*:-}"
		_default="${_default%\"}"
		_default="${_default%\}}"
		_default="${_default%\"}"
		set -- $_default
		if [ "$#" -eq 2 ] && [ "$1" = "sum.golang.org" ] && [ "${2#https://}" != "$2" ]; then
			ok "gvt-tools.sh 的 GOSUMDB 默认值合法（sum.golang.org https://goproxy.cn/...）"
		else
			bad "gvt-tools.sh 的 GOSUMDB 默认值不合法：'$_default'（须为 'sum.golang.org <https://...>' 两段）"
		fi
	else
		bad "gvt-tools.sh 未见形如 'GVT_TOOLS_GOSUMDB=...' 的赋值行"
	fi
	if grep -v '^[[:space:]]*#' "$GVT_TOOLS" | grep -qE 'GONOSUMDB|GONOSUMCHECK|GOSUMDB=off|GOFLAGS=.*-insecure'; then
		bad "gvt-tools.sh 关掉了校验库 —— 「关掉门禁换绿灯」，供应链校验不得省略"
	else
		ok "gvt-tools.sh 未关闭校验（只换入口，不降级为不校验）"
	fi
	# 调用侧：gvt-hook-check.sh 必须在跑 `gvt hook` 之前调用它
	if [ -f "$GVT_CHECK" ]; then
		if grep -qF 'scripts/cnb/gvt-tools.sh' "$GVT_CHECK"; then
			ok "gvt-hook-check.sh 在跑检查前安装检查工具（ISSUE #29）"
		else
			bad "gvt-hook-check.sh 未调用 gvt-tools.sh —— 工具没人装，4 项检查继续被跳过"
		fi
		# gvt 与工具必须同目录：分叉则工具落在 PATH 外，四项又退回跳过
		if grep -qF 'GVT_TOOL_DIR' "$GVT_CHECK"; then
			ok "gvt-hook-check.sh 用统一的 GVT_TOOL_DIR（gvt 与工具同目录、同 PATH）"
		else
			bad "gvt-hook-check.sh 没有统一的工具目录 —— PATH 对不上就会有工具却用不上"
		fi
		if grep -qF -- '-e PATH="$GVT_TOOL_DIR:' "$GVT_CHECK"; then
			ok "gvt-hook-check.sh 把工具目录注入容器 PATH（容器内也找得到工具）"
		else
			bad "gvt-hook-check.sh 未把工具目录注入容器 PATH —— 容器里装了也用不上"
		fi
	fi
	# ⑥.5 golangci-lint 配置必须是 v2 格式（ISSUE #29）：
	#    CI 装的是 v2（脚本里钉的版本），v2 缺 `version: "2"` 时直接
	#    `unsupported version of the configuration` 判红 —— 「工具装上了、
	#    配置不认」，比工具没装更难定位（后者至少会打印一句「已跳过」）。
	if [ -f .golangci.yml ]; then
		if grep -qE '^version:[[:space:]]*"?2"?' .golangci.yml; then
			ok ".golangci.yml 声明 version: \"2\"（golangci-lint v2 强制字段）"
		else
			bad ".golangci.yml 缺 version: \"2\" —— v2 会以「不支持的配置版本」判红（ISSUE #29）"
		fi
		# v2 把这两处改了名，旧的 v1 写法在 v2 里是未知字段（配置校验直接失败）
		if grep -qE '^[[:space:]]*linters-settings:' .golangci.yml; then
			bad ".golangci.yml 仍用 v1 的 linters-settings —— v2 要写成 linters.settings"
		else
			ok ".golangci.yml 未用已废弃的 v1 顶层 linters-settings"
		fi
		if grep -qE '^[[:space:]]*exclude-rules:' .golangci.yml; then
			bad ".golangci.yml 仍用 v1 的 issues.exclude-rules —— v2 要写成 linters.exclusions.rules"
		else
			ok ".golangci.yml 未用已废弃的 v1 issues.exclude-rules"
		fi
		# 反向红线：v2 的 depguard 规则格式与 v1 一致，但顶层若被错改成
		# `linters.depguard`（v2 正式名是 linters.settings.depguard）就失效了。
		if grep -qE '^[[:space:]]*settings:[[:space:]]*$' .golangci.yml && grep -qE '^[[:space:]]*depguard:' .golangci.yml; then
			ok ".golangci.yml 的 depguard 规则挂在 linters.settings 下（v2 形态）"
		else
			bad ".golangci.yml 的 depguard 规则位置不对 —— v2 下会被忽略，反向依赖门禁静默失效"
		fi
	else
		bad "缺少 .golangci.yml —— golangci_lint 检查会用默认集跑，funlen/depguard 口径全丢"
	fi
	# ⑦ 不得退回「shell 逐项重放」：TOML 解析器 + 逐项 grep 的实现痕迹应已消失
	if grep -qF 'toml_lookup' "$GVT_CHECK" || grep -qF 'gvt_enabled' "$GVT_CHECK"; then
		bad "gvt-hook-check.sh 仍在 shell 里解析 .gvt 配置并逐项执行 —— 应交给 gvt 本体（-m）"
	else
		ok "gvt-hook-check.sh 不再在 shell 里复写门禁（检查交回 gvt 本体）"
	fi
fi
# stage 片段必须在 dev-produce.yml 定义，并挂 .paths-gvt-hook
if grep -q '^\.gvt-hook-check-cnb:' .cnb/dev-produce.yml; then
	ok ".cnb/dev-produce.yml 定义了 .gvt-hook-check-cnb"
else
	bad ".cnb/dev-produce.yml 缺少 .gvt-hook-check-cnb —— 流水线没有 stage 可挂"
fi
if grep -q '^\.paths-gvt-hook:' .cnb/dev-produce.yml; then
	ok ".cnb/dev-produce.yml 定义了 .paths-gvt-hook（Pipeline 级与 Stage 级同源）"
else
	bad ".cnb/dev-produce.yml 缺少 .paths-gvt-hook —— 无法做变动过滤，且两级口径会漂移"
fi
_gvt_blk="$(awk '/^\.gvt-hook-check-cnb:/{f=1} f&&/^[^[:space:]]/{if(NR>1&&!/^\.gvt-hook-check-cnb:/)exit} f' .cnb/dev-produce.yml)"
if printf '%s' "$_gvt_blk" | grep -q 'ifModify: !reference \[.paths-gvt-hook\]'; then
	ok ".gvt-hook-check-cnb 挂了 .paths-gvt-hook（与 Pipeline 级同源）"
else
	bad ".gvt-hook-check-cnb 未挂 .paths-gvt-hook —— 流水线启动但 stage 全 skip 的迷惑状态"
fi
if printf '%s' "$_gvt_blk" | grep -q 'stage-time.sh'; then
	ok ".gvt-hook-check-cnb 用 stage-time.sh 计时（耗时在构建页面上可读）"
else
	bad ".gvt-hook-check-cnb 未用 stage-time.sh —— 规范检查耗时不可见"
fi
# 平行性：必须是 dev.yml 里独立的一条流水线
if grep -qE '^[[:space:]]*-[[:space:]]*name:[[:space:]]*gvt-hook[[:space:]]*$' .cnb/dev.yml; then
	ok ".cnb/dev.yml 把 gvt-hook 声明为独立流水线（ISSUE #14 的「平行任务」落点）"
else
	bad ".cnb/dev.yml 未把 gvt-hook 声明为独立流水线 —— 规范检查会失去平行性"
fi
if grep -qF '!reference [.gvt-hook-check-cnb]' .cnb/dev.yml; then
	ok ".cnb/dev.yml 挂载了 .gvt-hook-check-cnb"
else
	bad ".cnb/dev.yml 未挂载 .gvt-hook-check-cnb（片段定义了却没人引用）"
fi
# 反向红线：规范检查不得被塞进 ①② 的 stages（塞回去 = 判红就 skipped 交付链）
for _bin in .dev-build-frontend-install-cnb .dev-build-frontend-compile-cnb \
	.dev-build-backend-deps-cnb .dev-build-backend-compile-cnb .dev-publish-binary-cnb \
	.site-build-cnb .site-deploy-cnb; do
	# 段提取：从**键行本身**（`^<key>:`）开始，到下一个顶层键（行首非空白）为止。
	# ⚠️ 两个坑都要避：起点不能靠 index 在注释里误命中；终点必须真的截断，
	#    否则会把后面所有片段都吞进来（gvt 片段就在文件末尾）。
	# 终点判据有两条：下一个顶层键（行首非空白），或下一条片段的分隔注释
	# （`# ====` 开头的横幅）—— 片段之间普遍夹着横幅注释，只看顶层键会把
	# 最后一条片段一路吞到文件末尾，误报「混入」。
	_blk="$(awk -v k="^$_bin:" '
		$0 ~ k { f=1; print; next }
		f && /^#[[:space:]]*==/ { exit }
		f && /^[^[:space:]#]/ { exit }
		f { print }
	' .cnb/dev-produce.yml)"
	if grep -qF "!reference [$_bin]" .cnb/dev.yml && \
		printf '%s' "$_blk" | grep -q 'gvt-hook-check'; then
		bad "$_bin 里混入了 gvt 规范检查 —— 会让规范检查重新变成交付链的前置门禁"
	else
		ok "$_bin 未混入 gvt 规范检查（交付链与规范检查解耦）"
	fi
done

# ---- C.3 「依赖预取 = 编译口径」（2026-10-03，ISSUE #3 二轮）----
#  用户观察：③「后端依赖安装」已单独跑过 go mod download，④「后端编译」日志里
#  又出现一轮下载。根因是**两侧模块图口径不一致**：
#    · 预取用本机 GOOS/GOARCH，编译用 linux/amd64|arm64|arm（节点是 arm64，
#      amd64 与 arm/v7 两套配置从没被喂过）；
#    · 编译带 -tags（当时默认 db_sqlite）、预取不带 → 模块集不同。
#  下面的断言把「③ 的作用域必须覆盖 ④ 的全部构建配置」钉住，
#  防止有人把它退回「裸跑一次 go mod download」——那会让 ① 的耗时白花、
#  ④ 再走一次网络，且**不会有任何报错**（静默的性能回归）。
if [ -f "$BB" ]; then
	for pat in 'TARGET_PLATFORMS' 'prefetch_platforms' 'GOARM='; do
		if grep -q -- "$pat" "$BB"; then
			ok "build-binaries.sh 具备按目标平台预取的要素：$pat（ISSUE #3 二轮）"
		else
			bad "build-binaries.sh 缺少按目标平台预取的要素：$pat —— 依赖预取会回到「只喂本机平台」，编译阶段再次联网补下载"
		fi
	done
	# 预取必须真的把 GOOS/GOARCH 传给 go mod download（而不是只定义了个变量没人用）
	if grep -v '^[[:space:]]*#' "$BB" | grep -qE 'GOOS="\$_ed_os" GOARCH="\$_ed_arch"'; then
		ok "build-binaries.sh 的依赖预取按平台逐套设 GOOS/GOARCH（与编译同源）"
	else
		bad "build-binaries.sh 的依赖预取未按平台设置 GOOS/GOARCH —— 模块图与编译不一致，④ 会再次下载"
	fi
	# 预取的 tag 必须与编译的 tag 同源（同一个 GO_BUILD_TAGS 变量）
	if grep -q 'mod_download_flags' "$BB" && grep -q 'GO_BUILD_TAGS' "$BB"; then
		ok "build-binaries.sh 的依赖预取复用 GO_BUILD_TAGS（两侧 tag 同源）"
	else
		bad "build-binaries.sh 的依赖预取未复用 GO_BUILD_TAGS —— tag 不一致会让模块集不同（ISSUE #3 二轮）"
	fi
	# 空 tag：全仓无 //go:build db_sqlite 时不得再把 db_sqlite 当默认值
	if grep -rq --include='*.go' -- 'go:build db_sqlite' . 2>/dev/null; then
		ok "源码中存在 //go:build db_sqlite（该 tag 是有效开关，保留默认值合理）"
	elif grep -qE '^GO_BUILD_TAGS="\$\{GO_BUILD_TAGS:-db_sqlite\}"' "$BB"; then
		bad "build-binaries.sh 仍把 db_sqlite 当默认 tag —— 全仓无 //go:build db_sqlite，它换不来任何构建差异，只制造「预取/编译作用域不一致」（ISSUE #3）"
	else
		ok "build-binaries.sh 不再默认 db_sqlite（空开关已移除，ISSUE #3）"
	fi
	# GOMODCACHE 必须与 GOPATH 一起透传进容器（否则 host / docker 两份缓存永不互见）
	if grep -q '\-e GOMODCACHE=' "$BB"; then
		ok "build-binaries.sh 容器模式透传 GOMODCACHE（host/docker 缓存同源，ISSUE #3）"
	else
		bad "build-binaries.sh 未透传 GOMODCACHE —— 容器内会退回容器临时层，与 host 模式的缓存永不互见"
	fi
fi
if [ -f scripts/cnb/frontend-install.sh ]; then
	ok "存在 scripts/cnb/frontend-install.sh（前端依赖安装独立入口，ISSUE #3）"
	for pat in 'sha256sum' '.lock-hash' 'npm ci' 'DOCKER_BIN'; do
		if grep -qF -- "$pat" scripts/cnb/frontend-install.sh; then
			ok "frontend-install.sh 保留关键行为：$pat"
		else
			bad "frontend-install.sh 缺少关键行为：$pat —— 跳过判定/容器借工具链会失效"
		fi
	done
else
	bad "缺少 scripts/cnb/frontend-install.sh —— 「前端依赖安装」没有独立入口（ISSUE #3 回归）"
fi

# install.sh：必须下载压缩包 + 解压（只认压缩包，不做裸文件回退）
#
#  ⚠️ 2026-10-06 订正（构建 cnb-q54-1k46c8d7v 排查时发现）：原断言里有
#     `RAW_URL`（旧格式裸二进制回退链接），但那条回退已在 2026-10-04 的
#     「彻底清理历史兼容技术债」提交（632545d）里**按用户要求删除** ——
#     `install.sh` 现在只认 `GoPanel-linux-<arch>.tar.gz`，下载失败就明确报错。
#     于是本断言与代码口径相反：谁跑谁红。这里改成钉**现役形态**——
#     压缩包三要素齐全，且**不得**再把裸文件回退偷偷加回来
#     （开发阶段不留向后兼容；真加回来了应该先在 ISSUE 里定夺，而不是顺手过 CI）。
INSTALL_SH=scripts/install.sh
if [ -f "$INSTALL_SH" ]; then
	for pat in 'PKG_NAME=' '.tar.gz' 'tar -xzf'; do
		if grep -q -- "$pat" "$INSTALL_SH"; then
			ok "install.sh 具备压缩包下载/解压要素：$pat（ISSUE #238）"
		else
			bad "install.sh 缺少压缩包下载/解压要素：$pat —— 用户会下到压缩包却当裸二进制执行（ISSUE #238）"
		fi
	done
	if grep -qF 'RAW_URL' "$INSTALL_SH"; then
		bad "install.sh 又出现了 RAW_URL（裸文件回退）—— 与「不留向后兼容」的口径相反"
	else
		ok "install.sh 不再有裸文件回退（只认压缩包，失败即明确报错）"
	fi
	if grep -q 'EXTRACTED=' "$INSTALL_SH"; then
		ok "install.sh 有解压后的产物变量（EXTRACTED），解压产物与目标路径可核对"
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
	scripts/cnb/build-binaries.sh scripts/cnb/dev-binary-build.sh scripts/cnb/dev-binary-publish.sh \
	scripts/cnb/frontend-install.sh scripts/cnb/stage-time.sh \
	scripts/cnb/gvt-hook-check.sh scripts/cnb/gvt-tools.sh; do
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
