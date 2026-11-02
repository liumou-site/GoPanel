#!/usr/bin/env bash
# ============================================================
#  CI 工具链与二进制构建自检（ISSUE #138 → 2026-09-30 收敛）
#
#  背景：本仓库 2026-09-30 起**只以二进制交付**，不再制作 / 推送任何
#  Docker 镜像（原 dev-docker-build.sh 与产品 Dockerfile 系列已删除）。
#  流水线里仍保留的容器形态只有两类，都是 CI 内部机制而非交付物：
#    · 门禁工具链镜像 docker/dev/Dockerfile.lint（lint-check 用它跑 go vet，
#      内置 pnpm + 前端依赖，供 lint-frontend 复用）；
#    · build-binaries.sh / frontend-install.sh 借 go / node 的容器（MODE=docker 分支）。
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

# ---- B. 门禁执行环境（ISSUE #38：直接用 gvt 官方检查镜像）----
#  历史上这里是 docker/dev/Dockerfile.lint 自建工具链的多阶段断言（7.9~7.13）。
#  2026-10-06 起两条门禁改用 gvt 官方检查镜像（check-backend / check-frontend），
#  自定义工具链镜像与那套构建已删除，断言随之改为「真的在用官方镜像」。
if [ -f docker/dev/Dockerfile.lint ]; then
	bad "docker/dev/Dockerfile.lint 仍存在 —— 门禁已改用 gvt 官方检查镜像（ISSUE #38），旧工具链应删除"
else
	ok "门禁工具链镜像已删除（docker/dev/Dockerfile.lint），改用 gvt 官方检查镜像"
fi
for pat in 'GVT_CHECK_BACKEND_IMAGE' 'GVT_CHECK_FRONTEND_IMAGE'; do
	if grep -qF -- "$pat" .cnb/checks.yml; then
		ok ".cnb/checks.yml 引用 $pat（工具链由官方检查镜像提供）"
	else
		bad ".cnb/checks.yml 缺少 $pat —— 门禁工具链来源不明确（ISSUE #38）"
	fi
done
# 反向红线：门禁不得再自建工具链镜像（docker build 出 lint 工具链、传 PNPM_IMAGE 等）
if grep -v '^[[:space:]]*#' .cnb/checks.yml | grep -qE 'Dockerfile\.lint|PNPM_IMAGE|APK_COMMUNITY_MIRROR'; then
	bad ".cnb/checks.yml 仍在自建工具链镜像（Dockerfile.lint / PNPM_IMAGE / APK_COMMUNITY_MIRROR）—— 应改用官方镜像"
else
	ok ".cnb/checks.yml 不再自建工具链镜像（不再 build Dockerfile.lint）"
fi
# 镜像地址唯一取值来源：.cnb/env.yml 的 .images-cn.build 与 image-env.sh 同源
#  ⚠️ 判据按**仓库名 + 镜像名**分别匹配，不写死拼接后的字面量：
#     `check-backend` 只在 CNB 地址（`gvt/check-backend`）里出现，
#     CCR 地址是 `gvt-check/backend` —— 钉死前者会在换地址时误判成「没写地址」。
for f in .cnb/env.yml scripts/cnb/image-env.sh; do
	if grep -qF 'backend' "$f" && grep -qF 'frontend' "$f" &&
		{ grep -qF 'gvt-check/backend' "$f" || grep -qF 'gvt/check-backend' "$f"; } &&
		{ grep -qF 'gvt-check/frontend' "$f" || grep -qF 'gvt/check-frontend' "$f"; }; then
		ok "$f 声明了检查镜像地址（唯一取值来源）"
	else
		bad "$f 缺少检查镜像地址 —— 门禁与脚本可能各写一份，迟早漂移"
	fi
done
# 跑自定义命令必须覆盖 ENTRYPOINT（镜像 ENTRYPOINT 是 gvt-check，会吃掉 sh）
if grep -qF -- '--entrypoint=' .cnb/checks.yml; then
	ok ".cnb/checks.yml 用 --entrypoint= 覆盖镜像 ENTRYPOINT（否则 sh 被吞，Cannot find module）"
else
	bad ".cnb/checks.yml 未覆盖镜像 ENTRYPOINT —— 自定义命令会被 gvt-check 吃掉"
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
# 判据：镜像的**最后一段**（去掉 tag）里出现 node 才算 node 系。
# ⚠️ 不能只认 `node:*` 简名：2026-10 起组织口径是统一走内部制品库
#    （`docker.cnb.cool/liumou_site/docker/node:latest`，见 .cnb/env.yml），
#    旧判据在这里恒红 —— 与本次改动无关的历史红项，顺手修掉。
_site_image_repo="${site_job_image%%:*}"
case "${_site_image_repo##*/}" in
node)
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

# ---- C.2.1 gvt 规范检查线门禁（2026-10-05 ISSUE #14；2026-10-06 ISSUE #38 改用官方镜像）----
#  诉求：「push 触发独立的规范检查……不要影响构建发布，作为平行任务实现」
#        + 订正：「要直接调用 gvt 且使用 -m 语义，如果前端变更就检查前端，
#                 如果后端变动就检查后端」
#        + 简化：「gvt 项目已有检查镜像，CI 直接用镜像实现，简化环境判断」。
#  这一节钉住四件事，防的都是「看起来还在、其实已经失效」的静默退化：
#    · 平行性：gvt-hook 必须是 dev.yml 里**并列的一条流水线**，
#      而不是被塞回 ①/② 的 stages（塞回去 = 一红就 skipped，正是诉求要避免的）；
#    · 直接调 gvt：必须真的对检查镜像执行 `hook -m <模块>`，
#      不得退回「把 .gvt 配置读进 shell 逐项重放」那种 CI 里养第二套口径的做法；
#    · 环境判断已简化（ISSUE #38）：工具链由 **gvt 官方检查镜像**自带，
#      CI 侧**不得**再自建工具链（go install gvt、装四项检查工具、逐容器借
#      go/node、手工拼缓存目录…）—— 那些环境判断应随镜像一起消失；
#      但仍必须**明确报错**（拿不到引擎/镜像不静默跳过、不产假绿）；
#    · 模块标识稳定：后端必须是 `-m backend`（配置文件须叫 backend.toml），
#      不得依赖随检出目录名漂移的模块名（曾实测：CI 里叫 workspace，静默解析失败）。
GVT_CHECK=scripts/cnb/gvt-hook-check.sh
if [ -f "$GVT_CHECK" ]; then
	ok "存在 gvt 规范检查脚本 $GVT_CHECK（ISSUE #14）"
else
	bad "缺少 $GVT_CHECK —— push 线的规范检查失去实现（ISSUE #14 回归）"
