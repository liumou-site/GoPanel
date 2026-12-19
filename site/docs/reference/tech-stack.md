# 技术栈

> 版本按 2026-12-19 仓库实际依赖核对：前端取自 `frontend/management/package.json` 与 `pnpm-lock.yaml`，后端取自 `go.mod`，官网取自 `site/package.json`。

## 前端（`frontend/management/`）

React 19 单页应用。

| 类别 | 技术 | 版本 |
|------|------|------|
| 框架 | React / React DOM | 19.3 |
| 构建工具 | Vite | 8.4 |
| 语言 | TypeScript | 7.0 |
| UI 组件库 | antd | 6.7 |
| 图标 | @ant-design/icons | 6.3 |
| 路由 | react-router-dom | 7.18 |
| HTTP 客户端 | axios | 1.22 |
| 图表 | echarts | 6.1 |
| 终端 | @xterm/xterm · @xterm/addon-fit | 6.0 · 0.11 |
| 代码编辑器 | CodeMirror（@codemirror/*） | 6 |
| 远程桌面 | @hobbyfarm-org/guacamole-common-js | 1.6 |
| 日期处理 | dayjs | 1.11 |
| 进度条 | nprogress | 0.2 |
| 数据校验 | zod | 4.6 |
| 加密 | sm-crypto | 0.5 |
| YAML | yaml | 2.9 |
| Lint / 格式化 | oxlint · prettier | 1.97 · 3.10 |

## 后端（根 `main.go`、`internal/`）

Go 单一二进制，依赖版本取自 `go.mod`。

| 类别 | 技术 | 版本 |
|------|------|------|
| 语言 | Go（`go.mod` 工具链指令） | 1.27.5 |
| 入口 | 面板：仓库根 `main.go`（`go build -o GoPanel .`，编排在 `internal/app`）；统计端：`cmd/statistics`（`go build -o GoPanel-statistics ./cmd/statistics`，编排在 `internal/statisticsapp`） | — |
| Web 框架 | gin | 1.12 |
| 配置 / 日志 | viper / zap | 1.21 / 1.28 |
| ORM | GORM | 1.31 |
| 数据库驱动 | glebarez/sqlite（纯 Go SQLite） | 1.11 |
| API 文档 | swaggo/swag（OpenAPI 注解，构建时生成 `docs/swagger.json`，面板未内嵌 UI） | 1.16 |
| 证书签发 | mholt/acmez/v3（ACME DNS-01） · caddyserver/certmagic | 3.1 · 0.25 |
| 容器 | moby client（Docker Engine API，api / client） | 1.57 / 0.6 |
| SSH / 终端 | golang.org/x/crypto · creack/pty · gorilla/websocket | 0.60 · 1.1 · 1.5 |
| SSH 守护 | ssh-guardian | 1.5.10 |
| 数据库兼容 | SQLite（默认，纯 Go 驱动）/ MySQL 5.7+ / MariaDB / PostgreSQL 18+ | — |
| 模块路径 | `cnb.cool/liumou178/GoPanel` | — |
| 代码质量 | gvt 钩子（格式化 / 行数 / lint / 类型 / 构建） | — |

## 架构分层

后端业务代码按四层组织：

```text
handler → service → repository → model
```

- `handler` 只负责参数绑定与响应
- `service` 编排业务逻辑与仓储
- `repository` 是唯一查询层
- `model` 统一存放数据结构定义

## 官网与文档

| 类别 | 技术 |
|------|------|
| 站点框架 | React 19.3 + Vite 8.4 + TypeScript 7.0（落地页与文档同站） |
| 目录 | `site/`（文档正文 `site/docs/`，目录配置 `site/src/data/docs.ts`） |
| 部署 | `.cnb/site.yml` 在 `master` push 且命中 `site/**` 时构建并发布到 EdgeOne Pages |
| 图标与配色 | `brand/`（SVG 源 + 取色表，`python3 brand/export.py` 重新导出位图） |

## 交付形态

面板**只以二进制交付**（宿主机安装，`scripts/install.sh` 一键安装）：

| 形态 | 产物 |
|------|------|
| 二进制 | `GoPanel-linux-{amd64,arm64}.tar.gz`（仅面板；统计端不产出二进制发布），包内同名裸二进制，前端经 `go:embed` 嵌入 |
| 容器镜像 | 仅统计端：`docker.cnb.cool/liumou178/gopanel`，标签 `statistics-latest` / `statistics-dev` / `statistics-<版本>`（linux/arm64）；客户端只发二进制，不构建 Docker |

> 2026-09-30 曾移除 Docker 镜像制作，2026-11-14 已恢复 docker 制品交付
> （`Dockerfile.statistics` + `scripts/cnb/docker-build-push.sh`）；
> 2026-11-17 起只构建 linux/arm64、直接 `docker build`（不再使用 buildx），
> 统计端只发镜像、不发二进制；六套数据库编排见仓库 `docker-compose/` 目录。

## 相关

- [项目介绍](/guide/introduction)
- [与原项目的差异](/guide/difference)
- [从源码构建](/deploy/build)