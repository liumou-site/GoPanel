#!/usr/bin/env bash
# ============================================================
#  gvt 规范检查 —— 直接用 gvt 官方的检查环境镜像
#
#  诉求（ISSUE #14 / #38）：push 要触发独立的规范检查，且**不改动构建发布**；
#  检查实现直接用 gvt 项目已发布的镜像，**不再在 CI 里重建一套工具链环境**。
#
#  ── 镜像是什么 ─────────────────────────────────────────────
#  gvt 项目（https://cnb.cool/liumou_site/gvt）把代码检查能力打包成两个
#  **多架构**（linux/amd64 + linux/arm64）镜像，发版时同步到腾讯云 CCR：
#    ccr.ccs.tencentyun.com/gvt-check/backend     Go 后端
#    ccr.ccs.tencentyun.com/gvt-check/frontend    Vue / React 前端
#  镜像内已装好 go / node 工具链、gvt 本体与各检查工具（goimports /
#  staticcheck / unparam / golangci-lint / oxlint / prettier…），入口脚本
#  会把参数透传给 `gvt`。挂源码、传模块即可，宿主机什么都不用装。
#  详见 https://docs.gvt.liumou.site/docker/check-images
#
#  ⚠️ **地址取 CCR，不取 CNB 制品库**（ISSUE #83）：gvt 侧 `check-*` 的
#     canonical 位置是 CNB 制品库（`docker.cnb.cool/liumou_site/gvt/...`），
#     但那份按**仓库**授权（issue #138 实测过 `unauthorized to access package`），
#     换一个不是主组织的调用方就拉不动；CCR 上这份是发版时用
#     `buildx imagetools create` 从 CNB 原样复制过去的，按命名空间授权、
#     可匿名拉取。所以对外消费用 CCR，CNB 那份仍是构建侧的承诺。
#
#  ── 为什么改用它（ISSUE #38「简化环境判断」）────────────────
#  旧实现（本文件的历史版本）在 CI 里**自建了一套工具链环境**：
#    · 探测节点有没有 go / node / docker，按 host|docker 两态分叉；
#    · docker 模式下再接一层 host-engine.sh 解析引擎、探活 info；
#    · 用 golang 容器 `go install` 出 gvt，版本从 .gvt 配置里现读；
#    · 再用 gvt-tools.sh 把四项检查工具装进同一个目录、注入 PATH；
#    · 缓存放仓外、gocache/gomodcache/gotmp 逐个立变量、再整块挂进容器；
#    · 前端还得先 `npm ci` 才有 node_modules 给检查用。
#  这 600 行里绝大部分是「在没有工具链的环境里造工具链」——
#  而 gvt 官方镜像已经把这活干完了。所以现在只剩三件事：
#    1. 认准本次要查哪个模块；
#    2. 把仓库挂到 /workspace，`docker run <check-镜像> hook -m <模块>`；
#    3. 如实返回退出码。
#  环境判断从「探测 + 拼装」退化为「镜像自带」，CI 侧不再有第二套工具链口径。
#
#  ── 一次调用 = 一个模块（2026-10-07，ISSUE #59 二轮订正）──────
#  用户诉求演进：
#    一轮：「目前的 CICD 是逐一使用 gvt 的 -m 指定项目串行检查，需要改为
#          前后端并行检查」→ 当时把并行做进了**脚本内部**（fork 子进程 + wait）。
#    二轮：「要实际拆分，不要前后端钩子放在一个任务里面」→ 改成同一 stage 的
#          **两个并行 Job**（`jobs` 写成对象）。但现场证明只拆了任务粒度、
#          **没拆执行边界**：前端 49s 判红 → 整条 stage 出结论 → 后端 job 被
#          连带终止（还停在 go build 下载依赖那步）。用户二轮复看时说的正是
#          「前端检查完就终止了，后端都没进入检查」。
#    三轮：「我要的是各自独立，不要放在一起」→ 前后端各是**一条独立流水线**
#          （`.cnb/dev.yml` 的 push 数组两项），各有工作区 / 状态 / 耗时 /
#          生命周期，一方判红不连带终止另一方。
#
#  因此本脚本一直是「**单模块、单进程**」的简单形态，三轮也没动它：
#    · 入参 / GVT_CHECK_MODULES 指定**一个**模块，脚本只跑它，退出码即结论；
#    · 不再 fork、不再收集 .rc、不再回放日志 —— 一条流水线一个模块，
#      日志天然不交叉，退出码天然不外丢，那套复杂度整体消失。
#  并行/拆分的落点全在**流水线声明**上（.cnb/dev-produce.yml 的
#  .gvt-hook-backend-cnb / .gvt-hook-frontend-cnb），不在本脚本里。
#  参见 https://docs.cnb.cool/zh/build/configuration.html（多条 pipeline 并发）
#
#  ⚠️ 不指定模块时进入**变更检测模式**：只打印本次命中哪些模块，不执行检查
#     （本地排障用：想知道「这次 push 会查什么」而不想真跑镜像）。
#
#  ── 模块标识（必须与检出目录名无关）────────────────────────
#  gvt 按 `.gvt/hook/<子目录>/<名>.toml` 解析模块，`-m` 取内置名或目录路径：
#    · 后端 `backend`             → .gvt/hook/backend/backend.toml（dir="."）
#    · 前端 `frontend/management` → .gvt/hook/frontend/frontend-management.toml
#  ⚠️ 后端 dir="."，gvt 派生的模块名是**检出目录基名**（CI 里叫 workspace），
#     所以配置文件必须叫 `backend.toml` 命中 gvt 的内置分支，标识恒为 backend。
#     否则 ResolveModuleTOMLPath 返回 error，gvt 只打一行「检查失败」并 exit 1，
#     看不出是模块没找到（历史实测教训，勿回退）。
#
#  ── 可覆盖的环境变量 ────────────────────────────────────────
#    GVT_CHECK_MODULES       指定要检查的模块（**取第一个**，逗号/空格分隔均可）
#    GVT_CHECK_IMAGE_BACKEND / GVT_CHECK_IMAGE_FRONTEND
#                            覆盖镜像地址（默认见 .cnb/env.yml 的 .images-cn.build）
#    GVT_CHECK_DRY_RUN=1     只打印将执行的命令，不真跑（本地排障；不需要引擎）
#    GVT_CHECK_IMAGE_PULL=0  跳过强制拉取（改用节点已有镜像；排障用，日常别关）
#    GVT_CHECK_CACHE_DIR     覆盖工作目录（默认 ${TMPDIR:-/tmp}/gvt-check-cache/
#                            **<检出指纹>** —— 目录名带指纹是为了让同节点的
#                            并发流水线各用各的，见「工作目录」一节）
#    GVT_SKIP_CHECKS         本次运行**关掉**的检查项（取值唯一来源 .cnb/env.yml，
#                            本地直接跑时本脚本从该文件兜底读）——见下一节
#
#  ── 关掉的检查项（2026-10-09，用户拍板先关 govulncheck）─────────
#  当前清单：**govulncheck**。理由是它在**本仓库改不动**：报的是 Go 标准库漏洞
#  （Fixed in go1.27.2），而检查镜像内置 go1.27.1 且 GOTOOLCHAIN=local ——
#  升 go.mod 依赖一条都解不掉，却每天记在每个 PR 头上。
#
#  ⚠️ 「关闭」有两种做法，这里选的是**不产假绿**的那一种：
#    · 不把 .gvt/hook/backend/backend.toml 的 `enabled` 改成 false。
#      配置文件是**唯一事实源**，它必须如实写着 `enabled = true`；
#      把「当前关了哪些项」写进配置文件，会让下一个读它的人以为
#      「这一项本来就是通过的」——本仓库最忌讳的假绿。
#    · 关闭发生在**运行期**：本脚本把 .gvt/ 整棵树复制一份到仓库外，
#      在副本里把清单项的 `enabled` 置 false，再把副本挂回原路径
#      （副本挂载点在**仓库之外**，路径里不含仓库名，所以镜像里的相对
#      路径不会被改变）。
#      **工作区一个字节都不动**，配置的可信度不受影响。
#  于是「当前关了哪些项」有且只有一个事实源（.cnb/env.yml 的 GVT_SKIP_CHECKS），
#  并且每次运行都会把「关了什么 / 为什么关 / 什么条件才能开回来」打进日志。
#
#  ⚠️ **严禁**第二种写法（就地改工作区）：
#    · 直接 `sed -i` 改 .gvt/**，容器以 root 写入会留下清理不掉的 root 属主文件；
#    · 中途失败时工作区停在「配置被改过」的状态 —— 而失败现场恰恰最需要可复现。
#
#  ── 每次先强制拉取镜像（2026-10-06，ISSUE #51）──────────────
#  「gvt 镜像已经更新了」——而 docker run 默认只认**本地已有**的镜像：
#  镜像在远端更新后，不显式 pull 的节点会一直用旧层，检查结论与 gvt 当前版本脱节
#  （用户诉求原文：**gvt 检查要每次先强制拉取镜像**）。
#  因此每次检查前都 `pull` 一遍，并额外用 `--pull=always` 兜底 run：
#    · `pull` 显式执行 → 拉取过程有独立日志与失败退出码，排障时一眼可见，不用猜；
#    · `--pull=always`  → 即使有人把 run 换成别的形态，也不会回落到旧层；
#    · 失败即判红（**不降级用本地镜像**）：门禁宁可红，也不拿旧镜像给一个假绿。
#
#  ── 前端模块先装依赖（ISSUE #29 / 本次回归）─────────────────
#  前端检查项（prettier / oxlint / tsc / vite build）都要真实跑 npm 工具，
#  而 `npx --no-install` 是从**模块目录的 node_modules** 取工具的。
#  check-frontend 镜像自带的是**工具链本体**，不是本项目的依赖树 ——
#  干净检出下没有 frontend/management/node_modules，第一个用到依赖的检查项
#  就会红，表现为：
#      vite.config.ts (2:18) UNRESOLVED_IMPORT Could not resolve '@vitejs/plugin-react'
#      Error [ERR_MODULE_NOT_FOUND]: Cannot find package 'vite' imported from vite.config.ts
#      ✗ frontend/management - 构建检查失败
#  看着像代码/配置写错了，实则是环境缺依赖。
#  ⚠️ 前端流水线与后端流水线是**两条独立流水线**（各自的工作区），
#     平台为每条流水线各自准备检出，依赖必须在前端那条自己装
#     （ISSUE #29 的老结论；65a376f 改用官方镜像时把这步一起删了，
#     于是回归 —— 勿再删）。
#  装法与 dev 线同源：借节点 docker 跑 node 镜像做 `npm ci`，
#  package-lock 哈希一致（node_modules/.lock-hash）时跳过，避免重复等几分钟。
#
#  ── 不再挂载 gvt 工具链缓存（2026-10-06，ISSUE #51）──────────
#  历史做法是把 `${TMPDIR}/gvt-check-cache/gvtcache` 挂到镜像内 /root/.cache/gvt，
#  让镜像里的工具安装步骤跨构建复用。但镜像入口的逻辑是「工具装不上就报错」：
#     [gvt-check] 错误：gvt 未安装成功，可设置 GVT_TOOLS_FORCE=1 重试
#  挂进来的目录一旦与**新镜像**自带的工具布局不一致（版本升级换了路径 / 目录残留），
#  宿主机直跑节点上就直接判红（构建 cnb-g3b-1k4987997 现场）。
#  既然每次都拉最新镜像，镜像本身就自带工具，这层缓存只剩「和镜像抢目录」的风险：
#  改为**不挂缓存**，检查环境完全由镜像决定（少一层变量，失败也少一个怀疑对象）。
#  ⚠️ 工具链缓存不挂；**模块缓存要挂**（见下方「/go」一节）——
#     `-v <目录>:/go` 曾经同时是「模块缓存」和「/workspace 污染源」，两条路都堵。
#

