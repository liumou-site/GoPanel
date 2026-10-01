---
name: gvt-project-conventions
description: This skill should be used when working on the GoPanel project. It provides the project architecture, coding standards, GVT toolchain usage (init/add/hook/docker/skill/clean), common workflows (release), and step-by-step guidance for adding new resources.
---

# GoPanel - 项目规范

本项目使用 Go (Gin/GORM) + Vue 3 (TypeScript) + Pinia 技术栈。

## 项目架构

```
GoPanel/
├── backend/                    # Go 后端
│   ├── cmd/server/main.go      # 入口
│   ├── config/                 # 环境变量配置
│   ├── database/               # GORM 数据库连接
│   ├── handler/                # HTTP 处理器层
│   ├── middleware/             # Gin 中间件
│   ├── model/                  # GORM 模型 + Query 结构体
│   ├── pkg/
│   │   ├── logger/             # Zap 日志
│   │   └── response/           # 统一响应格式
│   ├── repository/             # 数据仓储层（Query 模式）
│   ├── router/                 # 路由注册
│   ├── service/                # 业务逻辑层
│   └── setup/                  # 依赖注入（sync.Once 单例）
├── frontend/                   # 前端（以 portal 为例，实际目录视项目而定）
│   └── portal/
│       ├── src/
│       │   ├── api/            # API 调用
│       │   ├── router/         # 路由
│       │   ├── stores/         # Pinia 状态管理
│       │   ├── types/          # TypeScript 类型
│       │   ├── views/          # 页面视图
│       │   ├── utils/          # 工具函数
│       │   └── styles/         # 样式
│       └── ...
├── .gvt/
│   ├── hook/                   # 代码检查配置（每模块一个 .toml）
│   ├── docker/                 # Docker 构建配置（config.toml + images/*.toml）
│   └── version/                # 版本集合配置（<name>.toml，供 gvt bump/release 使用）
├── .githooks/                  # Git 钩子
│   └── pre-commit              # 调用 gvt hook
└── ...
```

> 项目可能包含多个前端目录（如 admin、portal、react-app），结构类似，按需使用。

## 编码规范

详见 `references/conventions.md`。核心要点：

1. **分层严格**：handler → service → repository → model，禁止跨层调用
2. **Query 模式**：统一 `GetBy(query)` 方法，不创建 `GetByXxx`
3. **响应格式**：统一 `{code, message, data}` 结构
4. **行数限制**：后端/前端 ≤ 250 行，docs ≤ 200 行
5. **行数白名单**：在 `.gvt/hook.toml` 中通过 `line_count_whitelist_file` / `line_count_file_whitelist_file` 统一配置，所有钩子遵守，无需在各模块 .toml 中单独配置

## GVT 工具链 — 场景速查

`gvt` 是本项目的配套 CLI 工具。**根据当前任务选择对应命令**：

| 我要做的事 | 用哪个命令 | 详细文档 |
|-----------|-----------|---------|
| 初始化新项目 | `gvt init` | `references/gvt-init.md` |
| 新设备克隆后激活钩子 | `gvt activate` | `references/gvt-activate.md` |
| 为已有目录注册代码检查 | `gvt add --dir <目录>` | `references/gvt-add.md` |
| 提交前检查代码 | `gvt hook -t` | `references/gvt-hook.md` |
| 全量扫描项目 | `gvt hook -a` | `references/gvt-hook.md` |
| 生成开发规范文档 | `gvt doc` | `references/gvt-doc.md` |
| 构建 Docker 镜像 | `gvt docker` | `references/gvt-docker.md` |
| 注册 Dockerfile 到构建配置 | `gvt docker add` | `references/gvt-docker.md` |
| 仅交叉编译不构建镜像 | `gvt docker cross` | `references/gvt-docker.md` |
| 生成/更新 AI Skill 文件 | `gvt skill -i claude -i cursor` | `references/gvt-skill.md` |
| 清理前端 node_modules | `gvt clean` | `references/gvt-clean.md` |
| 提升版本号 | `gvt bump --set <集合名> --patch` | `references/gvt-bump.md` |
| 打标签发布 | `gvt release` | `references/gvt-release.md` |
| 更新钩子配置默认值 | `gvt update` | `references/gvt-update.md` |
| 升级 gvt 自身 | `gvt upgrade` | `references/gvt-upgrade.md` |
| 生成 shell 补全 | `gvt completion` | `references/gvt-completion.md` |

## 核心工作流（按场景选择）