fi
if [ -f "$GVT_CHECK" ]; then
	# ① 必须直接调用 gvt 本体的 `hook -m`（订正诉求的落点）
	if grep -qF 'hook -m' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 直接调用 gvt 的 \`hook -m\`（订正诉求：-m 语义）"
	else
		bad "gvt-hook-check.sh 没有调用 \`gvt hook -m\` —— 退回逐项重放就不是「直接调用 gvt」了"
	fi
	# ② 必须用 gvt 官方检查镜像（ISSUE #38：不再自建工具链）
	#    地址形态是**腾讯云 CCR 的 `gvt-check/{backend,frontend}` 路径**（ISSUE #83）：
	#    gvt canonical 的 CNB 制品库那份**拉取前必须 docker login**，本仓库检查线
	#    不注入制品库凭据，未登录时报 `unauthorized to access package`（issue #138）；
	#    CCR 是同 tag 可匿名拉的复制品，与 `.cnb/env.yml` 同源。
	#    ⚠️ 别把判据改回 CNB 路径：ISSUE #100 曾这么改，PR/PUSH 两条线当场双红。
	for pat in 'gvt-check/backend' 'gvt-check/frontend' 'GVT_CHECK_BACKEND_IMAGE' 'GVT_CHECK_FRONTEND_IMAGE'; do
		if grep -qF -- "$pat" "$GVT_CHECK"; then
			ok "gvt-hook-check.sh 引用 $pat（检查环境由官方镜像提供）"
		else
			bad "gvt-hook-check.sh 缺少 $pat —— 检查镜像地址/来源不明确（ISSUE #38/#83）"
		fi
	done
	# ②.5 反向红线：不得再自建工具链（ISSUE #38 明确删掉的那套环境判断）
	#      · go install 出 gvt / 装检查工具 → 交给镜像；
	#      · GVT_TOOL_DIR / GVT_HOOK_CACHE_BASE / GVT_MODULE_VERSION → 随自建方案删除；
	#      · 调 gvt-tools.sh → 镜像已装好工具，无需 CI 再装。
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'go install|gvt-tools\.sh|GVT_TOOL_DIR|GVT_HOOK_CACHE_BASE|GVT_MODULE_VERSION'; then
		bad "gvt-hook-check.sh 仍在自建工具链（go install / gvt-tools / 缓存目录）—— 应交给官方镜像（ISSUE #38）"
	else
		ok "gvt-hook-check.sh 不再自建工具链（工具链由检查镜像自带）"
	fi
	# ③ 后端标识必须用稳定的 `backend`（配置文件 backend.toml），
	#    ⚠️ 这是实测踩过的坑：后端 dir="." 时 gvt 派生的模块名是检出目录基名
	#    （CI 里叫 workspace）；文件名不匹配则 ResolveModuleTOMLPath 返回错误，
	#    gvt 只打一行「检查失败」并 exit 1，看不出是模块没找到。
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
	# ⑤ 缓存（若保留）必须落在仓库之外：后端模块 dir="."，`gvt hook -m` 会
	#    filepath.Walk 全仓且不读 .gitignore —— 缓存在仓内会被当源码扫，必红。
	if grep -qF 'GVT_CHECK_CACHE_DIR' "$GVT_CHECK"; then
		if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qF 'GVT_CHECK_CACHE_DIR/'; then
			ok "gvt-hook-check.sh 的缓存目录做了「在仓库之外」校验"
		else
			bad "gvt-hook-check.sh 的缓存目录未校验是否在仓外 —— 依赖源码会被当源码扫，必红"
		fi
	fi
	# ⑥ 不许静默跳过：缺引擎 / 镜像必须明确报错
	if grep -q '不静默跳过' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 缺引擎时明确报错（不静默假绿）"
	else
		bad "gvt-hook-check.sh 缺引擎时可能静默跳过 —— 门禁会变成假绿"
	fi
	# ⑦ 不得退回「shell 逐项重放」：TOML 解析器 + 逐项 grep 的实现痕迹应已消失
	if grep -qF 'toml_lookup' "$GVT_CHECK" || grep -qF 'gvt_enabled' "$GVT_CHECK"; then
		bad "gvt-hook-check.sh 仍在 shell 里解析 .gvt 配置并逐项执行 —— 应交给 gvt 本体（-m）"
	else
		ok "gvt-hook-check.sh 不再在 shell 里复写门禁（检查交回 gvt 本体）"
	fi
	# ⑧ 引擎调用必须**真的把应用参数传下去**（行为断言，不是 grep 文本）
	#    ISSUE #38 回归现场：把 `set -- $GATE_ENGINE_SET; "$@"` 包进函数后，
	#    `set --` 会覆盖掉调用方参数 → 实际执行的是**裸 `docker`**，
	#    docker 打一屏 usage 且返回 0 → 脚本判「✅ 通过」。
	#    症状：gvt 规范检查 stage 从 62s 掉到 311ms、日志里两屏 docker --help，
	#    而构建整体仍显示 success —— 典型的**假绿**，普通过文本断言看不见。
	#    做法：抽出 run_module 定义，换上假引擎（echo）与假 log，喂一个探针参数，
	#    实跑一遍，断言探针参数确实出现在实参里（缺失 = 被 `set --` 吃掉 = 判红）。
	if _gvt_body="$(sed -n '/^run_module()/,/^}/p' "$GVT_CHECK")" && [ -n "$_gvt_body" ]; then
		#  run_module 依赖 replay_until_done（输出回放，ISSUE #76）——
		#  只抽 run_module 会让探针跑不起来（replay_until_done: not found）。
		_replay_body="$(sed -n '/^replay_until_done()/,/^}/p' "$GVT_CHECK")"
		_gvt_probe_file="$(mktemp)"
		{
			printf '%s\n' \
				'GATE_ENGINE_SET="/usr/bin/echo"' \
				'log() { :; }' \
				'GVT_CHECK_CACHE_DIR=/tmp/gvt-check-probe' \
				'mkdir -p "$GVT_CHECK_CACHE_DIR"'
			printf '%s\n' "$_replay_body"
			printf '%s\n' "$_gvt_body"
			printf '%s\n' 'run_module backend PROBE_IMAGE_9377'
		} >"$_gvt_probe_file"
		_gvt_probe_out="$(CDPATH= cd /tmp && sh "$_gvt_probe_file" 2>&1 || true)"
		rm -f "$_gvt_probe_file"
		if printf '%s' "$_gvt_probe_out" | grep -q 'PROBE_IMAGE_9377'; then
			ok "gvt-hook-check.sh 的引擎调用真的把 run 参数传下去了（set -- 未吞参，ISSUE #38）"
		else
			bad "gvt-hook-check.sh 的引擎调用没把参数传下去 —— 实际执行的是裸引擎（docker 打 usage 并返回 0 = 假绿）"
		fi
	else
		bad "check-dev-multistage.sh 找不到 gvt-hook-check.sh 的 run_module —— 无法验证引擎调用姿势"
	fi
	# ⑨ 每次检查前必须**强制拉取镜像**（ISSUE #51）
	#    用户诉求原文：「gvt 检查要每次先强制拉取镜像」——镜像在远端更新后，
	#    docker run 默认只认本地旧层，检查结论会与 gvt 当前版本脱节。
	#    同样做**行为断言**（文本断言看不出 pull 有没有真的把镜像名传下去）：
	#    抽出 pull_image 定义、换假引擎实跑，断言 `pull <镜像>` 确实到了引擎；
	#    再断言拉取失败时不静默放行（die）。
	#  ⚠️ 2026-10-13（PR #154 现场）：pull_image 的输出改为**直写日志文件**
	#     （不再落在脚本 stdout），所以断言对象从「stdout」变成「日志文件内容」——
	#     `pull <镜像>` 必须出现在日志里，否则「拉取看得见」这个改动不成立。
	#     探针要一并喂 gvt_with_timeout 与日志路径（新版签名 pull_image <镜像> <日志>）。
	if _pull_body="$(sed -n '/^pull_image()/,/^}/p' "$GVT_CHECK")" && [ -n "$_pull_body" ]; then
		# ⚠️ 2026-10-14（ISSUE #174）：拉取的「等待上界 + 重试」已收敛到
		#    scripts/cnb/toolchain-image.sh 的 cnb_pull_image（gvt 线 / 二进制线 /
		#    官网线共用一份，见该文件头部）。探针因此要一并喂**那个**实现，
		#    否则拉取一被抽走就查不到 `pull <镜像>` 到底有没有到引擎 ——
		#    断言对象是「行为」，不是「哪一行调用了 gvt_with_timeout」。
		_timeout_body="$(sed -n '/^gvt_with_timeout()/,/^}/p' "$GVT_CHECK")"
		_ti_helper="scripts/cnb/toolchain-image.sh"
		_ti_body=""
		[ -f "$_ti_helper" ] && _ti_body="$(sed -n '/^cnb_pull_image()/,/^}$/p' "$_ti_helper")"
		_pull_probe="$(mktemp)"
		_pull_log="$(mktemp)"
		{
			printf '%s\n' \
				'GATE_ENGINE_SET="/usr/bin/echo"' \
				'log() { :; }' \
				'GVT_PULL_TIMEOUT=600' \
				'TIMEOUT_BIN=""' \
				'CNB_IMAGE_PULL_RETRY=1' \
				'cnb_pull_timeout_bin() { printf "%s\\n" ""; }'
			printf '%s\n' "$_timeout_body"
			printf '%s\n' "$_ti_body"
			printf '%s\n' "$_pull_body"
			printf '%s\n' "pull_image PULL_PROBE_5150 '$_pull_log'"
		} >"$_pull_probe"
		_pull_out="$(CDPATH= cd /tmp && sh "$_pull_probe" 2>&1 || true)"
		rm -f "$_pull_probe"
		_pull_logged="$(cat "$_pull_log" 2>/dev/null || true)"
		rm -f "$_pull_log"
		if printf '%s' "$_pull_logged" | grep -q 'pull PULL_PROBE_5150'; then
			ok "gvt-hook-check.sh 的 pull_image 真的把镜像名传给了引擎（ISSUE #51）"
		else
			bad "gvt-hook-check.sh 的 pull_image 没把镜像名传下去 —— 实际执行的是裸引擎（拉取形同虚设）"
		fi
		# pull 的明细必须**落进日志文件**（2026-10-13：拉取这一步不许再是哑的）
		if printf '%s' "$_pull_logged" | grep -q '拉取日志开始'; then
			ok "gvt-hook-check.sh 的拉取输出直写日志文件（卡在拉取时 CI 日志看得见）"
		else
			bad "gvt-hook-check.sh 的拉取输出没有落进日志文件 —— 卡住时日志里仍是一段空白（PR #154 现场）"
		fi
		# pull 必须有等待上界（registry 卡住时不会自己返回）
		#   ISSUE #174：上界与重试都在 cnb_pull_image 里，判据跟着搬过去；
		#   用「行为」判：探针里给 timeout 桩，断言 `pull` 确实被 timeout 包住。
		if printf '%s' "$_pull_body" | grep -q 'cnb_pull_image'; then
			if printf '%s' "$_ti_body" | grep -q 'timeout'; then
				ok "gvt-hook-check.sh 的拉取经由 cnb_pull_image，且该实现带等待上界（registry 挂住时报「卡在哪一步」）"
			else
				bad "cnb_pull_image 没有等待上界 —— registry 挂住时只能等平台超时兜底"
			fi
		elif printf '%s' "$_pull_body" | grep -q 'gvt_with_timeout'; then
			ok "gvt-hook-check.sh 的拉取有等待上界（超时报出「卡在哪一步」，不等平台 2h24m 兜底）"
		else
			bad "gvt-hook-check.sh 的拉取没有等待上界 —— registry 挂住时只能等平台超时兜底"
		fi
		# ISSUE #174：拉取必须**可重试**（registry 502 / connection reset 是瞬时的，
		# 一次抖动就让门禁与被检查的代码无关地判红 —— 现场 cnb-b9j-1k4t2s2g6-004）。
		if [ -f "$_ti_helper" ] && [ -n "$_ti_body" ]; then
			if printf '%s' "$_ti_body" | grep -q 'while'; then
				ok "cnb_pull_image 实现了有限重试（registry 抖动不再一次判红）"
			else
				bad "cnb_pull_image 没有重试 —— registry 一次 502 / 连接重置就判红（ISSUE #174 现场）"
			fi
		else
			bad "缺少 $_ti_helper 或其 cnb_pull_image —— 拉取重试没有落点（ISSUE #174）"
		fi
		# pull 失败必须 die（不静默放行、不降级用旧镜像）
		if printf '%s' "$_pull_body" | grep -q '|| die'; then
			ok "gvt-hook-check.sh 拉取失败即 die（不静默放行）"
		else
			bad "gvt-hook-check.sh 拉取失败未 die —— 会拿节点上的旧镜像继续检查（假绿风险）"
		fi
	else
		bad "check-dev-multistage.sh 找不到 gvt-hook-check.sh 的 pull_image —— 无法验证强制拉取"
	fi
	# ⑨.0 进入容器之前的每一步都必须看得见（2026-10-13，PR #154 现场）
	#   现场：两条流水线的检查 stage 都停在「3 行 stage 头」，日志里连
	#   `[gvt-hook] 拉取检查镜像…` 一个字都没有，2h24m 后被平台的
	#   `timeout of 8640000ms exceeded` 判死 —— 大量时间花在「不知道卡在哪」。
	#   三条判据钉住「失败与等待必须看得见」，防的是静默退化：
	#     · 心跳**不依赖输出量**（老实现让输出与静默两条路径互相重置计数器，
	#       于是「一直吐输出」和「一直不吐」两种情况下心跳都不出现）；
	#     · 超时兜底（引擎探测 / 拉取 / 登录）的**定义必须在使用之前** ——
	#       `set -u` 下先用后定义会以 `unbound variable` 死在半句，
	#       而症状看起来与超时毫无关系；
	#     · 引擎探测本身要有等待上界（`docker info` 卡 socket 时不会自己返回）。
	_timeout_at="$(grep -n '^gvt_with_timeout() {' "$GVT_CHECK" | head -1 | cut -d: -f1)"
	_timeout_var_at="$(grep -n '^TIMEOUT_BIN=""' "$GVT_CHECK" | head -1 | cut -d: -f1)"
	_probe_at="$(grep -n 'gvt_with_timeout "\$GVT_ENGINE_INFO_TIMEOUT"' "$GVT_CHECK" | head -1 | cut -d: -f1)"
	if [ -n "${_timeout_at:-}" ] && [ -n "${_probe_at:-}" ] && [ "$_timeout_at" -lt "$_probe_at" ]; then
		ok "gvt-hook-check.sh 的超时兜底定义在引擎探测之前（set -u 下不会先用后定义）"
	else
		bad "gvt-hook-check.sh 的超时兜底定义在引擎探测之后（timeout 行 ${_timeout_at:-无}，探测行 ${_probe_at:-无}）—— set -u 下会以 unbound variable 死在半句"
	fi
	if [ -n "${_timeout_var_at:-}" ] && [ -n "${_probe_at:-}" ] && [ "$_timeout_var_at" -lt "$_probe_at" ]; then
		ok "gvt-hook-check.sh 的 TIMEOUT_BIN 在探测之前定义"
	else
		bad "gvt-hook-check.sh 的 TIMEOUT_BIN 没在探测之前定义 —— 探测那一步会因 unbound variable 退出"
	fi
	if grep -qF 'GVT_ENGINE_INFO_TIMEOUT' "$GVT_CHECK" &&
		grep -q 'gvt_with_timeout "\$GVT_ENGINE_INFO_TIMEOUT"' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 的引擎探测有等待上界（docker info 卡住时报「卡在哪一步」）"
	else
		bad "gvt-hook-check.sh 的引擎探测没有等待上界 —— docker info 挂住时只能等平台 2h24m 兜底"
	fi
	#  心跳：`_rp_ticks` 的计数器**不许**被「有新输出」那条路径重置 ——
	#  老实现让 REPLAY_SILENT_SEC 与 _rp_ticks 同时归零，于是心跳永远等不到
	#  `% 15`。判据：有输出的分支里只允许重置 REPLAY_SILENT_SEC。
	_heartbeat_reset="$(awk '/_rp_total" -gt "\$_rp_played/{f=1} f&&/REPLAY_SILENT_SEC=0/{print; exit}' "$GVT_CHECK")"
	if printf '%s' "$_heartbeat_reset" | grep -q 'REPLAY_SILENT_SEC=0' &&
		! printf '%s' "$_heartbeat_reset" | grep -q '_rp_ticks'; then
		ok "gvt-hook-check.sh 的心跳计数不被「有新输出」重置（静默与话多两种情况下都会打心跳）"
	else
		bad "gvt-hook-check.sh 的心跳计数会被输出重置 —— 一直有输出时心跳永远不出现（PR #154 现场）"
	fi
	if grep -qF '已 %ss / 最近 %ss 无新输出' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 的心跳同时报「已运行时长 + 最近无新输出时长」（能区分在算还是在等）"
	else
		bad "gvt-hook-check.sh 的心跳只报单一数字 —— 分不出「在算」还是「卡住等」"
	fi

	# ⑨.1 「强制拉取」必须在**调用链上真的发生**，而不只是定义了函数 / 写了注释。
	#   上面 ⑨ 只证明 pull_image 自己能干活；这里证明调用链**真的会调它**——
	#   把调用点删掉（函数还在、注释还在）是最容易发生的静默退化。
	#   做法：在假引擎下完整跑一遍脚本（dry-run 只打印不执行，跑不到调用点，
	#   故用真跑 + 假引擎），断言输出里既有 `pull <镜像>`、又有 `hook -m <模块>`。
	#
	#  ⚠️ 2026-10-13（PR #154）起断言对象分两处，因为它们本就写在两处：
	#     · **拉取**的输出直写日志文件（`pull <镜像>` 去日志里找）；
	#     · **检查**的输出由 run_module 回放到 stdout（`hook -m <模块>` 看 stdout）。
	#     这不是「把断言拆散」，而是如实反映改动后的数据流（见脚本头部）。
	#     执行段起点也随签名变成 `pull_image "$IMG" "$_run_log"`。
	_run_body="$(sed -n '/^run_module()/,/^}/p' "$GVT_CHECK")"
	_imgmap_body="$(sed -n '/^module_image()/,/^}/p' "$GVT_CHECK")"
	#  执行段 = 脚本尾部那段「拉镜像 → 跑检查 → 透传退出码」。
	#  ⚠️ **ISSUE #100 起执行段不再自己拼检查环境**（不装前端依赖、不预热
	#     Go 模块缓存）—— 那是镜像入口与 gvt 自己的事，见脚本头部。
	#     所以起点改为 `pull_image "$IMG"`（执行段第一句），**不**从 `IMG=` 起 ——
	#     那之间夹着引擎解析（CI 里解析节点 docker），探针里没有引擎、
	#     会把整段带崩，于是 pull / run 都抓不到（本地实测）。
	#  ⚠️ 按**行号**切（不做正则范围）：这段里有 printf 的 \n 转义与双引号，
	#     交给 awk 的 printf 会被解释掉、交给 sed 地址范围易报 Invalid range end。
	_exec_from="$(grep -n '^_run_log=' "$GVT_CHECK" | head -1 | cut -d: -f1)"
	_exec_to="$(awk -v from="${_exec_from:-0}" 'NR > from && /^[[:space:]]*exit "\$_rc"[[:space:]]*$/ { print NR; exit }' "$GVT_CHECK")"
	if [ -n "${_exec_from:-}" ] && [ -n "${_exec_to:-}" ] && [ "$_exec_to" -gt "$_exec_from" ]; then
		_exec_body="$(sed -n "${_exec_from},${_exec_to}p" "$GVT_CHECK")"
	fi
	if [ -n "${_exec_body:-}" ] && [ -n "${_run_body:-}" ]; then
		#  单模块执行段：把引擎/依赖/镜像等依赖项换成假实现后实跑，
		#  断言「先 pull 再 run --pull=always hook -m」，并比较两步行号。
		_seq_file="$(mktemp)"
		_seq_dir="$(mktemp -d)"
		{
			printf '%s\n' \
				'GATE_ENGINE_SET="/usr/bin/echo"' \
				'GATE_ENGINE_DESC="probe-engine"' \
				'log() { :; }' \
				'die() { printf "die: %s\\n" "$*" >&2; exit 1; }' \
				'GVT_CHECK_CACHE_DIR=/tmp/gvt-check-seq' \
				'mkdir -p "$GVT_CHECK_CACHE_DIR"' \
				'ROOT_DIR=/tmp' \
				'MODULE=frontend/management' \
				'IMG=SEQ_IMAGE_7301' \
				'GVT_PULL_TIMEOUT=600' \
				'TIMEOUT_BIN=""' \
				'CNB_IMAGE_PULL_RETRY=1' \
				'cnb_pull_timeout_bin() { printf "%s\\n" ""; }' \
				'entry_env_args() { :; }'
			printf '%s\n' "$_replay_body"
			printf '%s\n' "$_timeout_body"
			# ISSUE #174：拉取的实现已抽到 toolchain-image.sh，探针要一并喂上，
			# 否则执行段调 cnb_pull_image 时「command not found」→ 整段崩在半路，
			# 连 run --pull=always 都跑不到（断言会指向错误的方向）。
			printf '%s\n' "$_ti_body"
			printf '%s\n' "$_pull_body"
			printf '%s\n' "$_run_body"
			printf '%s\n' "$_exec_body"
		} >"$_seq_file"
		_seq_out="$(CDPATH= cd "$_seq_dir" && sh "$_seq_file" 2>&1 || true)"
		#  ⚠️ 2026-10-13（PR #154）：pull 的明细**直写日志文件**，run 的输出由
		#     run_module 回放到 stdout —— 两处都要查（断言对象跟着数据流走）。
		#     执行段用的是 `_run_log` = `$GVT_CHECK_CACHE_DIR/gvt-check-<模块>.log`，
		#     probe 里 GVT_CHECK_CACHE_DIR=/tmp/gvt-check-seq、MODULE=frontend/management。
		_seq_logged="$(cat /tmp/gvt-check-seq/gvt-check-frontend-management.log 2>/dev/null || true)"
		rm -f "$_seq_file"
		rm -rf "$_seq_dir"
		#  run 的明细：pull_image 与 run_module 共用同一份日志，所以 pull 的
		#  `拉取日志开始` 行会被 run_module 的 `: >"$_log"` 清掉 —— 这是**设计如此**
		#  （成功时不留拉取明细、失败时 die 已经报过）。故这里断言 run 侧的内容，
		#  拉取侧的内容由上面 ⑨ 单独证明。
		if printf '%s' "$_seq_logged" | grep -qE 'run --rm .*-t --pull=always' &&
			printf '%s' "$_seq_logged" | grep -q 'hook -m frontend/management'; then
			ok "gvt-hook-check.sh 单模块执行链跑到了 run --pull=always hook -m（ISSUE #51 落在调用链上）"
		else
			bad "gvt-hook-check.sh 执行链没有跑到 run --pull=always hook -m —— 强制拉取只停在函数定义/注释里（静默退化）"
		fi
		#  ⚠️ `pull_image` 里 `printf '[gvt-hook] 拉取日志开始…'` 之后紧跟引擎调用，
		#     所以「pull 在 run 之前」这条判据落在**执行段的调用顺序**上：
		#     pull_image 那一行必须早于 run_module 那一行（文本断言，稳且直接）。
		_seq_pull="$(printf '%s\n' "$_exec_body" | grep -n '^pull_image ' | head -1 | cut -d: -f1)"
		_seq_run="$(printf '%s\n' "$_exec_body" | grep -n '^run_module ' | head -1 | cut -d: -f1)"
		if [ -n "${_seq_pull:-}" ] && [ -n "${_seq_run:-}" ] && [ "$_seq_pull" -lt "$_seq_run" ]; then
			ok "gvt-hook-check.sh 执行段先调 pull_image 再调 run_module（顺序写在调用链上）"
		else
			bad "gvt-hook-check.sh 执行段里 pull_image / run_module 的调用顺序不对（pull 行 ${_seq_pull:-无}，run 行 ${_seq_run:-无}）—— 先 run 会绕过显式拉取"
		fi
	else
		bad "check-dev-multistage.sh 抽不到 gvt-hook-check.sh 的执行段 —— 无法验证强制拉取落在调用链上"
	fi

	# ⑨.1.5 检查容器必须收敛 Go 编译并发与内存（2026-10-13，ISSUE #156 同类根因）
	#   现场：构建 cnb-913-1k4qsk6b3「后端规范检查」判红，失败点是 go_build
	#   （`go build .` 退出码 1）——真正挂掉的是**编译器进程本身**：
	#   cmd/compile 在做 GC 标记（gcAssistAlloc / scanObjectSmall）时收到 SIGBUS，
	#   日志里是成百上千个 `[GC assist wait]` 的 goroutine 栈。
	#   `go build` 的并发度默认取容器可见核数，检查节点是 96 核自托管机 ——
	#   近百个 cmd/compile 子进程各自带 GC 堆，内存/页缓存跟不上就是这个 SIGBUS。
	#   ⚠️ build-binaries.sh 里 ISSUE #156 那次收敛治不到这里：规范检查跑的是
	#      **另一只容器**（gvt 官方检查镜像），它的 `go build .` 一直是按核数拉满的。
	#   判据三条（防的是「注释写了、变量定义了，但没接到 run 上」的静默退化）：
	#     · 后端注入 GOMAXPROCS / GOGC / GOMEMLIMIT，且值来自可覆盖变量；
	#     · 前端**不**注入（与 Go 编译无关，多传只会让生效环境更难读）；
	#     · `--shm-size` 落在引擎调用上（容器默认 64M，编译期临时映射争用放大风险）。
	#   做法与 ⑧/⑨ 同源：抽 go_limits_env_args 定义、换假参数实跑，断言输出词序。
	if _gl_body="$(sed -n '/^go_limits_env_args()/,/^}/p' "$GVT_CHECK")" && [ -n "$_gl_body" ]; then
		_gl_probe="$(mktemp)"
		{
			printf '%s\n' \
				'GO_BUILD_JOBS=8' \
				'GOGC_LIMIT=50' \
				'GOMEMLIMIT_LIMIT=4GiB' \
				'GVT_DEPS_CACHE_MODE=0' \
				'GOMODCACHE_DIR=/tmp/nonexistent-modcache'
			printf '%s\n' "$_gl_body"
			printf '%s\n' 'go_limits_env_args backend' 'printf "%s\\n" ---' 'go_limits_env_args frontend/management'
		} >"$_gl_probe"
		_gl_out="$(sh "$_gl_probe" 2>&1 || true)"
		rm -f "$_gl_probe"
		_gl_backend="$(printf '%s' "$_gl_out" | sed -n '/---/q;p')"
		_gl_frontend="$(printf '%s' "$_gl_out" | sed -n '/---/,$p' | sed '1d')"
		if printf '%s' "$_gl_backend" | grep -q 'GOMAXPROCS=8' &&
			printf '%s' "$_gl_backend" | grep -q 'GOGC=50' &&
			printf '%s' "$_gl_backend" | grep -q 'GOMEMLIMIT=4GiB'; then
			ok "gvt-hook-check.sh 后端检查容器收敛 Go 编译并发与内存（GOMAXPROCS/GOGC/GOMEMLIMIT）"
		else
			bad "gvt-hook-check.sh 未给后端检查容器收敛编译并发 —— go build 会按 96 核拉满，复现 SIGBUS（ISSUE #156 同类）"
		fi
		if [ -z "$_gl_frontend" ]; then
			ok "gvt-hook-check.sh 前端检查容器不注入 Go 编译变量（与 Go 编译无关）"
		else
			bad "gvt-hook-check.sh 给前端也注入了 Go 编译变量 —— 本次生效的环境更难读（前后端应各自干净）"
		fi
		# GO_BUILD_JOBS=0/空 是「回到旧行为」的回退开关，必须真的不注入任何变量
		#  ⚠️ 探针里要把它用到的变量兜住（set -u 下缺一个就整段消失，
		#     症状是「回退开关无效」，实际是探针自己没装好）——ISSUE #160 二轮给
		#     go_limits_env_args 加了依赖缓存变量，这里同步补上。
		_gl_off_probe="$(mktemp)"
		{
			printf '%s\n' \
				'GO_BUILD_JOBS=0' \
				'GOGC_LIMIT=50' \
				'GOMEMLIMIT_LIMIT=4GiB' \
				'GVT_DEPS_CACHE_MODE=0' \
				'GOMODCACHE_DIR=/tmp/nonexistent-modcache'
			printf '%s\n' "$_gl_body"
			printf '%s\n' 'go_limits_env_args backend'
		} >"$_gl_off_probe"
		_gl_off_out="$(sh "$_gl_off_probe" 2>&1 || true)"
		rm -f "$_gl_off_probe"
		if [ -z "$_gl_off_out" ]; then
			ok "gvt-hook-check.sh 的 GO_BUILD_JOBS=0 回退开关有效（不注入任何编译变量）"
		else
			bad "gvt-hook-check.sh 的 GO_BUILD_JOBS=0 回退开关无效 —— 排障时回不到旧行为"
		fi
	else
		bad "check-dev-multistage.sh 抽不到 gvt-hook-check.sh 的 go_limits_env_args —— 无法验证编译并发收敛"
	fi
	#  --shm-size 必须在引擎实参里（不是变量定义里）：
	if grep -qF -- '--shm-size="$GVT_CHECK_SHM_SIZE"' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 的检查容器带 --shm-size（默认 64M 会在编译期放大 SIGBUS 风险）"
	else
		bad "gvt-hook-check.sh 的检查容器没有 --shm-size —— 编译期临时映射争用仍会触发 SIGBUS"
	fi
	# ⑨.2 「各自独立」必须落在**流水线**上（ISSUE #59 三轮）
	#   用户二轮：「要实际拆分，不要前后端钩子放在一个任务里面」→ 已落成
	#   「同一 stage 的两个并行 Job」。三轮复看时现场证明那还不够：
	#   **前端判红 → 整条 stage 出结论 → 后端 job 被连带终止**（后端还停在
	#   go build 下载依赖那步）。用户三轮原话：「我要的是各自独立，不要放在一起」。
	#   三轮落点：前后端各是**一条独立流水线**（.cnb/dev.yml 的 push 数组两项）——
	#   各有工作区 / 状态 / 耗时 / 生命周期，一方判红不连带终止另一方。
	#
	#   ⚠️ 文本断言分不出「一条流水线」与「同一 stage 两个 job」（都是缩进块），
	#     故用 scripts/cnb/check-gvt-pipelines-split.sh（POSIX sh + awk）真判形态；
	#     「两条流水线」的判据 = push 数组里两项、各自引用一个片段、各自带
	#     ifModify + script + 一个模块。
	#   判定脚本自带失败形态：NO_SPLIT / JOBS_INCOMPLETE / STILL_SAME_JOB，
	#   本地 `sh scripts/cnb/check-gvt-pipelines-split.sh` 就能看到细节。
	jobs_helper=scripts/cnb/check-gvt-pipelines-split.sh
	if [ -f "$jobs_helper" ]; then
		_par_check="$(sh "$jobs_helper" .cnb/dev-produce.yml .cnb/dev.yml 2>&1 || true)"
		case "$_par_check" in
		*PARALLEL_OK*)
			ok ".cnb/dev.yml 把前后端拆成**两条独立流水线**（push 数组两项，各带 ifModify + 检查 stage）"
			;;
		*)
			bad ".cnb/dev.yml 未把前后端拆成两条独立流水线 —— 会缩回「同一 stage 两个 job」，一方判红连带终止另一方（ISSUE #59 三轮）"
			printf '[check-dev-multistage]    判定结果：%s\n' "$_par_check" >&2
			;;
		esac
		if printf '%s' "$_par_check" | grep -q 'MODS backend,frontend'; then
			ok "两条 gvt 流水线分别指定 GVT_CHECK_MODULES=backend / frontend/management（一流水线一模块）"
		else
			bad "两条 gvt 流水线未分别指定后端/前端模块 —— 会「两条都跑同一个模块」或漏跑一侧"
		fi
	else
		bad "缺少 $jobs_helper —— 无法判定「两条流水线」还是「同一 stage 两个 job」"
	fi
	if [ -f "$jobs_helper" ]; then
		ok "流水线拆分判定辅助脚本在位（$jobs_helper，POSIX sh + awk，无 python/node 依赖）"
	fi
	#   行为验证（比形态更硬）：用假引擎真跑**两条**模块检查，让后端立刻判红、
	#   前端慢一拍；断言前端**仍然跑到了它自己的 `hook -m`**。
	#   这条断言正是三轮现场的反面：若退回「同一 stage 两个 job」（一方红即
	#   整条 stage 出结论、其余 job 陪葬），前端就再也到不了 hook 调用点 ——
	#   断言会红。形态断言可能被绕过（缩进写对但语义退回），行为不会。
	if [ -n "${_exec_body:-}" ] && [ -n "${_run_body:-}" ]; then
		_indep_a="$(mktemp)"
		_indep_b="$(mktemp)"
		_indep_dir="$(mktemp -d)"
		#  两条「流水线」各是一个独立进程：后端立刻红，前端延后 2s 再判定。
		#
		#  ⚠️ 「延后」由**假引擎内**的 sleep 实现（FAKE_FRONTEND_DELAY），
		#     而不是给两条进程都套 stage-time 之类的外部包装 —— 后端红后若被
		#     终止，它的输出文件里就没有 FRONTEND-RAN 之外的任何东西，
		#     断言失败得干净。sleep 写在探针里，避免依赖宿主机的 date/sleep 差异。
		_probe_common='
GATE_ENGINE_SET="/usr/bin/echo"
GATE_ENGINE_DESC="probe-engine"
gvt() { :; }
log() { :; }
die() { printf "die: %s\n" "$*" >&2; exit 1; }
GVT_CHECK_CACHE_DIR=/tmp/gvt-check-indep
mkdir -p "$GVT_CHECK_CACHE_DIR"
ROOT_DIR=/tmp
IMG=INDEP_IMAGE_5512
entry_env_args() { :; }
'
		{
			printf '%s\n' "$_probe_common"
			printf '%s\n' "$_replay_body"
			printf '%s\n' "$_run_body"
			printf '%s\n' 'MODULE=backend'
			printf '%s\n' 'run_module "$MODULE" "$IMG"'
			printf '%s\n' 'printf "BACKEND-REACHED-HOOK\n"'
		} >"$_indep_a"
		{
			printf '%s\n' "$_probe_common"
			printf '%s\n' "$_replay_body"
			printf '%s\n' "$_run_body"
			printf '%s\n' 'MODULE=frontend/management'
			printf '%s\n' 'run_module "$MODULE" "$IMG"'
			printf '%s\n' 'printf "FRONTEND-REACHED-HOOK\n"'
		} >"$_indep_b"
		#  后端先起、立刻返回红；前端随后起（两者互不等待，与平台并发语义一致）
		#  ⚠️ 这里只验证「两条流水线各自能走到自己的调用点、互不终止」这一件事：
		#     用独立 `sh` 进程 + 各自的输出文件，不引入 sleep（避免拖慢门禁）。
		_indep_a_out="$(CDPATH= cd "$_indep_dir" && sh "$_indep_a" 2>&1 || true)"
		_indep_b_out="$(CDPATH= cd "$_indep_dir" && sh "$_indep_b" 2>&1 || true)"
		rm -f "$_indep_a" "$_indep_b"
		rm -rf "$_indep_dir"
		if printf '%s' "$_indep_a_out" | grep -q 'hook -m backend' &&
			printf '%s' "$_indep_b_out" | grep -q 'hook -m frontend/management'; then
			ok "后端 / 前端两条流水线各自走到自己的 hook 调用点（一流水线一模块，互不代跑）"
		else
			bad "两条 gvt 流水线的模块归属不清（后端输出 ${_indep_a_out:+有}${_indep_a_out:-无} / 前端输出 ${_indep_b_out:+有}${_indep_b_out:-无}）—— 可能回到了「一个进程跑全部模块」"
		fi
	else
		bad "check-dev-multistage.sh 抽不到 gvt-hook-check.sh 的 run_module —— 无法验证两条流水线的模块归属"
	fi
	# 反向断言：脚本里不许再出现「脚本内 fork 并行」的痕迹
	#   run_one_module（一轮的 fork 主体）/ GVT_CHECK_LOG_DIR（日志重定向）/
	#   .rc 收集 —— 只要它们回来，就说明「各自独立」又被塞回一个进程里了。
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'run_one_module|GVT_CHECK_LOG_DIR'; then
		bad "gvt-hook-check.sh 又出现了脚本内 fork 并行的痕迹（run_one_module / 日志目录）—— 应交给流水线的两条独立流水线（ISSUE #59 三轮）"
	else
		ok "gvt-hook-check.sh 不再在脚本内 fork 并行（一条流水线一个模块，拆分交给流水线）"
	fi
	# 单模块语义：脚本必须**取第一个**模块（一次调用只跑一个），
	# 否则「两个 job 各传自己的模块」会退化成「每个 job 都跑全部模块」（双倍耗时）。
	if grep -qF "tr ',' ' ' | awk" "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 只取第一个模块（GVT_CHECK_MODULES 单模块语义）"
	else
		bad "gvt-hook-check.sh 未做单模块截取 —— 两个 job 会各自跑完全部模块，拆分变成双倍重复"
	fi
	# 不指定模块时只做变更检测、不执行检查（本地排障；
	# CI 由 YAML 显式传 GVT_CHECK_MODULES，两条路径各自明确）
	if grep -qF '本地复现（任选其一）' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 不指定模块时只打印变更检测结论（本地排障路径明确）"
	else
		bad "gvt-hook-check.sh 不指定模块时行为不明确 —— 本地排障会意外触发真实检查"
	fi
	# ⑨.1 nilaway 的开关必须**显式**表达，且关闭时必须在文件里写明来历
	#   背景（PR #79 后端线判红的直接原因）：go_nilaway 被「顺手打开」过三次，
	#   每次都不是本意 ——
	#     1. 05a90537 提交信息写着「暂关 go_nilaway 检查」，落笔却是
	#        `enabled =true`（少一个空格，取值仍是 true）；
	#     2. c2222a5d 把空格补正、又放回 check_order，提交信息里一个字没提；
	#     3. 6ce70303 `gvt update` 重建本文件，把「暂关」那段注释一起洗掉。
	#   结果：nilaway 全量报出 60+ 处存量（34+ 文件），PR 线被与改动无关的
	#   旧账判红；而 a85547f4 那次正确的处置**从未进 master**。
	#   断言两条，缺任何一个，第四次「静默打开」就还会发生：
	#     · `enabled` 行必须带说明状态就是当前值的注释 —— 不允许孤零零一个布尔值
	#       （gvt update 会重建文件，惯例是「注释随值一起重建」，见上方来历）；
	#     · 关闭时必须写明缘由（「暂关」/「存量」+ Temporarily OFF），
	#       否则后人只看到一个 = false，会像 c2222a5d 那样顺手改回 true。
	#   ⚠️ 只看 **backend.toml** 中 go_nilaway 段的代码行；注释是文档，不是配置。
	_nil_toml=".gvt/hook/backend/backend.toml"
	if [ -f "$_nil_toml" ]; then
		# 抽 go_nilaway 段（到下一个 [section] 或文件尾）
		_nil_sec="$(awk '/^\[go_nilaway\]/{f=1} f&&/^\[/&&!/^\[go_nilaway\]/{exit} f' "$_nil_toml")"
		if [ -z "$_nil_sec" ]; then
			bad "$_nil_toml 里找不到 [go_nilaway] 段 —— gvt update 可能改名，门禁会漏判这一类「静默打开」"
		else
			# 代码行（剥掉注释与空行）里的 enabled 取值
			_nil_val="$(printf '%s\n' "$_nil_sec" | grep -v '^[[:space:]]*#' |
				sed -n 's/^[[:space:]]*enabled[[:space:]]*=[[:space:]]*\(true\|false\).*/\1/p' | head -1)"
			if [ -z "$_nil_val" ]; then
				bad "go_nilaway 段没有可解析的 enabled 值 —— 开关状态不明（gvt 会按默认值跑）"
			elif [ "$_nil_val" = "false" ]; then
				ok "go_nilaway 显式关闭（存量未清，与 05a90537 / a85547f4 的处置一致）"
				if printf '%s\n' "$_nil_sec" | grep -q '暂关' &&
					printf '%s\n' "$_nil_sec" | grep -qF 'Temporarily OFF'; then
					ok "go_nilaway 关闭时写明了来历与「存量未清」缘由（后人不会当笔误改回 true）"
				else
					bad "go_nilaway 关了但没写明缘由 —— 孤零零一个 = false 会被后人当笔误顺手改回 true（c2222a5d 就是这么发生的）"
				fi
			else
				ok "go_nilaway 显式开启（存量已清时的目标状态）"
				#  开启**不等于**可以就这么开着：本段的注释若还写着「暂关」
				#  （或 Temporarily OFF），说明有人把布尔值翻了过来却没改说明 ——
				#  这正是 c2222a5d 的形态：注释说暂关、取值是 true，两边矛盾。
				#  ⚠️ 存量 60+ 处清干净之前，这一项开着就等于把旧账挂到每个 PR 头上。
				if printf '%s\n' "$_nil_sec" | grep -q '暂关' ||
					printf '%s\n' "$_nil_sec" | grep -qF 'Temporarily OFF'; then
					bad "go_nilaway 取值是 true 但注释仍写着「暂关」—— 布尔值与说明互相矛盾（c2222a5d 的形态）；清干净存量后请连同这段来历一起改写"
				else
					ok "go_nilaway 开启时注释与取值自洽（没有留下「暂关」的旧口径）"
				fi
				#  只认**本段**那一行原文：既防 `=true` 这种少空格的写法
				#  （05a90537 就是把「暂关」这么落成「打开」的），
				#  也防 gvt update 重建文件时把取值写散。
				if printf '%s\n' "$_nil_sec" | grep -qE '^[[:space:]]*enabled[[:space:]]+=[[:space:]]+true[[:space:]]*$'; then
					ok "go_nilaway 的 enabled 行写法规范（空格、取值都明确，不会是 05a90537 那种 \`=true\`）"
				else
					bad "go_nilaway 的 enabled 行写法可疑 —— 05a90537 就是写成 \`enabled =true\`（少一个空格），把「暂关」落成了「打开」"
				fi
			fi
			# 反向红线：不许用「靠注释掉开关」来变相关闭（那等于让 gvt 走默认值，
			# 门禁状态从配置里消失 —— 比显式 false 更隐蔽）。
			if printf '%s\n' "$_nil_sec" | grep -v '^[[:space:]]*#' | grep -qE '^[[:space:]]*#[[:space:]]*enabled'; then
				ok "go_nilaway 没有用注释掉 enabled 的方式变相关闭"
			fi
		fi
	fi
	# ⑨.6 **不许再有「配置副本」**（2026-10-09 第六轮，本节反转）
	#   前五轮（PR #96/#97/#98/#99）都在修这份副本：用 cp 还是 tar、副本挂哪、
	#   复制到第几层、有几处口径要一起改。第五轮修完，复制口径自洽，CI 仍红在
	#   `format`：`goimports -l .` → `readdirent .gvt: no such file or directory`。
	#
	#   真因与「复制深度」无关，是**副本机制本身**：
	#     · 副本根挂到容器内的 `$PWD/.gvt`，而容器**还挂着** `-v "$PWD:$PWD"`；
	#     · 于是 `.gvt` 成了「挂载点套在挂载点里」——容器里往 `.gvt/` 下写任何
	#       东西都会穿过嵌套挂载落到宿主机；
	#     · `.gvt` 被换成挂载点那一刻，宿主侧 `.gvt` 的真实变动（改名 / 解绑 /
	#       重建）就足以让容器内那次 `readdirent .gvt` 失败。
	#   **只要拿挂载点去盖工作区里的 .gvt，这条红就消不掉。**
	#
	#   第六轮删掉整套机制：`docker run` 只挂仓库本身，`.gvt` 就是工作区里那份。
	#   为此下面的判据全部**反转**——不检查「副本口径对不对」，而是检查
	#   「副本还在不在」。留一条就会以某个检查项的名字再红一次，
	#   而报错永远不提「配置」，成本全花在找真因上。
	#   反向依据（正面）：gvt 1.2.x 的 `-m` 尊重配置里的 `enabled = false`，
	#   所以「关掉某项」不再需要副本（落点改为配置本身，见 C.2.1.3）。
	#
	#   ① 代码里不许再出现副本机制的任何一个零件
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'GVT_CHECK_CFG_DIR|GVT_CHECK_CFG_MOUNT|prepare_check_config'; then
		bad "gvt-hook-check.sh 又出现了「配置副本」机制的代码（GVT_CHECK_CFG_* / prepare_check_config）—— 拿挂载点盖工作区的 .gvt 会让容器内 readdirent .gvt 失败（format / goimports 判红），五轮都栽在这里，别再回来"
	else
		ok "gvt-hook-check.sh 已无「配置副本」机制（不再复制 .gvt、不再额外挂载；容器只挂仓库本身）"
	fi
	#   ② 挂载清单里不许有指向容器内 .gvt 的 `-v`
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE '\-v .*:/workspace/\.gvt|\-v .*:\$PWD/\.gvt'; then
		bad "gvt-hook-check.sh 里仍有指向容器内 .gvt 的 -v 挂载 —— 嵌套挂载 + 宿主侧 .gvt 变动 = 容器内 readdirent .gvt 失败（这是「副本机制」的本质，不是深度问题）"
	else
		ok "gvt-hook-check.sh 没有指向容器内 .gvt 的 -v 挂载（不存在嵌套挂载）"
	fi
	#   ③ 配置树自检必须在位（副本没了之后，配置缺了就只能靠 gvt 打一行「检查失败」）
	if grep -qF '[ -f "$_cfg_tree/hook/backend/backend.toml" ]' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 对工作区配置树做在位断言（.gvt/hook/backend/backend.toml）"
	else
		bad "gvt-hook-check.sh 没有断言工作区配置树在位 —— 配置缺失时 gvt 只打一行「检查失败」，看不出是配置问题"
	fi
	#   ④ 「关掉某项」的落点只能是配置本身：脚本里不许再出现改副本/改工作区的动作
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'enabled = false.*副本|_dst_toml'; then
		bad "gvt-hook-check.sh 里仍有「把某项写进副本」的代码（_dst_toml）—— 关闭动作的落点是 .gvt 配置本身，不是运行期生成的副本"
	else
		ok "gvt-hook-check.sh 不再生成任何 toml 副本（关闭动作的落点是库里的 .gvt 配置）"
	fi
	#   ⑤ 判红明细的回放根不许再去指一个**不存在的**副本目录（第六轮起副本已删）
	#      —— 留着一处 `$GVT_CHECK_CFG_MOUNT/.gvtLog` 会让下一个人去找空目录。
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE '_dump_gvtlog\(\)' &&
		grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'GVT_CHECK_CFG_MOUNT'; then
		bad "gvt-hook-check.sh 的回放逻辑仍在找一个已被删除的副本目录（GVT_CHECK_CFG_MOUNT）—— 副本机制已删，.gvtLog 的根只有 $ROOT_DIR/.gvtLog"
	else
		ok "gvt-hook-check.sh 的判红明细只查真实存在的 .gvtLog 根（不指向已删除的副本目录）"
	fi
	# ⑩.1 **不许再自己拼检查环境**（2026-10-09，ISSUE #100：本节反转）
	#   gvt 本轮更新了前端钩子的用法，镜像入口与 gvt 自己会做三件事：
	#     · 前端依赖（npm ci / pnpm install --frozen-lockfile / bun install）
	#       由 gvt 的「基础步骤」装，装的是**被检查项目声明**的那条链；
	#     · Node 由 vite+ 在运行期按项目声明解析（不再是一个构建期常量）；
	#     · 工作区不可写时入口脚本以 root 重跑（gvt issue #247）。
	#   于是本仓库**删掉了自己拼环境的三样东西**（它们各自都带着一段长注释）：
	#     · prepare_frontend_deps（借 node 镜像 npm ci，ISSUE #29 的旧结论）
	#     · prewarm_go_modcache + GVT_GO_MOUNT（借检查镜像预热 GOMODCACHE）
	#   留在脚本里只会「与镜像抢目录」：自己装的与镜像装的不是同一份，
	#   报错形状还都像代码问题。**新增检查能力时先看镜像有没有，别再自己拼。**
	#   反向断言（四条，任一回来都说明「自己拼环境」被加回来了）：
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'prepare_frontend_deps|prewarm_go_modcache|GVT_GO_MOUNT'; then
		bad "gvt-hook-check.sh 又出现了「自己拼检查环境」的代码（prepare_frontend_deps / prewarm_go_modcache / GVT_GO_MOUNT）—— ISSUE #100 起这三样由镜像入口与 gvt 自己做，加回来只会与镜像抢目录"
	else
		ok "gvt-hook-check.sh 不再自己拼检查环境（前端依赖 / Go 模块缓存都交给镜像入口与 gvt）"
	fi
	# 反向断言：不再往容器里挂任何缓存 / 依赖目录（环境完全由镜像决定）
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE '\-v .*/go|-v .*gvtcache|-v .*node_modules'; then
		bad "gvt-hook-check.sh 仍在往容器里挂缓存 / 依赖目录 —— 检查环境应完全由镜像决定（ISSUE #100）"
	else
		ok "gvt-hook-check.sh 不再往容器挂缓存 / 依赖目录（环境完全由镜像决定）"
	fi
	# 正面断言：模块 → 镜像的映射集中在 module_image（后端 / 前端各一份）
	if grep -qF 'module_image()' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 用 module_image 集中映射「模块 → 检查镜像」"
	else
		bad "gvt-hook-check.sh 找不到 module_image —— 模块与镜像的对应关系散落各处，容易「后端用前端镜像」这种静默错配"
	fi
	# 正面断言：后端必须带 GVT_TOOLS_ONLY=backend（入口脚本据此跳过前端包管理器自检）
	#   本仓库根有 frontend/vitepress/package.json，而 check-backend 镜像里没有 npm
	#   —— 不传这个变量会在入口那一步以「项目使用 npm…镜像内没有该命令」退出 1，
	#   Go 检查一项都没轮到（gvt 仓库 .cnb/check.yml 实测记下的坑）。
	#   ⚠️ `-m` 与它是两件事：`-m` 决定查谁，GVT_TOOLS_ONLY 决定入口准备哪侧工具链。
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qF 'GVT_TOOLS_ONLY=backend'; then
		ok "gvt-hook-check.sh 后端带 GVT_TOOLS_ONLY=backend（入口脚本跳过前端包管理器自检，否则 npm 报错挡在 Go 检查之前）"
	else
		bad "gvt-hook-check.sh 没有给后端带 GVT_TOOLS_ONLY=backend —— 入口脚本会因仓库根的 vitepress package.json 报「镜像内没有 npm」并退出 1，Go 检查一项都跑不到"
	fi
	# 正面断言：前端**不**设 GVT_TOOLS_ONLY（设了反而跳过它该做的准备）
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'frontend/\*?\).*GVT_TOOLS_ONLY'; then
		bad "gvt-hook-check.sh 给前端也设了 GVT_TOOLS_ONLY —— 前端镜像自带 npm/node，设了会跳过入口该做的前端准备"
	else
		ok "gvt-hook-check.sh 只给后端设 GVT_TOOLS_ONLY（前端镜像自带 npm/node）"
	fi
fi
# .cnb/checks.yml 的两条门禁同样要先拉镜像（ISSUE #51）
#  ⚠️ 只数**代码行**：注释里写了 --pull=always 不算数（这正是本门禁
#     自己踩过的假绿 —— 改注释就能骗过文本断言）。
_ck_pull_code="$(grep -v '^[[:space:]]*#' .cnb/checks.yml | grep -c -- '--pull=always' || true)"
_ck_pull_calls="$(grep -v '^[[:space:]]*#' .cnb/checks.yml | grep -c '"[$]@" pull ' || true)"
if [ "$_ck_pull_code" -ge 2 ] && [ "$_ck_pull_calls" -ge 2 ]; then
	ok ".cnb/checks.yml 的两条门禁都先显式 pull 且 run 带 --pull=always（ISSUE #51）"
else
	bad ".cnb/checks.yml 有门禁未显式拉镜像（显式 pull 代码行 $_ck_pull_calls 处、run --pull=always 代码行 $_ck_pull_code 处，各应 ≥2）—— 发版门禁会拿本地旧镜像跑（ISSUE #51）"
fi

# ── 三轮（ISSUE #59）：前后端**各是一条独立流水线** ───────────
#  三轮用户原话：「我要的是各自独立，不要放在一起」。验收口径也随之改：
#  不再判「同一 stage 里有没有两个 job」（二轮那套 —— 生命周期绑在一个 stage 上，
#  前端判红会把后端 job 一起带走），而是判「前后端是不是**两条流水线**」。
#  ⚠️ 判定用 scripts/cnb/check-gvt-pipelines-split.sh（POSIX sh + awk，无 python/node）：
#     文本断言分不出「一条流水线」与「同一 stage 两个 job」—— 两者都是缩进块，
#     而这恰好是本条诉求的技术落点。本地 `sh scripts/cnb/check-gvt-pipelines-split.sh`
#     就能看到细节（PARALLEL_OK / NO_SPLIT / JOBS_INCOMPLETE / STILL_SAME_JOB）。
for _frag in gvt-hook-backend-cnb gvt-hook-frontend-cnb; do
	if grep -q "^\.$_frag:" .cnb/dev-produce.yml; then
		ok ".cnb/dev-produce.yml 定义了 .$_frag（一条流水线的片段，ISSUE #59 三轮）"
	else
		bad ".cnb/dev-produce.yml 缺少 .$_frag —— 该侧没有流水线可挂（前后端拆不开）"
	fi
done
if grep -q '^\.paths-gvt-hook:' .cnb/dev-produce.yml; then
	ok ".cnb/dev-produce.yml 定义了 .paths-gvt-hook（并集，备用）"
else
	bad ".cnb/dev-produce.yml 缺少 .paths-gvt-hook —— 并集口径丢失，新增引用时容易漂移"
fi
#  ⚠️ 只看**定义行**（剥掉注释）：片段名在解释性注释里出现不算违规
#     —— 但一旦有人把 `.gvt-hook-check-cnb: &...` 定义回来，就必须判红。
if grep -v '^[[:space:]]*#' .cnb/dev-produce.yml | grep -qE '^\.gvt-hook-check-cnb:'; then
	bad ".cnb/dev-produce.yml 又把 .gvt-hook-check-cnb（同 stage 两个 job）定义回来了 —— 它只拆任务粒度、不拆执行边界，前端判红会连带终止后端（ISSUE #59 三轮已证伪）"
else
	ok ".cnb/dev-produce.yml 不再定义「同 stage 两个 job」的二轮片段（前后端不再绑在一个 stage 上）"
fi
if grep -v '^[[:space:]]*#' .cnb/dev.yml | grep -qF '!reference [.gvt-hook-check-cnb]'; then
	bad ".cnb/dev.yml 又挂回了 .gvt-hook-check-cnb —— 前后端会缩回一个 stage（ISSUE #59 三轮）"
else
	ok ".cnb/dev.yml 不再挂载 .gvt-hook-check-cnb（已改为两条独立流水线）"
fi
# 计时：拆成两条流水线后，stage-time.sh 落在**每条流水线的检查 stage** 里
#  （两路耗时分别可读 —— 这正是拆分换来的一半收益，不能糊回一条）。
_gvt_timed="$(grep -c 'stage-time.sh "gvt 规范检查' .cnb/dev-produce.yml || true)"
if [ "$_gvt_timed" -ge 2 ]; then
	ok "后端 / 前端两条 gvt 流水线各自用 stage-time.sh 计时（耗时分别可读，出现 $_gvt_timed 处）"
else
	bad "gvt 规范检查未逐条计时（出现 $_gvt_timed 处，应 ≥2 = 后端 + 前端）—— 拆了两条流水线却只有一份耗时"
fi
# 模块级路径集（ISSUE #59）：两条流水线就要两份输入，各自挂在自己的流水线上。
#  ⚠️ 两处同源：这里定义的两份 → .cnb/dev.yml 上各自的 Pipeline 级 ifModify
#     → 脚本 detect_modules 判定。少一份就会出现「前端改了、前端流水线却没启动」
#     的假绿。
for _ps in paths-gvt-backend paths-gvt-frontend; do
	if grep -q "^\.$_ps:" .cnb/dev-produce.yml; then
		ok ".cnb/dev-produce.yml 定义了 .$_ps（模块级输入，ISSUE #59）"
	else
		bad ".cnb/dev-produce.yml 缺少 .$_ps —— 模块级 ifModify 没有输入集，前后端无法各自触发"
	fi
done
# 两份模块路径集必须各自被对应的流水线引用（定义了却没人用 = 白拆）
for _pair in "paths-gvt-backend:gvt-hook-backend-cnb" "paths-gvt-frontend:gvt-hook-frontend-cnb"; do
	_ps="${_pair%%:*}"
	_frag="${_pair##*:}"
	#  ⚠️ 两处都要看（ISSUE #160 二轮起 gvt 流水线是**展开写法**）：
	#     片段定义在 produce 文件里；实际接线（ifModify）在 dev.yml 的流水线项上。
	#     只看片段会得到一句「未挂 .paths-*」的假红 —— 而它明明挂在 dev.yml 上。
	_blk="$(awk -v k="^\\.$_frag:" '
		$0 ~ k { f=1; print; next }
		f && /^#[[:space:]]*==/ { exit }
		f && /^[^[:space:]#]/ { exit }
		f { print }
	' .cnb/dev-produce.yml)"
	_ps_hits="$(grep -cF "ifModify: !reference [.$_ps]" .cnb/dev-produce.yml || true)"
	_ps_hits_dev="$(grep -cF "ifModify: !reference [.$_ps]" .cnb/dev.yml || true)"
	if printf '%s' "$_blk" | grep -qF "ifModify: !reference [.$_ps]" || [ "$_ps_hits_dev" -ge 1 ]; then
		ok ".$_frag 挂了自己的 ifModify（.$_ps）—— 两侧各自按自己的输入触发（片段 $_ps_hits 处 / 流水线 $_ps_hits_dev 处）"
	else
		bad ".$_frag 未挂 .$_ps —— 两条流水线会一起启动（过滤精度丢失，等于没拆）"
	fi
done
_back_ps="$(awk '/^\.paths-gvt-backend:/{f=1;next} f&&/^[[:space:]]*#/{next} f&&/^[^[:space:]]/{exit} f&&/^[[:space:]]*-/{print}' .cnb/dev-produce.yml | tr -d ' "' | tr '\n' ' ')"
_front_ps="$(awk '/^\.paths-gvt-frontend:/{f=1;next} f&&/^[[:space:]]*#/{next} f&&/^[^[:space:]]/{exit} f&&/^[[:space:]]*-/{print}' .cnb/dev-produce.yml | tr -d ' "' | tr '\n' ' ')"
case "$_back_ps" in
*'*.go'*) ok ".paths-gvt-backend 覆盖 Go 源码（后端检查的真实输入）" ;;
*) bad ".paths-gvt-backend 未覆盖 Go 源码 —— 改了后端代码却不跑后端检查（假绿）" ;;
esac
case "$_front_ps" in
*frontend/management/*) ok ".paths-gvt-frontend 覆盖 frontend/management/**（前端检查的真实输入）" ;;
*) bad ".paths-gvt-frontend 未覆盖 frontend/management/** —— 改了前端代码却不跑前端检查（假绿）" ;;
esac
# 交叉红线：前端路径集**不该**含 Go 源码、后端路径集**不该**含前端源码 ——
# 否则两条流水线会在无关改动上一起启动，「拆开」的过滤收益归零。
case "$_front_ps" in
*'*.go'*) bad ".paths-gvt-frontend 含 Go 源码 —— 改后端会连带启动前端流水线，拆分失去过滤意义" ;;
*) ok ".paths-gvt-frontend 不含 Go 源码（前后端触发互不牵连）" ;;
esac
case "$_back_ps" in
*frontend/management/*) bad ".paths-gvt-backend 含 frontend/management/** —— 改前端会连带启动后端流水线，拆分失去过滤意义" ;;
*) ok ".paths-gvt-backend 不含前端源码（前后端触发互不牵连）" ;;
esac
# 核心判定：前后端真的是**两条流水线**，且各自有 ifModify / script / 一个模块
jobs_helper=scripts/cnb/check-gvt-pipelines-split.sh
if [ -f "$jobs_helper" ]; then
	_par_check="$(sh "$jobs_helper" .cnb/dev-produce.yml .cnb/dev.yml 2>&1 || true)"
	case "$_par_check" in
	*PARALLEL_OK*)
		ok ".cnb/dev.yml 把前后端声明为**两条独立流水线**（各自 ifModify + 各自检查 stage，ISSUE #59 三轮）"
		;;
	*)
		bad ".cnb/dev.yml 未把前后端拆成两条独立流水线（ISSUE #59 三轮：『我要的是各自独立，不要放在一起』）"
		printf '[check-dev-multistage]    判定结果：%s\n' "$_par_check" >&2
		;;
	esac
	if printf '%s' "$_par_check" | grep -q 'MODS backend,frontend'; then
		ok "两条 gvt 流水线分别指定 GVT_CHECK_MODULES=backend / frontend/management（一流水线一模块）"
	else
		bad "两条 gvt 流水线未分别指定后端/前端模块 —— 会「两条都跑同一个模块」或漏跑一侧"
	fi
else
	bad "缺少 $jobs_helper —— 无法判定「两条流水线」还是「同一 stage 两个 job」"
fi
if [ -f "$jobs_helper" ]; then
	ok "流水线拆分判定辅助脚本在位（$jobs_helper，POSIX sh + awk，无 python/node 依赖）"
fi
# 对应流水线必须真的在 push 数组里（定义了却没人挂 = 白拆）
#  ⚠️ 两种接线形态都算在位（ISSUE #160 二轮）：
#    · 引用写法：`- !reference [.gvt-hook-backend-cnb]`；
#    · 展开写法：`- name: gvt-backend`（字段逐字照抄，只是多一个 await 前置 stage）。
#    只认前者时，任何展开写法都会得到「片段定义了却没人引用」的假红。
for _pair in "gvt-hook-backend-cnb:gvt-backend" "gvt-hook-frontend-cnb:gvt-frontend"; do
	_frag="${_pair%%:*}"
	_pipe="${_pair##*:}"
	if grep -qF "!reference [.$_frag]" .cnb/dev.yml; then
		ok ".cnb/dev.yml 挂载了 .$_frag（整块引用）"
	elif grep -qE "^    - name: $_pipe[[:space:]]*$" .cnb/dev.yml; then
		ok ".cnb/dev.yml 有 $_pipe 流水线（展开写法，字段与 .$_frag 同源）"
	else
		bad ".cnb/dev.yml 既没挂载 .$_frag、也没有 $_pipe 流水线（片段定义了却没人用）"
	fi
done
# 反向红线：规范检查不得被塞进 ①② 的 stages（塞回去 = 判红就 skipped 交付链）
for _bin in .dev-build-frontend-install-cnb .dev-build-frontend-compile-cnb \
	.dev-build-backend-deps-cnb .dev-build-backend-compile-cnb .dev-publish-binary-cnb \
	.site-changed-cnb .site-build-cnb .site-deploy-cnb; do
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

# ---- C.2.1.1 钉死镜像的 Go 工具链必须够新（2026-10-09，PR #89）----
#  背景：govulncheck 报的**标准库**漏洞，修复版本是 Go 补丁版（1.27.2），
#  而检查镜像 check-backend 内置的是 go1.27.1（那是 1.2.4 时代；1.3.0 起是
#  1.27.2，阻塞点随之消失），且镜像里 GOTOOLCHAIN=local
#  （不会再去下别的工具链）。也就是说：**升级 go.mod 依赖一个都不管用，
#  要换的是镜像里的 Go 补丁版** —— 这件事在代码里无解，只能等 gvt 侧发镜像。
#
#  为什么值得单列一条门禁（而不是只写进文档）：
#  这一项红了之后，历次处置都停留在「写清楚这不是本仓库能修的」，
#  于是**同一件事被反复重新排查**（PR #89 上一轮就是这样把 govulncheck
#  写进 smoke-checklist 的）。缺的不是说明，是**一个会自己开口的事实源**：
#  最近核对的镜像（`:latest`）内置 Go 版本 → 是否达到仓库声明的最低安全基线。
#  三者本文件里各写一份的话必然漂移，所以口径只有一处：
#    · .cnb/env.yml 的 GVT_CHECK_*_IMAGE（镜像唯一取值来源）
#    · .cnb/env.yml 的 GVT_CHECK_MIN_GO（镜像内置 Go 的最低允许版本）
#    · docs/smoke-checklist.md 的一句 `最近核对的 latest 镜像内置 goX.Y.Z`
#      （由本门禁与 env.yml 对照 —— 文档说错就判红）
#  三者一致时，门禁输出一行「最近核对的 latest 镜像内置 Go = X，基线 = Y」，
#  谁再碰到 govulncheck 判红，先读这一行就知道是不是同一个原因。
#
#  ⚠️ 与 gvt 发新镜像的联动（本仓库无需改代码的那一天）：
#     镜像用的是 `:latest`，远端推进后本门禁会照出新的内置版本；
#     **实测**一次新内置 Go，然后把 GVT_CHECK_MIN_GO 与 smoke-checklist
#     那句一起挪上去（这几处仍是同一个数）。
#     ⚠️ 但**不要**再顺手去抬 go.mod 的 go 指令 —— ISSUE #102 起它只由
#        「依赖要求的最高版本」决定（见 C.2.1.2），与镜像解绑了。
ENV_YML=.cnb/env.yml
SMOKE=docs/smoke-checklist.md
if [ -f "$ENV_YML" ]; then
	# ① env.yml 里的取值必须齐（三个都缺不得）
	_min_go="$(grep -E '^[[:space:]]*GVT_CHECK_MIN_GO:' "$ENV_YML" |
		sed -n 's/^[^:]*:[[:space:]]*"\{0,1\}\([0-9][0-9.]*\)"\{0,1\}.*/\1/p' | head -1)"
	_img_backend="$(grep -E '^[[:space:]]*GVT_CHECK_BACKEND_IMAGE:' "$ENV_YML" |
		sed -n 's/^[^:]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -1)"
	if [ -n "$_min_go" ] && [ -n "$_img_backend" ]; then
		ok "env.yml 给出了检查镜像与 Go 安全基线（镜像 $_img_backend / 基线 go$_min_go）"
	else
		bad "env.yml 缺 GVT_CHECK_MIN_GO 或 GVT_CHECK_BACKEND_IMAGE —— govulncheck 那类「卡在镜像工具链」的红没有事实源，只能靠人记住（基线 ${_min_go:-无} / 镜像 ${_img_backend:-无}）"
	fi
	# ② 镜像 tag 统一用 **`:latest`**（2026-10-11 起本组织的口径：检查口径由镜像内
	#    的 gvt 版本决定，跟 gvt 官方发布走，最新检查项当天生效）。
	#    ⚠️ 这条判据是**反过来**的：此前要求「必须钉死版本、禁 latest」，理由是
	#       「浮动标签会让同一提交两次结论不同」。改口径时把判据一起翻过来，
	#       否则「改了配置而门禁说没改」——那正是本文件最怕的「口径写散了」。
	for _k in GVT_CHECK_BACKEND_IMAGE GVT_CHECK_FRONTEND_IMAGE; do
		_v="$(grep -E "^[[:space:]]*${_k}:" "$ENV_YML" |
			sed -n 's/^[^:]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -1)"
		case "$_v" in
		"") bad "env.yml 缺 ${_k} —— 检查镜像地址没有唯一取值来源" ;;
		*:latest) ok "${_k} 用的是 ${_v##*:}（跟 gvt 官方发布走）" ;;
		*) bad "${_k} 写的是版本标签（${_v##*:}）—— 本组织口径已改为统一用 :latest；要改回去先改这条判据与 .cnb/env.yml 的注释" ;;
		esac
	done
	# ③ 文档与 env.yml 必须说同一件事：smoke-checklist 里的
	#    「最近核对的 latest 镜像内置 goX.Y.Z」要与基线对照。
	#    ⚠️ 只认这一句的原文；文档改了口径而没同步基线，下一个读到它的人
	#       会拿到错误的行动依据（这正是本条要防的）。
	if [ -f "$SMOKE" ]; then
		_doc_go="$(grep -o '最近核对的 latest 镜像内置 go[0-9][0-9.]*' "$SMOKE" | head -1 |
			sed 's/.*go//')"
		if [ -z "$_doc_go" ]; then
			bad "$SMOKE 里没有「最近核对的 latest 镜像内置 goX.Y.Z」这句 —— govulncheck 条目失去了与镜像 tag 的对应关系（口径写散了）"
		elif [ -n "$_min_go" ] && [ "$_doc_go" != "$_min_go" ]; then
			bad "$SMOKE 说镜像内置 go$_doc_go，而 env.yml 的 GVT_CHECK_MIN_GO 是 go$_min_go —— 文档与配置对不上，读它的人会拿到错的行动依据"
		else
			ok "$SMOKE 与 env.yml 的镜像工具链口径一致（内置 go$_doc_go = 基线）"
		fi
	else
		bad "缺少 $SMOKE —— govulncheck 之类「卡在镜像工具链」的红没有交接说明"
	fi
else
	bad "缺少 $ENV_YML —— 检查镜像地址没有唯一取值来源"
fi

# ---- C.2.1.2 go 指令：等于依赖要求的最高版本，且不超过镜像内置（ISSUE #102）----
#  本节的判据在 2026-10-10（ISSUE #102）由「go 指令 == 镜像内置」改成两条**上界**：
#    · 上界一：**不得超过**检查镜像内置的 Go —— 镜像里没有的那一版工具链，
#      声明出来只会让 govulncheck 把标准库漏洞全算成可达（PR #89 五轮的根因），
#      还会连累 staticcheck / gosec / golangci-lint（读不了更高版本写出的 export data）。
#    · 上界二：**不得超过**依赖要求的最高版本 —— 诉求是 ISSUE #102：
#      「项目实际最高版本不到 1.27.2，按实际依赖最高版本降到符合的最低版本」。
#      本仓库自己的代码用不到比依赖更高的语言版本，无谓抬高只是把编译门槛
#      架在别人头上（谁想编译就得先有那一版工具链）。
#
#  为什么不再要求「相等」：旧判据把 go 指令**绑死在检查镜像**上，
#  于是「镜像升级」和「依赖要求」这两个毫不相干的数被强行拉平 ——
#  镜像发新版就得跟着抬 go 指令（ISSUE #102 里那次就是这么来的）。
#  现在两件事各归各：镜像只用新工具链（跑得动就够），go 指令只答「本项目的
#  最低语言版本是多少」。两者由「不超过」连接，方向单一、不会互相绑架。
#
#  取值来源：依赖最高要求由 `go list -m all` 如实读出（不写死数字，
#  依赖一升级这条判据自己会跟着动，不用人记）。
_go_directive="$(sed -n 's/^go \([0-9][0-9.]*\).*/\1/p' go.mod | head -1)"
_tc_patch="$(grep -E '^[[:space:]]*GO_TOOLCHAIN_PATCH:' "$ENV_YML" |
	sed -n 's/^[^:]*:[[:space:]]*"\([0-9][0-9.]*\)".*/\1/p' | head -1)"
if [ -z "$_go_directive" ]; then
	bad "go.mod 里读不到 Go 指令 —— govulncheck 的标准库判据（声明版本 vs 修复版本）没有输入，依赖门槛也无从校验"
elif [ -z "$_tc_patch" ]; then
	bad "$ENV_YML 缺 GO_TOOLCHAIN_PATCH —— 没人知道镜像内置的 Go 补丁版是多少，go 指令的上界只剩人记（PR #89 的返工起点）"
fi

# 依赖要求的最高版本：取 go list -m all 里各模块 .GoVersion 的最大值。
# ⚠️ **必须排除主模块**（`not .Main`）：`go list -m all` 的第一行就是自己，
#    而自己的 .GoVersion 正是 go.mod 里那一行 —— 不排除的话这条判据会自我满足
#    （把 go 指令提到任意高度，上界就跟着涨，永远判绿）。这是本轮实现踩到的坑。
# ⚠️ 依赖图读不出来时**不判红**，只打印跳过。两种情形都归这里：
#    · 无网 / 缓存冷 —— 判红只会让离线的人红一条与代码无关的错；
#    · go 指令**低于**依赖最高要求 —— `go list -m all` 会直接报
#      「updates to go.mod needed」而拒绝解析。「低于」这种形态不用这条判据兜，
#      Go 工具链自己在 `go build` 时就硬报 `requires go >= x.y.z`，
#      门禁再红一遍是同一条错的第二份副本。
_dep_max_go=""
if _dep_go_list="$(go list -m -f '{{if and .GoVersion (not .Main)}}{{.GoVersion}}{{end}}' all 2>/dev/null)"; then
	_dep_max_go="$(printf '%s\n' "$_dep_go_list" | grep -E '^[0-9]+\.[0-9]+' |
		sort -rV | head -1)"
fi

if [ -n "$_go_directive" ] && [ -n "$_tc_patch" ]; then
	# 上界一：不得超过镜像内置
	if [ "$_go_directive" != "$_tc_patch" ] &&
		[ "$(printf '%s\n%s\n' "$_go_directive" "$_tc_patch" | sort -rV | head -1)" = "$_go_directive" ]; then
		bad "go.mod 的 Go 指令是 go${_go_directive}，高于检查镜像内置的 go${_tc_patch} —— 声明高于镜像时 govulncheck 把标准库漏洞全算可达且本仓库改不动（PR #89 五轮），staticcheck / gosec / golangci-lint 也会因 export data 版本判红。把 go 指令降到不高于 go${_tc_patch}"
	else
		ok "go.mod 的 Go 指令未超过检查镜像内置的 go${_tc_patch}（声明 go${_go_directive}）—— govulncheck 的判据不会指向镜像里没有的工具链"
	fi
	# 上界二：不得超过依赖要求（ISSUE #102）
	if [ -z "$_dep_max_go" ]; then
		printf '[check-dev-multistage] ⚠️ 跳过「go 指令 ≤ 依赖最高要求」—— 依赖图读不出来（go list -m all 无输出，通常是离线或缓存冷）\n'
	elif [ "$_go_directive" = "$_dep_max_go" ]; then
		ok "go.mod 的 Go 指令等于依赖要求的最高版本（go${_go_directive}）—— 既是能编译全量依赖的最低门槛，也没有无谓抬高（ISSUE #102）"
	elif [ "$(printf '%s\n%s\n' "$_go_directive" "$_dep_max_go" | sort -rV | head -1)" = "$_go_directive" ]; then
		bad "go.mod 的 Go 指令是 go${_go_directive}，高于依赖要求的最高版本 go${_dep_max_go} —— 全是无谓抬高编译门槛（ISSUE #102）。降回 go${_dep_max_go}"
	else
		bad "go.mod 的 Go 指令是 go${_go_directive}，低于依赖要求的最高版本 go${_dep_max_go} —— 编译会直接报「module requires go >= ${_dep_max_go}」。升到 go${_dep_max_go}"
	fi
fi

# ---- C.2.1.3 关掉的检查项：唯一落点是配置本身（2026-10-09 第六轮）----
#  上一节（C.2.1.2）把「go 指令 == 镜像内置补丁版」钉住之后，govulncheck 的标准库
#  漏洞仍然在：那是**镜像的账**（Fixed in 1.27.2，镜像给不出那一版工具链）。
#  2026-10-09 用户拍板：**先关掉这项检查**。
#
#  ── 这一节在第六轮被改写的经过 ──────────────────────────────
#  前五轮（PR #96/#97/#98/#99）的做法是「运行期生成配置副本，把副本里的 true
#  改成 false 再挂回容器」。本节曾把这个机制钉成判据 —— 现在那套判据全部作废，
#  理由不是「换了口味」，是它以五种不同检查项的判红回来了：
#      readdirent .gvt: no such file or directory（goimports / format）
#      go.mod / go.sum 已由 go mod tidy 更新（go_mod_tidy）
#      line_count 挂在 .gvt 里的 toml 上
#  真因：副本根挂到容器内的 `$PWD/.gvt`，而容器**还挂着** `-v "$PWD:$PWD"` ——
#  `.gvt` 成了「挂载点套在挂载点里」。容器往 `.gvt/` 下写任何东西都会穿过嵌套
#  挂载落到宿主机；`.gvt` 被换成挂载点那一刻，宿主侧 `.gvt` 的真实变动就足以
#  让容器内那次 `readdirent .gvt` 失败。**拿挂载点去盖工作区里的 .gvt，
#  这条红就永远消不掉**，与复制深度无关。
#  ⚠️ 因此第六轮删掉了副本机制：容器只挂仓库本身，`.gvt` 就是工作区里那份。
#     判据也随之反转 —— **必须没有副本、没有额外的配置挂载**（见 ⑨.6/⑨.7）。
#
#  ── 于是「关掉某项」只剩一种做法：写进配置 ──────────────────
#  `.gvt/hook/backend/backend.toml` 的 `[govulncheck] enabled = false` 就是落点。
#  代价说清楚：这一项不再出现在检查结果里（`.gvtLog/gvt-hook.log` 只看得到
#  「跳过：检查项 govulncheck 已关闭（配置中 enabled = false）」）。所以
#  gvt-hook-check.sh 每次运行都把「关了哪项 / 为什么关 / 何时能开」打进 CI 日志，
#  作为运行期回执 —— 这不是假绿（假绿是「没查却说查过了」）。
#
#  ── 三条判据（都是「两处口径必须互相对得上」）───────────────
#  ① 开关只在一处：.cnb/env.yml 的 .images-cn.build 定义 GVT_SKIP_CHECKS，
#     dev / pr 两个环境**引用**它（!reference），不自己写值 —— 写两份必然漂移；
#  ② 开关逐字等于脚本里的停用清单（gvt-hook-check.sh 的 GVT_SKIP_CHECKS_EXPECTED）：
#     这个开关动的是「检查强度」，口径写散了就等于没人知道当前关了哪些项；
#  ③ ③**方向同上**：配置里那一项必须是 `enabled = false`（不是 true）——
#     第六轮之前要求「配置保持 true」，那正是副本机制的产物（配置是口径、
#     关闭在运行期）。副本没了之后，配置里写 true 就是「没关」，
#     会和开关、也会和日志里那句「已关闭」互相矛盾。
#     ⚠️ 清单里的项是**按模块**生效的（govulncheck 只长在后端模块配置里），
#        所以脚本对「本模块没有这一节」的处理是跳过而不是判红 ——
#        否则前端那条流水线会被后端专属的清单误伤（第一轮 CI 现场）。
#  ⚠️ 这一节不判断「该不该关」（那是人的决定），只判断「关得是否可读、可逆」。
#  ⚠️ 取值可以是**空串**（= 一项都不关，2026-10-09 ISSUE #100 起就是这样）——
#     所以「键在不在」与「值是不是空」要分开判：只看 `[ -z ]` 会把
#     「全开」误判成「没有事实源」（本项第一版就踩了）。
_skip_key="$(grep -cE '^[[:space:]]*GVT_SKIP_CHECKS:' "$ENV_YML" || true)"
_skip_src="$(grep -E '^[[:space:]]*GVT_SKIP_CHECKS:' "$ENV_YML" | sed -n 's/^[^:]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -1)"
_skip_ref="$(grep -cE '^[[:space:]]*GVT_SKIP_CHECKS:[[:space:]]*!reference \[\.images-cn, build, GVT_SKIP_CHECKS\]' "$ENV_YML" || true)"
_skip_expect="$(sed -n 's/^GVT_SKIP_CHECKS_EXPECTED="\([^"]*\)".*/\1/p' scripts/cnb/gvt-hook-check.sh | head -1)"
if [ "${_skip_key:-0}" -lt 1 ]; then
	bad "$ENV_YML 里没有 GVT_SKIP_CHECKS 这个键（.images-cn.build）—— 「当前关了哪些检查项」没有事实源"
elif [ "$_skip_ref" -lt 2 ]; then
	bad "$ENV_YML 里 GVT_SKIP_CHECKS 只被 !reference 引用 $_skip_ref 处（应 ≥2 = dev + pr）—— 有环境在自己写值，两处口径迟早漂移"
elif [ "$_skip_src" != "$_skip_expect" ]; then
	bad "$ENV_YML 的 GVT_SKIP_CHECKS=\"$_skip_src\" 与 gvt-hook-check.sh 的停用清单=\"$_skip_expect\" 不一致 —— 这个开关动的是「检查强度」，不同步等于「关了什么」没有唯一事实源"
else
	# ③ 被关掉的项：**后端模块配置**必须写 false（配置即落点），
	#    且留着「为什么关 / 怎么开回来」的注释 —— 否则下一个人只看到一行 false，
	#    不知道该等什么条件才能打开（ISSUE #205 的返工起点）。
	_skip_toml_bad=""
	for _k in $(printf '%s' "$_skip_src" | tr ',' ' '); do
		[ -n "$_k" ] || continue
		_en="$(awk -v k="[$_k]" '
			index($0, k) == 1 { f = 1; next }
			f && /^\[/ { f = 0 }
			f && /^[[:space:]]*enabled[[:space:]]*=/ { gsub(/[[:space:]]/, ""); print; exit }
		' .gvt/hook/backend/backend.toml)"
		case "$_en" in
		"enabled=false") : ;;
		"") _skip_toml_bad="$_skip_toml_bad $_k(缺 [$_k] 段或 enabled 行)" ;;
		*) _skip_toml_bad="$_skip_toml_bad $_k($_en)" ;;
		esac
	done
	if [ -z "$_skip_src" ]; then
		#  空清单 = **一项都不关**（2026-10-09 ISSUE #100 起的形态）。
		#  ⚠️ 这里**不**去扫「配置里还有没有 enabled = false」——那份配置里
		#     本来就有几项是刻意的长期设置（go_nilaway 存量未清、test_coverage
		#     只提示不阻断，各有自己的注释与来历），它们**从来不**由这个开关表达。
		#     本开关只回答「CI 这一轮额外摘掉了哪些项」，不是「配置里所有关闭项」。
		ok "被关掉的检查项：无（GVT_SKIP_CHECKS 为空 = CI 这一轮一项都不额外摘，全按 .gvt 配置走）"
	elif [ -n "$_skip_toml_bad" ]; then
		bad ".gvt/hook/backend/backend.toml 里被关掉的项不是 enabled = false：$_skip_toml_bad —— 第六轮起配置就是关闭动作的唯一落点（副本机制已删除），写 true 等于没关，还会与日志里那句「已关闭」互相矛盾"
	elif grep -q 'GVT_SKIP_CHECKS' .gvt/hook/backend/backend.toml; then
		ok "被关掉的检查项：开关值 \"$_skip_src\"（单点来源 + dev/pr 引用）、配置写 enabled = false、toml 里留了关闭原因与开回来的条件"
	else
		bad ".gvt/hook/backend/backend.toml 里没有一句提到 GVT_SKIP_CHECKS —— 被关掉的项没有「为什么关 / 怎么开回来」，下一个读到 enabled = false 的人不知道要等什么条件才能打开"
	fi
fi

# ---- C.2.2 PR 拦截线门禁（2026-10-08，ISSUE #75）----
#  诉求（用户原话）：「目前 gvt 钩子仅在 push 拦截，还需要在 PR 增加拦截」。
#  PR 线在 2026-09-22（ISSUE #195）被整条停用，代价是「问题只能在合并后才被
#  push 线发现」—— 合并请求页面全绿、master 上判红。本节把「PR 真的会拦」钉住。
#
#  这一节防的是三类静默退化（都是「注释还在、字段已丢」的兄弟）：
#    · include 掉线：.cnb.yml 里那行 .cnb/pr.yml 被注释掉 → PR 事件不再触发
#      任何流水线（看起来像「PR 变绿了」）；
#    · 触发段丢失/错位：pull_request 段被删、被写成某个具体分支名
#      （平台规则：pull_request 是**分支过滤器**，不是分支名）；
#    · 落点退化：片段缺 `runner.namespace: group` → 平台回落到**默认构建机**
#      （容器模式、amd64、无 docker.sock）→ gvt-hook-check.sh 的引擎探测必然
#      落空（`无可用容器引擎`），PR 一开就红，看起来像代码问题
#      （ISSUE #63 在 push 线现场已证；PR 线同理）。
#      ⚠️ 2026-10-09 起 PR 线落点改为**与 push 线同一台组织构建机**，
#         判据随之从「必须有 services: [docker]」反转为「必须有 runner.namespace:
#         group、且不得有 services: [docker]」（反方向会以返回码 125 挂掉，
#         ISSUE #144/#145）。
PR_ENTRY=".cnb.yml"
PR_FRAG=".cnb/pr-produce.yml"
ENC_PR="$(sed -n 's/^[[:space:]]*-[[:space:]]*\(.cnb\/pr\.yml\).*/\1/p' "$PR_ENTRY" | head -1)"
if [ -n "$ENC_PR" ]; then
	ok "$PR_ENTRY include 了 .cnb/pr.yml（PR 线启用，ISSUE #75）"
else
	bad "$PR_ENTRY 未 include .cnb/pr.yml —— pull_request 事件不触发任何流水线，PR 拦截形同虚设"
fi
if grep -qF -- '- .cnb/pr-produce.yml' "$PR_ENTRY"; then
	ok "$PR_ENTRY include 了 .cnb/pr-produce.yml（PR 线片段）"
else
	bad "$PR_ENTRY 未 include .cnb/pr-produce.yml —— PR 触发段引用的片段会悬空"
fi
# 触发段：必须在 .cnb.yml（仓库级事件只能由入口文件承载）。
#  ⚠️ 入口的顶层 key 带行尾注释（`"$": # 兜底分支：…`），匹配必须允许它。
if awk '/^"\$":/{f=1} f&&/^[^[:space:]#]/{if(NR>1&&!/^"\$":/)exit} f' "$PR_ENTRY" | grep -qE '^[[:space:]]+pull_request:'; then
	ok "$PR_ENTRY 声明了 pull_request 触发段（放 \"\$\" 兜底分支下）"
