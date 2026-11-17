# GoPanel 统计端 Docker Compose 编排

统计端是**独立入口 / 独立镜像**：源码 `cmd/statistics`，镜像
`docker.cnb.cool/liumou178/gopanel:statistics-latest`（CNB 容器类制品按源码仓库
归属，统计端与面板共用 `gopanel` 仓库，用 `statistics-` 前缀 tag 区分）。
只提供公共统计页 + `/api/statistics/*`，没有管理员账号，只监听 **12396**
（面板镜像是同仓库的 `dev` / `latest` / 版本标签，监听 12395；统计端不产出
二进制发布，只发镜像）。

本目录提供六套数据库形态的服务编排，每套都是「统计端 + 对应数据库」，
统计端启动时自动建表（`stat_installation` / `stat_app_install` / `stat_notice`）。

## 文件说明

| 文件 | 数据库 | 说明 |
| --- | --- | --- |
| `docker-compose.mysql.yml` | MySQL 8.4 | 统计端 + MySQL，库名 `gopanel_statistics` |
| `docker-compose.mariadb.yml` | MariaDB 11.4 | 统计端 + MariaDB，MySQL 兼容 |
| `docker-compose.postgresql.yml` | PostgreSQL 17 | 统计端 + PostgreSQL |
| `docker-compose.sqlite.yml` | SQLite | 单容器，库文件 `./data/statistics-sqlite/gopanel.db` |
| `docker-compose.tidb.yml` | TiDB 8.5 | pd + tikv + tidb + 一次性建库任务 |
| `docker-compose.external-db.yml` | 外部数据库 | 只起统计端，连接参数由 `.env` 提供 |
| `.env.example` | — | 公共变量与各数据库默认值示例 |

## 前置条件

- Docker Engine 24+、Docker Compose v2.20+（用到顶层 `name:` 与
  `service_completed_successfully`）。
- 拉取镜像（CNB 制品库需要登录；有公开只读权限时可跳过）：

  ```bash
  docker login docker.cnb.cool
  ```

  统计端镜像默认 `docker.cnb.cool/liumou178/gopanel:statistics-latest`：tag 发布线打
  `:statistics-latest` + `:statistics-<版本>`，master push 线打滚动 `:statistics-dev`。
  可用 `GOPANEL_STATISTICS_IMAGE` 覆盖（面板镜像与本目录共用 `gopanel` 仓库，但
  标签不同，互不覆盖）。
- 宿主机 12396 端口空闲（统计端对外只暴露这一个端口，数据库端口不对外发布）。

## 快速开始

以 MySQL 为例：

```bash
cd docker-compose
cp .env.example .env          # 至少改掉 MySQL / MariaDB / PostgreSQL 的密码
docker compose -f docker-compose.mysql.yml up -d
docker compose -f docker-compose.mysql.yml ps
docker compose -f docker-compose.mysql.yml logs -f statistics
```

验证：

```bash
curl -s http://127.0.0.1:12396/healthz
curl -s http://127.0.0.1:12396/api/statistics/overview
```

浏览器打开 `http://<主机 IP>:12396/` 即为公共统计页；上报地址填
`http://<主机 IP>:12396`（HTTPS 由前置反代终止，编排本身只提供 HTTP）。

停止（bind mount 数据保留）：

```bash
docker compose -f docker-compose.mysql.yml down
```

删除数据需手动删对应 `data/` 子目录（见下表），`down -v` 不会删 bind mount。

## 六种形态

| 变体 | 启动命令 | 数据目录 |
| --- | --- | --- |
| MySQL | `docker compose -f docker-compose.mysql.yml up -d` | `./data/mysql`、`./data/statistics-mysql` |
| MariaDB | `docker compose -f docker-compose.mariadb.yml up -d` | `./data/mariadb`、`./data/statistics-mariadb` |
| PostgreSQL | `docker compose -f docker-compose.postgresql.yml up -d` | `./data/postgresql`、`./data/statistics-postgresql` |
| SQLite | `docker compose -f docker-compose.sqlite.yml up -d` | `./data/statistics-sqlite` |
| TiDB | `docker compose -f docker-compose.tidb.yml up -d` | `./data/tidb-pd`、`./data/tidb-tikv`、`./data/statistics-tidb` |
| 外部库 | `docker compose -f docker-compose.external-db.yml up -d` | `./data/statistics-external` |

各变体的数据库连接（统计端侧，均可用 `.env` 覆盖）：

- **MySQL**：`type=mysql`、`host=mysql`、`port=3306`、
  库 `MYSQL_DATABASE`（默认 `gopanel_statistics`）、账号 `MYSQL_USER`。
- **MariaDB**：`type=mariadb`（代码归一化为 mysql 驱动）、`host=mariadb`、`port=3306`。
- **PostgreSQL**：`type=postgres`、`host=postgresql`、`port=5432`，
  账号 / 库对应 `POSTGRES_USER` / `POSTGRES_DB`。
- **SQLite**：`type=sqlite`、`GOPANEL_DB_PATH=/app/data/gopanel.db`。
- **TiDB**：`type=mysql`、`host=tidb`、`port=4000`、`user=root`（默认无密码）；
  `tidb-init` 先执行 `CREATE DATABASE IF NOT EXISTS gopanel_statistics`。
- **外部库**：`EXTERNAL_DB_TYPE` / `HOST` / `PORT` / `USER` / `PASSWORD` / `NAME`。