### 流程 A：日常开发 → 提交 → 发布

这是最常见的开发循环。**每次代码变更后按此流程执行**：

```
1. 编写代码
       ↓
2. gvt hook -t              ← 提交前检查（pre-commit 自动触发）
       ↓
3. gvt bump --set <集合名> --patch   ← 提升版本号
       ↓
4. git add . && git commit  ← 提交（版本文件和代码一起）
       ↓
5. git push origin <branch> ← 推送
       ↓
6. gvt release              ← 打标签 + 推送标签
```

> 完整发版流程详见 `references/gvt-workflow.md`。
> 预览：`gvt bump --dry-run` / `gvt release --dry-run`

### 流程 B：Docker 镜像构建 → 推送

当代码需要构建为 Docker 镜像并部署时：

```
1. gvt docker               ← 一键完成：绑定钩子检查 → 交叉编译 → 多架构构建 → 推送
       ↓  （调试时可加参数）
   gvt docker -i <镜像名>    ← 单镜像构建
   gvt docker --local        ← 本地构建（不推送）
   gvt docker --no-hook      ← 跳过绑定的钩子检查
   gvt docker cross          ← 仅交叉编译，不构建镜像（验证编译通过）
```

> `gvt docker` 会自动执行镜像配置中 `hook` 字段绑定的钩子模块（代码检查 + 前端构建），
> 无需手动先跑 `gvt hook`。Docker 配置位于 `.gvt/docker/`，详见 `references/gvt-docker.md`。

### 流程 C：新增功能模块 → 注册检查 → 构建镜像

当项目新增了一个目录（如新的前端模块或后端微服务）：

```
1. 编写代码（新目录下的文件）
       ↓
2. gvt add --dir <新目录>   ← 注册到钩子系统
   （后端需 --entry，前端需 --framework）
       ↓
3. gvt doc                  ← 重新生成规范文档
       ↓
4. gvt docker add -f <Dockerfile> -n <镜像名>  ← 注册到 Docker 构建配置
   （prebuilt 类型需 --type prebuilt --src-dir <入口> --output <名称>）
       ↓
5. gvt docker -i <镜像名>   ← 构建验证（自动执行绑定的钩子检查 + 交叉编译 + 构建）
```

### 流程 D：新设备环境初始化

在新设备上克隆项目后的完整准备流程：

```
1. git clone <repo-url>
       ↓
2. cd <project>
       ↓
3. gvt activate             ← 激活 Git 钩子
       ↓
4. gvt hook ls              ← 确认已注册的检查模块
       ↓
5. （可选）gvt skill -i claude -i cursor  ← 生成 AI Skill 文件
```

## 发版流程详解

项目使用 `gvt bump` + `gvt release` 两阶段发版，版本号由 `.gvt/version/*.toml` 版本集合管理。

### 版本类型选择

| 变更类型 | 版本级别 | 命令 |
|---------|---------|------|
| Bug 修复、小改动 | patch | `gvt bump --set <集合名> --patch` |
| 新功能、向后兼容 | minor | `gvt bump --set <集合名> --minor` |
| 重大变更、不兼容 | major | `gvt bump --set <集合名> --major` |
| 直接指定版本 | target | `gvt bump --set <集合名> --target 1.2.3` |

### 多集合版本管理

一个项目可维护多套独立版本号（如 CLI 版本、前端版本），每套是一个 `.gvt/version/<name>.toml` 集合：

```bash
# 同时提升多集合
gvt bump --set cli --set web --minor

# 提升全部集合
gvt bump --set all --patch

# 查看所有集合及当前版本
gvt bump ls
```

`gvt release` 默认使用首个集合的版本号。若需指定集合，后续可扩展 `--set` 标志。

### 发布前置条件

`gvt release` 会依次校验以下条件，任一不满足都会阻止发布：

| 检查项 | 说明 |
|--------|------|
| origin 远程 | 必须配置 origin 远程仓库 |
| 工作区干净 | 无未提交的已跟踪文件改动 |
| 提交已推送 | 本地提交已全部推送到 origin |
| 版本文件已改 | 最近一次提交包含版本文件改动 |

> 使用 `gvt bump --dry-run` 预览版本变更，使用 `gvt release --dry-run` 预览发布计划。
> 详细配置和用法见 `references/gvt-bump.md` 和 `references/gvt-release.md`。

## 钩子检查体系