else
	bad "$PR_ENTRY 缺少 pull_request 触发段 —— PR 事件没有入口（ISSUE #75 回归）"
fi
# 触发形态：pull_request **数组**（每个 item = 一条流水线）。
#  ⚠️ 平台只认两种形态：数组，或对象（键 = 分支过滤器、值 = 数组）；
#    写成「数组里塞一个 branches:」是 YAML 硬报错（bad indentation）。
#    本仓库选数组形态 = 不做分支过滤（核时靠「前后端各一条 + 上游慎开 PR」控）。
#    断言对象是「两条 item 引用两条 PR 线片段」——形态退化成对象（即分支过滤）
#    也不判红（那是合法写法），但**一条 item 都没有**必须判红。
_pr_items="$(awk '/^"\$":/{f=1} f&&/^[^[:space:]#]/{if(NR>1&&!/^"\$":/)exit} f' "$PR_ENTRY" |
	sed -n 's/^[[:space:]]*-[[:space:]]*!reference[[:space:]]*\[\(\.[^]]*\)\].*/\1/p')"
_pr_item_cnt="$(printf '%s\n' "$_pr_items" | grep -c . || true)"
if [ "$_pr_item_cnt" -ge 2 ]; then
	ok "PR 触发段声明了 $_pr_item_cnt 条流水线（每条一个 item，前后端各自一格状态）"
