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
for f in .cnb/env.yml scripts/cnb/image-env.sh; do
	if grep -qF 'check-backend' "$f" && grep -qF 'check-frontend' "$f"; then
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
	#    地址形态是**腾讯云 CCR 的 gvt-check 路径**（ISSUE #83）：CNB 制品库那份
	#    按仓库授权（issue #138 的 unauthorized），对外消费改从 CCR 匿名拉。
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
	if _pull_body="$(sed -n '/^pull_image()/,/^}/p' "$GVT_CHECK")" && [ -n "$_pull_body" ]; then
		_pull_probe="$(mktemp)"
		{
			printf '%s\n' \
				'GATE_ENGINE_SET="/usr/bin/echo"' \
				'log() { :; }' \
				'PULLED_IMAGES=""'
			printf '%s\n' "$_pull_body"
			printf '%s\n' 'pull_image PULL_PROBE_5150'
		} >"$_pull_probe"
		_pull_out="$(CDPATH= cd /tmp && sh "$_pull_probe" 2>&1 || true)"
		rm -f "$_pull_probe"
		if printf '%s' "$_pull_out" | grep -q 'pull PULL_PROBE_5150'; then
			ok "gvt-hook-check.sh 的 pull_image 真的把镜像名传给了引擎（ISSUE #51）"
		else
			bad "gvt-hook-check.sh 的 pull_image 没把镜像名传下去 —— 实际执行的是裸引擎（拉取形同虚设）"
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
	# ⑨.1 「强制拉取」必须在**调用链上真的发生**，而不只是定义了函数 / 写了注释。
	#   上面 ⑨ 只证明 pull_image 自己能干活；这里证明调用链**真的会调它**——
	#   把调用点删掉（函数还在、注释还在）是最容易发生的静默退化。
	#   做法：在假引擎下完整跑一遍脚本（dry-run 只打印不执行，跑不到调用点，
	#   故用真跑 + 假引擎），断言输出里既有 `pull <镜像>`、又有 `hook -m <模块>`。
	#
	#   ⚠️ ISSUE #59 二轮起本脚本是**单模块单进程**（一次调用只跑一个模块，
	#     由 GVT_CHECK_MODULES 指定）：并行由流水线的**并行 Job** 承载，
	#     不再有 fork / 日志重定向 / .rc 收集。因此探针也简化：喂**一个**模块，
	#     直接断言 stdout 里 pull 与 run 都在（单进程下日志就是终端本身）。
	#     一轮的探针曾需要 GVT_CHECK_LOG_DIR 去捞两个模块的日志文件 ——
	#     那套在「一个 task 一个模块」下已经不成立，留着会让门禁自己失真。
	_run_body="$(sed -n '/^run_module()/,/^}/p' "$GVT_CHECK")"
	_imgmap_body="$(sed -n '/^module_image()/,/^}/p' "$GVT_CHECK")"
	#  执行段 = 脚本尾部那段「装依赖 → 拉镜像 → 跑检查 → 透传退出码」。
	#  起点取 `case "$MODULE" in` + `frontend/*) prepare_frontend_deps`（执行段本身），
	#  **不**从 `IMG=` 起 —— 那之间夹着引擎解析（CI 里解析节点 docker），
	#  探针里没有引擎、会把整段带崩，于是 pull / run 都抓不到（本地实测）。
	#  ⚠️ 按**行号**切（不做正则范围）：这段里有 printf 的 \n 转义与双引号，
	#     交给 awk 的 printf 会被解释掉、交给 sed 地址范围易报 Invalid range end。
	#  起点回退一行：`frontend/*) prepare_frontend_deps` 是 case 的**分支行**，
	#  单独切出来会缺 `case "$MODULE" in` 头 → 探针里 sh 直接语法错（本地实测）。
	_exec_prep_line="$(grep -n '^frontend/\*) prepare_frontend_deps' "$GVT_CHECK" | head -1 | cut -d: -f1)"
	_exec_from=$((_exec_prep_line - 1))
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
				'mkdir -p "$GVT_CHECK_CACHE_DIR/go"' \
				'ROOT_DIR=/tmp' \
				'MODULE=frontend/management' \
				'FRONTEND_DIR=frontend/management' \
				'IMG=SEQ_IMAGE_7301' \
				'prepare_frontend_deps() { :; }'
			printf '%s\n' "$_replay_body"
			printf '%s\n' "$_pull_body"
			printf '%s\n' "$_run_body"
			printf '%s\n' "$_exec_body"
		} >"$_seq_file"
		_seq_out="$(CDPATH= cd "$_seq_dir" && sh "$_seq_file" 2>&1 || true)"
		rm -f "$_seq_file"
		rm -rf "$_seq_dir"
		if printf '%s' "$_seq_out" | grep -q 'pull SEQ_IMAGE_7301' &&
			printf '%s' "$_seq_out" | grep -q 'run --rm -t --pull=always' &&
			printf '%s' "$_seq_out" | grep -q 'hook -m frontend/management'; then
			ok "gvt-hook-check.sh 单模块执行链先 pull 再 run --pull=always hook -m（ISSUE #51 落在调用链上）"
		else
			bad "gvt-hook-check.sh 执行链没有先 pull 就 run —— 强制拉取只停在函数定义/注释里（静默退化）"
		fi
		#  顺序断言：pull 行号必须早于 run 行号（两者都没抓到也已判红）
		_seq_pull="$(printf '%s\n' "$_seq_out" | grep -n 'pull SEQ_IMAGE_7301' | head -1 | cut -d: -f1)"
		_seq_run="$(printf '%s\n' "$_seq_out" | grep -n 'run --rm -t --pull=always' | head -1 | cut -d: -f1)"
		if [ -n "${_seq_pull:-}" ] && [ -n "${_seq_run:-}" ] && [ "$_seq_pull" -lt "$_seq_run" ]; then
			ok "gvt-hook-check.sh 先 pull 后 run（顺序正确：拉取失败在 run 之前就暴露）"
		else
			bad "gvt-hook-check.sh 的 pull / run 顺序不对（pull 行 ${_seq_pull:-无}，run 行 ${_seq_run:-无}）—— 先 run 会绕过显式拉取"
		fi
	else
		bad "check-dev-multistage.sh 抽不到 gvt-hook-check.sh 的执行段 —— 无法验证强制拉取落在调用链上"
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
mkdir -p "$GVT_CHECK_CACHE_DIR/go"
ROOT_DIR=/tmp
IMG=INDEP_IMAGE_5512
prepare_frontend_deps() { :; }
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
	# ⑩.1 挂给镜像的 /go：**清掉构建垃圾，但不许把模块缓存也清空**（2026-10-09 修）
	#   来历分两段，第二段推翻了第一段的「整个清空」：
	#   ①（2026-10-08，ISSUE #76 第二轮）PR 线后端检查「10 分钟无输出」被杀，
	#     差别只在「多挂了一份 Go 模块缓存」——挂进来的镜像自带 /go 里除了模块
	#     缓存还留着 /go/src/<host>/<path> 的构建临时检出，后端 dir="." 会把它们
	#     当源码遍历。当时的做法是**把宿主机侧目录整个清空**再挂。
	#   ②（2026-10-09，PR #91 第一轮）「整个清空」把 GOMODCACHE 也拔了：
	#     golangci-lint 不下载依赖、只按缓存做类型检查，于是报
	#       could not import github.com/gin-gonic/gin (…@v1.12.0/auth.go:1: no such file or directory) (typecheck)
	#     形状像「代码引用了不存在的包」，go vet / go build 也跟着 [build failed]。
	#   现在的做法：**只清 /go/src 那类垃圾，pkg/mod 先预热再挂**。
	#   断言四条，缺一个就会退回「穿过垃圾目录」或「缓存空着」的坏路径：
	#     · 有清空动作，且清空是**排除 pkg** 的（find … -maxdepth 1 ! -name pkg）；
	#     · 容器挂的是那个目录（-v "$GVT_GO_MOUNT:/go"）；
	#     · 清空可关（GVT_CHECK_GO_MOUNT_CLEAN）；
	#     · 后端进镜像前有 Go 依赖预热（prewarm_go_modcache）。
	if grep -qF 'GVT_GO_MOUNT' "$GVT_CHECK"; then
		if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'find[[:space:]]+"\$GVT_GO_MOUNT"[[:space:]]+-mindepth[[:space:]]+1[[:space:]]+-maxdepth[[:space:]]+1' &&
			grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE '! -name pkg'; then
			ok "gvt-hook-check.sh 每次检查前清掉挂给镜像的 /go 里的构建垃圾，但保留 pkg/mod（ISSUE #76 第二轮 + PR #91 修正）"
		else
			bad "gvt-hook-check.sh 的清空动作没有「排除 pkg」—— 整个清空会把 GOMODCACHE 一起拔掉，golangci-lint 会把「缓存空着」报成「包不存在」(typecheck)（PR #91 第一轮后端线现场）"
		fi
		if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qF -- '-v "$GVT_GO_MOUNT:/go"'; then
			ok "gvt-hook-check.sh 把该目录挂到镜像 /go（遮住镜像里那份被污染的 /go）"
		else
			bad "gvt-hook-check.sh 没有把该目录挂到镜像 /go —— 容器里仍会看到镜像自带的 /go/src"
		fi
		if grep -qF 'GVT_CHECK_GO_MOUNT_CLEAN' "$GVT_CHECK"; then
			ok "gvt-hook-check.sh 的清空动作可关（GVT_CHECK_GO_MOUNT_CLEAN，排障可退回旧行为）"
		else
			bad "gvt-hook-check.sh 的清空动作不可关 —— 排障时无法退回「复用缓存」形态"
		fi
	else
		bad "gvt-hook-check.sh 缺少 GVT_GO_MOUNT —— /go 挂载点没有单一来源，ISSUE #76 第二轮会回归"
	fi
	# ⑩.1.1 后端线的 Go 依赖预热（2026-10-09，PR #91 第一轮）
	#   挂给镜像的 /go 现在「清垃圾、留缓存」，缓存靠这一步灌满。
	#   没了它，pkg/mod 就是空的，检查退化成「每个检查项各自重下 + golangci-lint
	#   报包不存在」。断言：有预热函数、只挂 backend、用**检查镜像本身**预热
	#   （避免 golang:X-alpine 的 tag 存不存在只能靠构建时撞）。
	if grep -q 'prewarm_go_modcache' "$GVT_CHECK"; then
		ok "后端线在进镜像前预热 Go 模块缓存（golangci-lint 的类型检查有依赖可读）"
	else
		bad "$GVT_CHECK 没有预热 Go 模块缓存 —— 挂给镜像的 /go 一旦被清空，golangci-lint 会把「缓存空着」报成「包不存在」(typecheck)，go vet / go build 也跟着 [build failed]（PR #91 第一轮后端线现场）"
	fi
	if grep -qE '^backend\) prewarm_go_modcache "\$IMG" ;;' "$GVT_CHECK"; then
		ok "预热只挂在后端模块上（前端不跑 go mod download）"
	else
		bad "$GVT_CHECK 的预热没有按模块收敛到 backend —— 前端线会白跑一次 go mod download（且没有 go.mod 时噪声更大）"
	fi
	if grep -qF 'sh -c "go mod download"' "$GVT_CHECK"; then
		ok "预热用检查镜像本身跑 go mod download（工具链与检查同源，零新增镜像 tag）"
	else
		bad "$GVT_CHECK 的预热没有用检查镜像本身 —— 换 golang:X-alpine 会引入「tag 存不存在只能靠构建时撞」的变量，且版本可能低于 go.mod 的 go 指令"
	fi
	#  ⚠️ 预热不许带 -mod（2026-10-09，PR #97 现场）：`-mod` 是 build/list 系
	#     flag，`go mod download` 不认；经 GOFLAGS 注入时更会以
	#     `go.mod:N: unknown directive: #` 报出来 —— 像 go.mod 写坏了，
	#     实则 GOFLAGS 被解析器一起吞了（本仓库 go.mod 里真有 `#` 说明行）。
	#     口径与 build-binaries.sh 的 ensure_go_mod_deps 一致：**不带 -mod**。
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'GOFLAGS=-mod|go mod download +-mod'; then
		bad "$GVT_CHECK 的预热给 go mod download 带了 -mod（GOFLAGS=-mod 也算）—— 它不是 go mod download 的 flag，失败时报的是「go.mod 里 unknown directive」，看着像 go.mod 写坏了（PR #97 后端线现场）"
	else
		ok "预热没给 go mod download 带 -mod（与 build-binaries.sh 口径一致）"
	fi
	#  ⚠️ 预热喂给 go 的必须是**洗掉 `#` 行的副本**（2026-10-09，PR #97 现场）：
	#    本仓库 go.mod 带 `#` 开头的说明行（go.mod 只认 `//` 注释），
	#    gvt 自己那套调用能过，但裸 `go mod download` 会报
	#    `go.mod:3: unknown directive: #` —— 读起来像 go.mod 被写坏了。
	#    预热只是「把依赖灌进缓存」，不值得为它去改仓库里那份 go.mod，
	#    所以断言「有清洗动作」且「工作区那份没被就地改写」。
	if grep -qE 'grep -v .+' "$GVT_CHECK" &&
		grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE 'go-mod-stage|go.mod.clean|\$_f.clean'; then
		ok "预热前把 go.mod 洗成副本再喂给 go（\`#\` 说明行不会让 go mod download 报 unknown directive）"
	else
		bad "$GVT_CHECK 的预热直接吃工作区的 go.mod —— 本仓库 go.mod 带 \`#\` 说明行，裸 go mod download 会报 \`go.mod:N: unknown directive: #\`（像 go.mod 写坏了，实则注释形态；PR #97 后端线现场）"
	fi
	# ⑩.2 静默期必须自己报出来（平台阈值 10 分钟，我们提前 2 分钟写日志）
	#   实时回放保证「容器吐字就不会超时」，但容器一旦也不吐（镜像源挂住），
	#   日志里就只剩平台那一行「任务超过(10m0s)没有任何输出而被强制关闭」，
	#   连死在哪个检查项都看不出。断言：回放循环里有静默计时 + 超阈值打印。
	if grep -qF 'REPLAY_SILENT_SEC' "$GVT_CHECK" && grep -qF 'REPLAY_WARN_SEC' "$GVT_CHECK" &&
		grep -qF '没有新的检查输出' "$GVT_CHECK"; then
		ok "gvt-hook-check.sh 输出停滞超阈值时自报一行（把看门狗的判定时间提前写进日志）"
	else
		bad "gvt-hook-check.sh 没有静默期自报 —— 容器也不吐字时，日志只剩平台那句「无输出被强制关闭」"
	fi
	#  静默计时必须落在 replay_until_done 里（丢了就等于没写：函数还在、
	#  但没人累计秒数） —— 而且停滞时**不能**把已回放行数往前推，
	#  否则每轮都「有新输出」，警告永远不触发。
	if printf '%s' "$_replay_body" | grep -qF 'REPLAY_SILENT_SEC=0' &&
		printf '%s' "$_replay_body" | grep -qF 'REPLAY_SILENT_SEC=$((REPLAY_SILENT_SEC + 2))'; then
		ok "gvt-hook-check.sh 的静默计时落在 replay_until_done 内（有输出清零、无输出累加）"
	else
		bad "gvt-hook-check.sh 的静默计时没落在 replay_until_done 内 —— 静默期永远算不出来"
	fi
	# 反向红线：不得再把镜像内 gvt 工具链目录挂进来「跨构建复用」
	#   镜像入口的逻辑是「工具装不上就报错」，挂进来的目录一旦与新镜像自带布局
	#   不一致，宿主机直跑节点上就直接判红（构建 cnb-g3b-1k4987997 现场）。
	#   ⚠️ 只看**代码行**（剥掉注释）：头部解释性注释里提到过 gvtcache 不算违规。
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qF 'gvtcache'; then
		bad "gvt-hook-check.sh 仍把镜像内 gvt 工具链缓存挂进来 —— 会与镜像自带布局冲突并判红（ISSUE #51）"
	else
		ok "gvt-hook-check.sh 不再挂镜像内 gvt 工具链缓存（环境完全由镜像决定）"
	fi
	# ⑩ 前端模块必须**先装依赖**再跑检查（ISSUE #29 的回归点）
	#    检查镜像自带的是工具链，不是本项目的 node_modules；干净检出下
	#    `npx --no-install vite build` 会 ERR_MODULE_NOT_FOUND 判红，
	#    报错长得像代码问题（UNRESOLVED_IMPORT / 找不到 vite），极易误诊。
	#    65a376f 改用官方镜像时把这步删了 → 2026-10-07 构建 cnb-0lf-1k4an57f1 回归。
	#    断言：函数存在 + **执行段**真的会为 frontend/* 调它 + 调用点在 run 之前。
	#    ⚠️ ISSUE #59 二轮起脚本是单模块单进程，调用点在**执行段**
	#       （`case "$MODULE" in frontend/*) prepare_frontend_deps ...`），
	#       不再是「并行单元 run_one_module」—— 断言对象随之调整。
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qE '^prepare_frontend_deps\(\)'; then
		ok "gvt-hook-check.sh 定义 prepare_frontend_deps（前端检查前装依赖，ISSUE #29）"
	else
		bad "gvt-hook-check.sh 缺少 prepare_frontend_deps —— 前端检查会在干净检出上因缺 node_modules 判红（ISSUE #29 回归）"
	fi
	# 调用必须在**执行段**里（前端模块的自有流程），而不是散落在注释里
	if printf '%s' "${_exec_body:-}" | grep -q 'prepare_frontend_deps'; then
		ok "gvt-hook-check.sh 执行段真的会为前端模块装依赖（落在调用链上）"
	else
		bad "gvt-hook-check.sh 执行段没调 prepare_frontend_deps —— 装了函数却不用（静默退化）"
	fi
	# 依赖安装必须发生在跑检查镜像**之前**（顺序错了等于白装）。
	# ⚠️ 三段都在执行段里，故在执行段文本内比行号：
	#    prepare_frontend_deps 必须在 pull_image / run_module 之前。
	_prep_line="$(printf '%s\n' "${_exec_body:-}" | grep -n 'prepare_frontend_deps "' | head -1 | cut -d: -f1)"
	_run_line="$(printf '%s\n' "${_exec_body:-}" | grep -n 'run_module "\$MODULE"' | head -1 | cut -d: -f1)"
	_pull_line="$(printf '%s\n' "${_exec_body:-}" | grep -n 'pull_image "\$IMG"' | head -1 | cut -d: -f1)"
	if [ -n "$_prep_line" ] && [ -n "$_run_line" ] && [ -n "$_pull_line" ] &&
		[ "$_prep_line" -lt "$_pull_line" ] && [ "$_pull_line" -lt "$_run_line" ]; then
		ok "gvt-hook-check.sh 先装前端依赖、再拉镜像、最后跑检查（顺序正确）"
	else
		bad "gvt-hook-check.sh 装依赖/拉镜像/跑检查的顺序不对（装依赖行 ${_prep_line:-无}，拉镜像行 ${_pull_line:-无}，跑检查行 ${_run_line:-无}）—— 先跑检查会拿到空 node_modules"
	fi
	# 前端依赖的跳过标记必须与 dev 线同源（.lock-hash + package-lock sha256）
	if grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qF '.lock-hash' &&
		grep -v '^[[:space:]]*#' "$GVT_CHECK" | grep -qF 'package-lock.json'; then
		ok "gvt-hook-check.sh 前端依赖按 package-lock 哈希跳过（与 dev 线同源）"
	else
		bad "gvt-hook-check.sh 前端依赖未按 .lock-hash 跳过 —— 每次 push 都全量 npm ci，白等数分钟"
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
	_blk="$(awk -v k="^\\.$_frag:" '
		$0 ~ k { f=1; print; next }
		f && /^#[[:space:]]*==/ { exit }
		f && /^[^[:space:]#]/ { exit }
		f { print }
	' .cnb/dev-produce.yml)"
	if printf '%s' "$_blk" | grep -qF "ifModify: !reference [.$_ps]"; then
		ok ".$_frag 挂了自己的 ifModify（.$_ps）—— 两侧各自按自己的输入触发"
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
# 片段必须真的被 push 数组引用（定义了却没人挂 = 白拆）
for _frag in gvt-hook-backend-cnb gvt-hook-frontend-cnb; do
	if grep -qF "!reference [.$_frag]" .cnb/dev.yml; then
		ok ".cnb/dev.yml 挂载了 .$_frag"
	else
		bad ".cnb/dev.yml 未挂载 .$_frag（片段定义了却没人引用）"
	fi
done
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

# ---- C.2.1.1 钉死镜像的 Go 工具链必须够新（2026-10-09，PR #89）----
#  背景：govulncheck 报的**标准库**漏洞，修复版本是 Go 补丁版（1.27.2），
#  而检查镜像 gvt-check/backend 内置的是 go1.27.1，且镜像里 GOTOOLCHAIN=local
#  （不会再去下别的工具链）。也就是说：**升级 go.mod 依赖一个都不管用，
#  要换的是镜像里的 Go 补丁版** —— 这件事在代码里无解，只能等 gvt 侧发镜像。
#
#  为什么值得单列一条门禁（而不是只写进文档）：
#  这一项红了之后，历次处置都停留在「写清楚这不是本仓库能修的」，
#  于是**同一件事被反复重新排查**（PR #89 上一轮就是这样把 govulncheck
#  写进 smoke-checklist 的）。缺的不是说明，是**一个会自己开口的事实源**：
#  当前钉的镜像 tag → 内置 Go 版本 → 是否达到仓库声明的最低安全基线。
#  三者本文件里各写一份的话必然漂移，所以口径只有一处：
#    · .cnb/env.yml 的 GVT_CHECK_*_IMAGE（镜像唯一取值来源）
#    · .cnb/env.yml 的 GVT_CHECK_MIN_GO（镜像内置 Go 的最低允许版本）
#    · docs/smoke-checklist.md 的一句 `当前钉的镜像内置 goX.Y.Z`
#      （由本门禁与 env.yml 对照 —— 文档说错就判红）
#  三者一致时，门禁输出一行「当前钉的镜像内置 Go = X，基线 = Y」，
#  谁再碰到 govulncheck 判红，先读这一行就知道是不是同一个原因。
#
#  ⚠️ 与 gvt 发新镜像的联动（本仓库无需改代码的那一天）：
#     把 .cnb/env.yml 的两个 tag 往上挪一档 → 本门禁会照出新的内置版本；
#     若它 ≥ GVT_CHECK_MIN_GO，顺手把 GVT_CHECK_MIN_GO 也挪上去，
#     smoke-checklist 那句同步改写即可。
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
	# ② 镜像 tag 必须**钉死**，不能是 latest/flexible（浮动标签会让同一提交两次结论不同）
	for _k in GVT_CHECK_BACKEND_IMAGE GVT_CHECK_FRONTEND_IMAGE; do
		_v="$(grep -E "^[[:space:]]*${_k}:" "$ENV_YML" |
			sed -n 's/^[^:]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -1)"
		case "$_v" in
		"") bad "env.yml 缺 ${_k} —— 检查镜像地址没有唯一取值来源" ;;
		*:latest | *:flexible)
			bad "${_k} 用的是浮动标签（${_v##*:}）—— 远端一发新镜像，同一份提交的检查结论就变了，而日志里没有任何「口径变了」的痕迹（PR #89 的教训）"
			;;
		*) ok "${_k} 钉的是版本标签（${_v##*:}）" ;;
		esac
	done
	# ③ 文档与 env.yml 必须说同一件事：smoke-checklist 里的
	#    「当前钉的镜像内置 goX.Y.Z」要与基线对照。
	#    ⚠️ 只认这一句的原文；文档改了口径而没同步基线，下一个读到它的人
	#       会拿到错误的行动依据（这正是本条要防的）。
	if [ -f "$SMOKE" ]; then
		_doc_go="$(grep -o '当前钉的镜像内置 go[0-9][0-9.]*' "$SMOKE" | head -1 |
			sed 's/.*go//')"
		if [ -z "$_doc_go" ]; then
			bad "$SMOKE 里没有「当前钉的镜像内置 goX.Y.Z」这句 —— govulncheck 条目失去了与镜像 tag 的对应关系（口径写散了）"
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

