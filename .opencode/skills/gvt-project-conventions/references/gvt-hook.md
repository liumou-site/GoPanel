# gvt hook — 代码检查

运行预提交代码检查，包括行数限制、Go vet/build、前端格式化/lint/build 等。

## 用法

```bash
gvt hook                          # 检查所有变更文件（dev 模式）
gvt hook -t                       # 仅检查暂存区（pre-commit 钩子默认行为）
gvt hook -a                       # 全项目扫描（等同 CI 全量检查）
gvt hook --mode prod              # 生产模式构建
gvt hook --mode test              # 测试模式构建
gvt hook -m frontend-gi-admin     # 对指定模块全量检查
gvt hook -m portal -m backend     # 对多个模块全量检查
gvt hook -q                       # 安静模式（仅写日志，不输出到终端）
```

## 参数

| 参数 | 简写 | 说明 |
|------|------|------|
| `--staged` | `-t` | 仅检查暂存区文件 |
| `--all` | `-a` | 全项目扫描 |
| `--module` | `-m` | 指定模块全量检查（不依赖 git 状态） |
| `--mode` | `-e` | 前端构建模式：`dev` / `test` / `prod` |
| `--quiet` | `-q` | 安静模式：构建工具输出仅写入日志文件，不在终端显示（降低 AI Agent 上下文成本） |

## 模块标识

支持三种格式：

| 格式 | 示例 | 说明 |
|------|------|------|
| 模块名 | `frontend-gi-admin` | `.gvt/hook/` 下注册的名称 |
| 目录路径 | `frontend/gi-admin` | 相对项目根目录的目录 |
| toml 路径 | `frontend/frontend-gi-admin.toml` | `.gvt/hook/` 下的配置文件路径 |

查看可用模块：`gvt hook ls`

## 检查项

### 后端 (Go)

| 检查项 | 说明 | 工具 |
|--------|------|------|
| `format` | Go 格式化检查（优先 goimports，回退 gofmt） | 内置 |
| `line_count` | 单文件行数检查 | 内置 |
| `param_count` | 函数参数个数检查（超过 `max_params` 时提示将参数封装为 `XxxParams` 并放入 `model/<领域>/params.go`，类型定义目录由 `suffix_rules_file` 配置） | 内置 |
| `struct_alias` | 结构体命名规范检查（禁止类型别名 + 强制目录后缀） | 内置 |
| `go_vet` | Go 静态分析 | `go vet` |
| `go_build` | Go 编译检查（支持多入口 `[[entries]]`） | `go build` |
| `staticcheck` | 代码质量静态分析 | `staticcheck` |
| `go_nilaway` | NilAway 空指针检测 | `nilaway`（未安装时跳过） |
| `go_unparam` | 未使用参数检查 | `unparam`（未安装时跳过） |
| `go_swagger` | Swagger 文档生成 | `swag init`（未安装或 go.mod 无依赖时跳过） |
| `go_test` | 单元测试执行 | `go test` |

> `go_nilaway` / `go_unparam` / `go_swagger` 仅在二进制或依赖存在时执行，缺工具时自动跳过而非报错。

> ⚠️ `golangci_lint` / `goimports` / `gosec` / `govulncheck` **同样**是「缺工具就跳过」，
> 但它们默认是**开**的（见 `.gvt/hook/backend/backend.toml`）。也就是说：工具不在
> PATH 上时，这四项会打印一行「跳过：xx 未安装」然后流水线照样全绿 —— 开关开着
> 却不检查（ISSUE #29）。**CI 侧改由 gvt 官方检查镜像
> `ccr.ccs.tencentyun.com/gvt-check/backend` 自带这些工具**（2026-10-06，
> ISSUE #38），无需再手工装配。本地要跑齐这四项，自行装一遍：
>
> ```bash
> go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0
> go install golang.org/x/tools/cmd/goimports@v0.51.0
> go install github.com/securego/gosec/v2/cmd/gosec@v2.29.0
> go install golang.org/x/vuln/cmd/govulncheck@v1.8.0
> ```
>
> ⚠️ golangci-lint 必须是 **v2**：`.golangci.yml` 用的是 v2 格式（`version: "2"` +
> `linters.settings`），v1 载入会以「不支持的配置版本」判红。