#  ── 挂给镜像的 /go：清掉构建垃圾，但模块缓存先预热（2026-10-08 / 2026-10-09）────
#  上一轮给 `docker run` 加了 `-t`、又加了实时回放，构建 cnb-rtc-1k4des7qe
#  依然「10 分钟无输出」被杀。把那次日志与**成功**的那次（2h 那次）逐项对齐，
#  差别只有一处：**这次多挂了 Go 模块缓存**。深挖下去是两个坑叠在一起：
#
#  ① `-v "$GVT_CHECK_CACHE_DIR/go:/go"` 挂进来的**不只是**模块缓存。GOPATH
#     的默认布局里 /go 根目录还站着 bin/ 与 src/：宿主机第一次把 /go 交给
#     go/git 用时，它们会在里面建出 /go/src/<host>/<path>（git clone 的临时
#     检出区）。检查镜像是 root、而我们 `-v` 挂的是宿主机目录，于是：
#       · `go vet`/`go build`/`gopls` 在 /go/src 下**递归遍历源码树**；
#       · gvt 的 `-m` 又会 filepath.Walk 整个挂载点。
#     结果是每个 GO 命令都要先穿透 /go 下几千个文件 —— 静默期从十几秒涨到分钟级。
#
#  ② /go/pkg/mod 里的模块缓存与镜像自带 /go 的**归属/时区/权限**不一致时，
#     Go 不认这份缓存，于是**每一个** GO 命令都重新下载全部依赖（日志里
#     200 行 `go: downloading` 就是这么来的，且分布在前 10 个检查项里、
#     由 replay 实时吐出来 —— 所以「一直在输出」也没能救回看门狗，
#     真正掐死它的是两条输出之间的 10 分钟空档）。
#
#  做法：挂载点**保留**（遮住镜像内那份），但把宿主机侧目录里的**构建垃圾清掉**，
#  **模块缓存先预热好再挂**：
#    · /go/src 不落垃圾 → 源码树干净，GO 命令不再穿透无关文件；
#    · pkg/mod 先 `go mod download` 灌满 → golangci-lint 的类型检查有依赖可读，
#      不必每个检查项各自重下一次。
#  ⚠️ 「整个清空」是这一节在 2026-10-08 的写法，已被 PR #91 推翻：
#     它把 GOMODCACHE 一起拔了，于是 golangci-lint 报
#     `could not import …/gin@v1.12.0/auth.go: no such file or directory (typecheck)`，
#     形状像代码问题。确定性的代价不该是「缓存空着」。
#  ⚠️ 只清空仓库之外的那个目录（上一条 die 已经保过底），**不要**写成
#     `rm -rf /go` 之类对绝对路径动手的形态 —— 宿主机上真有 /go 时同样危险。
#  ── 输出必须实时可见（2026-10-08，ISSUE #76 现场）────────────
#  平台看门狗按「任务多久没有输出」判死。检查镜像里跑的是 golangci-lint 这类
#  「先静默几分钟、最后一次性吐结论」的工具，而 `docker run` **默认没有 TTY**，
#  容器里认为 stdout 是管道 → **块缓冲**（攒满 4KB/8KB 才吐一坨）。
#  两头一叠，这几分钟里 CI 日志一个字都没有，进程被看门狗掐掉（返回码 -1 /
#  signal 9），日志正好停在检查项标题那一行 —— 看起来像代码问题，实则是
#  输出被吞（构建 cnb-noe-1k4cqpl4s / cnb-5m2-1k4bh2l6a：检查本身十几秒跑完，
#  却分别挂了 10 分钟和 2 小时）。
#  解法三条，缺一不可：
#    · `docker run -t` —— 让容器内认为 stdout 是终端，改**行缓冲**；
#    · replay_until_done —— 输出落盘后由宿主机侧**实时回放**到 CI 日志；
#    · 把宿主机的 /go 挂进镜像（见下）—— `-v <目录>:/go` 不是加速手段，
#      而是**为了遮住镜像里那份被污染的 /go**（它会把 2000+ 个无关文件塞进
#      源码树，让每一次 GO 命令都重复下载全部依赖，把 10 分钟的静默期坐实）。
#      这一条单独看不像「输出」问题，实测却是耗时的主要来源。
#      ⚠️ 2026-10-09（PR #91）修正：这份目录**不能整个清空** —— 模块缓存要
#         先预热再挂，否则 golangci-lint 的类型检查会因 GOMODCACHE 空着而报
#         「包不存在」。清的是 /go/src 那类构建垃圾，留的是 pkg/mod。
#  ⚠️ 回放**不能**写成 `cmd | tee`：POSIX sh 没有 `pipefail`，管道退出码是
#     tee 的（恒 0），检查的真实失败会被吞成「全绿」—— 这是本仓库最忌讳的
#     假绿（门禁宁可红）。故一律走**重定向 + wait**，退出码如实返回。
#
#  ⚠️ 不装工具链、不静默跳过：拿不到镜像/引擎就**明确报错**（门禁不产假绿）。
# ============================================================
set -eu

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT_DIR"

log() { printf '[gvt-hook] %s\n' "$*"; }
die() {
	printf '[gvt-hook] ❌ %s\n' "$*" >&2
	exit 1
}

# 国内镜像加速（npm / Go）：镜像内的下载动作也吃这套地址
if [ -f "$ROOT_DIR/scripts/cnb/mirror-env.sh" ]; then
	CNB_MIRROR_QUIET=1
	export CNB_MIRROR_QUIET
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/mirror-env.sh"
fi
# 检查镜像地址（唯一取值来源见 .cnb/env.yml 的 .images-cn.build）
if [ -f "$ROOT_DIR/scripts/cnb/image-env.sh" ]; then
	CNB_IMAGE_QUIET=1
	export CNB_IMAGE_QUIET
	# shellcheck disable=SC1091
	. "$ROOT_DIR/scripts/cnb/image-env.sh"
fi

# 兜底地址与 .cnb/env.yml / scripts/cnb/image-env.sh 同源（腾讯云 CCR，ISSUE #83）。
BACKEND_IMAGE="${GVT_CHECK_IMAGE_BACKEND:-${GVT_CHECK_BACKEND_IMAGE:-ccr.ccs.tencentyun.com/gvt-check/backend:1.2.4}}"
FRONTEND_IMAGE="${GVT_CHECK_IMAGE_FRONTEND:-${GVT_CHECK_FRONTEND_IMAGE:-ccr.ccs.tencentyun.com/gvt-check/frontend:1.2.4}}"

# ------------------------------------------------------------
# 关掉的检查项（GVT_SKIP_CHECKS）—— 生成一份临时的 .gvt 配置给 gvt 用
#
#  ── 要解决的是什么 ──────────────────────────────────────────
#  govulncheck 报的是 **Go 标准库**漏洞（修复版本 go1.27.2，检查镜像内置
#  go1.27.1）—— 本仓库改代码一条都解不掉，却每天记在每个 PR 头上。
#  2026-10-09 用户拍板：**先关闭这项检查**。但「关闭」有两种做法，结果完全不同：
#    · 把 .gvt/hook/backend/backend.toml 的 `enabled` 改成 false —— 这会让
#      「后端全量检查」少一项，而配置里**看不出是被关掉还是本来就通过**；
#      下一轮谁想开回来，也不知道要同时等什么条件。这就是假绿（本仓库最忌讳的）。
#    · 配置保持 `enabled = true`（唯一事实源），关闭由**这里的开关**落在运行期，
#      每次运行都把「关了什么、为什么关、什么条件才能开回来」打进日志。
#  本脚本用后者：容器内拿不到「改配置」的能力（挂进去的 .gvt 是工作区里那份），
#  所以做法是「把 .gvt 复制一份，在副本里改配置，再让副本挡在工作区那份前面」。
#
#  ── 为什么用复制而不是就地改 ────────────────────────────────
#  就地改工作区有两条硬伤：容器以 root 写入会留下 root 属主的文件（后续步骤
#  清不掉）；脚本中途失败会留下「配置被改过」的状态，而这正是最需要可复现的时刻。
#  复制一份改副本，工作区一个字节都不动。
#
#  ── 取值来源 ────────────────────────────────────────────────
#  唯一取值来源是 .cnb/env.yml 的 .env-cn.dev / .env-cn.pr 里的 GVT_SKIP_CHECKS
#  （随 Pipeline env 注入；本地直接跑时从该文件兜底读取，两边同源）——
#  与镜像地址、Go 基线同一套「配置只写一处」的口径。
#  它必须**逐字**等于下面这个停用清单，否则判红：这个开关动的是「检查强度」，
#  不同步等于两处口径漂移，而没有哪一处会自己开口。
# ------------------------------------------------------------
GVT_SKIP_CHECKS_EXPECTED="govulncheck"
GVT_SKIP_WHY="本仓库改不动：报的是 Go 标准库漏洞（Fixed in 1.27.2），而检查镜像内置 go1.27.1、GOTOOLCHAIN=local"
GVT_SKIP_UNBLOCK="gvt 侧发出内置 go1.27.2+ 工具链的检查镜像 → 升 .cnb/env.yml 的 GVT_CHECK_*_IMAGE tag 与 GVT_CHECK_MIN_GO / GO_TOOLCHAIN_PATCH → 把 GVT_SKIP_CHECKS 置空 → 摘掉 .gvt/hook/backend/backend.toml 与 go.mod 里的停用注释（判据写在注释里）"

