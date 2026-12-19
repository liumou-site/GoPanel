# 开发指引

> 本页是官网精简版，完整内容见仓库文档
> [`docs/developer.md`](https://cnb.cool/liumou178/GoPanel/-/blob/master/docs/developer.md)。

## 目录结构

| 目录 | 内容 |
|------|------|
| `./` | 面板入口薄壳（`go build -o GoPanel .`），转发到 `internal/app` |
| `cmd/statistics/` | 统计端独立入口（`go build -o GoPanel-statistics ./cmd/statistics`），编排在 `internal/statisticsapp` |
| `internal/` | 后端业务代码（handler / service / repository / model 分层） |
| `internal/app/` | 面板启动编排：参数解析、配置加载、库迁移、服务启动 |
| `internal/statisticsapp/` | 统计端启动编排：配置加载、库迁移、公共统计页 + `/api/statistics/*` |
| `internal/bootstrap/` | 版本号与构建信息注入 |
| `frontend/management/` | 管理后台 React SPA（`pnpm run build` 的输出即 go:embed 目标） |
| `frontend/embed.go` | `//go:embed all:management/dist` 原地嵌入 SPA 产物（不用 `../`，无复制） |
| `internal/handler/frontend/` | SPA 静态文件 gin 处理器（只依赖 gin，资源由入口注入） |
| `site/` | 官网与文档（React + Vite 单页，文档源在 `site/docs/`） |
| `config/` | 配置示例、i18n、预升级 SQL |
| `scripts/` | 安装脚本、CI 脚本、自检脚本 |
| `docs/` | 仓库内开发文档与 Swagger 定义 |

## 后端开发环境

需要 Go ≥ 1.27.5。

程序有两个独立入口，各自对应一个二进制：

```bash
export GOPROXY=https://goproxy.cn,direct

go build -o GoPanel .                            # 面板（仓库根 main.go）
go build -o GoPanel-statistics ./cmd/statistics  # 统计端（公共统计页 + 统计接口）
go vet ./...                                     # 静态检查
go test ./...                                    # 单元测试
```

> ⚠️ `go build` 请带 `-o`：裸跑 `go build` / `go build ./...` 会在根目录留下一个
> 150MB+ 的无扩展名二进制，被 gvt 钩子的「无扩展名二进制」检查拦下。
>
> 前端产物目录 `frontend/management/dist` 就是 `go:embed` 的目标
> （`frontend/embed.go`），`pnpm run build` 之后**无需任何复制**即可编译嵌入；
> 干净检出下该目录只有一个占位 `index.html`，保证 `go build` 不会失败。
> 完整步骤见 [从源码构建](/deploy/build)。

### 分层约定

```text
handler → service → repository → model
```

- 数据结构统一在 `internal/model` 定义
- `repository` 是唯一查询层，分页在 repo 内完成
- `service` 编排顺序与容错，`handler` 只做参数与响应

### 代码质量

提交前跑 `gvt hook -t`（暂存文件）/ `gvt hook -a`（全量）：

- 格式化、行数限制（单文件警告 250 / 限制 300）、lint、类型、构建

## 前端开发环境

需要 Node.js ≥ 22。

```bash
cd frontend/management
pnpm install --frozen-lockfile       # 按锁文件精确安装，可复现
pnpm run dev        # http://localhost:3003
pnpm run typecheck  # tsc --noEmit
pnpm run lint       # oxlint --max-warnings 0
pnpm run build      # 产物 dist/ —— 就是 frontend/embed.go 的 go:embed 目标，无需复制
```

开发服务器把 `/api`、`/captcha`、`/term`、`/server` 代理到后端，
目标由 `.env.development` 的 `VITE_API_PROXY_TARGET` 控制（默认 `http://localhost:12395`）。

## 官网 / 文档开发

```bash
cd site
pnpm install
pnpm run dev      # 本地预览（http://localhost:4173）
pnpm run build    # 类型检查 + 构建到 dist/
```

文档正文放在 `site/docs/*.md`，目录与顺序在 `site/src/data/docs.ts`；
文档链接使用 `#/docs/...` hash 路由，静态托管无需服务端 rewrite。
`master` push 且命中 `site/**` 时由 `.cnb/site.yml` 自动构建并发布到 EdgeOne Pages。

## 相关

- [从源码构建](/deploy/build)
- [技术栈](/reference/tech-stack)
- [参与贡献](/contributing)
