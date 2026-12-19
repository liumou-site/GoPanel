# 从源码构建

> **两个独立入口，各对应一个二进制**：
>
> | 入口 | 构建命令 |
> |------|----------|
> | 面板 / 客户端（仓库根 `main.go`） | `go build -o GoPanel .` |
> | 统计端（`cmd/statistics`） | `go build -o GoPanel-statistics ./cmd/statistics` |
>
> 面板启动编排在 `internal/app`，统计端在 `internal/statisticsapp`；
> 统计端只提供公共统计页 + `/api/statistics/*`，监听 12396。

## 环境要求

| 工具 | 版本 | 说明 |
|------|------|------|
| Go | ≥ 1.27.5 | 与 `go.mod` 的 `go` 指令一致 |
| Node.js | ≥ 22 | 构建前端 SPA；只构建后端时可不装 |
| pnpm | ≥ 12 | 前端依赖安装与构建，锁文件为 `pnpm-lock.yaml` |

国内网络建议先设模块代理：

```bash
go env -w GOPROXY=https://goproxy.cn,direct
```

## 最短路径（三行）

```bash
git clone https://cnb.cool/liumou178/GoPanel.git
cd GoPanel

# 1. 构建前端（管理端产物 frontend/management/dist —— go:embed 的目标，无需复制）
cd frontend/management && pnpm install --frozen-lockfile && pnpm run build && cd ../..
# 统计端另需 frontend/statistics/dist 同样构建（它的入口单独嵌入该目录）

# 2. 构建面板（前端产物被 go:embed 原地打进二进制）
go build -o GoPanel .
```

跑起来：

```bash
./GoPanel              # 默认监听 12395（主配置 /etc/gopanel/config.toml，缺失则自动生成默认模板）
./GoPanel -version     # 只看版本号
./GoPanel -h           # 看全部参数
```

浏览器打开 <https://localhost:12395/>（HTTPS 默认开启，证书为自建 CA、浏览器提示
不受信任属预期；写 `tls_enable = false` 可切回 HTTP），未初始化时会直接跳转安装向导。

## embed 在哪、为什么不用复制

前端不是外挂目录，而是编译期**嵌进二进制**的：

```go
// frontend/embed.go
//go:embed all:management/dist
var distFS embed.FS
```

关键点：`go:embed` 的路径是**相对本包目录**的，而本包就在 `frontend/` 下，
vite 的输出恰好也在 `frontend/management/dist` —— 于是**嵌入目录 = 构建产物目录**，
一条相对路径就够，`pnpm run build` 之后直接编译，中间**不需要任何复制动作**。

```text
frontend/
├── embed.go            //go:embed all:management/dist
└── management/dist/    ← pnpm run build 的原始输出（真实产物不入库）
```

干净的 git 检出任然能 `go build`：`.gitignore` 只放行一个占位 `index.html`
（`/frontend/management/dist/*` + `!/frontend/management/dist/index.html`），
保证 `//go:embed` 在目录为空时不会以
`pattern all:management/dist: no matching files found` 报错。

> 注意：嵌入的是**你构建时那一刻**的 dist。先 `go build` 再改前端，二进制里仍是旧页面 ——
> 改了前端记得重新编译。

### 读取规则：磁盘优先、embed 兜底

- **发布形态**：产物已嵌在二进制里，运行时不需要任何外挂文件
- **本机源码运行**：进程还能从磁盘 `frontend/management/dist` 读到刚构建的产物，
  改完前端不必重编译后端（`internal/server.WithAssetsDir`，目录不存在则自动跳过）

### 为什么 embed 不放在根包

`go:embed` 只能嵌入**本包目录及其子目录**，不允许 `..`。`internal/server` 需要导入
SPA 处理器，若它反向导入根包就构成 `import cycle`。所以：

- 嵌入放在 `frontend/embed.go`（只依赖 `embed` / `io/fs`，**零第三方依赖**）
- HTTP 处理器放在 `internal/handler/frontend`（只依赖 gin）
- 仓库根 `main.go` 调用 `frontend.Assets()` 后
  经 `server.WithAssets(...)` 注入

三方互不反向依赖，既无 `../`、也无循环。

