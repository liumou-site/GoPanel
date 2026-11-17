# 开发说明

本软件项目不仅仅实现了一些网站服务工具，本身还是一个具有很好扩展性的通用网站后台管理系统，通过本项目，您可以很轻松的构建一个全新的网站项目，省去从头构建项目的麻烦，减少重复性劳动。

## Ⅰ、模块说明

当您基于本项目来构建新软件的时候，您可以根据需要来选用本系统的网站服务工具：
```go
import (
	"github.com/coscms/webcore/library/module"

	// module
	"cnb.cool/liumou178/GoPanel/application/handler/cloud"
	"cnb.cool/liumou178/GoPanel/application/handler/task"
	"github.com/nging-plugins/caddymanager"
	"github.com/nging-plugins/collector"
	"github.com/nging-plugins/dbmanager"
	"github.com/nging-plugins/ddnsmanager"
	"github.com/nging-plugins/dlmanager"
	"github.com/nging-plugins/frpmanager"
	"github.com/nging-plugins/ftpmanager"
	"github.com/nging-plugins/servermanager"
	"github.com/nging-plugins/sshmanager"
)
```
并注册功能模块
```go
func main(){
    initModule()
}

func initModule() {
	module.Register(
		&caddymanager.Module,
		&servermanager.Module,
		&ftpmanager.Module,
		&collector.Module,
		&task.Module,
		&dlmanager.Module,
		&cloud.Module,
		&dbmanager.Module,
		&frpmanager.Module,
		&sshmanager.Module,
		&ddnsmanager.Module,
	)
}
```

## Ⅱ、源码构建与本地启动

> **两个独立入口**：
> - 面板 / 客户端：仓库根 `main.go`（`go build -o GoPanel .`），启动编排在 `internal/app`；
> - 统计端：`cmd/statistics`（`go build -o GoPanel-statistics ./cmd/statistics`），
>   启动编排在 `internal/statisticsapp`（公共统计页 + `/api/statistics/*`）。

### 环境

| 工具 | 版本 |
|------|------|
| Go | ≥ 1.26（与 `go.mod` 的 `go` 指令一致） |
| Node.js | ≥ 22（只编后端可跳过） |

```bash
go env -w GOPROXY=https://goproxy.cn,direct   # 国内网络
```

### 构建步骤

```bash
# 1. 前端构建（产物直接落在 go:embed 目标目录 frontend/management/dist，无复制）
cd frontend/management && pnpm install --frozen-lockfile && pnpm run build && cd ../..

# 2. 编译后端（SPA 经 go:embed 打进二进制，随二进制一起发布）
go build -o GoPanel .        # 面板入口（仓库根 main.go）
go build -o GoPanel-statistics ./cmd/statistics   # 统计端独立入口

# 3. 运行（默认监听 12395）
./GoPanel
```

浏览器访问 <http://localhost:12395/>：未完成初始化时根路径**直接跳安装向导**，
装完用管理员账号登录（不再有 `/setup` 独立端口，端口也不是 8080）。

### 常用命令

```bash
go build -o GoPanel .     # 构建面板（根包入口）
go build -o GoPanel-statistics ./cmd/statistics  # 构建统计端独立入口
go vet ./...                        # 静态检查
go test ./...                       # 单元测试
gvt hook -t                         # 提交前质量门禁（暂存文件）/ -a 全量
```

### 前端开发模式

```bash
cd frontend/management
pnpm install --frozen-lockfile
pnpm run dev        # http://localhost:3003，/api /captcha /term /server 代理到后端
```

代理目标由 `frontend/management/.env.development` 的 `VITE_API_PROXY_TARGET` 控制。

### 一键脚本（可选）

```bash
sh scripts/cnb/dev-binary-build.sh       # 前端构建 → 交叉编译出 GoPanel 二进制（见 scripts/cnb/dev-binary-build.sh）
```

### 数据库与构建标签

`sqlite` / `mysql` / `mariadb` / `postgres` 四种数据库**默认均可用**，
其中 **`sqlite` 是默认类型**（`config.DefaultDBType`）：未配置 `db.type` / `DB_TYPE` /
`GOPANEL_DB_TYPE` 时按 SQLite 启动，数据文件默认 `data/gopanel.db`，
本地开发与宿主机部署零前置条件。

SQLite 走纯 Go 驱动（`github.com/glebarez/sqlite`，不依赖 CGO），
源码构建**不需要任何构建 tag**（全仓 grep 不到 `//go:build db_sqlite`）；
CI 二进制构建原先默认带 `-tags db_sqlite`，该空开关已于 2026-10-03 移除
（ISSUE #3：它换不来任何构建差异，却让「依赖预取」与「编译」的模块图不一致）。