> ⚠️ **`govulncheck` 判标准库漏洞时，要动的是镜像、不是 `go.mod`。**
> 它的判据是「`go.mod` 的 `go` 指令声明的补丁版 vs 每个漏洞的 `Fixed in`」——
> 把 `go` 指令往上提**不是修漏洞**，而是把「镜像里还没有的那一版工具链」声明成
> 基线：声明越高，可达的标准库漏洞越多，且一条都修不掉（还会连累
> staticcheck / gosec / golangci-lint：它们读不了更高版本写出的 export data）。
> 本仓库的判据（2026-10-10，ISSUE #102 起）有两条，都由
> `scripts/cnb/check-dev-multistage.sh` 的 C.2.1.2 节判红：
> `go 指令 ≤ 检查镜像内置的补丁版`（`go.mod` 高过 `.cnb/env.yml` 的
> `GO_TOOLCHAIN_PATCH` 就是必红），且 `go 指令 == 依赖要求的最高版本`
> （`go list -m all` 里最高的那个，不用人记）。
> 镜像归 https://cnb.cool/liumou_site/gvt 出，发新补丁版的镜像后升 tag 即可
> （详见 `docs/smoke-checklist.md` 的 govulncheck 条目）。

### 前端 (Vue)

| 检查项 | 说明 | 工具 |
|--------|------|------|
| `format` | 代码格式化（后跟 autofix） | oxfmt / prettier |
| `vue-types` | Vue 类型检查 | `vue-tsc --noEmit` |
| `ts-types` | TS 类型检查 | `tsc --noEmit` |
| `lint` | 代码规范（后跟 autofix） | oxlint |
| `inline_styles_template` | 禁止 Vue 模板 `style` 属性内联样式 | 内置 |
| `inline_styles_block` | 禁止 `<style>` 块内联样式 | 内置 |
| `relative_imports` | 禁止跨上级导入（`../`） | 内置 |
| `error_handling` | 禁止静默忽略错误 | 内置 |
| `line_count` | 单文件行数检查 | 内置 |
| `build` | 项目构建（dev/ test / prod 三模式，含 vite-browser-external 静默外部化检测） | `vite build` |

### 文档

| 检查项 | 说明 | 工具 |
|--------|------|------|
| `line_count` | 行数检查 | 内置 |
| `build` | 构建检查 | astro build |

## 配置

每个模块一个 `.toml` 文件，位于 `.gvt/hook/` 目录：

```toml
# .gvt/hook/frontend/portal.toml
enabled = true
dir = "frontend/portal"
module_type = "frontend"
framework = "vue3"
check_order = ["format", "vue-types", "lint", "relative_imports", "line_count", "build"]
# 各检查项列在对应段下，如 [line_count] / [lint] / [build]

### 行数白名单（全局配置）

白名单统一在 `.gvt/hook.toml` 中配置，通过 txt 文件引用，所有钩子模块遵守：

```toml
# .gvt/hook.toml
line_count_whitelist_file = "whitelist_dirs.txt"
line_count_file_whitelist_file = "whitelist_files.txt"
```

```txt
# .gvt/hook/whitelist_dirs.txt — 一行一个目录路径，匹配前缀的目录跳过行数检查
docs
frontend/dashboard/docs
licenseServer/docs
```

```txt
# .gvt/hook/whitelist_files.txt — 一行一个文件路径，精确匹配的文件跳过行数检查
test/common/db_setup.go
docs/docs.go
docs/swagger/docs.go
```

### 后端绑定前端钩子（`bound_hooks`）

在 `.gvt/hook/backend/backend.toml` 中，可通过 `bound_hooks` 字段声明"构建后端 Go 代码前，先执行这些前端钩子模块的完整检查流程（含前端构建）"。适用于 Go 后端通过 `embedded` biz_type 或 `go:embed` 嵌入前端静态资源的场景。

```toml
# .gvt/hook/backend/backend.toml
enabled = true
dir = "."
module_type = "backend"
check_order = ["line_count", "go_vet", "go_build", "staticcheck"]

# 构建后端前先执行门户端前端检查（含前端构建 → 产出 dist/）
bound_hooks = ["frontend/portal"]