# 开关值：环境变量优先，其次从 .cnb/env.yml 兜底（本地直接跑时）
if [ -z "${GVT_SKIP_CHECKS+x}" ] && [ -f "$ROOT_DIR/.cnb/env.yml" ]; then
	GVT_SKIP_CHECKS="$(sed -n 's/^[[:space:]]*GVT_SKIP_CHECKS:[[:space:]]*"\([^"]*\)".*/\1/p' "$ROOT_DIR/.cnb/env.yml" | head -1)"
fi
GVT_SKIP_CHECKS="${GVT_SKIP_CHECKS:-}"
if [ "$GVT_SKIP_CHECKS" != "$GVT_SKIP_CHECKS_EXPECTED" ]; then
	die "GVT_SKIP_CHECKS 与停用清单不符（开关=\"${GVT_SKIP_CHECKS:-空}\" / 清单=$GVT_SKIP_CHECKS_EXPECTED）
      · 这个开关动的是「检查强度」：清单改了这里也必须改，否则「关了什么」没有唯一事实源；
      · 取值来源见 .cnb/env.yml 的 .env-cn.dev / .env-cn.pr（本地直接跑时本脚本从该文件兜底读）；
      · 要把某项**开回来**，就把它从清单里去掉，并同时摘掉配置里的停用注释（别只改一处）。"
fi
# 生成检查用的副本：把模块配置里的停用项 enabled 改 false，只挂副本进容器。
#  · 副本落在仓库之外（同 GVT_CHECK_CACHE_DIR 的理由：仓内多出来的文件会被
#    后端模块 dir="." 当源码遍历，gofmt / 行数 / TODO 必红）；
#  · 副本的**路径**保持 .../x/.gvt/hook/...，与镜像内 WORKSPACE 的布局一致。
GVT_CHECK_CFG_DIR=""
prepare_check_config() {
	_src="$(module_toml_abs "$1")"
	[ -f "$_src" ] || die "模块配置不存在：$_src（后端标识 $BACKEND_ID 依赖这个文件名）"
	# ⚠️ 副本路径 = 挂载点 + **相对仓库根**的路径（$_src 是绝对路径，直接拼会
	#    多出一层 $ROOT_DIR，副本落在挂载点之外 → 挂进去的还是原配置，静默失效）
	_rel="${_src#"$ROOT_DIR"/}"
	_dst_toml="$GVT_CHECK_CFG_DIR/$_rel"
	mkdir -p "$(dirname "$_dst_toml")"
	_tmp="$(dirname "$_dst_toml")/.cfg.$$"
	# 本模块没有要关的项：原样复制（副本仍然要挂 —— 它挡的是镜像里那份被
	# 构建垃圾污染的 .gvt，与关不关某项无关）。
	[ -n "$SKIP_FOR_MODULE" ] || {
		cp "$_src" "$_dst_toml"
		log "检查配置：$1 无停用项，配置原样复制到副本（工作区未改动，副本 $_dst_toml）"
		return 0
	}
	# 把清单里的项逐个处理：命中该段就把段内第一条 `enabled = true` 改成 false。
	#  ⚠️ 不做正则拼接、也不给 `[` / `]` 加转义：`\[` 这类写法在 awk（mawk / busybox）
	#     里会告警；用「行首 `[` + 段名精确匹配」的状态机最直白。
	#  ⚠️ 断言的是「清单里的项**都**被改到了」：清单写了却一处没命中，说明清单与
	#     配置不同源（该项已不在 / 已写过 false），那要响亮失败，不能静默放行。
	awk -v skip_list="$(printf '%s' "$SKIP_FOR_MODULE" | tr ',' ' ')" '
		BEGIN { want_n = split(skip_list, want, " ") }
		substr($0, 1, 1) == "[" {
			sec = substr($0, 2, index($0, "]") - 2)
			inside = 0
			for (i = 1; i <= want_n; i++) if (sec == want[i]) inside = 1
		}
		inside && !done_sec[sec] && $0 ~ /^[[:space:]]*enabled[[:space:]]*=[[:space:]]*true/ {
			print "enabled = false   # ← 由 GVT_SKIP_CHECKS（.cnb/env.yml）在运行期关闭；开回来见本节注释"
			done_sec[sec] = 1
			changed++
			next
		}
		{ print }
		END { if (changed != want_n) exit 3 }
	' "$_src" >"$_tmp" || {
		rm -f "$_tmp"
		die "生成检查配置失败：$_src 里对不上停用清单 [$GVT_SKIP_CHECKS] 的 enabled = true
      · 停用清单与配置不同源了 —— 先把两处对齐（配置写 enabled = true，清单写该项名）。"
	}
	mv "$_tmp" "$_dst_toml"
	log "检查配置：$GVT_SKIP_CHECKS 已在副本里置为 enabled = false（工作区未改动，副本 $_dst_toml）"
}

# 模块标识 + 各自 toml（标识必须与检出目录名无关，见头部说明）
BACKEND_ID="backend"
BACKEND_TOML=".gvt/hook/backend/backend.toml"
FRONTEND_ID="frontend/management"
FRONTEND_TOML=".gvt/hook/frontend/frontend-management.toml"
FRONTEND_DIR_DEFAULT="frontend/management"

# 被检查的模块配置在本机的**绝对路径**（上面那个是「副本里的相对路径」，
# 用来拼给容器；这里是读源文件的入口，二者别混）。
module_toml_abs() {
	case "$1" in
	backend) printf '%s/%s\n' "$ROOT_DIR" "$BACKEND_TOML" ;;
	frontend/*) printf '%s/%s\n' "$ROOT_DIR" "$FRONTEND_TOML" ;;
	*) die "未知模块：$1（无法定位模块配置）" ;;
	esac
}

# ------------------------------------------------------------
# 模块 → 检查镜像（模块类型只有两类，映射集中一处）
# ------------------------------------------------------------
module_image() {
	case "$1" in
	backend) printf '%s' "$BACKEND_IMAGE" ;;
	frontend/*) printf '%s' "$FRONTEND_IMAGE" ;;
	*) die "未知模块类型：$1（预期 backend 或 frontend/*，见 .gvt/hook/ 目录结构）" ;;
	esac
}

# 从模块 toml 读 dir（与 gvt 口径一致：前端模块的 dir 就是模块目录）
module_dir() {
	sed -n 's/^[[:space:]]*dir[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$1" | head -1
}

# ------------------------------------------------------------
# 变更检测：只回答「本次改了哪些模块」，不执行检查
#
#  基线取上一次构建的提交（平台注入），拿不到退化到 HEAD~1 / 本次提交。
#  ⚠️ 绝不用 `git ls-files`：那会把未改动的文件也算进来，等于每次都全跑。
#
#  ⚠️ 模块归属判据必须与流水线的 **job 级 ifModify**（.paths-gvt-backend /
#     .paths-gvt-frontend）**同源**：
#       · 这里是「不指定模块时打印什么」，本地排障看；
#       · YAML 那边是「哪个 job 跑不跑」，CI 结论看。
#     两处不一致会出现「打印说该查前端、实际前端 job 被 skip」的迷惑状态 ——
#     改任一处都要同步另一处。
# ------------------------------------------------------------
changed_files() {
	_base=""
	for _c in "${CNB_BUILD_BEFORE_SHA:-}" "${CNB_BEFORE_SHA:-}" "${CNB_PUSH_BEFORE:-}"; do
		[ -n "$_c" ] && _base="$_c" && break
	done
	[ -n "$_base" ] || _base="$(git rev-parse -q --verify HEAD~1 2>/dev/null || true)"
	if [ -n "$_base" ] && git cat-file -e "$_base^{commit}" 2>/dev/null; then
		log "变更基线：$_base..HEAD（相对上一次构建）"
		git diff --name-only --no-renames "$_base" HEAD 2>/dev/null || true
		return 0
	fi
	log "变更基线：本次提交（拿不到构建基线，已退化为 HEAD 提交）"
	git show --pretty=format: --name-only --no-renames HEAD 2>/dev/null | sed '/^$/d' || true
}

HIT_BACKEND=0
HIT_FRONTEND=0
GLOBAL_HIT=0
detect_modules() {
	for _f in $(changed_files); do
		case "$_f" in
		frontend/management/*) HIT_FRONTEND=1 ;;
		esac
		case "$_f" in
		*.go | go.mod | go.sum | go.work | go.work.sum) HIT_BACKEND=1 ;;
		esac
		# 规则本身 / 构建逻辑变了：两侧都要重跑（与 .paths-gvt-* 的全局触发项一致）
		case "$_f" in
		.gvt/* | .githooks/* | .pre-commit-config.yaml | scripts/cnb/* | .cnb/*)
			GLOBAL_HIT=1
			HIT_BACKEND=1
			HIT_FRONTEND=1
			;;
		esac
	done
}

# 本次要查的模块：显式指定优先（**取第一个** —— 一次调用只干一个模块）
MODULE=""
if [ -n "${GVT_CHECK_MODULES:-}" ]; then
	MODULE="$(printf '%s' "$GVT_CHECK_MODULES" | tr ',' ' ' | awk '{print $1}')"
	log "GVT_CHECK_MODULES 已指定模块：$MODULE（一次调用只跑一个模块）"
else
	detect_modules
	HITS=""
	[ "$HIT_BACKEND" = "1" ] && HITS="$HITS $BACKEND_ID"
	[ "$HIT_FRONTEND" = "1" ] && HITS="$HITS $FRONTEND_ID"
	if [ -z "$HITS" ]; then
		log "本次变更未命中任何 gvt 模块（改的是文档 / 无关目录）—— 无需检查"
		exit 0
	fi
	# 变更检测模式：只打印结论，不执行检查。
	# 每个模块由**各自一条流水线**承载（gvt-backend / gvt-frontend，
	# 见 .cnb/dev.yml），所以这里不再自己挑一个跑 ——
	# 想知道结论就去构建页面看那两条流水线。
	log "本次变更命中模块：${HITS# }（后端=$HIT_BACKEND 前端=$HIT_FRONTEND 全局触发=$GLOBAL_HIT）"
	log "各模块由各自一条流水线执行（gvt-backend / gvt-frontend，各一格状态）——"
	log "本脚本不指定 GVT_CHECK_MODULES 时只做变更检测，不执行检查。"
	printf '[gvt-hook] 本地复现（任选其一）：\n'
	for _id in $HITS; do
		printf '[gvt-hook]     GVT_CHECK_MODULES=%s bash scripts/cnb/gvt-hook-check.sh\n' "$_id"
	done
	exit 0
fi

# 模块配置必须真实存在（路径写错要在这里响亮失败，而不是到 gvt 里静默失败）
case "$MODULE" in
backend) [ -f "$BACKEND_TOML" ] || die "后端钩子配置不存在：$BACKEND_TOML（后端标识 $BACKEND_ID 依赖这个文件名）" ;;
frontend/*) [ -f "$FRONTEND_TOML" ] || die "前端钩子配置不存在：$FRONTEND_TOML（前端标识 $FRONTEND_ID 依赖这个文件）" ;;
esac

IMG="$(module_image "$MODULE")"
FRONTEND_DIR=""
case "$MODULE" in
frontend/*) FRONTEND_DIR="$(module_dir "$FRONTEND_TOML")" ;;
esac

# 停用清单**只对后端生效**：清单里的项（govulncheck）只长在后端模块配置里，
# 前端 `-m frontend/management` 的 toml 里没有这一节 —— 那不是「清单与配置
# 不同源」，而是「本模块不适用」。两个模块各跑一条流水线，不该因为一处不适用
# 就让另一条判红（前端那条第一次就是这么被误伤的）。清单本身仍然只是后端口径。
SKIP_FOR_MODULE=""
case "$MODULE" in
backend) SKIP_FOR_MODULE="$GVT_SKIP_CHECKS" ;;
*) SKIP_FOR_MODULE="" ;;
esac

if [ -n "$SKIP_FOR_MODULE" ]; then
	log "⚠️  本次运行关闭了检查项：$SKIP_FOR_MODULE（清单唯一来源 .cnb/env.yml 的 GVT_SKIP_CHECKS，仅对 $MODULE 生效）"
	log "    为什么关：$GVT_SKIP_WHY"
	log "    何时能开：$GVT_SKIP_UNBLOCK"
	log "    开回来之前，这一项**不会**在 CI 里判红 —— 「它过了」这句话在当前形态下不成立。"
fi

# dry-run 只打印「将要做什么」，不真跑（本地排障；此时可以没有容器引擎）
if [ "${GVT_CHECK_DRY_RUN:-0}" = "1" ]; then
	case "$MODULE" in
	frontend/*) log "[dry-run] run ... node 镜像 npm ci（前端依赖，目录 ${FRONTEND_DIR:-$FRONTEND_DIR_DEFAULT}）" ;;
	esac
	log "[dry-run] pull $IMG"
	log "[dry-run] run --rm --pull=always -v \"$PWD\":$PWD -w \"$PWD\" -v <check-cfg>/.gvt:$PWD/.gvt -e WORKSPACE=\"$PWD\" $IMG hook -m $MODULE"
	printf '[gvt-hook] ✅ %s（dry-run，未真正执行）\n' "$MODULE"
	exit 0
fi

# ------------------------------------------------------------
# 容器引擎：检查镜像是一个 docker 镜像，必须有能跑它的引擎。
#   · PR / dev（master push）走**根组织自托管构建机**（官方形态：脚本直跑宿主机
#     → 用**节点自带的 docker**）；
#   · release 仍走平台构建机（服务自带 dind）。
#  解析交给共享的 host-engine.sh（硬编码路径优先 + `info` 真探活），
#  拿不到就**明确报错** —— 不静默跳过、不产假绿。
#
#  引擎是换行分隔的位参序列，展开与调用必须在**同一层**完成。
#
#  ⚠️ 不要包成 `engine() { set -- ...; "$@"; }` 这种函数 —— `set --` 改的是
#     **当前函数的**位置参数，它会把调用方传进来的参数（`run --rm -v ...`）
#     整批覆盖掉，于是实际执行的是**裸 `docker`**：docker 打一屏 usage、返回 0，
#     脚本据此判「✅ 通过」—— 检查一项没跑，却给出全绿（ISSUE #38 现场：
#     gvt 规范检查 stage 从 62s 掉到 311ms，日志里两屏 docker --help）。
#     这与 scripts/cnb/sourced-guard.sh 警告的是同一个坑的另一面。
#
#  因此用**子 shell**：`set --` 只污染子 shell，调用方位置参数原封不动，
#  业务参数在 `"$@"` 之后追加（顺序：引擎前缀 → 应用参数）。
#  本文件三处用到引擎（制品库登录 / run_module / pull_image），都按上面的姿势
#  内联展开，不在函数里 `set --`。
# ------------------------------------------------------------
. "$ROOT_DIR/scripts/cnb/host-engine.sh"
cnb_resolve_engine >/dev/null 2>&1 || die "无可用容器引擎（docker/podman/nerdctl 均不可用）—— 无法运行 gvt 检查镜像。
      · 容器模式节点：检查 dockerd / socket 权限（节点事实见 scripts/cnb/prepare-diag.sh）；
      · 宿主机直跑节点：节点应自带 docker（官方形态），缺则由运维修节点。
      门禁**不装工具链**、也不静默跳过。"
log "容器引擎：$GATE_ENGINE_DESC"

# 登录镜像所在仓库（ISSUE #83 后是**腾讯云 CCR**，不再是 CNB 制品库）。
#
#  为什么还要留着登录这段：CCR 上的 gvt-check/* 现在能匿名拉（换仓库、
#  换节点都不必带 CNB 的按仓库授权），但凭据一旦由 `imports` 注入就用它 ——
#  公共镜像将来转私有、或走私有镜像源加速时，不必再改一遍脚本。
#
#  凭据名**不是猜的**：与 gvt 仓库同步 CCR 时用的是同一份密钥
#  （secrets 的 tencent-registry.yml，key 逐字为 TENCENT_REGISTRY /
#  TENCENT_USER / TENCENT_PASSWORD）。名字对不上时读到的是空值，
#  这里**不静默**：有 token 没域名这种半截状态直接报错，因为它的症状
#  （拉取 401）会被读成「网络问题」。
#
#  密码一律走 --password-stdin，避免 token 出现在进程列表 / 日志里。
if [ -n "${TENCENT_REGISTRY:-}" ]; then
	if [ -n "${TENCENT_USER:-}" ] && [ -n "${TENCENT_PASSWORD:-}" ]; then
		log "登录镜像仓库 ${TENCENT_REGISTRY}"
		(
			_old_ifs="$IFS"
			IFS='
'
			# shellcheck disable=SC2086
			set -- $GATE_ENGINE_SET
			IFS="$_old_ifs"
			printf '%s' "$TENCENT_PASSWORD" | "$@" login "$TENCENT_REGISTRY" \
				-u "$TENCENT_USER" --password-stdin
		) >/dev/null 2>&1 ||
			log "⚠️  ${TENCENT_REGISTRY} 登录失败（继续尝试公开拉取）"
	else
		die "注入了 TENCENT_REGISTRY 却缺少 TENCENT_USER / TENCENT_PASSWORD
      —— 三个变量是同一份密钥（secrets 的 tencent-registry.yml）的 key，
         半截状态只会在拉取时变成 401，读起来像网络问题，故在此直接报错。"
	fi
fi

# 宿主机侧的工作目录（日志落盘 / 镜像挂载点都在这下面）。
#  ⚠️ 必须落在**仓库之外**（系统临时目录）：后端模块 dir="."，`gvt hook -m`
#     会走遍全仓且不读 .gitignore，这些文件落在仓内会被当成源码扫描
#     （gofmt / 行数 / TODO 必红）。
#
#  ── 目录名带**本次检出**的指纹（2026-10-09，本次判红现场）──────────
#  前后端是**两条并发流水线**，但同落组织构建机 —— 也就是**同一个 /tmp**。
#  原先目录名是固定的 `gvt-check-cache`，两条流水线于是共用 `check-cfg`：
#  前端先跑 `rm -rf check-cfg/.gvt` 再重建，后端同时也在往 `.gvt` 里解包 ——
#  目录被对面删掉的一瞬间，解包侧 tar 就只剩一屏
#      `tar: ./docker：无法 mkdir: 没有那个文件或目录`
#  （构建 cnb-i92-1k4ftqbae-001 现场：后端只撑了 2.5s，日志里除了 tar 报错
#   什么都没有，看起来像配置写错，实则是两条流水线在 /tmp 里抢同一份配置副本）。
#  指纹取**检出路径**（平台给每条流水线各自准备检出，路径本就唯一：
#  `...-001~xxxx/workspace` vs `...-002~yyyy/workspace`），哈希后做目录名后缀：
#    · 两条流水线各用各的，互不触碰 —— 竞态从根上消失，不是加锁绕开；
#    · 同一节点上重跑同一条流水线仍是同一个目录（指纹稳定，日志路径可预期）；
#    · 不做 `mktemp -d`（每次路径都变，排障时「上一条的日志」再也找不到）。
GVT_CHECK_CACHE_BASE="${TMPDIR:-/tmp}/gvt-check-cache"
if [ -n "${GVT_CHECK_CACHE_DIR:-}" ]; then
	: # 外部显式指定优先（本地排障，与 TMPDIR 同口径可覆盖）
else
	if command -v sha256sum >/dev/null 2>&1; then
		GVT_CHECK_CACHE_KEY="$(printf '%s' "$ROOT_DIR" | sha256sum | cut -c1-8)"
	else
		GVT_CHECK_CACHE_KEY="$(printf '%s' "$ROOT_DIR" | cksum | awk '{print $1}')"
	fi
	GVT_CHECK_CACHE_DIR="${GVT_CHECK_CACHE_BASE}/${GVT_CHECK_CACHE_KEY}"
fi
case "$GVT_CHECK_CACHE_DIR/" in
"$ROOT_DIR"/*) die "工作目录必须位于仓库之外：$GVT_CHECK_CACHE_DIR（仓库根 $ROOT_DIR）" ;;
esac
mkdir -p "$GVT_CHECK_CACHE_DIR"

# 挂给镜像的 /go：**清掉 /go/src 那类构建垃圾，但把模块缓存预热好再挂**。
#
#  ── 为什么不能只清空（2026-10-09 修）────────────────────────
#  上一版把宿主机的 /go 挂载点**整个清空**后挂进容器。出发点是对的
#  （遮住镜像里被构建垃圾污染的 /go/src），但代价是 GOMODCACHE 也一起空了：
#    · 每个用到依赖的检查项都要从零 `go mod download`（CI 日志里几百行
#      `go: downloading` 就是这么来的）；
#    · 而 `golangci-lint` **不下载依赖**，它按 GOMODCACHE 做类型检查 ——
#      缓存空着时它拿到的是「模块目录不存在」：
#        internal/requestid/requestid.go:17:2: could not import github.com/gin-gonic/gin
#            (/go/pkg/mod/github.com/gin-gonic/gin@v1.12.0/auth.go:1: no such file or directory) (typecheck)
#        github.com/ugorji/go/codec: .../asm: chdir /go/pkg/mod/.../codec@v1.3.1: no such file or directory
#        go vet / go build: FAIL ... [build failed]
#      看起来像「代码引用了不存在的包」，实则是**缓存被我们自己拔空了**
#      （PR #91 第一轮后端线现场；同一条线上一轮把它读成「源码树脏」）
#
#  ── 做法：一次预热，全程复用（确定性不变）──────────────────
#  · 进镜像前用**检查镜像本身**跑一次 `go mod download`（借节点 docker），
#    把依赖灌进 $GVT_GO_MOUNT/pkg/mod；
#  · 再把这份**预热好的**目录挂进容器的 /go —— 各检查项共用一份完整缓存，
#    golangci-lint 的类型检查自然有依赖可读；
#  · `/go/src` 那类构建垃圾**不产生**（只 mkdir pkg/mod，且下载用的是
#    容器内一次性的 GOPATH，不写宿主机的 /go/src）；
#  · 预热失败即判红（模块下不全时后面必然红，且红的形状是「代码问题」，
#    会把人引到错方向 —— 门禁宁可在这里响亮失败）。
#  ⚠️ 预热**不做「有缓存就跳过」**：`go mod download` 本身幂等且会按 go.mod
#     补齐缺的模块，跳过判断只会多一处会漂移的状态。
GVT_GO_MOUNT="$GVT_CHECK_CACHE_DIR/go"
GVT_GO_MODCACHE="$GVT_GO_MOUNT/pkg/mod"
mkdir -p "$GVT_GO_MODCACHE"
# 清掉上一次留下的 /go/src（构建垃圾的落点）与 bin；pkg/mod 保留（预热成果）
if [ "${GVT_CHECK_GO_MOUNT_CLEAN:-1}" = "1" ]; then
	find "$GVT_GO_MOUNT" -mindepth 1 -maxdepth 1 \
		! -name pkg -exec rm -rf {} + 2>/dev/null || true
	mkdir -p "$GVT_GO_MODCACHE"
fi

# ------------------------------------------------------------
# 检查配置副本（GVT_SKIP_CHECKS 的落点）
#
#  · 只复制 .gvt/：容器要读的只有这份配置，挂整个仓库等于把工作区再挂一遍；
#  · 副本里必须**真的有文件**（.gvt/hook/**.toml）—— 只有空目录时镜像里的
#    匿名卷会把挂载点盖住（docker 的匿名卷只覆盖空目录），配置就「挂了个寂寞」；
#  · 只在**正常结束**时清理（见脚本尾部）：失败现场留着它，
#    因为「到底关了哪几项」正是那一刻最需要看见的东西。
# ------------------------------------------------------------
GVT_CHECK_CFG_DIR="${GVT_CHECK_CACHE_DIR}/check-cfg"
#  ⚠️ 挂载点与副本根**是同一个路径**（直接挂 $GVT_CHECK_CFG_DIR），
#     `mkdir -p` 之前把**上一轮的残留**删掉。
#  ── 「上一轮的残留」到底是什么（2026-10-09，勘误）──────────────
#  容器以 root 挂载/写过这个目录，属主与只读位可能与宿主侧不一致；残留里
#  还可能有 `.gvt` 目录，会让下面那次复制半途而废。
#  ⚠️ 这里**只**处理「同一检出自己的上轮残留」，**不**是那条
#     `tar: ./docker：无法 mkdir` 的根因 —— 那条是**两条并发流水线共用
#     同一个固定目录**互相删（后端线只撑了 2.5s、日志里除 tar 报错什么都没有，
#     构建 cnb-i92-1k4ftqbae-001 现场）。根因已由**目录名带检出指纹**解决
#     （见上方 GVT_CHECK_CACHE_DIR 一节）；清残留只是同目录重跑时的卫生动作，
#     两件事别混成一句「清掉就好了」—— 那会让下一个读它的人以为加了 rm -rf
#     就能防住并发，于是把指纹那一段当成多余。
#     真删不掉（权限）时明确报错，不带着脏状态往下跑。
chmod -R u+rwX "$GVT_CHECK_CFG_DIR" 2>/dev/null || true
rm -rf "$GVT_CHECK_CFG_DIR" 2>/dev/null || true
if [ -e "$GVT_CHECK_CFG_DIR" ]; then
	die "旧的检查配置副本清不掉：$GVT_CHECK_CFG_DIR
      · 本目录只属于**本次检出**（目录名带检出指纹），所以这里清不掉的只可能是
        自己上一轮的残留，不会是别的流水线在用；
      · 它是容器（root）挂载过的目录，属主/权限可能不对，手工清一次即可：
        rm -rf $GVT_CHECK_CFG_DIR"
fi
mkdir -p "$GVT_CHECK_CFG_DIR"
# 副本根（本机路径）。⚠️ 口径必须与 prepare_check_config 拼副本路径的方式一致：
# 那里是「副本根 + 相对仓库根的 .gvt 路径」，所以复制 `.gvt` 要落到同一相对位置。
GVT_CHECK_CFG_MOUNT="$GVT_CHECK_CFG_DIR"
_cfg_tree="$(dirname "$(dirname "$(dirname "$(module_toml_abs "$MODULE")")")")" # 工作区里的 .../.gvt
# ⚠️ 副本挂在**工作区里 .gvt 的位置**（$PWD/.gvt），把原配置**盖住**：
#    docker 的 `Duplicate mount point` 只在两个 `-v` 目标**逐字相同**时报
#    （返回码 125，第一轮 CI 现场的写法是把副本挂到 $PWD，与工作区那份撞了）。
#    `$PWD/.gvt` 是工作区挂载点**下面的子路径**，属合法嵌套挂载，
#    不撞工作区那份 `-v "$PWD:$PWD"`。
#    ⚠️ **不要**把副本挂到镜像内的专属路径（如 /cnb-gvt-cfg）再把 WORKSPACE
#       指过去：gvt 按 **WORKSPACE** 解析模块配置里的 `dir`
#       （前端 "frontend/management"、后端 "."），那样等于把「项目根」搬到只
#       装着 .gvt 的副本上 ——
#         · 后端 `dir="."` → 副本里没有源码 → 打印「模块 . 未找到任何源文件，
#           跳过检查」并**假绿通过**；
#         · 前端 `dir="frontend/management"` → 副本里没有这个目录 → 模块
#           未通过，**判红**。
#       （2026-10-09 现场：同一处错挂的两个方向，前端判红、后端假绿。）
#    因此 WORKSPACE 恒为**工作区**（$PWD）：模块 `dir` 解析到真实源码，
#    .gvt 则由盖在上面的副本提供（停用清单在这里生效）。
GVT_CHECK_CFG_MOUNT_IN="$PWD/.gvt"
#  `cp -R` 而不是 `tar 两段管道`：职责就是「复制一棵配置树」，而 tar 在两段
#  不同 cwd 之间按各自 cwd 解析条目名，任一目标缺失就报看似无关的
#  「无法 mkdir / 无法 open」；cp 出错时说得出源与目标。
#  ⚠️ `$_cfg_tree` 带 `/.` 结尾（写全路径）—— 历史上这里吃过暗亏：
#     路径被截断成 `.gvt/docker` 之类的尾部，症状同样是 mkdir 失败。
[ -d "$_cfg_tree" ] || die "工作区里没有 .gvt 配置树：$_cfg_tree（后端标识依赖 .gvt/hook/backend/backend.toml）"
[ -f "$_cfg_tree/hook/backend/backend.toml" ] ||
	die "工作区的配置树不完整：$_cfg_tree/hook/backend/backend.toml 不存在"
cp -R "$_cfg_tree/." "$GVT_CHECK_CFG_MOUNT/.gvt" ||
	die "复制 .gvt 配置失败：$_cfg_tree/ → $GVT_CHECK_CFG_MOUNT/.gvt"
[ -d "$GVT_CHECK_CFG_MOUNT/.gvt/hook" ] ||
	die "复制 .gvt 配置后仍缺 hook/ 目录：$GVT_CHECK_CFG_MOUNT/.gvt/hook（复制不完整）"
log "检查配置副本：$GVT_CHECK_CFG_MOUNT/.gvt → 容器内 $GVT_CHECK_CFG_MOUNT_IN（盖住工作区那份 .gvt；WORKSPACE=$PWD，模块 dir 解析到真实源码）"

# ------------------------------------------------------------
# 跑本模块：把仓库挂到 /workspace，参数透传给镜像内的 gvt
#
#  · 镜像 ENTRYPOINT 是 gvt-check：默认 `gvt hook --all`，我们显式传
#    `hook -m <模块>`，让 gvt 对该模块全量检查（不依赖 git 状态）；
#  · 挂载用 $PWD（不是硬编码 /workspace）：镜像的 WORKDIR 与挂载点一致，
#    避免 docker 忽略 -w 后保留镜像 CMD 把要跑的命令吞掉（历史踩坑）；
#  · WORKSPACE 恒指**工作区**（$PWD）：镜像入口与 gvt 据此定位项目根，
#    模块 `dir` 也按它解析 —— 必须是**真实源码所在的工作区**，
#    否则会解析到只装着 .gvt 的配置副本上（后端假绿 / 前端判红，见上段注释）；
#  · 把**空的**宿主机目录挂到镜像内的 /go（GOMODCACHE）—— 目的是遮住镜像
#    自带的、已被构建垃圾污染的 /go，而不是「复用缓存」；
#    gvt 工具链**不挂缓存**，完全由镜像自带（ISSUE #51，见头部说明）。
# ------------------------------------------------------------

# ------------------------------------------------------------
# 实时回放：把「静默期很长」的命令输出边跑边打进 CI 日志
#
#  ── 为什么必须这么做（三个坑，缺一个就出事故）────────────────
#   ① 平台看门狗按「任务多久没有输出」判死（报错原文
#      「任务超过(10m0s)没有任何输出而被强制关闭」，返回码 -1 / signal 9）。
#      两层缓冲叠起来就会撞上它：
#        · `docker run` 默认没有 TTY → 容器内认为 stdout 是管道 → **块缓冲**
#          （攒满 4KB/8KB 才吐一坨）—— 这是 **`-t`** 解决的（见 run_module）；
#        · 工具**自己**也可能长时间不吐东西 —— nilaway / gosec 全量分析
#          1000+ 文件时实测静默 10 分钟，日志文件同样不增长。
#          这时没有输出可回放，只能**自己产出输出** —— 这是 **心跳**解决的。
#      缺了心跳，会出现「回放在跑、文件不长、平台照杀」的迷惑状态
#      （构建 cnb-rtc-1k4des7qe 现场：前 1.5 分钟正常，之后 10 分钟全静默，
#       在第 11 分钟被 signal 9 掐掉）。
#   ② POSIX sh 没有 `pipefail`，`cmd | tee file` 的退出码是 **tee** 的（恒 0）
#      —— 真实失败被吞成「全绿」（本仓库最忌讳的假绿）。
#      故先重定向到文件（退出码原样拿到），再轮询回放该文件。
#   ③ 心跳只报「已运行多久」，**不伪造任何检查结论** —— 它不会让「必红」
#      变绿，只是把「我还在跑」这个事实持续说出来。
#
#  ── 用法 ─────────────────────────────────────────────────────
#    _rc=0
#    ( set -- $GATE_ENGINE_SET; "$@" run ... ) >"$log" 2>&1 &
#    _pid=$!
#    replay_until_done "$log" "$_pid" "<步骤名（心跳里显示）>" || _rc=$?
#    …
#  即：调用方自己 `&` 起后台子 shell 并把 stdout/stderr 重定向到 $log，
#  然后把 pid 交给本函数回放 —— 这样既不碰调用方的位置参数（`set --` 的坑），
#  也不必把引擎命令塞进 `sh -c` 的嵌套引号里。
#  ⚠️ 回放期间本函数会周期性 `sleep`，故它只适合「长时间静默」的调用点。
#
#  ── 顺带把「静默多久」也打出来（2026-10-08，ISSUE #76 第二轮）──────
#  看门狗阈值是「10 分钟没有任何输出」。我们**实时回放**了容器输出，所以只要
#  容器在吐字就不会超时；可一旦连它也不吐（镜像源挂住、网络无声超时），
#  日志里就只剩平台那一行「任务超过(10m0s)没有任何输出而被强制关闭」——
#  连「死在哪个检查项」都看不出来（cnb-rtc-1k4des7qe 现场：最后一个检查项
#  是 `golangci-lint` 标题，实际卡在它之前的依赖下载里）。
#  所以：输出停滞满 WARN_SEC 秒就自报一行「已经多久没有新输出」，
#  把平台的判定时间**提前 2 分钟**写进日志 —— 定位靠这一行，不靠猜。
# ------------------------------------------------------------
REPLAY_SILENT_SEC=0
REPLAY_WARN_SEC="${GVT_CHECK_SILENT_WARN_SEC:-480}"
replay_until_done() {
	_rp_log="$1"
	_rp_pid="$2"
	_rp_name="${3:-检查}"
	_rp_played=0
	_rp_ticks=0
	while kill -0 "$_rp_pid" 2>/dev/null; do
		# 心跳：被跑的工具**本身**可能长时间一个字都不吐 —— nilaway / gosec
		# 全量分析 1000+ 文件时实测静默 10 分钟，直到被平台看门狗掐掉
		# （返回码 -1 / signal 9）。那种情况下日志文件也不增长，
		# 单靠「回放增量」救不了：根本没有输出可放。
		# 平台看的是「多久没有输出」，那就**自己产出输出**：每 ~30s 打一行
		# 进度（已运行多久），把看门狗喂住。
		# ⚠️ 只报「已运行时长」，不伪造任何检查结论 —— 这些行不会被当成
		#    通过/失败来读，纯属「我还在跑」的证据。
		# ⚠️ 心跳**不能**顶替「静默多久」这行自报：心跳证明「我们还在等」，
		#    而那行说明「等的是什么、卡在哪个检查项」。两者是给不同的读者看的。
		_rp_ticks=$((_rp_ticks + 1))
		if [ -s "$_rp_log" ]; then
			_rp_total="$(wc -l <"$_rp_log" | tr -d '[:space:]')"
			if [ "$_rp_total" -gt "$_rp_played" ]; then
				sed -n "$((_rp_played + 1)),${_rp_total}p" "$_rp_log"
				_rp_played="$_rp_total"
				REPLAY_SILENT_SEC=0
			fi
		fi
		REPLAY_SILENT_SEC=$((REPLAY_SILENT_SEC + 2))
		if [ "$REPLAY_SILENT_SEC" -ge "$REPLAY_WARN_SEC" ]; then
			printf '[gvt-hook] ⏳ 已 %s 分 %s 秒没有新的检查输出（容器仍在运行）。\n' "$((REPLAY_SILENT_SEC / 60))" "$((REPLAY_SILENT_SEC % 60))"
			printf '[gvt-hook]    平台阈值是「10 分钟无输出即强制关闭」，本行是为了把\n'
			printf '[gvt-hook]    「死在哪个检查项」提前写进日志；同一命令可在本地复现。\n'
			REPLAY_SILENT_SEC=0
		fi
		if [ $((_rp_ticks % 15)) = 0 ]; then
			printf '[gvt-hook] …仍在检查 %s（已 %ss，工具静默属正常）\n' "$_rp_name" "$((_rp_ticks * 2))"
		fi
		sleep 2
	done

	_rp_rc=0
	wait "$_rp_pid" || _rp_rc=$?

	# 收尾：补齐最后一轮没来得及回放的尾巴（失败结论行通常在这里）
	if [ -s "$_rp_log" ]; then
		_rp_total="$(wc -l <"$_rp_log" | tr -d '[:space:]')"
		if [ "$_rp_total" -gt "$_rp_played" ]; then
			sed -n "$((_rp_played + 1)),${_rp_total}p" "$_rp_log"
		fi
	fi
	return "$_rp_rc"
}

run_module() {
	_id="$1"
	_img="$2"
	log "---- gvt hook -m $_id（$_img）----"
	# 先把本次要用的模块配置写成副本（GVT_SKIP_CHECKS 在这里落为 enabled = false），
	# 再挂副本进容器 —— 工作区里的 .gvt 保持「唯一事实源」的样子，一个字节不改。
	prepare_check_config "$_id"
	# 模块标识可能带 `/`（frontend/management）—— 直接把 `-m` 的值拼进文件名
	# 会去创建一个不存在的子目录（`gvt-check-frontend/management.log`），
	# 重定向当场失败。把 `/` 换成 `-` 做一次扁平化，得到 gvt-check-frontend-management.log。
	_log="$GVT_CHECK_CACHE_DIR/gvt-check-$(printf '%s' "$_id" | tr '/' '-').log"
	: >"$_log"
	# ⚠️ `-t` 不是「为了颜色好看」：它让容器内认为 stdout 是终端，从而**行缓冲**
	#     而不是块缓冲（攒满 4KB/8KB 才吐一坨）。golangci-lint 这类「先静默几分钟、
	#     最后一次性输出结论」的工具，不加 `-t` 时这几分钟里 CI 日志一个字都没有，
	#     「10m 无输出」的看门狗直接掐进程（返回码 -1 / signal 9）。
	#     容器内行缓冲 + replay_until_done 的落盘回放，两头都不攒输出。
	# ⚠️ 不要改用 `cmd | tee`：POSIX sh 没有 pipefail，真实退出码会被 tee 吞掉
	#     （门禁「必红」变「全绿」）。这里是**重定向**，退出码由 wait 如实取回。
	# --pull=always：即使镜像层已在本地，也让引擎回去问一次远端
	#   （与上方 pull_image 双保险；pull_image 负责把失败显式暴露出来）
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		"$@" run --rm -t --pull=always \
			-v "$PWD:$PWD" -w "$PWD" \
			-v "$GVT_CHECK_CFG_MOUNT/.gvt:$GVT_CHECK_CFG_MOUNT_IN" \
			-v "$GVT_GO_MOUNT:/go" \
			-e WORKSPACE="$PWD" \
			-e CI=true \
			-e GOPROXY="${GOPROXY:-https://goproxy.cn,direct}" \
			-e GOSUMDB="${GOSUMDB:-sum.golang.org https://goproxy.cn/sumdb/sum.golang.org}" \
			-e NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}" \
			-e npm_config_registry="${npm_config_registry:-${NPM_REGISTRY:-https://registry.npmmirror.com}}" \
			-e ALPINE_MIRROR="${ALPINE_MIRROR:-mirrors.tuna.tsinghua.edu.cn}" \
			"$_img" \
			hook -m "$_id"
	) >"$_log" 2>&1 &
	_rc=0
	replay_until_done "$_log" "$!" "$_id" || _rc=$?
	# 「假绿」兜底：gvt 找不到模块源码时会**跳过检查并通过**，
	#   原文 `模块 <dir> 未找到任何源文件，跳过检查` + `✓ 全部检查通过`。
	#   那是「配置副本错挂成项目根」这类问题的典型症状（模块 dir 解析到只装着
	#   .gvt 的副本上）—— 退出码是 0，门禁却一项没查。
	#   这里把它翻成判红：门禁宁可红，也不给一个「什么都没查」的绿。
	if grep -q '未找到任何源文件，跳过检查' "$_log" 2>/dev/null; then
		log "❌ 模块 $_id 被判「未找到任何源文件，跳过检查」—— 这是假绿，不是通过："
		log "   · gvt 按 WORKSPACE 解析模块的 dir，找不到源码时会跳过并要求 exit 0；"
		log "   · 多半是检查副本挂到了项目根上（模块 dir 落到只装着 .gvt 的副本里），"
		log "     见本脚本「检查配置副本」段的挂载注释；"
		log "   · 修的是挂载，不是去改 gvt 的结论。"
		return 1
	fi
	if [ "$_rc" != "0" ]; then
		log "❌ 原始输出已留存：$_log（退出码 $_rc）"
		log "   · 退出码 -1 / 137：多半是「10 分钟无输出」被平台看门狗掐掉，"
		log "     而不是检查真的报错 —— 对照上面最后一个检查项标题与最后一行输出，"
		log "     那里就是它卡住的位置；"
		log "   · 退出码 1 / 2：检查本身判红，明细见下面回放或 .gvtLog/ 目录。"
		# gvt 对**部分**检查项只在 CI 里打一行「完整 <工具> 输出：<路径>」，
		# 明细本身留在容器内的 .gvtLog/ 下（gosec / nilaway 就是这类）——
		# 容器一退出就没了，日志里只剩「检测到风险」四个字，等于没给线索。
		# 这里把 .gvtLog 下的明细文件回放到 CI 日志（有就放、没有就跳过），
		# 让「哪一行、什么规则」直接可读，省掉一轮本地同镜像复现。
		_dump_gvtlog
	fi
	return "$_rc"
}

# 把 .gvtLog 下的明细文件回放到 CI 日志（只读、不判红）
#   ⚠️ 末尾用 `|| true`：本函数是**附加信息**，读不到不能反过来改变检查结论。
#
#  ── 为什么要在**两个根**下找 ────────
#  gvt 把 .gvtLog/ 写在 **WORKSPACE** 下。现在的 WORKSPACE 是**工作区**（$PWD），
#  所以主路径是 $ROOT_DIR/.gvtLog；副本那份只在前一版「WORKSPACE 指到配置副本」
#  时才会出现，一并查作兜底。
#  现场教训（2026-10-09）：日志落在 WORKSPACE 下，而回放只读了一个根，
#  前端线判红时 CI 日志里一个字明细都没有，只剩「失败模块: frontend/management」。
#  两个根都查、都不命中就明说查过哪里，别再静默返回。
_dump_gvtlog() {
	_dumped=0
	_gvtlog_root=""
	# ① 先定位「.gvtLog 落在哪个根」——WORKSPACE 是工作区（$PWD），
	#    gvt 于是把 .gvtLog/ 写在**工作区**下（= $ROOT_DIR/.gvtLog），这是主路径；
	#    副本那份只在前一版「WORKSPACE 指向副本」时才会出现，作为兜底一起查。
	for _cand in "$ROOT_DIR/.gvtLog" "$GVT_CHECK_CFG_MOUNT/.gvtLog"; do
		[ -d "$_cand" ] || continue
		_gvtlog_root="$_cand"
		break
	done

	# ② 项级摘要（gvt-hook.log）：判红时「哪一个检查项没过」就写在里面 ——
	#    这是最该先给读者的一行，比任何工具明细都直接。
	if [ -n "$_gvtlog_root" ] && [ -s "$_gvtlog_root/gvt-hook.log" ]; then
		log "---- 项级摘要：gvt-hook.log（失败项在这里）----"
		tail -n 80 "$_gvtlog_root/gvt-hook.log" || true
		_dumped=1
	fi

	# ③ 工具明细：原样只挑已知的几份 —— 后端在 `.gvtLog/root/`（模块 dir="."），
	#    前端在 `.gvtLog/frontend-management/`（模块名扁平化）。两边都放，
	#    免得只有后端线的明细可读、前端线又回到「只报一句『未通过』」。
	if [ -n "$_gvtlog_root" ]; then
		for _f in \
			"$_gvtlog_root/root/gosec.log" \
			"$_gvtlog_root/root/nilaway.log" \
			"$_gvtlog_root/root/golangci-lint.log" \
			"$_gvtlog_root/root/govulncheck.log" \
			"$_gvtlog_root/frontend-management/build.log" \
			"$_gvtlog_root/frontend-management/ts-types.log" \
			"$_gvtlog_root/frontend-management/lint.log" \
			"$_gvtlog_root/frontend-management/format.log"; do
			[ -s "$_f" ] || continue
			log "---- 明细：${_f#"$_gvtlog_root"/} ----"
			# ⚠️ 只取**尾部**：gosec 的日志绝大部分是 `Import directory` /
			#    `Checking file` 这类进度噪声（几百上千行），真正的 findings
			#    （`file.go:12: [G404] ...`）在最末尾 —— 从头 tail 会只看到进度。
			sed -n '1,5p' "$_f" || true
			_lines="$(wc -l <"$_f" | tr -d '[:space:]')"
			if [ "$_lines" -gt 5 ]; then
				log "（中间 $((_lines - 5)) 行进度输出已省略，这里是末尾 120 行）"
				tail -n 120 "$_f" || true
			fi
			_dumped=1
		done
	fi

	# ④ 模块自己的失败报告：`.gvtLog/<模块>/` 下是**前端线最该看的那份** ——
	#    前端检查项（vite build / tsc / prettier…）的失败原文留在那里，
	#    而 ② 的 gvt-hook.log 只给到「失败模块: frontend/management」这一行。
	#    PR #97 前端线现场就是「② 有了、④ 没放」，日志里只有模块名，
	#    仍然没法据此改代码。这里把每个模块目录下的文本报告按**尾部**放出来。
	if [ -n "$_gvtlog_root" ]; then
		for _d in "$_gvtlog_root"/*/; do
			[ -d "$_d" ] || continue
			case "$_d" in */check-trace/) continue ;; esac
			_mod="${_d#"$_gvtlog_root"/}"
			_mod="${_mod%/}"
			for _f in "$_d"*.log "$_d"*.txt; do
				[ -s "$_f" ] || continue
				log "---- 模块报告：.gvtLog/$_mod/$(basename "$_f") ----"
				tail -n 120 "$_f" || true
				_dumped=1
			done
		done
	fi

	# ⑤ 兜底：上面一条都没命中时，把「没有明细可放」这件事说出来 ——
	#    静默返回会让下一次排障又以为「脚本忘了回放」，白再找一轮。
	if [ "$_dumped" = "0" ]; then
		log "（未找到可回放的 .gvtLog 明细：已查 $ROOT_DIR/.gvtLog 与 $GVT_CHECK_CFG_MOUNT/.gvtLog，含各模块子目录）"
	fi
	return 0
}