### 完整文档

- 官网「从源码构建」：<https://docs.gopanel.liumou.site/deploy/build>
- 版本注入符号：`-X cnb.cool/liumou178/GoPanel/internal/bootstrap.build.Version`

## 用户与注册约定

本项目**只保留「管理员创建用户」这一条账号来源**，请勿引入自助注册能力：

- 后端不提供 `/register` 路由与处理器（原 `application/handler/index/index.go` 的 `Register` 已删除）
- 前端不提供 `/register` 页面与登录页注册入口（原 `frontend/management/src/views/Register` 已删除）
- 邀请码（`nging_code_invitation`）相关的后台接口、菜单与权限项已下线
  （表名 `nging_*` 为框架 webcore 的既定约定，与程序名无关，保持不变）
- 新增账号的唯一入口是 `POST /manager/user_edit`（不传 `id` 即新增，前端「设置 → 用户管理 → 添加用户」）；`POST /manager/user_add` 保留为历史兼容路由，行为与前者一致

涉及安全入口与白名单的路径清单已同步去掉 `/register`（见 `backend/service/safe_entry.go`、
`backend/middleware/ip_whitelist.go`），如需恢复注册功能，需要同时在这两处白名单中加回。

## 配置文件格式（本地配置同步）

`backend/service` 的配置同步模块支持三种配置文件格式，按内容特征自动识别
（`DetectConfigFormat`），也可通过 `ParseConfig(format, content)` 显式指定：

| 格式 | 常量 | 识别特征 | 关键语法 |
|------|------|----------|----------|
| nginx | `FormatNginx` | `server`/`location`/`proxy_pass` 等指令 | `upstream` 组、`location` 嵌套、`proxy_pass` 无 scheme |
| caddy1 | `FormatCaddy1` | `proxy / ` 开头的指令 | `proxy` 指令、全局选项块、端口地址 `:8080` |
| caddy2 | `FormatCaddy2` | `reverse_proxy`/`handle_path`/`{$VAR}` | 环境变量默认值、`handle`/`handle_path` 路径、route 嵌套 |

解析结果统一为 `[]caddySite`（域名 + 路径 + 上游地址列表），供
`ConfigSyncService.ScanLocal / ImportFromLocal` 增量导入数据库使用。

约定与注意点：

- 站点名 = 域名（+ 非根路径），用于导入判重；无域名站点回退为监听端口（如 `:8080`）
- 单个 caddy2 route 匹配多个域名（`a.com, b.com`）时按域名拆成多个站点
- nginx `upstream` 组会展开为多个上游节点；`server ... backup` 排在主节点之后
- `proxy_pass` 目标含变量（如 `$host`）时无法静态解析，按字面保留
- 目录中被同步的文件需满足命名约定：`Caddyfile`、`*.caddyfile`、`*.caddy`、`*.conf`

对应的单元测试：`backend/service/config_format_test.go`（格式识别）、
`nginxfile_test.go`、`caddyfile_v1_test.go`、`caddyfile_v2_test.go`（各格式场景）、
`config_import_test.go`（导入落库与增量语义）。

## 服务路径解析（配置目录 / 站点目录）

`backend/service/config_path.go` 统一解析 nginx / caddy 的配置目录与站点(html)目录，
取值优先级：**自定义配置 > 自动探测（存在即采用） > 内置默认值**。

- 自定义配置落库 `nging_kv`（键 `system.config_path`，与安全入口同一机制），
  内存缓存避免每次请求查库
- 自动探测候选由 `AutoDetectCandidates(serverKind, pathKind)` 给出，`DetectPath`
  返回首个真实存在的候选；全部不存在时回退 `defaultPaths()`，保证首次部署可用
- `EffectivePaths()` 返回全部生效路径、来源与候选清单，供接口与同步流程使用
- `EffectiveConfigDir(kind, fileName)` 解析一份配置文件应写入的目录：
  `kind` 为 nginx/caddy 时取该服务的生效配置目录，未给出时按文件名归
  （`*.conf` → nginx，其余 → caddy）
- `LocalConfigDir()` 是「面板托管的同步目录」：自定义了 caddy 配置目录时以其为准，
  否则回退 `data/caddy`（不会被系统 caddy 安装目录污染）

对应的单元测试：`backend/service/config_path_test.go`（优先级、探测、重置、分类、
同步目标过滤、按类型导入导出）与 `backend/handler/config_path_test.go`（接口信封与
参数校验）。

