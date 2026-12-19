# 安装统计服务

统计端（`statistics.gopanel.liumou.site`）收集各实例的安装 / 升级 / 应用清单数据，
对外只有一个**公共统计页**和一组只读接口 —— 它没有管理员账号，也不需要登录。

## 一眼看懂

- 面板默认开启**数据共享**：只上报版本号、更新通道、系统 / 架构、发行包与已安装应用清单；
  不采集站点域名、访问日志、配置内容或任何业务数据。
- 管理员可在「系统设置 → 数据共享」随时关闭；关闭后立即停发（已上报的聚合数据不会因此删除）。
- 商店页可以按「安装次数」排序，数据来自统计端（未接统计端时静默回退按名称排序）。
- 统计端与面板是**两个入口、两个二进制**：面板负责上报，统计端
  （`cmd/statistics` → `GoPanel-statistics`）只负责接收与展示。

## 部署形态

### 面板：参与数据共享（默认）

```toml
[statistics]
share = true           # 参与数据共享（默认开启，可在网页端关闭）
remote_url = "https://statistics.gopanel.liumou.site"
```

面板进程**不监听统计端口**，也不对外提供统计页。

### 统计端：独立入口

统计端不在面板入口里运行，而是独立的 `GoPanel-statistics`：

```bash
# 源码构建（本地调试用）
go build -o GoPanel-statistics ./cmd/statistics
./GoPanel-statistics            # 默认读 /etc/gopanel/config.toml，缺失时由环境变量驱动
```

发布形态：统计端**不产出二进制发布**，只提供独立 Docker 镜像
`docker.cnb.cool/liumou178/gopanel:statistics-latest`（默认入口
`/app/GoPanel-statistics`，只监听 12396）。统计端使用本仓库的容器制品库
`docker.cnb.cool/liumou178/gopanel`，以 `statistics-` 前缀 tag 区分；
客户端只发二进制，不构建 Docker 镜像。

镜像由仓库根的 `Dockerfile.statistics` **多阶段从源码构建**：统计站前端
（pnpm + vite）与统计端 Go 二进制都在镜像内完成，构建机不需要预先编译
`GoPanel-statistics-linux-arm64`；pnpm store、Go 模块与编译缓存走 BuildKit
缓存挂载，重复构建不会每次重下依赖（不进入最终镜像层）。

镜像**以普通用户运行**（`USER gopanel`，uid/gid 默认 1000，基础镜像来自组织制品库
`docker.cnb.cool/liumou_site/docker/alpine:latest`）：不需要任何特权，也就没有 root 身份。
因此部署时 bind mount 的宿主机目录属主必须与运行身份一致（`chown -R 1000:1000`），
否则 SQLite 建库等数据写入会失败；日志目录会先做真实写权限探测并自动回退，
仍不可写时输出「日志链路降级」告警，不因日志问题中断统计服务。
uid 不同时用 `GOPANEL_UID` / `GOPANEL_GID` 覆盖，详见 `docker-compose/README.md`
「非 root 运行与目录属主」。

统计端仍使用与面板相同的配置结构，只需要数据库和统计端口：

```toml
[db]
type = "sqlite"        # 或 mysql / mariadb / postgres
file = "data/gopanel.db"

[statistics]
port = 12396           # 统计端监听端口
cnb_repo = "liumou178/GoPanel"      # 统计页展示收藏 / Fork 的 CNB 仓库（owner/repo）
github_repo = "liumou-site/GoPanel" # 统计页展示收藏 / Fork 的 GitHub 仓库（owner/repo）
```

环境变量（优先于配置文件，统计端口仅统计端入口使用）：

| 变量 | 含义 | 缺省 |
| --- | --- | --- |
| `GOPANEL_STATISTICS_PORT` | 统计端监听端口 | `12396` |
| `GOPANEL_STATISTICS_SHARE` | 数据共享总开关（面板侧） | `true` |
| `GOPANEL_STATISTICS_REMOTE_URL` | 上报目标统计端地址（面板侧） | 官方地址 |
| `GOPANEL_STATISTICS_CNB_REPO` | 统计页展示的 CNB 仓库（owner/repo） | `liumou178/GoPanel` |
| `GOPANEL_STATISTICS_GITHUB_REPO` | 统计页展示的 GitHub 仓库（owner/repo） | `liumou-site/GoPanel` |