# ------------------------------------------------------------
# 每次检查前**强制拉取镜像**（ISSUE #51）
#
#  · 显式 `pull`（而不是只靠 run 时的隐式拉取）：拉取过程在日志里独立可见，
#    网络/制品库问题在这里就亮出来，不必等 gvt 的间接报错；
#  · 失败即 die：**不降级用节点上的旧镜像** —— 旧镜像的 gvt 与 .gvt 配置口径
#    可能已经错位，用它的检查结论等于假绿（门禁宁可红）。
# ------------------------------------------------------------
pull_image() {
	_img="$1"
	if [ "${GVT_CHECK_IMAGE_PULL:-1}" != "1" ]; then
		log "⚠️  跳过镜像拉取（GVT_CHECK_IMAGE_PULL=0，使用节点已有镜像）：$_img"
		return 0
	fi
	log "拉取检查镜像（强制刷新到远端最新）：$_img"
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		"$@" pull "$_img"
	) || die "拉取检查镜像失败：$_img
       · 制品库登录是否成功（见上方「登录 CNB 制品库」日志）；
       · 镜像地址是否存在 / 可访问（.cnb/env.yml 的 .images-cn.build）；
       · 网络与鉴权问题由运维处理 —— 门禁**不降级**用节点上的旧镜像，
         那会让检查结论与 gvt 当前版本脱节（ISSUE #51）。"
}