[go_build]
enabled = true
```

执行顺序：先运行 `frontend/portal` 的完整检查（format → lint → build → ...），前端构建产出 `dist/` 后，再执行后端的 `go_vet` → `go_build`。任一钩子失败立即中断，阻止提交/构建。

#### 参数化绑定语法

`bound_hooks` 支持在模块标识符后附加查询参数，灵活控制前端钩子的执行行为：

```toml
bound_hooks = [
  "frontend/portal",                        # 完整运行 portal 检查（含构建）
  "frontend/portal?mode=prod",              # portal 使用 prod 构建模式覆盖
  "frontend/portal?checks=lint,build",      # portal 仅运行 lint + build，跳过其他检查
  "backend#server",                          # 后端模块：仅编译 server 入口（#entry 语法）
  "backend#server?mode=prod&checks=go_build" # 组合：入口过滤 + 构建模式 + 检查过滤
]
```

| 参数 | 说明 | 示例 |
|------|------|------|
| `?mode=xxx` | 覆盖前端模块的 `default_build_mode` | `frontend/portal?mode=prod` |
| `?checks=a,b` | 仅运行指定检查项（逗号分隔），空则使用模块默认 `check_order` | `frontend/portal?checks=lint,build` |
| `#entry1,entry2` | 后端模块过滤 `[go_build.entries]`，仅编译指定入口 | `backend#server` |
| `&` 组合 | 多个参数可组合使用 | `backend#server?mode=prod&checks=go_build` |

> 注意：`?mode` 和 `?checks` 仅对前端模块有意义；后端模块仅支持 `#entry` 入口过滤。任一绑定钩子失败立即中断后端检查流程。

#### 完整示例

```toml
# .gvt/hook/backend/backend.toml
enabled = true
dir = "."
module_type = "backend"
check_order = ["line_count", "go_vet", "go_build"]

# 先构建 portal（prod 模式），再构建 admin（仅 lint + build），最后编译后端
bound_hooks = [
  "frontend/portal?mode=prod",
  "frontend/admin?checks=lint,build"
]

[go_build]
enabled = true
command = "go"
args = ["build", "./..."]

[[go_build.entries]]
name = "server"
path = "cmd/server"
output = "server"

[[go_build.entries]]
name = "worker"
path = "cmd/worker"
output = "worker"
```


## 检查日志

详细日志写入 `.gvtLog/` 目录（已在 `.gitignore` 中忽略）：

| 日志文件 | 格式 | 内容 |
|---------|------|------|
| `gvt-hook.log` | JSON (zap) | 完整运行日志：每步的开始/结束、耗时、状态 |
| `gvt-err.log` | 纯文本 | 子进程原始输出（go vet / vite build / oxlint） |
| `gvt-lint.jsonl` | JSONL | lint 结构化记录：文件路径、行数、超限详情 |

> **排查失败时优先读取日志文件**，终端仅显示摘要。

## 安静模式（--quiet / -q）

默认情况下，构建工具（go vet、vite build、oxlint 等）的 stdout/stderr 会同时输出到终端和日志文件。这对人工调试很方便，但会显著增加 AI Agent 的上下文成本。

使用 `-q` 参数启用安静模式：

```bash
gvt hook -q                       # 安静模式，仅写日志
gvt hook -t -q                    # 安静 + 仅暂存区
```

安静模式下：
- 构建工具输出 **仅写入 `.gvtLog/gvt-err.log`**，不在终端显示
- 终端仍显示：检查步骤摘要、通过/失败结果、错误时的日志路径提示
- 适用于 CI/CD 流水线、AI Agent 自动执行等场景

| 模式 | 终端输出 | 日志文件 |
|------|---------|---------|
| 默认（无 -q） | 完整工具输出 + 摘要 | ✅ 写入 |
| 安静模式（-q） | 仅摘要（步骤/结果/错误提示） | ✅ 写入 |

## Git 钩子集成

`.githooks/pre-commit` 自动调用 `gvt hook -t`。

跳过检查：
```bash
git commit --no-verify
```

激活钩子：
```bash
gvt activate                  # 推荐：一键激活（新设备克隆后使用）
git config core.hooksPath .githooks  # 手动配置
# 或运行
gvt add --dir <任意目录>   # 会自动安装并激活钩子
```

## 从配置生成规范文档

`.gvt/hook/` 下的模块配置文件可生成可读的开发规范文档：

```bash
gvt doc          # 重新生成所有已启用模块的规范文档
gvt doc backend  # 只为后端模块生成
gvt doc portal   # 只为前端模块生成
```

模块名通过 `gvt ls` 查看。`gvt add` 注册时自动生成；修改配置后运行 `gvt doc` 重新生成所有模块文档。详见 `gvt-doc.md`。