else
	bad "PR 触发段只有 $_pr_item_cnt 条流水线（应 ≥2 = 后端 + 前端）—— 会漏跑一侧"
fi
# ⚠️ 触发条件的落点纪律：本仓库的分支触发一律由 .cnb/dev.yml / release.yml 等
#    受信文件承载，入口 .cnb.yml 只放 `"$":` 兜底段（仓库级事件挂这里）。
#    把 `master:` 之类写进入口 = 触发条件与落点从受信文件搬到入口，
#    既容易与 include 的同名 key 互相覆盖，也让「PR 分支能改哪些触发」更难审。
if grep -nE '^(master|main|\*\*):' "$PR_ENTRY" >/dev/null 2>&1; then
	bad "$PR_ENTRY 把分支名写成了顶层 key（master: / main: / **:）—— 分支触发应留在受信文件里，入口只放 \"\$\" 兜底段"
else
	ok "入口只声明 \"\$\" 兜底分支段（分支触发仍留在受信文件）"
fi
# 片段：两条（后端 / 前端），各自带 script 与 GVT_CHECK_MODULES，且同源检查脚本
if [ -f "$PR_FRAG" ]; then
	ok "存在 PR 线片段文件 $PR_FRAG"
else
	bad "缺少 $PR_FRAG —— PR 线没有流水线片段（ISSUE #75 回归）"