# ------------------------------------------------------------
# 前端模块前置：装依赖（node_modules）
#
#  为什么必须装：见头部「前端模块先装依赖」。gvt 的 prettier / oxlint / tsc /
#  vite build 都靠 `npx --no-install` 从模块目录的 node_modules 取工具，
#  装了才不会把「环境缺依赖」误报成「代码没格式化 / 构建失败」。
#  跳过条件与 dev 线完全一致：node_modules 在，且 .lock-hash == package-lock sha256。
# ------------------------------------------------------------
prepare_frontend_deps() {
	_dir="$1"
	[ -n "$_dir" ] || _dir="$FRONTEND_DIR_DEFAULT"
	[ -f "$_dir/package-lock.json" ] || die "缺少 $_dir/package-lock.json（npm ci 必需）"

	_lock_hash="$(sha256sum "$_dir/package-lock.json" | cut -d' ' -f1)"
	_lock_mark="$_dir/node_modules/.lock-hash"
	if [ -d "$_dir/node_modules" ] && [ -f "$_lock_mark" ] &&
		[ "$(cat "$_lock_mark" 2>/dev/null || true)" = "$_lock_hash" ]; then
		log "前端依赖未变化（package-lock 哈希一致），跳过 npm ci：$_dir"
		return 0
	fi

	log "---- 安装前端依赖 $_dir（npm ci，node 镜像借 docker）----"
	_uid="$(id -u 2>/dev/null || echo 0)"
	_gid="$(id -g 2>/dev/null || echo 0)"
	_apk_mirror_cmd='if [ -n "${ALPINE_MIRROR:-}" ] && [ -f /etc/apk/repositories ]; then sed -i "s|dl-cdn.alpinelinux.org|${ALPINE_MIRROR}|g" /etc/apk/repositories; fi'
	_npm_ci="npm ci --no-audit --no-fund --fetch-timeout=600000 --fetch-retries=5 && printf '%s' $_lock_hash > node_modules/.lock-hash"
	# 与 run_module 同口径：`-t` 行缓冲 + 落盘回放（npm ci 在「解析依赖树、
	# 建立虚拟 store」阶段也常年静默几分钟，同样会撞上「10m 无输出」的看门狗）。
	# ⚠️ 同样是**重定向**而不是 `| tee`（后者会吞掉 npm 的退出码，见 replay_until_done）。
	_npm_log="$GVT_CHECK_CACHE_DIR/npm-ci-${_uid}-${_gid}.log"
	: >"$_npm_log"
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		# --pull=always 与 run_module 同口径；NODE_IMAGE 见 scripts/cnb/image-env.sh
		"$@" run --rm -t --pull=always \
			-u "$_uid:$_gid" \
			-e HOME=/tmp \
			-e npm_config_registry="${npm_config_registry:-${NPM_REGISTRY:-https://registry.npmmirror.com}}" \
			-e ALPINE_MIRROR="${ALPINE_MIRROR:-mirrors.tuna.tsinghua.edu.cn}" \
			-v "$ROOT_DIR:/src" \
			-w "/src/$_dir" \
			"${NODE_IMAGE:-node:22-alpine}" \
			sh -c "$_apk_mirror_cmd; $_npm_ci"
	) >"$_npm_log" 2>&1 &
	_npm_rc=0
	replay_until_done "$_npm_log" "$!" "前端依赖安装" || _npm_rc=$?
	[ "$_npm_rc" = "0" ] || die "前端依赖安装失败（$_dir，npm ci，原始输出：$_npm_log）
       · 依赖装不上时前端检查必然红，且报错长得像代码问题（UNRESOLVED_IMPORT /
         ERR_MODULE_NOT_FOUND）—— 先看上面的 npm 输出，别去改 vite.config；
       · 源地址：NPM_REGISTRY=${NPM_REGISTRY:-https://registry.npmmirror.com}
         与 frontend/management/package-lock.json 的 resolved 保持一致。"
	log "✅ 前端依赖就绪（$_dir/node_modules）"
}

