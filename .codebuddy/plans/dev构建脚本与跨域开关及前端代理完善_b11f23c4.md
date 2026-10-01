---
name: dev构建脚本与跨域开关及前端代理完善
overview: 改造 docker-compose/dev/build.sh 为「前端构建→后端编译→打镜像→down/up 启动」一站式脚本（默认 postgres，可切库）；为后端新增全局跨域(CORS)能力：启动配置兜底 + 后台 KV 运行时覆盖 + 管理后台设置页；并把 frontend/management 的 dev 代理目标改为 10.1.33.252:12395。
design:
  architecture:
    framework: react
  styleKeywords:
    - 极简运维后台
    - 卡片式分区
    - 状态可读
  fontSystem:
    fontFamily: system-ui
    heading:
      size: 20px
      weight: 600
    subheading:
      size: 14px
      weight: 500
    body:
      size: 14px
      weight: 400
  colorSystem:
    primary:
      - "#1677FF"
      - "#4096FF"
    background:
      - "#FFFFFF"
      - "#F5F5F5"
    text:
      - "#000000E0"
      - "#00000073"
    functional:
      - "#52C41A"
      - "#FAAD14"
      - "#FF4D4F"
todos:
  - id: build-script
    content: 完善 docker-compose/dev/build.sh 为一站式流程（前端构建、产物复制、后端编译、镜像构建、down/up），默认 postgres 并支持 --db/--no-start/--no-build/--clean，同步更新 dev README 与主 README
    status: completed
  - id: cors-startup-config
    content: 新增 application/cors.go 与 cliconfig 的 cors* 键（含 boolFlags 登记），在 main.go 于 webcore.Start 前调用 InitCORS，并补充 config.yaml.sample 示例
    status: completed
  - id: cors-service-middleware
    content: 参考 config_path.go 实现 backend/service/cors_service.go（KV system.cors 持久化+缓存+启动默认兜底+Reset），并新增 backend/middleware/cors.go 全局中间件
    status: completed
    dependencies:
      - cors-startup-config
  - id: cors-handler
    content: 新增 backend/handler/cors.go 查询/保存/重置接口并在 handler/init.go 的 /manager 组注册路由
    status: completed
    dependencies:
      - cors-service-middleware
  - id: cors-frontend-page
    content: 新增前端 API 模块与「跨域设置」页面，接入 router/index.tsx 路由与 menu.tsx 菜单，展示生效来源并支持重置
    status: completed
    dependencies:
      - cors-handler
  - id: dev-proxy
    content: 更新 frontend/management/.env.development 的 VITE_API_PROXY_TARGET 为 http://10.1.33.252:12395
    status: completed
  - id: verify
    content: 使用 [skill:gvt-project-conventions] 执行 go build/vet、前端 typecheck/lint/build 与 gvt hook 检查，确保全部通过且 CORS 默认关闭不改变既有行为
    status: completed
    dependencies:
      - build-script
      - cors-service-middleware
      - cors-handler
      - cors-frontend-page
      - dev-proxy
---

## 产品概述

完善 GoPanel 本地调试链路与后端跨域能力：`docker-compose/dev` 的构建脚本升级为「一条命令跑完全流程」，后端新增可配置的全局跨域开关（启动配置兜底 + 管理后台可覆盖），并让前端 dev 服务器把后端请求转发到 `10.1.33.252:12395` 的后端主机。

## 核心功能

- **一键本地调试**：`docker-compose/dev/build.sh` 串联「前端构建 → 产物复制 → 后端交叉编译 → 构建镜像 → down → up -d」全部步骤；默认使用 PostgreSQL 编排，可通过参数切换 MySQL/MariaDB 或跳过启动，失败即退出并输出清晰步骤日志。
- **后端全局跨域开关**：支持「是否允许跨域」四层优先级配置（命令行 > 环境变量 > config.yaml > 内置默认值），默认关闭，不影响既有响应。
- **后台可覆盖**：管理后台新增「跨域设置」页面，可运行时开启/关闭跨域、配置允许来源、是否允许携带凭证、缓存时长等；设置持久化落库并立即生效，支持一键重置回退到启动配置。
- **生效来源可读**：页面明确展示当前生效来源（后台覆盖 / 启动配置），便于排障。
- **dev 代理指向远程后端**：前端 dev 服务器将 `/api`、`/term`、`/server` 请求转发到 `http://10.1.33.252:12395`。
- **文档同步**：dev 使用流程、环境变量表、配置示例一并更新。

