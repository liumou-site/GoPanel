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
`/app/GoPanel-statistics`，只监听 12396）。统计端与面板共用同一个源码仓库的
容器制品库 `docker.cnb.cool/liumou178/gopanel`，以 `statistics-` 前缀 tag 区分；
面板镜像用 `dev` / `latest` / 版本标签（`/app/GoPanel`，监听 12395）。

统计端仍使用与面板相同的配置结构，只需要数据库和统计端口：

```toml
[db]
type = "sqlite"        # 或 mysql / mariadb / postgres
file = "data/gopanel.db"

[statistics]
port = 12396           # 统计端监听端口
```

环境变量（优先于配置文件，统计端口仅统计端入口使用）：

| 变量 | 含义 | 缺省 |
| --- | --- | --- |
| `GOPANEL_STATISTICS_PORT` | 统计端监听端口 | `12396` |
| `GOPANEL_STATISTICS_SHARE` | 数据共享总开关（面板侧） | `true` |
| `GOPANEL_STATISTICS_REMOTE_URL` | 上报目标统计端地址（面板侧） | 官方地址 |

> 统计端启动时会建库迁移（`stat_installation` / `stat_app_install` / `stat_notice`），
> 所以 `db.*` 配置对它同样生效。`docker-compose/` 目录提供了 MySQL、MariaDB、
> PostgreSQL、SQLite、TiDB 与外部数据库六套现成编排。

## 上报口径

| 事件 | 何时发生 | 统计端怎么记 |
| --- | --- | --- |
| `install` | 统计端第一次见到该安装 ID | 安装次数 +1，记录首报版本与时间 |
| `upgrade` | 已知安装 ID 但版本号变化 | 升级次数 +1，刷新版本 |
| `heartbeat` | 其余上报（约每 6 小时一次） | 只刷新最近活跃时间 |

**事件由统计端判定，客户端说了不算**：即便主程序每次启动都上报，安装次数也不会被刷高。
安装 ID 是首次运行生成的随机 UUID（`data/install-id`），与主机名 / IP 无关；
重装面板会换新 ID —— 这正是「安装次数」的语义。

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

全部接口都不返回安装 ID、IP、最近上报时间等可识别单台实例的字段：
公共页面只回答「有多少人在用、哪些应用最受欢迎」。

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
