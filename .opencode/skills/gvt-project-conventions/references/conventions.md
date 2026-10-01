# GoPanel 编码规范参考

## 后端规范

### 分层架构

```
handler（参数解析 + 响应）→ service（业务逻辑）→ repository（数据操作）→ model（数据结构）
```

- 禁止 `handler` 直接调用 `repository`
- 禁止 `service` 直接返回 GORM 查询结果（需转换为 model）
- 统一通过 `setup` 包获取各层实例

### Model 规范

- 使用 GORM 标签定义字段约束
- 密码字段使用 `json:"-"`
- Query 结构体字段全部使用指针类型（nil 表示不查该条件）
- IDs 数组优先级最高
- Mode 支持 AND/OR

### Repository 规范

- 只暴露一个 `GetBy(query)` 方法查单条
- `List(query)` 支持关键词搜索和分页
- 不创建 `GetByUsername` 等特定方法

### Service 规范

- 方法名：Create, GetByID, List, Update, Delete
- 使用 `XxxCreateInput` / `XxxUpdateInput` 结构体
- 密码字段在 Service 层 bcrypt 加密

### Handler 规范

- 使用 `ParseUint` 解析 ID 参数
- 使用 response 包统一返回格式
- 请求体用 struct 定义，做基础校验

### Response 规范

```json
{"code": 0, "message": "success", "data": {}}
{"code": 0, "message": "success", "data": [...], "total": 100, "page": 1, "pageSize": 10}
```

业务状态码：0 成功、400 参数错误、401 未认证、403 无权限、404 未找到、409 冲突、500 内部错误。

### Setup 规范

```go
var (
    userRepo *repository.UserRepository
    userRepoOnce sync.Once
)

func UserRepo() *repository.UserRepository {
    userRepoOnce.Do(func() { userRepo = repository.NewUserRepository(DB()) })
    return userRepo
}
```

### 行数限制

- 单文件不超过 250 行
- 超过 250 行需拆分为多个文件
- 白名单统一在 `.gvt/hook.toml` 中配置：`line_count_whitelist_file` 指向目录白名单 txt 文件，`line_count_file_whitelist_file` 指向文件白名单 txt 文件，所有钩子统一遵守，无需在各模块 .toml 中单独配置

### 日志规范

- 使用 `zap` 结构化日志
- Error 级别附加 stack trace
- 不要用 `fmt.Println` 或 `log.Println`

### 错误处理

- 业务错误使用 `fmt.Errorf("message")` 返回
- Service 层错误通过 Handler 层转换为对应 HTTP 状态码
- 不使用 panic/recover 处理业务异常

### 结构体后缀检查 (struct_alias)

后端模块专属检查项，包含两条独立规则：

**1. 类型别名禁止**
- 禁止 `type X = Y` 语法，必须直接从源路径导入
- 检查所有受检文件，无视目录配置

**2. 方法结构体后缀强制**
- 只检查「定义了方法」的结构体（即作为接收器出现的类型）
- 通过独立规则文件配置，格式：`"目录名" = "后缀名"`
- 仅**精确匹配**目录，子目录和父目录均不继承
- 推荐约定：

| 目录 | 后缀 | 示例 |
|------|------|------|
| `repository` | `Repo` | `UserRepo` |
| `service` | `Service` | `UserService` |
| `handler` | `Handler` | `UserHandler` |

- 未匹配任何目录时跳过检查（不强制后缀）
- 使用 `gvt add` 注册 Go 后端模块时，会自动检测 `internal/handler`、`internal/service`、`internal/repo` 等常见目录并生成后缀规则文件

配置示例（`.gvt/hook/backend/backend.toml`）：

```toml
[struct_alias]
enabled = true
suffix_rules_file = "struct_alias_suffix_rules.toml"
```

规则文件（`struct_alias_suffix_rules.toml`）：

```toml
"internal/handler" = "Handler"
"internal/repo" = "Repo"
"internal/service" = "Service"
```

### 函数参数数量检查 (param_count)

后端模块专属检查项：校验 Go 函数参数个数不超过 `max_params`（默认 3），超过时拦截并提示整改。

**整改方式（统一类型定义目录）：**
- 当函数参数过多时，应将参数封装为内部传参结构体 `动词XxxParams`
- 参数结构体统一放在类型定义目录 `model/<领域>/params.go`（如 `model/user/params.go`），与 HTTP Request 结构体分离
- 由 `suffix_rules_file` 配置类型定义目录规则，格式：`"model/<领域>" = "Params"`，拦截提示会据此指明放置位置

配置示例（`.gvt/hook/backend/backend.toml`）：