## 技术栈

沿用项目现有技术栈，不引入新依赖：

- 后端：Go 1.26 + webx-top/echo + coscms/webcore + GORM + zap 结构化日志
- 配置：viper（`application/cliconfig_*` 四层优先级：命令行 > 环境变量 > config.yaml > 默认值）
- 持久化：GORM 读写框架表 `nging_kv`（`backend/model/kv.go`）
- 前端：React 19 + Vite 8 + TypeScript + antd 6 + zod
- 编排：Docker Compose（`docker-compose/dev/docker-compose.dev-{postgres,mysql,mariadb}.yml`）

## 实现方案

### 1. build.sh 一站式（POSIX sh）

保持 `cd "$(dirname "$0")/../.."` 的任意目录可调用特性，在现有 3 步后追加第 4/5 步：

- 步骤 1-3（保留并完善）：`npm ci` + `vite build` → 复制 `frontend/management/dist` 到 `frontend/embed/dist` 与 `artifacts/frontend-dist` → `CGO_ENABLED=0 GOOS=linux go build -o artifacts/GoPanel .`
- 步骤 4：`docker compose -f docker-compose/dev/docker-compose.dev-<db>.yml build`（默认 postgres）
- 步骤 5：`docker compose ... down` 后 `up -d`（`down` 失败可忽略，保证重复执行幂等）
- 参数解析：`--db=postgres|mysql|mariadb`（默认 postgres，非法值报错退出）、`--no-build`（跳过镜像构建）、`--no-start`（只构建不启动）、`--clean`（先 down 再 down --volumes）、`-h/--help`
- 关键点：`-f docker-compose/dev/xxx.yml` 的 project dir 取 compose 文件所在目录，故在仓库根执行同样有效；因当前用户已切换者此前确有该文件在 root 下执行的成功案例，无需额外 `cd`。

### 2. 后端 CORS：启动配置兜底（复用 login-lock 范式）

- `application/cliconfig_load.go`：新增键常量 `keyCORS='cors'`、`keyCORSAllowOrigins='cors-allow-origins'`、`keyCORSAllowCredentials='cors-allow-credentials'`、`keyCORSMaxAge='cors-max-age'`，并在 `specs()` 中追加（`Scope: scopeServer`，Env 如 `GOPANEL_CORS` / `GOPANEL_CORS_ALLOW_ORIGINS` / `GOPANEL_CORS_ALLOW_CREDENTIALS` / `GOPANEL_CORS_MAX_AGE`，默认关闭）
- `application/cliconfig_args.go`：把 `keyCORS`、`keyCORSAllowCredentials` 加入 `boolFlags`，避免 `-cors` 被误吞下一个 token
- `application/cliconfig.go`：新增 `registerBool/registerString/registerInt` 注册（只能注册到私有 FlagSet）
- `application/cliconfig_types.go`：新增默认值常量（默认关闭、来源 `*`、凭证 false、max-age 0）
- `application/cors.go` [NEW]：`InitCORS()` 读取 `ParseCLI().Value(...)` 后调用 `service.SetCORSDefaults(...)`；`main.go` 在 `application.InitLoginLock()` 之后、`webcore.Start` 之前调用
- 可选 `config/config.yaml.sample` 增补 `server.cors*` 示例键

### 3. 运行时覆盖：KV 持久化 + 内存缓存（照抄 config_path.go）

- `backend/service/cors_service.go` [NEW]：KV 键 `system.cors`、type `system`、JSON 持久化；`sync.RWMutex` + `cache/loaded`；`load/save/read/Reset*Cache` 结构照搬 `config_path.go`；提供 `SetCORSDefaults`、`EffectiveCORS`（KV 覆盖 > 启动默认）、`CORSSource`（custom/default）、`SaveCORS`、`ResetCORS`；数据库未就绪时回退启动默认，绝不 panic

### 4. 全局中间件（动态生效）

- `backend/middleware/cors.go` [NEW]：`func init(){ route.Use(CORSMiddleware()) }`
- 逐请求读取 `service.EffectiveCORS()`：未开启直接 `h.Handle(c)` 放行；开启则写入跨域响应头
- 采用自实现（约 80 行，镜像 echo `middleware/cors.go` 语义）而非静态 `CORSWithConfig`，原因是配置可在后台运行时变更，必须在请求期动态取值
- 正确处理两类边界：`AllowCredentials=true` 且来源为 `*` 时回显请求 `Origin`（避免浏览器拒绝）、OPTIONS 预检直接返回 204 不进入业务处理器
- 注册顺序注意：`backend/handler/init.go` 已在 `e.Pre` 中剥离 `/api` 前缀，CORS 用 `route.Use` 注册在其后即可；关闭态对现有请求零影响