# ------------------------------------------------------------
# 后端模块前置：把 Go 依赖预热进挂载给镜像的模块缓存
#
#  为什么必须做：见上方「挂给镜像的 /go」。`golangci-lint` 不下载依赖、只按
#  GOMODCACHE 做类型检查；缓存空着时它会报「包不存在」（形状像代码问题），
#  所以进镜像之前先把 go.mod 里的依赖下全。
#
#  借节点 docker 跑**检查镜像本身**：
#    · 镜像里就是检查要用的那套工具链（当前 go1.27.1）—— 预热与检查口径同源，
#      不会出现「下依赖的 Go 与检查的 Go 不是同一个版本」；
#    · `go mod download` 只认 go.mod 的 go 指令，用**更旧**的 golang 镜像会直接
#      以「go.mod requires go >= 1.27.1」失败（容器里 GOTOOLCHAIN=local，不会去
#      下更高版本）；而 `golang:1.27-alpine` 这类 tag 是否存在只能靠构建时撞 ——
#      不如用那个「因为要检查所以必然已拉取」的镜像，零新增依赖；
#    · 镜像 ENTRYPOINT 是 gvt-check，故显式 `--entrypoint= sh -c`。
#  工作目录挂**只读**（下载只需读 go.mod / go.sum），GOMODCACHE 指到宿主机
#  的 $GVT_GO_MODCACHE（预热成果，随后挂进检查镜像）。
#
#  ⚠️ **不要给 `go mod download` 加 `-mod`**（含 `GOFLAGS=-mod=mod`）：
#     `-mod` 是 build/list 系的 flag，`go mod download` 不认它，会以
#     `flag provided but not defined: -mod` 失败；而 GOFLAGS 更狠 —— 它把
#     `-mod=mod` 塞进**每一次** go 调用，报出来的却是
#     `go.mod:N: unknown directive: #`（解析器把 GOFLAGS 里的东西一起吞了），
#     读起来像「go.mod 写坏了」。本仓库的 go.mod 里就有 `#` 开头的说明行，
#     于是这条错误特别像真的。口径与 build-binaries.sh 一致：**不带 -mod**。
#  ⚠️ 与 npm ci 一样走「落盘 + 回放」：`go mod download` 在国内源下也可能
#     安静几分钟，直接跑会撞上「10m 无输出」的看门狗。
#  ⚠️ 失败即 die：模块下不全时后面每条检查都会红，而红的形状是「代码问题」。
# ------------------------------------------------------------
prewarm_go_modcache() {
	_img="$1"
	[ -f "$ROOT_DIR/go.mod" ] || {
		log "无 go.mod —— 跳过 Go 依赖预热"
		return 0
	}
	log "---- 预热 Go 模块缓存（go mod download，用检查镜像 $_img）----"

	# ── 为什么要先把 go.mod 洗一遍再喂给 go ────────────────────
	#  本仓库的 go.mod 里带 `#` 开头的说明行（不是 go.mod 的合法注释，
	#  合法形态只有 `//`）。gvt 跑检查时能过（它自己那套调用对这份文件是
	#  宽容的），但**裸 `go mod download` 不认**，会直接报：
	#      go: errors parsing go.mod:
	#      go.mod:3: unknown directive: #
	#      …
	#  这条错误读起来像「go.mod 被写坏了」，而它其实只是注释形态的问题
	#  （PR #97 后端线现场）。预热只是「把依赖灌进缓存」，没必要为此去改
	#  仓库里那份 go.mod（那是口径问题，得单独议）—— 所以：**在副本里洗掉
	#  `#` 行，用副本下依赖**，工作区的 go.mod 一个字节不动。
	#  只保留 `module` / `go` / `require` … 这些真指令所在的行，其余原样。
	_stage="$GVT_CHECK_CACHE_DIR/go-mod-stage"
	rm -rf "$_stage"
	mkdir -p "$_stage"
	cp "$ROOT_DIR/go.mod" "$_stage/go.mod"
	[ -f "$ROOT_DIR/go.sum" ] && cp "$ROOT_DIR/go.sum" "$_stage/go.sum"
	# `#` 行只在 go.mod / go.sum 里出现，删掉即可（不影响任何指令）
	for _f in "$_stage/go.mod" "$_stage/go.sum"; do
		[ -f "$_f" ] || continue
		grep -v '^[[:space:]]*#' "$_f" >"$_f.clean" && mv "$_f.clean" "$_f"
	done
	# 依赖清单是「模块图」的输入：清洗后必须仍能读出 module 与 go 指令
	grep -q '^module ' "$_stage/go.mod" ||
		die "清洗后的 go.mod 读不到 module 指令：$_stage/go.mod —— 预热没有可用的输入"

	_log="$GVT_CHECK_CACHE_DIR/go-mod-download.log"
	: >"$_log"
	(
		_old_ifs="$IFS"
		IFS='
'
		# shellcheck disable=SC2086
		set -- $GATE_ENGINE_SET
		IFS="$_old_ifs"
		"$@" run --rm -t --pull=always --entrypoint= \
			-e HOME=/tmp \
			-e GOMODCACHE=/gomodcache \
			-e GOPROXY="${GOPROXY:-https://goproxy.cn,direct}" \
			-e GOSUMDB="${GOSUMDB:-sum.golang.org https://goproxy.cn/sumdb/sum.golang.org}" \
			-v "$GVT_GO_MODCACHE:/gomodcache" \
			-v "$_stage:/src:ro" \
			-w /src \
			"$_img" \
			sh -c "go mod download"
	) >"$_log" 2>&1 &
	_go_rc=0
	replay_until_done "$_log" "$!" "Go 依赖预热" || _go_rc=$?
	[ "$_go_rc" = "0" ] || die "Go 依赖预热失败（go mod download，原始输出：$_log）
      · 预热不全时 golangci-lint 会把「依赖缺失」报成「包不存在」（typecheck），
        读起来像代码问题 —— 门禁不在这里降级放行；
      · 输入是**清洗过 \`#\` 行的 go.mod 副本**（$_stage/go.mod，工作区未改动）；
      · 源地址：GOPROXY=${GOPROXY:-https://goproxy.cn,direct}。"
	log "✅ Go 模块缓存就绪（$GVT_GO_MODCACHE）"
}

# ------------------------------------------------------------
# 执行（单模块、单进程 —— 本脚本的全部职责）
#   ①（仅前端）装依赖 → ②强制拉镜像 → ③（仅后端）预热 Go 模块缓存
#   → ④跑检查镜像 → ⑤如实返回退出码
#   ⚠️ 拉镜像排在预热之前：预热用的就是检查镜像本身，先拉一次后面直接复用
#      （少一次 pull，且拉取失败在推进到检查之前就报出来）。
#
#  ⚠️ 本脚本**不做并行/拆分**（ISSUE #59 三轮）：一次调用只跑一个模块，
#     拆分由**两条独立流水线**承载（.cnb/dev-produce.yml 的
#     .gvt-hook-backend-cnb / .gvt-hook-frontend-cnb，挂在 .cnb/dev.yml
#     的 push 数组两项上 → 各是 pipeline，互不连带终止）。
#     所以这里没有 fork / wait / 日志回放 / 退出码收集 —— 那些复杂度整体消失。
# ------------------------------------------------------------
case "$MODULE" in
frontend/*) prepare_frontend_deps "$FRONTEND_DIR" ;;
esac

# 镜像先拉：预热也用这个镜像（省一次 pull；且拉取失败要在这里就响亮报出来）
pull_image "$IMG"

case "$MODULE" in
backend) prewarm_go_modcache "$IMG" ;;
esac

_rc=0
run_module "$MODULE" "$IMG" || _rc=$?

if [ "$_rc" = "0" ]; then
	# 正常结束：清掉检查配置副本（跑的时候要用，跑完就不必留着）
	if [ -n "$GVT_CHECK_CFG_DIR" ] && [ -d "$GVT_CHECK_CFG_DIR" ]; then
		rm -rf "$GVT_CHECK_CFG_DIR" 2>/dev/null || true
	fi
	printf '[gvt-hook] ✅ %s 检查通过\n' "$MODULE"
	exit 0
fi

# 检查配置副本**故意不删**：它是「本次到底关了哪些检查项」的实况记录
# （工作区的 .gvt/** 保持原样，见头部「关掉的检查项」一节）。
# ⚠️ 副本在系统临时目录里（仓库之外），留着不会污染任何一次检查。
[ -n "$GVT_CHECK_CFG_DIR" ] && [ -d "$GVT_CHECK_CFG_DIR" ] &&
	printf '[gvt-hook]    本次生效的检查配置副本（看「哪些项被关掉」）：%s\n' "$GVT_CHECK_CFG_DIR" >&2

printf '[gvt-hook] ❌ %s 未通过（退出码 %s）\n' "$MODULE" "$_rc" >&2
# gvt 把详细日志写 .gvtLog/（已 gitignore），失败时指路省一轮找日志
[ -f "$ROOT_DIR/.gvtLog/gvt-hook.log" ] &&
	printf '[gvt-hook]    详情：.gvtLog/gvt-hook.log（项级摘要） / .gvtLog/gvt-err.log（原始输出）\n' >&2
printf '[gvt-hook] 本地复现（与 CI 同一条命令）：\n' >&2
printf '[gvt-hook]     %s pull %s\n' "$GATE_ENGINE_DESC" "$IMG" >&2
printf '[gvt-hook]     %s run --rm --pull=always -v "$PWD":$PWD -w "$PWD" %s hook -m %s\n' "$GATE_ENGINE_DESC" "$IMG" "$MODULE" >&2
printf '[gvt-hook]     或：GVT_CHECK_MODULES=%s bash scripts/cnb/gvt-hook-check.sh\n' "$MODULE" >&2
exit "$_rc"