## 数据库支持与构建标签

后端自带 GORM，四个数据库**默认全部可用**，无需额外标签：

`mysql` / `mariadb` / `postgres` / `sqlite`

SQLite 走纯 Go 驱动（`github.com/glebarez/sqlite`，不依赖 CGO），
所以 `CGO_ENABLED=0` 也能开箱用 SQLite。

> 只做本地调试时，可以完全不装数据库：

```bash
GOPANEL_DB_TYPE=sqlite GOPANEL_DB_DATABASE=config/gopanel.db ./GoPanel
```

> 官方发布构建与源码构建口径一致，都不带任何构建 tag
> （原默认的 `-tags db_sqlite` 是历史遗留的空开关，已于 2026-10-03 移除）。

## 交叉编译 / 自己出发布包

发布产物命名与安装脚本约定一致：`GoPanel-linux-<arch>`（32 位 ARM 已于 2026-11-14 下线：依赖链 eino→bytedance/sonic 不支持 32 位架构），
官方发布时再打成同名的 `.tar.gz` 压缩包。

```bash
# amd64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -ldflags "-s -w" -o GoPanel-linux-amd64 .

# arm64
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -ldflags "-s -w" -o GoPanel-linux-arm64 .

```

想让「面板里的版本号 / 检查更新」显示正确，可以在构建期注入：

```bash
go build -o GoPanel . \
  -ldflags "-X cnb.cool/liumou178/GoPanel/internal/bootstrap.build.Version=v1.0.0 \
            -X cnb.cool/liumou178/GoPanel/internal/bootstrap.build.Commit=$(git rev-parse --short HEAD) \
            -X cnb.cool/liumou178/GoPanel/internal/bootstrap.build.BuildTime=$(TZ=Asia/Shanghai date +%Y-%m-%dT%H:%M:%S+08:00)"
```

> 运行期还可用 `GOPANEL_VERSION` / `GOPANEL_COMMIT` / `GOPANEL_BUILD_TIME` 覆盖（环境变量优先）。

## 注意事项

- **不要提交前端产物**：`frontend/management/dist/*`（仅 `index.html` 占位入库）
  （除占位 `index.html`）都在 `.gitignore` 里
- **`go build` 请带 `-o`**：裸跑 `go build` / `go build ./...` 会在仓库根留下一个
  150MB+ 的无扩展名二进制，被 gvt 提交钩子的「无扩展名二进制」检查拦下
- 只改后端、图快可以先跳过前端：沿用仓库里已有的 `frontend/management/dist` 产物直接编译
- 前端构建报错时，先确认 Node 版本够新（`node -v`），依赖用 `pnpm install --frozen-lockfile` 而非随手 `pnpm install`

## 可选：用脚本一条命令跑通

仓库自带构建脚本，把「前端构建 → 交叉编译」串起来：

```bash
bash scripts/cnb/dev-binary-build.sh    # 交叉编译出 GoPanel 二进制
```

产物落在 `dist/`（`GoPanel` 二进制，压缩为 `.tar.gz` + `SHA256SUMS`）。

## 前端开发模式

```bash
cd frontend/management
pnpm install --frozen-lockfile
pnpm run dev        # http://localhost:3003
```

开发服务器把 `/api`、`/captcha`、`/term`、`/server` 代理到后端，
目标地址由 `frontend/management/.env.development` 的 `VITE_API_PROXY_TARGET` 控制
（默认 `http://localhost:12395`）。

质量检查：

```bash
pnpm run typecheck  # tsc --noEmit
pnpm run lint       # oxlint --max-warnings 0
pnpm run format     # prettier --write
```

## 官网与文档站

官网与文档源码在 `site/`（React + Vite 单页，文档正文在 `site/docs/`）：

```bash
cd site
pnpm install
pnpm run dev      # 本地预览（http://localhost:4173）
pnpm run build    # 类型检查 + 构建到 dist/
```

`master` push 且命中 `site/**` 时由 `.cnb/site.yml` 自动发布到 EdgeOne Pages。

## 相关

- [开发指引](/developer)
- [参与贡献](/contributing)
- [技术栈](/reference/tech-stack)
