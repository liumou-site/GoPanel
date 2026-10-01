# gvt add — 注册模块钩子检查

为已有项目注册一个目录，让 `gvt hook` 可以对其进行代码检查。自动检测工具链并生成对应的 `.toml` 配置。

## 用法

```bash
gvt add --dir backend
gvt add --dir frontend/portal --framework vue3
gvt add --dir frontend/my-app --framework react
gvt add --dir backend --type backend --entry cmd/server:server
gvt add --dir backend --entry cmd/server:server --entry cmd/worker:worker
```

> 所有参数均通过标志传入，无交互模式。

## 必填参数

| 参数 | 简写 | 说明 |
|------|------|------|
| `--dir` | `-d` | 目录路径（相对项目根目录），**必填** |

## 可选参数

| 参数 | 简写 | 说明 |
|------|------|------|
| `--type` | `-t` | 模块类型：`backend` / `frontend`（无法自动判断时显式指定） |
| `--framework` | `-f` | 前端框架：`vue3` / `react`（注册前端模块时**必选**） |
| `--allow-inline-styles` | `-s` | 允许 Vue 内联样式 |
| `--entry` | `-e` | Go 编译入口（格式 `path:output`，注册后端模块时**必选**，可多次指定） |

## 工作流程

1. **分析目标目录**：检测 `go.mod`（后端）或 `package.json`（前端）
2. **自动识别工具链**：
   - 后端：Go + GORM
   - 前端：通过 lockfile 识别包管理器（pnpm-lock.yaml / yarn.lock / package-lock.json）
3. **生成配置文件**：在 `.gvt/hook/` 下创建对应 `.toml`，包含 `framework` 字段
4. **安装 Git 钩子**：创建/更新 `.githooks/pre-commit` 并自动激活
5. **生成规范文档**：自动为所有已启用模块生成 `CONVENTIONS.md`（详见 `gvt-doc.md`）

## 生成的配置示例

### Vue 3 前端模块

```toml
# .gvt/hook/frontend/my-app.toml
enabled = true
dir = "frontend/my-app"
module_type = "frontend"
framework = "vue3"
warn_lines = 250
max_lines = 300
check_order = ["line_count", "lint", "build", "format", "inline_styles_block", "vue-types", "error_handling"]
```

### React 前端模块

```toml
# .gvt/hook/frontend/my-app.toml
enabled = true
dir = "frontend/my-app"
module_type = "frontend"
framework = "react"
warn_lines = 250
max_lines = 300
check_order = ["line_count", "lint", "build", "format", "ts-types", "error_handling"]
```

### 后端模块

```toml
# .gvt/hook/backend/backend.toml
enabled = true
dir = "backend"
module_type = "backend"
warn_lines = 250
max_lines = 300
check_order = ["format", "line_count", "go_vet", "go_build"]

[format]
enabled = true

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

## Vue 3 与 React 的差异化检查

| 检查项 | Vue 3 | React |
|--------|-------|-------|
| `inline_styles_block` | ✓（无 oxlint 时启用） | ✗ |
| `vue-types` | ✓（有 vue-tsc 时启用） | ✗ |
| `ts-types` | ✓（有 typescript 时启用） | ✓ |

## 典型场景

```bash
# 为已有 Vue 3 项目添加检查
gvt add --dir frontend/admin --framework vue3

# 为已有 React 项目添加检查
gvt add --dir frontend/react-app --framework react

# 为新增的后端服务添加检查（单入口）
gvt add --dir backend/services/user --type backend --entry cmd/server:server

# 为后端模块添加多入口
gvt add --dir backend --type backend \
  --entry cmd/server:server \
  --entry cmd/worker:worker

# 注册多个前端模块
gvt add --dir frontend/portal --framework vue3
gvt add --dir frontend/admin --framework vue3
gvt add --dir frontend/mobile --framework react
```

> 此命令通常在 `gvt init` 之后使用，或为已有项目逐步添加检查支持。