> 同一时间只建议跑一个变体（都占用 12396）。需要并行时给每个变体设不同的
> `GOPANEL_STATISTICS_PORT`，并注意各自 `.env` 的加载目录。

## 环境变量

公共：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `GOPANEL_STATISTICS_IMAGE` | `docker.cnb.cool/liumou178/gopanel:statistics-latest` | 统计端独立镜像（只含统计端入口） |
| `GOPANEL_STATISTICS_PORT` | `12396` | 宿主机映射端口 = 容器内统计端端口 |
| `TZ` | `Asia/Shanghai` | 容器时区 |

数据库相关默认值见 `.env.example`；统计端还使用以下与面板相同的键：

| 变量 | 说明 |
| --- | --- |
| `GOPANEL_DB_TYPE` | `sqlite` / `mysql` / `mariadb` / `postgres` |
| `GOPANEL_DB_HOST` / `GOPANEL_DB_PORT` | 数据库地址与端口 |
| `GOPANEL_DB_USER` / `GOPANEL_DB_PASSWORD` | 账号与密码 |
| `GOPANEL_DB_NAME` | 数据库名 |
| `GOPANEL_DB_PATH` | SQLite 数据文件路径 |
| `GOPANEL_DB_RETRY` / `GOPANEL_DB_RETRY_INTERVAL` | 建连重试次数 / 间隔 |

密码含 `$` 时在 `.env` 里写成 `$$`（Compose 会先做插值）。

## 外部数据库

先创建库与账号，再启动 `docker-compose.external-db.yml`。

MySQL / MariaDB / TiDB：

```sql
CREATE DATABASE gopanel_statistics DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;
CREATE USER 'gopanel'@'%' IDENTIFIED BY 'gopanel-change-me';
GRANT ALL PRIVILEGES ON gopanel_statistics.* TO 'gopanel'@'%';
FLUSH PRIVILEGES;
```

PostgreSQL：

```sql
CREATE USER gopanel WITH PASSWORD 'gopanel-change-me';
CREATE DATABASE gopanel_statistics OWNER gopanel;
\c gopanel_statistics
GRANT ALL ON SCHEMA public TO gopanel;
```

连接地址：

- 数据库在**宿主机**上：`EXTERNAL_DB_HOST=host.docker.internal`
  （编排已加 `extra_hosts: host.docker.internal:host-gateway`，Linux 可用）。
- 数据库在其他机器：填 IP / 域名，并确认容器网络可达、防火墙放行。
- `EXTERNAL_DB_PORT` 按类型改：MySQL/MariaDB 3306、PostgreSQL 5432、TiDB 4000。
- TiDB：`EXTERNAL_DB_TYPE=mysql`。

## TiDB 说明

- 首次启动要等 PD 选主、TiKV 注册、TiDB 可连接，通常比 MySQL 慢；
  统计端通过 `tidb-init` 的 `service_completed_successfully` 等建库完成。
- 查看进度：`docker compose -f docker-compose.tidb.yml logs -f tidb-init`。
- 单节点 TiKV 需要一定内存（建议 ≥ 2 GB 可用）；数据在 `./data/tidb-pd`、
  `./data/tidb-tikv`，升级 / 迁移前先停容器再拷贝。
- 版本由 `TIDB_PD_IMAGE` / `TIDB_TIKV_IMAGE` / `TIDB_SERVER_IMAGE` 控制，
  三者应保持同一版本号（默认 `v8.5.1`）。

## 备份与升级

- **SQLite**：停统计端后拷贝 `./data/statistics-sqlite/gopanel.db`。
- **MySQL / MariaDB**：

  ```bash
  docker compose -f docker-compose.mysql.yml exec mysql \
    sh -c 'mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" gopanel_statistics' > gopanel_statistics.sql
  ```

- **PostgreSQL**：

  ```bash
  docker compose -f docker-compose.postgresql.yml exec postgresql \
    sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' > dump.sql
  ```
- **升级镜像**：`docker compose -f <文件> pull && docker compose -f <文件> up -d`；
  数据库结构由统计端启动时的迁移自动更新，数据卷 / 目录保持不变。

## 常见问题

1. **`unauthorized` / 拉不到镜像**：先 `docker login docker.cnb.cool`；
   或把 `GOPANEL_STATISTICS_IMAGE` 指向本地已构建的统计端镜像。
2. **12396 被占用**：改 `GOPANEL_STATISTICS_PORT`，或先停掉另一个变体。
3. **统计页 404、接口正常**：统计端没拿到前端产物。用本仓库构建的镜像不会出现；
   自建镜像时确认 `frontend/statistics/dist` 已构建并嵌入
   （日志会打印「统计前端产物未注入」）。
4. **数据库连不上**：看 `docker compose logs statistics` 的启动自检（会打印脱敏后的
   类型 / 主机 / 库名）；内置库等健康检查通过才启动，外部库检查
   `EXTERNAL_DB_HOST/PORT` 与账号权限。
5. **`./data` 权限**：容器以 root 写入，Linux 上目录归 root 所有属正常；
   SELinux 环境给挂载加 `:Z`（如 `./data/mysql:/var/lib/mysql:Z`）。
6. **想连数据库调试**：编排没有把数据库端口发布到宿主机，用
   `docker compose -f docker-compose.mysql.yml exec mysql mysql -ugopanel -p gopanel_statistics`。