### 5. 管理接口

- `backend/handler/cors.go` [NEW]：`CORSIndex`(GET `/manager/cors`)、`CORSSave`(POST `/manager/cors`)、`CORSReset`(POST `/manager/cors/reset`)；返回 `{effective, defaults, source}`，校验来源格式与 `*`+凭证冲突并给出中文提示
- `backend/handler/init.go`：在既有 `route.RegisterToGroup('/manager', ...)` 内追加三行路由
- 统一用 `backend/pkg/response`（OK/BadRequest/ServerError）

### 6. 管理后台 UI

- `frontend/management/src/api/manager/cors.ts` [NEW]（`request<T>`）+ `index.ts` 追加 `export *`
- `frontend/management/src/views/manager/Cors.tsx` [NEW]：独立设置页（比并入系统设置大表单更贴合 ip_whitelist 范式），antd `Card + Form + Switch + Select(mode: tags) + InputNumber + Alert + Button`
- `src/router/index.tsx` 增 `const ManagerCors = lazy(...)` 与 `{ path:"manager/cors", element: lazyEl(ManagerCors) }`
- `src/router/menu.tsx` 在 `/manager` 组加入 `{ path:"/manager/cors", title:"跨域设置" }`

### 7. dev 代理

- `frontend/management/.env.development` 改为 `VITE_API_PROXY_TARGET=http://10.1.33.252:12395`（`vite.config.ts` 默认值保持不变，仍可被环境变量覆盖）

### 8. 性能与可靠性

- CORS 判定为纯内存读（RWMutex 读锁），无 DB 查询、无每次请求重建中间件，单请求开销可忽略
- build.sh 全程 `set -e` 失败即退出；`down` 容忍首次无容器；`up -d` 交由 healthcheck 判定就绪
- 不破坏既有行为：CORS 默认关闭；KV 未就绪回退启动默认；未配置时不改变任何响应

## 实现注意事项

- 新增 bool 参数必须同步登记到 `application/cliconfig_args.go` 的 `boolFlags`，否则 `-cors` 会吞掉后续 token 导致参数解析错乱
- `route.Use` 中间件在路由解析之后执行，且会包裹 404 处理器，故预检请求可被正确短路
- 复用既有工具：`service.unixNow()`、`model.KV`、`response.*`、`PageTitle`、`reportError`；不要新增通用工具或抽象
- 保持后端单文件 200±30 行；前端沿用 antd 与既有 `message`/`Card` 交互风格
- 不修改生产镜像与其它编排；仅动 dev 目录与新增能力

## 架构设计

```mermaid
flowchart LR
  A[启动配置: 命令行/环境变量/config.yaml] --> B[application.InitCORS]
  B --> C[service.SetCORSDefaults]
  D[后台跨域设置页] --> E[POST /manager/cors]
  E --> F[(KV system.cors)]
  F --> G[service.EffectiveCORS]
  C --> G
  G --> H[middleware.CORSMiddleware]
  H --> I[逐请求写入跨域响应头]
  G --> J[GET /manager/cors 返回 effective/source]
```

生效优先级：后台 KV 覆盖 > 启动配置默认值 > 内置默认值（关闭）。

## 目录结构