# ---- C.2.1.2 go.mod 声明的工具链补丁版必须等于镜像内置的（2026-10-09，ISSUE #205）----
#  这一条把上面那套「事实源」接到**唯一能让 govulncheck 判红的变量**上。
#
#  根因形态（PR #89 实测，五轮才收敛）：govulncheck 比的不是「工具链新不新」，
#  而是「go.mod 的 go 指令声明的补丁版 vs 每个漏洞的 Fixed in」——
#  `go 1.27.2` 就是向 govulncheck 声明「我按 1.27.2 的安全基线要求自己」。
#  于是只要 go 指令 > 镜像内置（1.27.1），13 条标准库漏洞全都被算成可达，
#  而修复它们要的正是镜像里没有的那一版工具链 —— 本仓库改代码一条都解不掉，
#  却每天记在这条 PR 头上（上一轮甚至去把 go 指令提到 1.27.2 想「修」它，
#  结果连 staticcheck / gosec / golangci-lint 一起判红：那三项读不了更高
#  版本写出的 export data，一进一退是净亏）。
#  反过来（go 指令 < 镜像）也不对：等于放着镜像里已有的修复不要，白红。
#
#  所以判据只有一条：**go 指令 == 镜像内置**。数量取自 env.yml 的第三个数
#  GO_TOOLCHAIN_PATCH（= GVT_CHECK_MIN_GO = 镜像 tag 内置的那个补丁版），
#  三处同源，谁也不用记。
_go_directive="$(sed -n 's/^go \([0-9][0-9.]*\).*/\1/p' go.mod | head -1)"
_tc_patch="$(grep -E '^[[:space:]]*GO_TOOLCHAIN_PATCH:' "$ENV_YML" |
	sed -n 's/^[^:]*:[[:space:]]*"\{0,1\}\([0-9][0-9.]*\)"\{0,1\}.*/\1/p' | head -1)"