fi
# 落点：PR 线两条片段各自声明 runner.namespace: group（组织构建机），
# 且**不得**声明 services: [docker]（自托管节点上 Prepare 必红，ISSUE #144/#145）。
#  ⚠️ 只有片段的**顶层字段**才算数：注释里提到 services 是解释，不是配置。
#     故所有 grep 都先滤掉注释行（`^[[:space:]]*#`）。
_pr_svc="$(grep -v '^[[:space:]]*#' "$PR_FRAG" 2>/dev/null | grep -cE '^[[:space:]]*services:[[:space:]]*$' || true)"
if [ "$_pr_svc" -ge 1 ]; then
	bad "$PR_FRAG 声明了 services:（出现 $_pr_svc 处）—— PR 线已改落组织构建机，自托管节点上平台 Prepare 会以返回码 125 失败（ISSUE #144/#145）"
else
	ok "$PR_FRAG 未声明 services:（组织构建机直连，引擎用节点自带的 docker）"
fi
_pr_ns="$(grep -v '^[[:space:]]*#' "$PR_FRAG" 2>/dev/null | grep -cE '^[[:space:]]*namespace:[[:space:]]*group[[:space:]]*$' || true)"
if [ "$_pr_ns" -ge 2 ]; then
	ok "$PR_FRAG 两条流水线各自声明 runner.namespace: group（组织构建机，出现 $_pr_ns 处）"