> 统计端启动时会建库迁移（`stat_installation` / `stat_app_install` / `stat_notice` /
> `stat_repo_metric`），所以 `db.*` 配置对它同样生效。`docker-compose/` 目录提供了 MySQL、MariaDB、
> PostgreSQL、SQLite、TiDB 与外部数据库六套现成编排。

### 启动验证与日志

统计端**每一步都写日志**，容器里排障不用猜，按四类输出定位：

| 想确认的事 | 看什么 |
| --- | --- |
| 进程是否真的起来了 | 首行 `统计端启动自检`（版本 / 配置文件 / 端口 / 库 / 静态资源来源） |
| 端口是否在监听 | `HTTP 服务已监听 addr=0.0.0.0:12396`；绑定失败会打 `HTTP 监听失败` 并带原因（端口被占用 / 无权限） |
| 数据库通不通 | `数据库就绪 open=…migrate=…` 耗时；失败为 `连接数据库失败`（带排查 hint）与 `数据库迁移失败` |
| 统计页 404 但接口正常 | 自检里 `assets=missing` —— 镜像没嵌入前端产物 |
| 当前生效配置 | `统计端配置生效`：环境变量与配置文件合并后的 `db_type` / `db_host` / `db_port` / `db_database` / `db_user`（密码仅 `****(len=N)`）、`statistics_port`、日志级别与上限 |
| 文件日志是否真的落盘 | 自检里 `log_output` / `log_dir` / `log_file` / `log_file_active`；`log_file_active=false` 时搜 `日志链路降级` |

```bash
docker compose -f docker-compose.sqlite.yml logs -f statistics   # 实时日志（stdout）
curl -s http://127.0.0.1:12396/healthz                            # 探活（返回 code=200 即可用）
```

日志同时落盘到宿主机（编排已挂载）：`./data/statistics-<变体>/logs/`

- `gopanel.log`：主日志（启动自检、监听地址、访问日志、错误）
- `db-init.log`：每次启动覆盖，记录数据库初始化全过程（首个失败原因在最前面）

> 容器内日志目录由 `GOPANEL_LOG_DIR` 指定（镜像默认 `/app/logs`），
> `GOPANEL_LOG_OUTPUT=console,file` 表示同时输出到 stdout 与文件。
>
> 日志目录会做**真实写权限探测**（不再只看 `mkdir` 是否成功）：目录存在但属主不对时，
> 自动依次回退 `data/logs`、系统临时目录 `gopanel-logs`，并把原因写进 `日志链路降级`
> 告警与启动自检。宿主机 `./data/statistics-<变体>/logs/gopanel.log` 没有新内容时，
> 先看自检里的 `log_dir` 是否已经回退。
>
> 外部库报 `database "sslmode=disable" does not exist` 或 TLS 错误时，优先检查
> `GOPANEL_DB_DATABASE` 是否为空：空库名会让驱动把后续连接参数误当成库名。
> 新版会在建连前直接报「数据库名称为空」，并追加环境变量自检（未设置的显示 `(unset)`）。
> **镜像架构注意**：统计端镜像当前只发布 `linux/arm64`，amd64 主机上容器会以
> `exec format error` 立即退出，表现正是「没有任何日志、也访问不了」；
> 在 amd64 上自建镜像的办法见 `docker-compose/README.md` 常见问题。

## 上报口径

| 事件 | 何时发生 | 统计端怎么记 |
| --- | --- | --- |
| `install` | 统计端第一次见到该安装 ID | 安装次数 +1，记录首报版本与时间 |
| `upgrade` | 已知安装 ID 但版本号变化 | 升级次数 +1，刷新版本 |
| `heartbeat` | 其余上报（约每 6 小时一次） | 只刷新最近活跃时间 |