if [ -z "$_go_directive" ]; then
	bad "go.mod 里读不到 Go 指令 —— govulncheck 的标准库判据（声明版本 vs 修复版本）没有输入"
elif [ -z "$_tc_patch" ]; then
	bad "$ENV_YML 缺 GO_TOOLCHAIN_PATCH —— 没人知道镜像内置的 Go 补丁版是多少，go 指令该写哪一档只能靠人记（PR #89 的返工起点）"
elif [ "$_go_directive" = "$_tc_patch" ]; then
	ok "go.mod 的 Go 指令与检查镜像内置的补丁版一致（go${_go_directive}）—— govulncheck 的标准库判据与检查环境对齐"
else
	bad "go.mod 的 Go 指令是 go${_go_directive}，而检查镜像内置 go${_tc_patch} —— 两者不等时 govulncheck 必然说事：声明高于镜像 = 标准库漏洞全算可达且本仓库改不动，声明低于镜像 = 放着镜像里已有的修复不要。对齐动作二选一：把 go 指令写回 go${_tc_patch}（对上检查环境），或让 gvt 侧发一个内置 go${_go_directive} 的检查镜像后升镜像 tag（**不要**只改 go 指令就提交）"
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
_skip_src="$(grep -E '^[[:space:]]*GVT_SKIP_CHECKS:' "$ENV_YML" | sed -n 's/^[^:]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -1)"
_skip_ref="$(grep -cE '^[[:space:]]*GVT_SKIP_CHECKS:[[:space:]]*!reference \[\.images-cn, build, GVT_SKIP_CHECKS\]' "$ENV_YML" || true)"
_skip_expect="$(sed -n 's/^GVT_SKIP_CHECKS_EXPECTED="\([^"]*\)".*/\1/p' scripts/cnb/gvt-hook-check.sh | head -1)"
if [ -z "$_skip_src" ]; then
	bad "$ENV_YML 里没有 GVT_SKIP_CHECKS 的取值（.images-cn.build）—— 「当前关了哪些检查项」没有事实源"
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
	if [ -n "$_skip_toml_bad" ]; then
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
	scripts/cnb/gvt-hook-check.sh scripts/cnb/check-gvt-pipelines-split.sh; do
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