## 注意事项
1. **不要在仓库根目录 `go build`**：根目录没有 `.go` 文件（会报
   `no Go files in .../GoPanel`）；`go build ./...` 还会生成一个 150MB+ 的
   无扩展名二进制，被 gvt 钩子的「无扩展名二进制」检查拦截。请用
   `go build -o GoPanel ./.`，并及时清理产物（`/GoPanel` 已在 .gitignore）

2. 为了便于 CSS 代码清理工具准确运行，在 JS/CSS 中写类名时确保完整，不要拆开来写

  	例如：
  	```js
  	className={`wd-${size} text-primary`}
  	```
  	应该写为
  	```js
  	className={size ? "wd-100 text-primary" : "wd-200 text-primary"}
  	```

3. SQLite 支持

	SQLite **开箱可用**：`internal/store` 直接引用纯 Go 驱动
	`github.com/glebarez/sqlite`（无 CGO，`CGO_ENABLED=0` 亦可）。
	源码构建不需要任何 tag：

	```bash
	go build -o GoPanel ./.
	```

	CI 二进制构建（`scripts/cnb/build-binaries.sh`）与源码构建口径一致，
	不带任何构建 tag（原默认的 `db_sqlite` 是空开关，已于 2026-10-03 移除）。

## 前端架构（React SPA）

本项目已**彻底移除服务端 HTML 模板渲染**，后端只提供 JSON 接口：

* 前端源码：`frontend/management/`（React 19 + Ant Design + React Router，hash 模式）
* 构建产物：`frontend/management/dist/`（vite 默认输出），由 `frontend/embed.go`
  的 `//go:embed all:management/dist` **原地嵌入**后端二进制（无中间复制），
  再由 `internal/handler/frontend` 的 `New()` 统一提供静态文件与 SPA 路由回退
* 视图适配层：`backend/pkg/view` —— 历史 handler 的 `ctx.Render` / `ctx.Redirect`
  语义统一映射为 JSON：
  - 列表/详情/表单页 → `{code,message,data:{...ctx.Stored(), form}}`
  - 写操作成功 → `{code,message,data:{reload:true, url}}`
  - 页面跳转 → `{code,message,data:{redirect:url}}`（JSON 请求）/ 真实 302（浏览器）
* 响应规范：`backend/pkg/response`（统一信封 code/message/data/timestamp/request_id）
* 浏览器直接访问后台旧路径（如 `/task/index`）时由 404 兜底处理返回 SPA 入口，
  交由前端路由接管，不再返回裸 JSON

### 图标与配色

品牌资源（图标 SVG 源 + 取色表）集中在仓库根 `brand/`，是站点与管理台的**唯一来源**：

* 改图标只改 `brand/gopanel-icon.svg`（完整版，≥128px）与 `brand/gopanel-icon-small.svg`
  （简化版，favicon 档位），然后跑 `python3 brand/export.py` 重新导出全部位图
* 管理台静态资源在 `frontend/management/public/`（`logo.png` / `favicon.ico` /
  `favicon-512.png`），由 vite 复制进 dist，**不要手改**
* 官网 `frontend/vitepress/public/` 放 `logo.png` 与矢量 `logo.svg`（favicon），
  同样由导出脚本产出
* 图标在界面上的落点：管理台登录页与顶栏品牌位（`frontend/management/src/`）、
  官网 favicon 与 hero（`.vitepress/config.mts` 的 `head`、`index.md` 的 hero）

## 前端 JS 库文档

### 官方库文档
* [JQuery 3.5.1 文档](https://api.jquery.com/)
* [Bootstrap 3.4.1 文档](https://getbootstrap.com/docs/3.4/getting-started/)
* [Select2 4.0.13 文档](https://select2.org/)
* [Typeahead.js 0.11.1 文档](https://github.com/twitter/typeahead.js/blob/master/doc/jquery_typeahead.md)
* [Gritter 1.7.0 文档](https://github.com/jboesch/Gritter/blob/master/README.md)
* [NProgress 0.2.0 文档](https://ricostacruz.com/nprogress/)
* [daterangepicker 2.1.25 文档](https://www.daterangepicker.com/)
* [NanoScroller 0.9.1 文档](https://jamesflorentino.github.io/nanoScrollerJS/)

### 自定义 JS 库文档

* [general.js 文档](developer/general.js.md)
* [editor.js 文档](developer/editor.js.md)
* [modal.js 文档](developer/modal.js.md)