**事件由统计端判定，客户端说了不算**：即便主程序每次启动都上报，安装次数也不会被刷高。
安装 ID（设备 ID）由 [license 库](https://cnb.cool/liuyi178/library/license)的硬件指纹生成
（DMI UUID / 主板 / 磁盘 / 网卡标识的 SHA256），落盘 `data/install-id`——**跨重启与重装面板都稳定**，
与主机名 / IP 无关；硬件标识全部不可用的极简环境不上报（宁可缺失，不上报噪声 ID）。

应用清单按**当前状态覆盖**：卸载应用后再上报，该应用在这个实例上的记录被删除，
排行自然回落。

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/statistics/report` | 上报（安装 ID 做幂等键；单 IP 限流 30 次/分钟） |
| GET | `/api/statistics/overview` | 安装次数 / 实例数 / 升级次数 / 升级失败 / 活跃实例 / 应用总数 |
| GET | `/api/statistics/versions` | 版本号分布（按实例去重） |
| GET | `/api/statistics/archs` | 架构分布 |
| GET | `/api/statistics/apps` | 应用安装次数排行 |
| GET | `/api/statistics/apps/counts?idents=a,b` | 批量查安装次数（商店排序用） |
| GET | `/api/statistics/trend?days=30` | 最近 N 天新增安装趋势 |
| GET | `/api/statistics/repos?days=30` | CNB / GitHub 仓库收藏、Fork、提交次数当前值及最近 N 天收藏 / Fork 趋势 |

全部接口都不返回安装 ID、IP、最近上报时间等可识别单台实例的字段：
公共页面只回答「有多少人在用、哪些应用最受欢迎」。

## 社区数据（收藏、Fork 与提交次数）

统计页的「开源社区」区块展示 CNB 与 GitHub 仓库的收藏（Star）数、Fork 数与默认分支提交次数，
以及最近 30 天收藏 / Fork 趋势：

- **采集**：统计端进程启动后立即采集一次，之后每小时刷新一次当天快照，
  落在 `stat_repo_metric`（按 `platform + repo + date` 幂等 upsert）；
  页面接口只读本地快照，不在请求路径上访问外部平台。
- **趋势**：按日读取快照，缺失日期沿用上一个已知值；趋势历史随统计端运行自然累积（趋势图展示收藏 / Fork，提交次数展示当前值）。
- **提交次数**：CNB 按提交列表接口分页累计（单页上限 100 条）；GitHub 取 `/commits?per_page=1` 的 `Link` 头 `rel="last"` 页码（空仓库按 0 计）。
- **取数源**：CNB 走官方 SDK 仓库详情接口（公开仓库匿名可读，失败且配置
  `GOPANEL_CNB_TOKEN` / `GOPANEL_UPGRADE_TOKEN` 时回退 OpenAPI）；
  GitHub 走 REST API（匿名限流 60 次/小时，建议配置 `GOPANEL_GITHUB_TOKEN`
  提升到 5000 次/小时）。
- **仓库配置**：`[statistics]` 段的 `cnb_repo` / `github_repo`（或
  `GOPANEL_STATISTICS_CNB_REPO` / `GOPANEL_STATISTICS_GITHUB_REPO`）可覆盖默认仓库。

## 商店排序

商店页的「按安装次数」排序口径是**全网实例数**（装着该应用的实例数），
不是本机安装次数 —— 所以只能问统计端：

- 统计端可达 → 卡片显示安装次数徽标，排序按次数降序；
- 统计端不可达 / 无数据 → 静默回退按名称排序，商店页照常可用；
- 查询结果进程内缓存 5 分钟（翻页 / 反复筛选不重复打统计端）。

## 隐私边界

上报内容仅限：

- 版本号、更新通道（stable / dev）、发行包标识（free / pro）
- 操作系统与 CPU 架构（编译目标平台）
- 已安装应用的标识、名称、版本、所属仓库 key
- 随机安装 ID

不采集：站点域名、访问 IP（统计端记录来源 IP 仅用于限流，不对外输出）、
用户数据、面板配置、应用运行数据。

关闭方式：「系统设置 → 数据共享」关掉开关，或设 `GOPANEL_STATISTICS_SHARE=false`；
自建统计端时把 `remote_url` 改成自己的地址即可完全离线。