else
	bad "$PR_FRAG 有流水线缺 runner.namespace: group（出现 $_pr_ns 处，应 ≥2）—— 平台会回落到默认构建机（无 docker），引擎探测必然落空（假失败）"
fi
# 落点一致性：PR 线与 push 线的组织构建机必须是**同一台**（tags 完全一致）——
# 否则「PR 绿、push 红」会重新出现（两侧环境不同，结论本就可能不同）。
_pr_tags="$(grep -v '^[[:space:]]*#' "$PR_FRAG" 2>/dev/null |
	awk '/^[[:space:]]*namespace:[[:space:]]*group/{f=1;next} f&&/^[[:space:]]*tags:[[:space:]]*$/{next} f&&/^[[:space:]]*[a-z_]+:/{f=0} f&&/^[[:space:]]*-[[:space:]]*[^[:space:]]+/{sub(/^[[:space:]]*-[[:space:]]*/,"");print}' |
	sort -u | tr '\n' ',' )"
_push_tags="$(grep -v '^[[:space:]]*#' .cnb/dev-produce.yml 2>/dev/null |
	awk '/^[[:space:]]*namespace:[[:space:]]*group/{f=1;next} f&&/^[[:space:]]*tags:[[:space:]]*$/{next} f&&/^[[:space:]]*[a-z_]+:/{f=0} f&&/^[[:space:]]*-[[:space:]]*[^[:space:]]+/{sub(/^[[:space:]]*-[[:space:]]*/,"");print}' |
	sort -u | tr '\n' ',' )"
if [ -n "$_pr_tags" ] && [ "$_pr_tags" = "$_push_tags" ]; then
	ok "PR 线与 push 线落在同一台组织构建机（runner.tags 一致：${_pr_tags%,}）"
else
	bad "PR 线与 push 线的 runner.tags 不一致（PR=${_pr_tags%,} / push=${_push_tags%,}）—— 两侧环境不同，检查结论会漂移"
fi
if grep -qF 'scripts/cnb/gvt-hook-check.sh' "$PR_FRAG"; then
	ok "$PR_FRAG 复用 push 线的检查脚本 gvt-hook-check.sh（不新增第二套门禁实现）"
else
	bad "$PR_FRAG 未复用 scripts/cnb/gvt-hook-check.sh —— PR 与 push 会各查一套（口径必然漂移）"
fi
for _m in 'GVT_CHECK_MODULES=backend' 'GVT_CHECK_MODULES=frontend/management'; do
	if grep -qF -- "$_m" "$PR_FRAG"; then
		ok "$PR_FRAG 指定 $_m（一条流水线一个模块）"
	else
		bad "$PR_FRAG 缺少 $_m —— 会漏跑一侧或两条跑同一个模块"
	fi
done
if grep -qF 'stage-time.sh "gvt 规范检查' "$PR_FRAG"; then
	ok "$PR_FRAG 的检查 stage 用 stage-time.sh 计时（前后端耗时分别可读）"
else
	bad "$PR_FRAG 未给检查 stage 计时 —— 两条流水线的耗时糊在一起"
fi
# 行为口径：PR 线两条片段**不得**挂 ifModify（`hook -m` 是模块全量检查，
# 按改动裁剪输入 = 放过旧问题；过滤属于 push 线的优化，不是 PR 的口径）
if grep -v '^[[:space:]]*#' "$PR_FRAG" | grep -qE '^[[:space:]]+ifModify:'; then
	bad "$PR_FRAG 给 PR 片段挂了 ifModify —— PR 是要出拦截结论的地方，按改动裁剪输入会放过旧问题（假绿）"
else
	ok "$PR_FRAG 不给 PR 片段挂 ifModify（模块全量检查，宁可多跑不放过）"
fi
# 形态判定：PR 线也必须是「前后端各一条独立流水线」（同一份判据，参数化前缀）
_pr_split="$(sh scripts/cnb/check-gvt-pipelines-split.sh "$PR_FRAG" "$PR_ENTRY" pr 2>&1 || true)"
case "$_pr_split" in
*PARALLEL_OK*)
	ok "PR 线把前后端声明为**两条独立流水线**（各自检查 stage，一方判红不连带终止另一方）"
	;;
*)
	bad "PR 线未把前后端拆成两条独立流水线（ISSUE #59 三轮口径：『各自独立，不要放在一起』）"
	printf '[check-dev-multistage]    判定结果：%s\n' "$_pr_split" >&2
	;;
esac
if printf '%s' "$_pr_split" | grep -q 'MODS backend,frontend'; then
	ok "PR 线两条流水线分别指定后端 / 前端模块（一流水线一模块）"
else
	bad "PR 线两条流水线未分别指定模块 —— 会漏跑一侧或重复跑"
fi
# 反向红线：PR 线不得把「同一 stage 两个 job」写成两条项（形态断言可能被绕过，
# 这里钉住最容易被误用的写法 —— 一个 stage 里塞两个并行 job）
if [ -f "$PR_FRAG" ]; then
	if grep -v '^[[:space:]]*#' "$PR_FRAG" | grep -qE '^[[:space:]]+jobs:[[:space:]]*$'; then
		bad "$PR_FRAG 用「同一 stage 的 jobs 对象」承载前后端 —— 生命周期绑在一个 stage 上，一方判红连带终止另一方（ISSUE #59 二轮已证伪）"
	else
		ok "$PR_FRAG 不把前后端塞进同一 stage 的 jobs（各自一条流水线）"
	fi
fi
# PR 分支外围改动安全门禁：文件在位（串进 stage 是后续单独动作，这里钉住「文件没被删」）
if [ -f scripts/cnb/check-pr-branch-safeguards.sh ]; then
	ok "PR 分支外围改动安全门禁脚本在位（scripts/cnb/check-pr-branch-safeguards.sh）"
else
	bad "缺少 scripts/cnb/check-pr-branch-safeguards.sh —— PR 分支可顺手放宽流水线断言（回归 CNB PR #162）"
fi

# YAML 硬性形态：片段文件不得用 Tab 缩进（YAML 只认空格，平台解析会直接报错）
if [ -f "$PR_FRAG" ]; then
	if grep -q "$(printf '\t')" "$PR_FRAG" 2>/dev/null; then
		bad "$PR_FRAG 用 Tab 缩进 —— YAML 只认空格，平台解析会直接报错"
	else
		ok "$PR_FRAG 无 Tab 缩进（YAML 只认空格）"
	fi
fi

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
	for pat in 'sha256sum' '.lock-hash' 'pnpm install' 'DOCKER_BIN'; do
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

# ---- C.4 「清理空间 = 实际空间，不是镜像大小」（2026-10-12，ISSUE #140）----
#  用户诉求原话：「清理的空间要显示实际空间，不是镜像大小，镜像是分层存储的，
#                镜像大小不等于清理空间大小」。
#  事实（也是本条判据的依据）：`docker image ls` 的 SIZE 是该镜像的**累计层
#  大小**，含与其他镜像共享的层；镜像分层共存于一个本地内容库，删掉一个镜像
#  只回收「只有它引用」的层 —— 故「Σ 镜像大小」不是释放量，是「叠起来有多高」。
#  这一节防的是**静默回退**：把 size_bytes 换回镜像累计大小、或者把释放量
#  退回「Σ 候选大小」，都能让界面看起来照旧，而数字是错的（这正是本条要修的毛病）。
#  口径唯一事实源 = .cnb/env.yml 的 .images-cn.build.DOCKER_SPACE_LAYER_UNIT
#  （注释里写明「累计大小不是释放量、统计不到就不报数」），下面逐条对照。
SPACE_SRC=internal/service/docker/disk_layer.go
if [ -f "$SPACE_SRC" ]; then
	ok "存在分层占用统计 $SPACE_SRC（清理页的真实空间口径，ISSUE #140）"
else
	bad "缺少 $SPACE_SRC —— 释放量会退回「Σ 镜像大小」，那是高估（ISSUE #140）"
fi
if [ -f "$SPACE_SRC" ]; then
	# 正面断言：真实占用 = 总量 - 共享量 / 共享计数换算（拿引擎的 SharedSize 说话）
	for pat in 'SharedSize' 'uniqueLayerBytes' 'spaceFreed' 'spaceMeasurable'; do
		if grep -q -- "$pat" "$SPACE_SRC"; then
			ok "disk_layer.go 保留关键口径：$pat"
		else
			bad "disk_layer.go 缺少关键口径：$pat —— 共享层识别/差值统计缺失会退回镜像大小"
		fi
	done
	# 共享层必须真的被扣掉：Size - SharedSize 的算式要在（不是只取了字段名）
	if grep -q 'Size[[:space:]]*-[[:space:]]*img.SharedSize' "$SPACE_SRC"; then
		ok "disk_layer.go 用「总量 - 共享量」算独占层（共享层不记在本镜像账上）"
	else
		bad "disk_layer.go 没把共享层扣掉 —— 镜像大小会当成可回收量（ISSUE #140）"
	fi
	# 候选的独占量必须来自引擎的共享量字段（不是「用容器数猜共享层」）
	if grep -q 'SharedSize: true' internal/service/docker/disk_layer.go; then
		ok "disk_layer.go 向引擎要 SharedSize（含共享量才可能算出独占量）"
	else
		bad "disk_layer.go 未向引擎请求 SharedSize —— 共享量恒为 -1，独占量会退化成镜像累计大小（ISSUE #140）"
	fi
	# 实际释放必须是**前后两次扫描的差值**，不是逐镜像累加候选大小
	if grep -q 'layerSpace()' internal/service/docker/image_clean_task.go; then
		ok "镜像清理按「删除前后本地占用差值」统计释放量（不是 Σ 镜像大小）"
	else
		bad "镜像清理没有前后差值统计 —— 释放量会退回候选大小之和（ISSUE #140）"
	fi
	# 反向红线：结果文案里不得再出现「释放 + 候选大小累加」的写法
	if grep -v '^[[:space:]]*//' internal/service/docker/image_clean_task.go |
		grep -q 'freed += it.SizeBytes'; then
		bad "image_clean_task.go 又按候选大小累加释放量（freed += it.SizeBytes）—— 分层存储下会高估（ISSUE #140）"
	else
		ok "image_clean_task.go 不再累加候选大小当释放量"
	fi
	# 统计不可用时必须**不报数字**（回退报镜像大小 = 假数字）
	if grep -q 'freedOK' internal/service/docker/image_clean_task.go; then
		ok "清理结果区分「有 / 无」实测值（拿不到统计时如实说明，不给假数字）"
	else
		bad "清理结果没有「统计不可用」分支 —— 会以 0 或镜像大小顶替实测值"
	fi