```toml
[param_count]
enabled = true
max_params = 3
suffix_rules_file = "suffix_rules/backend_param_rules.toml"
```

规则文件（`backend_param_rules.toml`）：

```toml
"model/user" = "Params"
"model/project" = "Params"
```

- 使用 `gvt add` / `gvt init` 注册 Go 后端模块时，会自动检测 `model/` 子目录并生成 `_param_rules.toml` 规则文件
- 函数参数不超过 `max_params` 时不触发，不影响既有项目

### 配置管理

- 使用环境变量配置（`config/config.go`）
- 数据库连接通过环境变量 `DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME` 控制
- JWT 密钥通过 `JWT_SECRET` 环境变量设置
- 初始管理员通过 `ADMIN_USERNAME` / `ADMIN_PASSWORD` 环境变量配置（默认 admin / admin123）

## 前端规范

> 以下以 Vue 3 + TypeScript 前端为例，React 前端遵循类似规范。

### 三文件分离

- `index.vue`：HTML 模板（scoped 样式引用）
- `<Name>.ts`：Vue Options API 逻辑（export default）
- `<Name>.css`：样式（scoped）

### 命名

- 文件/目录：PascalCase（组件）、kebab-case（普通文件）
- 变量：camelCase
- API 函数：`fetchXxx` / `createXxx` / `updateXxx` / `deleteXxx`
- Store：`useXxxStore`

### 路由

- 资源路由使用复数形式：`/users`、`/tags`
- 懒加载：`component: () => import('@/views/user/index.vue')`

### 样式

- 使用 scoped CSS 隔离
- 全局样式在 `global.css` 中
- 通用组件使用 BEM 命名

### API 调用

- 统一通过 `@/utils/request`（axios 实例）
- 响应在拦截器中检查 `code === 0`
- 错误在页面层通过 try-catch 处理

### 包管理器

- 推荐使用 pnpm
- 支持 npm / yarn
- 前端工具链使用 oxlint（代码规范）+ oxfmt（格式化）

## Docker 规范

### 目录结构

```
docker/
├── backend/Dockerfile          # 后端多阶段构建（编译 + 运行）
├── frontend/                   # 前端 Dockerfile + nginx.conf（按实际前端目录）
├── docker-compose.yml          # 容器编排配置
└── scripts/
    ├── build.sh                # 构建脚本
    └── deploy.sh               # 部署脚本
```

### 构建流程

1. `gvt docker` 读取 `.gvt/docker/` 配置
2. 宿主机预编译（`go build` 交叉编译目标架构）
3. Dockerfile 将预编译产物复制到运行镜像
4. buildx 多架构构建并推送到镜像仓库

### 镜像加速

- 项目根目录 `buildkitd.toml` 配置 buildx 镜像加速
- 配置国内镜像源加速 Docker Hub 拉取

### docker-compose

- 后端服务映射 8080 端口
- 前端服务映射 80 端口（nginx）
- 数据库服务根据 ORM 选择自动配置（MySQL 3306 / PostgreSQL 5432）

## Git Hooks 规范

### pre-commit 钩子

- 位于 `.githooks/pre-commit`
- 自动调用 `gvt hook` 执行代码检查
- 激活方式：`git config core.hooksPath .githooks` 或运行 `scripts/install-hooks.sh`

### 检查流水线

| 模块类型 | 检查项 | 说明 |
|---------|--------|------|
| 前端 (Vue) | format → vue-types/ts-types → lint → inline_styles_* → relative_imports → error_handling → line_count → build | oxfmt + vue-tsc/tsc + oxlint + 内置检查 + 行数 + Vite 构建 |
| 前端 (React) | format → ts-types → lint → error_handling → line_count → build | oxfmt + tsc + oxlint + 行数 + Vite 构建 |
| 后端 (Go) | format → line_count → param_count → struct_alias → go_vet → go_build → staticcheck → go_test | gofmt/goimports + 行数 + go vet + go build + 测试 |
| 文档 | line_count → build | 行数 + astro 构建 |

### 白名单机制

在 `.gvt/hook.toml` 中配置全局白名单，所有钩子模块统一遵守，无需在各模块 .toml 中单独配置：

- `line_count_whitelist_file`：指向 `.gvt/hook/whitelist_dirs.txt`（一行一个目录路径），匹配前缀的目录跳过行数检查
- `line_count_file_whitelist_file`：指向 `.gvt/hook/whitelist_files.txt`（一行一个文件路径），精确匹配的文件跳过行数检查
- `exclude_dirs`：在各模块 .toml 的 `[line_count]` 中配置，匹配前缀的目录跳过所有检查