配置位于 `.gvt/hook/` 目录，每个模块一个 `.toml` 文件。行数白名单统一在 `.gvt/hook.toml` 中通过 txt 文件配置，所有钩子模块统一遵守。详见 `references/gvt-hook.md`。

| 模块类型 | 配置路径 | 检查项示例 |
|---------|----------|-----------|
| 前端 (Vue) | `.gvt/hook/frontend/portal.toml` → 名称 `frontend-portal` | format → vue-types → lint → inline_styles_* → error_handling → line_count → build |
| 前端 (React) | `.gvt/hook/frontend/<name>.toml` → 名称 `frontend-<name>` | format → ts-types → lint → error_handling → line_count → build |
| 后端 (Go) | `.gvt/hook/backend/backend.toml` → 名称 `backend` | format → line_count → param_count（超参时提示封装为 `XxxParams` 放入 `model/<领域>/params.go`）→ struct_alias → go_vet → go_build → staticcheck → go_test |
| 文档 | `.gvt/hook/docs/docs.toml` → 名称 `docs` | line_count → build |

### 行数白名单配置

白名单不再嵌入各模块 .toml，改为在 `.gvt/hook.toml` 中引用两个 txt 文件：

```toml
# .gvt/hook.toml
line_count_whitelist_file = "whitelist_dirs.txt"
line_count_file_whitelist_file = "whitelist_files.txt"
```

```txt
# .gvt/hook/whitelist_dirs.txt（一行一个目录路径）
docs
frontend/dashboard/docs
licenseServer/docs
```

```txt
# .gvt/hook/whitelist_files.txt（一行一个文件路径）
test/common/db_setup.go
docs/docs.go
docs/swagger/docs.go
```

## Docker 构建配置

配置位于 `.gvt/docker/`。详见 `references/gvt-docker.md`。

```toml
# .gvt/docker/config.toml — 全局配置
[build]
registries = ["registry.example.com"]    # 镜像仓库地址列表
platforms = ["linux/amd64", "linux/arm64"]  # 目标平台（支持 linux/arm/v7 等）
builder_name = "gvt-builder"
default_tag = "latest"
push = true
```

```toml
# .gvt/docker/images/<name>.toml — 单镜像配置
[image]
name = "backend"
remote = ["registry.example.com/GoPanel-server"]
dockerfile = "docker/backend/Dockerfile"
context = "."
build_type = "prebuilt"                   # full 自包含 / prebuilt 宿主机预编译
src_dirs = [{ path = "backend/cmd/server", output = "server" }]
hook = ["portal", "backend"]              # 构建前先执行绑定的钩子检查
```

### 多架构构建

gvt 支持 `linux/amd64`、`linux/arm64`、`linux/arm/v7`、`linux/386` 等多平台构建。

**prebuilt 模式的多架构流程**：
1. gvt 在宿主机上交叉编译 Go 二进制（设置 `GOARCH`/`GOARM` 等环境变量）
2. 二进制文件命名格式：`<output>-linux-<arch>`（如 `server-linux-amd64`、`server-linux-arm-v7`）
3. Dockerfile 使用 `${TARGETARCH}${TARGETVARIANT:+-}${TARGETVARIANT}` 匹配文件名
4. Docker buildx 多平台构建并推送

> 镜像加速通过项目根目录 `buildkitd.toml` 配置。

## 新增资源标准流程

以新增 Tag 资源为例：

### Backend

1. **model**：`model/tag.go` + `model/tag_query.go`
2. **repository**：`repository/tag_repo.go` — 实现 GetBy/List/Create/Update/Delete
3. **service**：`service/tag_service.go` — 实现 CreateInput/UpdateInput + CRUD
4. **handler**：`handler/tag_handler.go` — 实现 5 个 HTTP 方法
5. **router**：注册 `/api/v1/tags` 路由
6. **setup**：`setup/repository.go` + `service.go` + `handler.go` 添加 Tag 单例

### Frontend

1. **types**：`src/types/tag.ts` — Tag + TagQuery 接口
2. **api**：`src/api/tag.ts` — CRUD 函数
3. **stores**：`src/stores/tag.ts` — Pinia store
4. **views**：`src/views/tag/index.vue` + `utils/tag/TagList.ts` + `styles/tag/TagList.css`
5. **router**：添加 Tag 路由

### 新增资源后的流程

```bash
gvt hook -t                    # 代码检查
gvt bump --set <集合名> --patch  # 提升版本
git add . && git commit -m "feat: add tag resource"
git push origin <branch>
gvt release                     # 发布
```