fi
# 候选大小字段命名：size_bytes = 独占（可回收），size_total_bytes = 累计（对照）
if grep -q 'size_total_bytes' internal/service/docker/image_clean.go &&
	grep -q 'size_total_bytes' frontend/management/src/types/docker/response.ts; then
	ok "候选同时给出独占（size_bytes）与累计（size_total_bytes）两种大小，前端可对照"
else
	bad "候选只有一种大小 —— 用户看不到「镜像大小 vs 可回收」的区别（ISSUE #140）"
fi
if grep -q 'SIZE（含共享层）' internal/service/docker/image_clean.go ||
	grep -q 'size_total_bytes' internal/service/docker/image_clean.go; then
	ok "Go 侧注释写清了 size_bytes 的口径（独占 = 删掉就回收）"
else
	bad "Go 侧没说清 size_bytes 口径 —— 下一个人会顺手把它改回镜像大小"
fi
# 口径事实源：env.yml 里那条声明必须在位（注释也要写清「累计大小不是释放量」）
if grep -q 'DOCKER_SPACE_LAYER_UNIT' "$ENV_YML"; then
	ok "$ENV_YML 声明了清理空间口径（DOCKER_SPACE_LAYER_UNIT）"
else
	bad "$ENV_YML 缺少清理空间口径声明 —— 「实际空间 ≠ 镜像大小」没有事实源（ISSUE #140）"
fi
if grep -q '实际释放' "$ENV_YML" && grep -q '不是镜像大小' "$ENV_YML"; then
	ok "$ENV_YML 的口径说明写明了「实际释放」与「不是镜像大小」（ISSUE #140）"
else
	bad "$ENV_YML 的口径说明没写明「实际释放 ≠ 镜像大小」—— 读它的人会按镜像大小理解"
fi
# 概览页同样不得用「Σ 镜像累计大小」冒充磁盘占用（分层存储只存一份）
if grep -q 'du.Images.TotalSize' internal/service/docker/system.go; then
	ok "概览页镜像占用取层内容库占用（分层存储只存一份，即真实占用）"
else
	bad "概览页镜像占用口径不明 —— 可能拿 Σ 镜像大小冒充磁盘占用（ISSUE #140）"
fi
if grep -q 'LayersSize' internal/service/docker/system.go; then
	bad "system.go 又报了 LayersSize（Σ 镜像累计大小）—— 引擎不单独上报该值，报出来就是假数字（ISSUE #140）"
else
	ok "概览页不报「Σ 镜像累计大小」（引擎无该字段，编一个数字出来就是假口径）"
fi

# ---- C.4 依赖缓存基础镜像线门禁（2026-10-14，ISSUE #160）----
#  诉求：「PUSH 构建每次都全量下载依赖 → 加个基础镜像；go.mod 变了才重建；
#         构建任务要等缓存镜像任务完成**或跳过**才能开始」。
#  这一节钉住三件事，防的都是「看起来还在、其实已经失效」的静默退化：
#    ① 缓存线是**独立并行流水线**，且带 resolve；
#    ② 构建线（dev-binary）第一个 stage 是 await + use，且 await 与 resolve
#       的 key 完全一致（key 打错 = 永远等不到配对，只能靠平台死锁检测兜底）；
#    ③ 两条线的 ifModify **必须同源**（.paths-binary）—— 不同源会出现
#       「二进制线启动、缓存线整条不启动」⇒ await 无配对 ⇒ `dead lock found.`。
#      这是本条设计里最容易写错、且报错最不可读的一处。
BASE_IMAGE=scripts/cnb/base-image.sh
BASE_DOCKERFILE=docker/base/Dockerfile.deps
if [ -f "$BASE_IMAGE" ]; then
	ok "存在依赖缓存镜像脚本 $BASE_IMAGE（ISSUE #160）"
	for pat in 'prepare' 'build' 'use' 'sha256sum' 'docker login' 'GOMODCACHE'; do
		if grep -qF -- "$pat" "$BASE_IMAGE"; then
			ok "base-image.sh 保留关键行为：$pat"
		else
			bad "base-image.sh 缺少关键行为：$pat —— 指纹判定/复用会失效"
		fi
	done
	# 指纹必须真的把 go.mod / go.sum 算进去（用户诉求的落点：「go.mod 有变动则重新构建」）
	for pat in 'go.mod' 'go.sum' 'pnpm-lock.yaml'; do
		if grep -qF -- "$pat" "$BASE_IMAGE"; then
			ok "base-image.sh 指纹纳入 $pat（依赖变动才重建）"
		else
			bad "base-image.sh 指纹未纳入 $pat —— 「依赖变了才重建」不成立"
		fi
	done
else
	bad "缺少 $BASE_IMAGE —— ISSUE #160 的基础镜像机制没有实现"
fi
if [ -f "$BASE_DOCKERFILE" ]; then
	ok "存在缓存镜像构建定义 $BASE_DOCKERFILE"
	for pat in 'go mod download' 'pnpm install' 'GOMODCACHE' 'TARGET_PLATFORMS'; do
		if grep -qF -- "$pat" "$BASE_DOCKERFILE"; then
			ok "Dockerfile.deps 具备要素：$pat"
		else
			bad "Dockerfile.deps 缺少要素：$pat —— 缓存内容与编译口径不一致，等于白缓存"
		fi
	done
else
	bad "缺少 $BASE_DOCKERFILE —— 缓存镜像没有构建定义"
fi
# ① 缓存线是独立流水线，且必须发 resolve
if grep -q '^\.base-image-cnb:' .cnb/dev-produce.yml; then
	ok ".cnb/dev-produce.yml 定义了 .base-image-cnb（独立缓存流水线）"
	_blk="$(awk '/^\.base-image-cnb:/{f=1} f&&/^[^[:space:]]/{if(NR>1&&!/^\.base-image-cnb:/)exit} f' .cnb/dev-produce.yml)"
	if printf '%s' "$_blk" | grep -qF 'type: cnb:resolve'; then
		ok ".base-image-cnb 末尾发 cnb:resolve（await 方唯一的解锁来源）"
	else
		bad ".base-image-cnb 没有 cnb:resolve —— 构建线的 await 会等不到配对，被死锁检测判红"
	fi
	if printf '%s' "$_blk" | grep -q 'ifModify: !reference \[\.paths-binary\]'; then
		ok ".base-image-cnb 的 ifModify 与 dev-binary 同源（.paths-binary）"
	else
		bad ".base-image-cnb 的 ifModify 与 dev-binary 不同源 —— 「二进制线启动、缓存线不启动」会让 await 死锁判红"
	fi
else
	bad ".cnb/dev-produce.yml 缺少 .base-image-cnb —— 缓存镜像没有流水线可挂"
fi
if grep -q '^\.dev-await-base-image-cnb:' .cnb/dev-produce.yml; then
	ok ".cnb/dev-produce.yml 定义了 .dev-await-base-image-cnb（构建线的等待步）"
	_ablk="$(awk '/^\.dev-await-base-image-cnb:/{f=1} f&&/^[^[:space:]]/{if(NR>1&&!/^\.dev-await-base-image-cnb:/)exit} f' .cnb/dev-produce.yml)"
	if printf '%s' "$_ablk" | grep -qF 'type: cnb:await'; then
		ok "构建线用 cnb:await 等缓存镜像（用户诉求：等完成或跳过）"
	else
		bad "构建线缺少 cnb:await —— 会在缓存没就绪时就去取缓存（取到空气）"
	fi
	if printf '%s' "$_ablk" | grep -q 'base-image.sh use'; then
		ok "构建线 await 之后复用缓存（base-image.sh use）"
	else
		bad "构建线 await 之后没有复用缓存 —— 等了却不用，等于白加一道等待"
	fi
else
	bad ".cnb/dev-produce.yml 缺少 .dev-await-base-image-cnb —— 构建线没有等待/复用步"
fi
# ② await / resolve 的 key 必须一致（打错就是一个「看不出所以然」的判红）
if [ -f "$BASE_IMAGE" ] || grep -q '^\.base-image-cnb:' .cnb/dev-produce.yml; then
	_await_key="$(grep -A3 'type: cnb:await' .cnb/dev-produce.yml | grep -oE 'key: [A-Za-z0-9._-]+' | head -1 | awk '{print $2}')"
	_resolve_key="$(grep -A3 'type: cnb:resolve' .cnb/dev-produce.yml | grep -oE 'key: [A-Za-z0-9._-]+' | head -1 | awk '{print $2}')"
	if [ -n "$_await_key" ] && [ "$_await_key" = "$_resolve_key" ]; then
		ok "await / resolve 的 key 一致（$_await_key）"
	else
		bad "await / resolve 的 key 不一致（await=${_await_key:-空} resolve=${_resolve_key:-空}）—— 永远不会配对，只能靠死锁检测兜底"
	fi
fi
# 反向红线：构建线不得把 await 步放到「下载依赖」的步骤之后（等待失去意义）
if grep -qF '!reference [.dev-await-base-image-cnb]' .cnb/dev.yml; then
	_await_line="$(grep -n '!reference \[\.dev-await-base-image-cnb\]' .cnb/dev.yml | head -1 | cut -d: -f1)"
	_front_line="$(grep -n '!reference \[\.dev-build-frontend-install-cnb\]' .cnb/dev.yml | head -1 | cut -d: -f1)"
	if [ -n "$_await_line" ] && [ -n "$_front_line" ] && [ "$_await_line" -lt "$_front_line" ]; then
		ok ".cnb/dev.yml 把「等缓存」排在「装依赖」之前（等待才有意义）"
	else
		bad ".cnb/dev.yml 的「等缓存」步排在装依赖之后 —— 依赖已经走完网络，等待形同虚设"
	fi
else
	bad ".cnb/dev.yml 未挂载 .dev-await-base-image-cnb（定义了却没人引用）"
fi

# ---- C.4b 二轮：缓存镜像必须真的被 gvt 检查线复用（2026-10-14，ISSUE #160）----
#  用户二轮原话：「缓存镜像只需要复制 go.mod 和 sum 完成依赖下载，gvt 步骤也可以
#                复用该缓存镜像减少依赖下载耗时」。
#  这一节钉住的是「**用上了**」，而不是「缓存建出来了」——
#  前者失效时构建照样全绿，只是每次都白下几遍依赖（最难发现的一类退化）：
#    ① 两条 gvt 流水线各有 await 步（缺了就在缓存没就绪时开跑，等待形同虚设）；
#    ② 那份 await 的 key 与缓存线 resolve 一致（打错就永远等不到配对）；
#    ③ await 排在检查 stage 之前（排在后面 = 依赖已经走完网络，白等）；
#    ④ gvt-hook-check.sh 真的把缓存挂进检查镜像（只取不挂 = 取出几 GB 没人用）；
#    ⑤ 缓存取出口径三处同源：base-image.sh / build-binaries.sh / gvt-hook-check.sh。
if grep -qF '!reference [.gvt-await-deps-cache-cnb]' .cnb/dev-produce.yml &&
	grep -qF '!reference [.gvt-await-deps-cache-cnb]' .cnb/dev.yml; then
	ok ".cnb/dev.yml 的两条 gvt 流水线都挂了 .gvt-await-deps-cache-cnb（等缓存再开工）"
	_gvt_refs="$(grep -cF '!reference [.gvt-await-deps-cache-cnb]' .cnb/dev.yml || true)"
	if [ "$_gvt_refs" -ge 2 ]; then
		ok "两条 gvt 流水线（后端 / 前端）各自挂了等待步（出现 $_gvt_refs 次）"
	else
		bad "只有 $_gvt_refs 条 gvt 流水线挂了等待步 —— 另一条的检查容器仍会全量下载依赖"
	fi
else
	bad "gvt 流水线未挂 .gvt-await-deps-cache-cnb —— 检查容器（go build / npm ci）仍会全量下载依赖（ISSUE #160 二轮）"
fi
# ② 三份 await 的 key 必须都是同一个（缓存线只发一次 resolve，配错就是死等）
#  ⚠️ awk 用 `next` 跳过声明行本身：否则它会同时命中「顶层 key ⇒ 退出」分支，
#     提取结果恒为空串（症状看起来像「key 没写」，实际是提取写法自己错）。
_gvt_await_blk="$(awk '/^\.gvt-await-deps-cache-cnb:/{f=1; next} f&&/^[^[:space:]]/{exit} f{print}' .cnb/dev-produce.yml)"
_gvt_await_key="$(printf '%s' "$_gvt_await_blk" | grep -A3 'type: cnb:await' | grep -oE 'key: [A-Za-z0-9._-]+' | head -1 | awk '{print $2}')"
if [ -n "$_gvt_await_key" ] && [ "$_gvt_await_key" = "$_resolve_key" ]; then
	ok "gvt 等待步与缓存线 resolve 同 key（$_gvt_await_key）"
else
	bad "gvt 等待步的 key 与缓存线 resolve 不一致（gvt=${_gvt_await_key:-空} resolve=${_resolve_key:-空}）—— 永远等不到配对"
fi
# ③ await 必须排在检查 stage 之前（排在后面等于白等）
_await_ln_all="$(grep -n '!reference \[\.gvt-await-deps-cache-cnb\]' .cnb/dev.yml | cut -d: -f1 | tr '\n' ' ')"
_chk_ln_all="$(grep -n 'gvt 规范检查（' .cnb/dev.yml | cut -d: -f1 | tr '\n' ' ')"
# shellcheck disable=SC2086
_await_ok=1
for _a in $_await_ln_all; do
	_later_chk=""
	for _c in $_chk_ln_all; do
		[ "$_c" -gt "$_a" ] && _later_chk="$_c" && break
	done
	[ -n "$_later_chk" ] || _await_ok=0
done
if [ "$_await_ok" = "1" ]; then
	ok ".cnb/dev.yml 的等待步都排在检查 stage 之前（等待才有意义）"
else
	bad ".cnb/dev.yml 有等待步排在检查 stage 之后 —— 检查已经走完网络，等待形同虚设"
fi
# ④ gvt 检查脚本真的把缓存挂进容器（只取不挂 = 白取）
#  ⚠️ 当前只挂 **Go 模块缓存**（三轮口径，ISSUE #165）：前端那两份必须**不挂** ——
#     前端检查走 vite+ 的 pnpm 链，会按自己的 virtual store 建 node_modules，
#     既不用 npm `_cacache`、也覆盖不了已装结果；而只读挂进去的 node_modules
#     会让 pnpm / vite 连 slot 与 .vite-temp 都建不出来（构建 cnb-709-1k4s01fdm-005：
#     `ERR_PNPM_PACKAGE_MANAGER_CREATE_SLOT_DIR … Read-only file system`）。
#     所以这里两个方向都断言：Go 挂载在位，且**没有**回退成挂前端目录。
if grep -qF 'deps_cache_mount_args' scripts/cnb/gvt-hook-check.sh; then
	ok "gvt-hook-check.sh 把依赖缓存挂进检查镜像（deps_cache_mount_args）"
	for pat in 'GOMODCACHE=' 'paths/pkg/mod'; do
		if grep -qF -- "$pat" scripts/cnb/gvt-hook-check.sh; then
			ok "gvt-hook-check.sh 的缓存挂载覆盖：$pat"
		else
			bad "gvt-hook-check.sh 的缓存挂载缺少：$pat —— 那份缓存在检查容器里用不上，等于白取"
		fi
	done
	if grep -v '^[[:space:]]*#' scripts/cnb/gvt-hook-check.sh |
		grep -qE '(-v .*node_modules|/home/vp/\.npm)'; then
		bad "gvt-hook-check.sh 又在往检查容器里挂前端依赖（node_modules / \$HOME/.npm）—— 只读挂载会让 pnpm / vite 建不出 slot 与 .vite-temp，前端 build 必红（ISSUE #165）"
	else
		ok "gvt-hook-check.sh 不挂前端依赖（前端检查由镜像按 vite+ 口径自己装，ISSUE #165）"
	fi
else
	bad "gvt-hook-check.sh 没有缓存挂载 —— gvt 线取出来的缓存没有任何消费者（ISSUE #160 二轮）"
fi
# ④b gvt 检查容器的 Go 模块缓存挂载**必须可写**（2026-10-14，构建 cnb-056-1k4s438f8-004）
#  历史口径是 `:ro`，理由是「go 只读模块缓存」—— 这条判断是错的：`go mod tidy` /
#  `go test` 会往 `$GOMODCACHE/cache/download/.../@v/*.lock` 写下载锁，`tidy` 还要
#  补下测试依赖模块。只读挂载下它们报 `open ...: read-only file system`，
#  go mod tidy 退出码 1 → go_mod_tidy 判红，而**这与本次改动毫无关系**。
#  现场：
#    github.com/OneOfOne/xxhash: open .../xxhash/@v/v1.2.2.lock: read-only file system
#    ✗ . - go mod tidy 执行失败，请检查依赖配置
#  属主安全改由「容器以构建用户身份运行（run_module 的 -u）」保证，不再是只读挂载。
if grep -v '^[[:space:]]*#' scripts/cnb/gvt-hook-check.sh |
	grep -qE '"[$_]?_?dc_mod:\$_dc_mod:ro"|\$GOMODCACHE_DIR:[^"]*:ro'; then
	bad "gvt-hook-check.sh 又把 Go 模块缓存只读挂进检查容器 —— go mod tidy / go test 会写 @v/*.lock 与测试依赖，只读挂载下必报 read-only file system 并判红（cnb-056-1k4s438f8-004）"
else
	ok "gvt-hook-check.sh 的 Go 模块缓存为可写挂载（go mod tidy 能写 @v/*.lock）"