```
GoPanel/
├── main.go                                   # [MODIFY] webcore.Start 前调用 application.InitCORS()
├── README.md                                 # [MODIFY] 环境变量表补充 GOPANEL_CORS* 说明
├── config/
│   └── config.yaml.sample                    # [MODIFY] 补充 server.cors* 注释示例
├── docker-compose/dev/
│   ├── build.sh                              # [MODIFY] 一站式：前端构建→复制→后端编译→镜像构建→down/up；支持 --db/--no-start/--no-build/--clean
│   └── README.md                             # [MODIFY] 使用流程与参数说明同步
├── application/
│   ├── cors.go                               # [NEW] InitCORS()，读取四层配置写入 service.SetCORSDefaults
│   ├── cliconfig_load.go                     # [MODIFY] 新增 cors* 键常量与 specs() 条目
│   ├── cliconfig_args.go                     # [MODIFY] boolFlags 登记 keyCORS/keyCORSAllowCredentials
│   ├── cliconfig.go                          # [MODIFY] register() 注册 cors* 参数
│   └── cliconfig_types.go                    # [MODIFY] 新增 cors 默认值常量
├── backend/
│   ├── service/cors_service.go               # [NEW] KV system.cors 持久化 + 内存缓存 + 启动默认兜底 + Reset
│   ├── middleware/cors.go                    # [NEW] route.Use 全局跨域中间件，逐请求按生效配置写入响应头
│   ├── handler/cors.go                       # [NEW] GET/POST /manager/cors + POST /manager/cors/reset
│   └── handler/init.go                       # [MODIFY] /manager 组内注册三条 CORS 路由
└── frontend/management/
    ├── .env.development                      # [MODIFY] VITE_API_PROXY_TARGET=http://10.1.33.252:12395
    └── src/
        ├── api/manager/cors.ts               # [NEW] 查询/保存/重置跨域设置 API
        ├── api/manager/index.ts              # [MODIFY] barrel 追加 export * from "./cors"
        ├── views/manager/Cors.tsx            # [NEW] 跨域设置页（开关/来源/凭证/缓存时长 + 重置 + 生效来源提示）
        ├── router/index.tsx                  # [MODIFY] 新增 manager/cors 懒加载路由
        └── router/menu.tsx                   # [MODIFY] /manager 组新增「跨域设置」菜单
```

## 关键代码结构

```
// backend/service/cors_service.go
type CORSConfig struct {
    Enabled          bool     `json:"enabled"`
    AllowOrigins     []string `json:"allow_origins"`
    AllowMethods     []string `json:"allow_methods"`
    AllowHeaders     []string `json:"allow_headers"`
    AllowCredentials bool     `json:"allow_credentials"`
    ExposeHeaders    []string `json:"expose_headers"`
    MaxAge           int      `json:"max_age"`
}

func SetCORSDefaults(cfg CORSConfig)      // 启动配置兜底（main 启动前写入）
func EffectiveCORS() CORSConfig           // KV 覆盖 > 启动默认
func CORSSource() string                  // custom / default
func SaveCORS(cfg CORSConfig) error       // 写入 KV 并刷新缓存
func ResetCORS() error                    // 删除覆盖，回退启动默认

// backend/middleware/cors.go
func CORSMiddleware() echo.MiddlewareFunc // route.Use 注册，逐请求判定
```

## 设计风格

沿用管理后台既有 antd 6 视觉体系（与 `IpWhitelist`/`Settings` 一致），保持极简、克制、信息清晰的运维后台风格，不引入新设计语言。新增「跨域设置」独立页面，采用卡片式分区布局。

## 页面设计（跨域设置 /manager/cors）

- 顶部导航：既有 AppLayout 顶栏 + 侧边「设置 → 跨域设置」高亮，页首 `PageTitle` 显示「跨域设置」。
- 状态提示块（Alert）：展示当前生效来源（后台覆盖 / 启动配置）与是否启用，启用为 success 主题、关闭为 info 主题；`AllowCredentials` 与来源 `*` 冲突时以 warning 提示「浏览器将拒绝携带凭证的跨源请求」。
- 配置表单卡片（Card + Form，labelCol 4 / wrapperCol 14）：
- 「允许跨域」Switch（关闭时其余项禁用并置灰）
- 「允许来源」Select mode=tags（可输入域名，默认 `*`，带占位说明「* 表示允许任意来源」）
- 「允许携带凭证」Switch（开启时若来源含 `*` 给出即时警示）
- 「预检缓存时长(秒)」InputNumber（min 0）
- 操作区：主按钮「保存」（primary + loading）、次按钮「重置为启动配置」（Popconfirm 二次确认）。
- 提交后 `message.success` 反馈，并重新拉取展示最新生效配置。
- 响应式：沿用 antd Grid，窄屏表单项自动撑满宽度；沿用既有暗色/亮色主题变量，无需自定义色板。

## Agent Extensions

### Skill

- **gvt-project-conventions**
- Purpose: 提供 gvt-project 的分层架构、编码规范与 gvt 工具链用法，确保新增 backend service/middleware/handler 与前端页面严格遵循项目既有约定。
- Expected outcome: 变更符合项目目录分层与文件行数规范，`gvt hook -t` 的 format/lint/typecheck/build 六项检查全部通过。