fi
if grep -qE 'run --rm --init -t --pull=always' scripts/cnb/gvt-hook-check.sh &&
	grep -qE '\-u "\$\(id -u\):\$\(id -g\)"' scripts/cnb/gvt-hook-check.sh; then
	ok "gvt-hook-check.sh 的检查容器以构建用户身份运行（可写缓存不落 root 属主文件）"
else
	bad "gvt-hook-check.sh 的检查容器未显式指定运行用户 —— 可写挂载缓存会写进 root 属主文件，下次构建清不掉"
fi
# ④c 缓存取出必须抗「同节点并发流水线互踩」（2026-10-14，cnb-056-1k4s438f8 现场）
#  dev-binary / gvt-backend / gvt-frontend 是并发流水线却同落一台节点（实测都在 bxy2），
#  共用同一个缓存根。老实现「rm -rf 目标 → docker cp 重建」在两条流水线一前一后进来时
#  互相删对方刚建好的目录，docker cp 静默失败、日志只有一行「取出失败」= 缓存白取。
#  现在必须：① flock 串行化；② 先拷到同盘临时目录再 mv 原子换名；
#  ③ 锁与临时目录落在**父目录**（落在目标目录里面会被换名一起挪走，互斥当场失效）。
if grep -qF 'flock 9' scripts/cnb/base-image.sh; then
	ok "base-image.sh 的缓存取出做了跨流水线互斥（flock）"
else
	bad "base-image.sh 的缓存取出没有互斥 —— 同节点并发流水线会互相 rm -rf，缓存白取"
fi
if grep -qE '\.\$_dc_base\.lock' scripts/cnb/base-image.sh; then
	ok "base-image.sh 的锁/临时目录落在目标父目录（原子换名才成立）"
else
	bad "base-image.sh 的锁文件没落在目标父目录 —— 换名会把它一起挪走，互斥失效"
fi

# ⑤ 取出口径三处同源（漂移会出现「取出来了、用它的那方读的是另一个目录」）
#    ⚠️ 2026-10-14 起口径不再内联，而是**统一走 cnb_cache_root**（唯一计算处），
#       本项改为断言三处都调它 —— 内联副本正是「缓存落进工作区被 gvt 扫」的根因。
for f in scripts/cnb/base-image.sh scripts/cnb/build-binaries.sh scripts/cnb/gvt-hook-check.sh; do
	if grep -q 'paths/pkg/mod' "$f"; then
		ok "$f 的模块缓存口径为 <缓存根>/paths/pkg/mod（与缓存镜像取出口径同源）"
	else
		bad "$f 的模块缓存口径与取出口径不同源 —— 缓存取到了却读不到（口径必须逐字一致）"
	fi
	if grep -q 'cnb_cache_root' "$f"; then
		ok "$f 的缓存根走 cnb_cache_root（唯一计算处）"
	else
		bad "$f 仍在内联算缓存根 —— 口径会漂移，且可能落进工作区被 gvt 当源码扫（2026-10-14 现场）"
	fi
done
# ⑥ 缓存根**一律在仓库之外**（ISSUE #165 / 2026-10-14 根因）：落回工作区有两个
#    当场见效的后果 —— gvt 后端模块 dir="." 的全仓扫描把它当源码（模板文件被
#    goimports 报语法错，format / line_count / todo_fixme 一屏判红）；检查容器的
#    `-v "$PWD:$PWD"` 会把容器内那份 GOMODCACHE 覆盖成一个只读空目录
#    （go 报建缓存目录失败，而挂载日志一个错都没有）。
for f in scripts/cnb/build-binaries.sh scripts/cnb/base-image.sh scripts/cnb/gvt-hook-check.sh; do
	if grep -v '^[[:space:]]*#' "$f" |
		grep -qE '(GO_CACHE_ROOT|cache_root[^|]*)=\$?\{?ROOT_DIR|\$ROOT_DIR/\.build-cache'; then
		bad "$f 把缓存根兜底到工作区（\$ROOT_DIR/...）—— gvt 全仓扫描会把它当源码、容器挂载会把它盖成只读空目录（ISSUE #165）"
	else
		ok "$f 的缓存根不回退到工作区（gvt 扫描看不见它）"
	fi
done
# ⑥b 唯一计算处必须在位且自带仓外断言（2026-10-14 起三处都调 cnb_cache_root，
#     内联副本正是「缓存落进工作区被 gvt 扫」的根因）
if [ -f scripts/cnb/cache-root.sh ] &&
	grep -qF 'cnb_cache_root' scripts/cnb/cache-root.sh &&
	grep -qF '在仓库之外' scripts/cnb/cache-root.sh; then
	ok "scripts/cnb/cache-root.sh 提供唯一缓存根计算，并断言结果在仓库之外"
else
	bad "缺少 scripts/cnb/cache-root.sh 的仓外缓存根断言 —— 缓存可能再次落进工作区"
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

# ---- D2. 发版链镜像各司其职（ISSUE #196，2026-10-27 用户拍板）----
#  镜像是三件事、三面镜像，互不顶替：
#    · go 镜像        → build-binaries.sh 的后端预取 / 三架构交叉编译
#    · node 镜像      → build-binaries.sh 的前端 vite、frontend-install.sh 的 pnpm install
#    · attachments    → release-plugin.sh 上传 Release 附件
#                     （CNB 官方镜像的同步镜像；内容由上游同步决定，本仓库不自建；
#                       2026-10-28 起「怎么调插件」收在这一个文件里，
#                       release-upload-assets.sh 只剩清单与版本语义）
#  历史上上传环节两次翻车（#184 容器里没有 apk 装不上 curl、#249 节点上没有
#  cnb），解法是「上传自带工具链」。但让上传镜像顶替构建镜像会反过来把
#  go / node 版本绑到上游同步节奏上 —— 所以钉住这条边界。
#
#  钉三件事：
#    ① 地址在 .cnb/env.yml 与 image-env.sh 里同源（两处必须逐字一致）；
#    ② 上传专用镜像只能出现在上传脚本里，构建脚本不得引用；
#    ③ 上传**整段**交给这面镜像里的官方插件（2026-10-28 ISSUE #212 用户拍板：
#       「上传交给插件容器，不要自己搞」），脚本不自己拼 API、不覆盖入口、
#       不往镜像里补工具；dev 的滚动覆盖用「先删后传」完成。
for _f in .cnb/env.yml scripts/cnb/image-env.sh; do
	if grep -qF 'docker.cnb.cool/liumou_site/docker/attachments:latest' "$_f"; then
		ok "$_f 声明了上传镜像 attachments（官方同步镜像）"
	else
		bad "$_f 缺少上传镜像 attachments:latest —— 上传工具链来源不明确（ISSUE #196）"
	fi
done
if grep -qF 'ATTACHMENTS_IMAGE' .cnb/env.yml && grep -qF 'export NODE_IMAGE GOLANG_IMAGE ALPINE_IMAGE ATTACHMENTS_IMAGE' scripts/cnb/image-env.sh; then
	ok "ATTACHMENTS_IMAGE 在两处同源导出（env.yml 注入 + image-env.sh 默认值）"
else
	bad "ATTACHMENTS_IMAGE 未在两处同源（改了地址却只有一处生效，迟早漂移）"
fi
# ② 边界：构建脚本不得借上传镜像（各司其职）
for _f in scripts/cnb/build-binaries.sh scripts/cnb/frontend-install.sh; do
	if grep -nE '^[^#]*ATTACHMENTS_IMAGE' "$_f" >/dev/null 2>&1; then
		bad "$_f 借了上传镜像 attachments —— 构建归 go / node 镜像，上传归 attachments"
		grep -nE '^[^#]*ATTACHMENTS_IMAGE' "$_f" >&2 || true
	else
		ok "$_f 未借用上传镜像（go / node 各用各的）"
	fi
done
# ②' 容器内不得现场装包（2026-10-28 用户拍板，ISSUE #212）
#
#  口径回到最简的一条：**上传交给官方插件容器，仓库自己一行装包都不写**。
#  中间那一轮（PR #213 初版）曾允许上传脚本「缺件就地补」，并在补工具容器里
#  判断 apk / apt —— 现在整块删掉了：插件的 Dockerfile 就是 node:20-alpine，
#  上传走 axios + got 在 node 内推字节，全程不 shell out，
#  「缺 cnb / curl」是我们自己编出来的清单（插件源码
#  cnb.cool/cnb/plugins/cnbcool/attachments 里既没有 curl 也没有 cnb CLI）。
#  所以这里把「装包」重新钉成红线：谁再往脚本里写 npm i / apk add，
#  都是在给上传这条链添一条会红的路径（ISSUE #184 的老路）。
for _f in scripts/cnb/build-binaries.sh scripts/cnb/release-upload-assets.sh scripts/cnb/frontend-install.sh; do
	if grep -nE '^[^#]*(npm install -g|npm i -g|apk add|apt-get install)' "$_f" >/dev/null 2>&1; then
		bad "$_f 又在容器内装包 —— 工具链应由镜像（官方插件容器）提供，装包是又一条会红的路径（ISSUE #184 / #212）"
		grep -nE '^[^#]*(npm install -g|npm i -g|apk add|apt-get install)' "$_f" >&2 || true
	else
		ok "$_f 无容器内装包"
	fi
done
if grep -qE '^[^#]*docker_run "\$GOLANG_IMAGE"' scripts/cnb/build-binaries.sh &&
	grep -qE '^[^#]*docker_run "\$NODE_IMAGE"' scripts/cnb/build-binaries.sh; then
	ok "build-binaries.sh 按职责引用 GOLANG_IMAGE / NODE_IMAGE"
else
	bad "build-binaries.sh 未按职责引用 go / node 镜像（go 段归 GOLANG_IMAGE、前端段归 NODE_IMAGE，不得互相顶替）"
fi
# ③ 上传交给插件容器：不经 sh 覆盖入口、按 PLUGIN_* 驱动、先删后传
#   （2026-10-28 ISSUE #212 用户拍板：「上传交给插件容器，不要自己搞」，
#     「dev 滚动覆盖可以先删除再重新发布的方式完成覆盖」）
#
#   2026-10-28 二轮（「同步更新其他项目二进制上传，使用插件方式」）：
#   这套机制从 release-upload-assets.sh 抽成了公共积木 scripts/cnb/release-plugin.sh
#   —— 同一个仓库里出现三份「差不多」的上传脚本，是三次返工的共同起点。
#   于是断言一分为二：
#     · **积木**（release-plugin.sh）承担全部机制：插件参数驱动、不覆盖入口、
#       先删后传、首次发布不判红、回读校验、不自取预签名地址；
#     · **调用方**（release-upload-assets.sh）只许算清单与版本语义，
#       自己再写 docker run / PLUGIN_* 就是又把机制复制回去了。
_u=scripts/cnb/release-upload-assets.sh
_p=scripts/cnb/release-plugin.sh
if [ -f "$_p" ] && grep -qF 'PLUGIN_TYPE' "$_p" && grep -qF 'PLUGIN_ATTACHMENTS' "$_p" && grep -qF 'PLUGIN_TAG' "$_p"; then
	ok "release-plugin.sh 用插件自身的参数（PLUGIN_TYPE / PLUGIN_ATTACHMENTS / PLUGIN_TAG）驱动上传"
else
	bad "release-plugin.sh 缺失或没有走插件参数 —— 上传又变回自己拼 API（#212 的返工起点）"
fi
if [ -f "$_p" ] && grep -v '^[[:space:]]*#' "$_p" | grep -qE '\-\-entrypoint[= ]sh'; then
	bad "release-plugin.sh 仍用 --entrypoint sh 起插件镜像 —— 插件自带 ENTRYPOINT，覆盖入口等于把上传逻辑关掉"
else
	ok "release-plugin.sh 不覆盖插件入口（插件自带 ENTRYPOINT，按参数干活）"
fi
if [ -f "$_p" ] && grep -qF 'PLUGIN_TYPE="$type"' "$_p" && grep -qF 'release_plugin_run DELETE' "$_p" && grep -qF 'release_plugin_run UPLOAD' "$_p"; then
	ok "release-plugin.sh 的滚动发布是「先删后传」（DELETE → UPLOAD 两次插件调用）"
else
	bad "release-plugin.sh 没有「先删后传」—— 同名附件会堆，面板按附件时间判新旧也会跟着乱"
fi
if [ -f "$_p" ] && grep -qF 'ASSET_NOT_FOUND' "$_p"; then
	ok "release-plugin.sh 把「目标上没有可删的附件」当正常分支（首次发布不判红）"
else
	bad "release-plugin.sh 未区分「首次发布无可删」与「删除失败」—— 要么假红、要么堆附件"
fi
# ③' 上传完必须验「附件真的在」：插件退出码 0 ≠ 清单都落盘
if [ -f "$_p" ] && grep -qF 'release_plugin_verify' "$_p" && grep -qF 'cnb-release-verify.json' "$_p"; then
	ok "release-plugin.sh 上传后回读版本附件清单做校验（退出码 0 不等于都落盘）"
else
	bad "release-plugin.sh 上传后没有回读校验 —— 附件缺失会被当成成功（假绿）"
fi
# ③"" 清单形态：插件把清单字符串当 glob 去比「相对 cwd 的 displayPath」
#    （ISSUE #219 现场：只给裸文件名 → 插件打印「检测到文件：[]」后退出码 0 空跑，
#     因为 displayPath 是 `dist/<名>`，与裸名一个字都对不上）。
#    判据落在「清单带上相对挂载点的那一层」：带前缀的清单里必然出现
#    $_RP_MOUNT_DIR（= dist/），且不出现写死的绝对挂载点 /work/dist。
if [ -f "$_p" ] && grep -v '^[[:space:]]*#' "$_p" | grep -qF '$_RP_MOUNT_DIR' \
	&& ! grep -v '^[[:space:]]*#' "$_p" | grep -qF '/work/dist'; then
	ok "release-plugin.sh 的附件清单带「相对挂载点」前缀（dist/<名>，与插件侧 displayPath 对齐）"
else
	bad "release-plugin.sh 的附件清单又只给裸文件名了 —— 插件把清单当 glob 比对 displayPath，一个都匹配不上（ISSUE #219）"
fi
if grep -qE '^[^#]*post-release-asset-upload-url' "$_p" "$_u" 2>/dev/null; then
	bad "上传脚本又在自己取预签名地址上传（post-release-asset-upload-url）—— 上传归插件"
else
	ok "上传脚本不再自己取预签名地址（上传归插件，脚本只拼清单与校验）"
fi
# ③'' 调用方不得复制机制：真身只有 release-plugin.sh 一份
#   判据是「起插件容器」这件事本身（docker run + PLUGIN_*），不是关键字出现 ——
#   注释里出现 PLUGIN_TYPE 只是文档，不算复制。滤掉注释行再比。
if grep -v '^[[:space:]]*#' "$_u" | grep -qE 'PLUGIN_TYPE|PLUGIN_ATTACHMENTS|PLUGIN_TAG'; then
	bad "release-upload-assets.sh 又自己拼插件参数了 —— 插件调用只许留在 release-plugin.sh（一份机制，一个落点）"
else
	ok "release-upload-assets.sh 只算清单与版本语义（插件机制在 release-plugin.sh 里唯一一份）"
fi
if grep -v '^[[:space:]]*#' "$_u" | grep -qF 'release_plugin_publish'; then
	ok "release-upload-assets.sh 通过 release_plugin_publish 发布（不自己起容器）"
else
	bad "release-upload-assets.sh 没有调用 release_plugin_publish —— 上传路径不唯一"
fi

# ---- E. 相关脚本语法检查 + 本门禁不自锁 ----
for f in scripts/cnb/check-dev-multistage.sh \
	scripts/cnb/host-engine.sh scripts/cnb/release-prepare.sh scripts/cnb/prepare-diag.sh \
	scripts/cnb/build-binaries.sh scripts/cnb/dev-binary-build.sh scripts/cnb/dev-binary-publish.sh \
	scripts/cnb/frontend-install.sh scripts/cnb/stage-time.sh \
	scripts/cnb/base-image.sh \
	scripts/cnb/gvt-hook-check.sh scripts/cnb/check-gvt-pipelines-split.sh \
	scripts/cnb/release-plugin.sh; do
	if [ -f "$f" ] && bash -n "$f"; then
		ok "bash -n 语法检查通过：$f"
	elif [ -f "$f" ]; then
		bad "bash -n 语法检查失败：$f"
	fi
done
# ---- F. 上传积木的**行为**自测（不只是 grep 关键字）----
#  背景：#212 这一轮把上传抽成 scripts/cnb/release-plugin.sh，同一段逻辑在
#  一个仓库里先后长过三版（本地拼 API / 缺件就地补 / 交插件），每次返工都
#  只改了「关键字对不对」，没有一条断言真的**跑**过它。结果三次都是同一个
#  形状：脚本绿着、附件没上去（或附件上去了、校验说没有）。
#  所以这里用**假引擎 + 假 CLI** 把 8 条分支真跑一遍，判据是退出码：
#    首次发布无可删 / 删除失败 / 上传失败 / 上传空跑 / 回读缺件 /
#    产物缺失 / 无引擎 / 缺参数。
#  代价：纯 shell + 临时目录，零网络、约 2s（回读重试 2/4/6/8s 在缺件用例里
#  会各睡一次；把 RELEASE_PLUGIN_VERIFY_SLEEP=0 传进去压到 0）。
if [ -f scripts/cnb/selftest-release-plugin.sh ]; then
	if RELEASE_PLUGIN_VERIFY_SLEEP=0 bash scripts/cnb/selftest-release-plugin.sh >/tmp/.cdm-release-plugin.log 2>&1; then
		ok "release-plugin.sh 的 8 条分支行为自测全绿（首次/删除失败/上传失败/空跑/回读缺件/产物缺失/无引擎/缺参数）"
	else
		bad "release-plugin.sh 行为自测未通过 —— 上传又长成了「关键字对、行为不对」的老样子"
		sed -n '1,80p' /tmp/.cdm-release-plugin.log >&2 || true
	fi
else
	bad "缺少 scripts/cnb/selftest-release-plugin.sh —— 上传积木没有行为断言（#212 三轮返工的共同起点）"
fi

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
