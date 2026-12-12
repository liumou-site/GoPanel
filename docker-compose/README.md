# GoPanel 统计端 Docker Compose 编排

统计端是**独立入口 / 独立镜像**：源码 `cmd/statistics`，镜像
`docker.cnb.cool/liumou178/gopanel:statistics-latest`（CNB 容器类制品按源码仓库
归属，统计端使用本仓库的 `gopanel` 制品库，以 `statistics-` 前缀 tag 区分）。
只提供公共统计页 + `/api/statistics/*`，没有管理员账号，只监听 **12396**。
客户端只发二进制，不构建 / 不发布 Docker 镜像；统计端不产出二进制发布，只发镜像。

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
| `.env.example` | — | 公共变量与一套通用数据库变量示例 |

## 前置条件

- Docker Engine 24+、Docker Compose v2.20+（用到顶层 `name:` 与
  `service_completed_successfully`）。
- 拉取镜像（CNB 制品库需要登录；有公开只读权限时可跳过）：

  ```bash
  docker login docker.cnb.cool
  ```

  统计端镜像默认 `docker.cnb.cool/liumou178/gopanel:statistics-latest`：tag 发布线打
  `:statistics-latest` + `:statistics-<版本>`，master push 线打滚动 `:statistics-dev`。
  可用 `GOPANEL_STATISTICS_IMAGE` 覆盖。客户端只发二进制，不提供 Docker 镜像；
  本目录只编排统计端。
- 宿主机 12396 端口空闲（统计端对外只暴露这一个端口，数据库端口不对外发布）。

## 快速开始

以 MySQL 为例：

```bash
cd docker-compose
cp .env.example .env          # 至少改掉 EXTERNAL_DB_PASSWORD / EXTERNAL_DB_ROOT_PASSWORD

# 统计端以非 root（镜像内 uid/gid 1000）运行：先把 bind mount 的宿主机目录交给它，
# 否则容器会因「数据 / 日志目录不可写」启动失败（见下方「非 root 运行与目录属主」）
mkdir -p data/statistics-mysql data/statistics-mysql/logs
sudo chown -R 1000:1000 data/statistics-mysql

docker compose -f docker-compose.mysql.yml up -d
docker compose -f docker-compose.mysql.yml ps
docker compose -f docker-compose.mysql.yml logs -f statistics
```

验证：

```bash
# 启动是否到位：应看到「统计端启动自检」→「数据库就绪」→「HTTP 服务已监听 addr=0.0.0.0:12396」
docker compose -f docker-compose.mysql.yml logs -f statistics
tail -f data/statistics-mysql/logs/gopanel.log      # 同一份日志的落盘副本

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

统计端的日志单独挂载在各自数据目录下的 `logs/`（如 `./data/statistics-mysql/logs`），
容器重建不丢历史日志，备份时连同数据目录一起拷即可。

各变体的数据库连接（统计端侧）：

- 库名 / 账号 / 密码统一取 `EXTERNAL_DB_NAME` / `EXTERNAL_DB_USER` /
  `EXTERNAL_DB_PASSWORD`，不再按数据库实现各写一套；
- **MySQL**：`type=mysql`、`host=mysql`、`port=3306`；
- **MariaDB**：`type=mariadb`（代码归一化为 mysql 驱动）、`host=mariadb`、`port=3306`；
- **PostgreSQL**：`type=postgres`、`host=postgresql`、`port=5432`；
- **SQLite**：`type=sqlite`、`GOPANEL_DB_DATABASE=/app/data/gopanel.db`，不读通用库变量；
- **TiDB**：`type=mysql`、`host=tidb`、`port=4000`、`user=root`（默认无密码）；
  `tidb-init` 按 `EXTERNAL_DB_NAME` 建库；
- **外部库**：`type=EXTERNAL_DB_TYPE`，主机 / 端口 / 账号 / 密码 / 库名全部取
  `EXTERNAL_DB_HOST` / `EXTERNAL_DB_PORT` / `EXTERNAL_DB_USER` /
  `EXTERNAL_DB_PASSWORD` / `EXTERNAL_DB_NAME`。

> 同一时间只建议跑一个变体（都占用 12396）。需要并行时给每个变体设不同的
> `GOPANEL_STATISTICS_PORT`，并注意各自 `.env` 的加载目录。

## 环境变量

公共：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `GOPANEL_STATISTICS_IMAGE` | `docker.cnb.cool/liumou178/gopanel:statistics-latest` | 统计端独立镜像（只含统计端入口） |
| `GOPANEL_STATISTICS_PORT` | `12396` | 宿主机映射端口 = 容器内统计端端口 |
| `GOPANEL_LOG_OUTPUT` | `console,file` | 日志输出目标：`console`（stdout）/ `file` / `console,file` |
| `GOPANEL_LOG_DIR` | `/app/logs` | 容器内日志目录（编排已挂载到 `./data/statistics-<变体>/logs`） |
| `GOPANEL_UID` / `GOPANEL_GID` | `1000` / `1000` | 容器内运行身份（非 root）；与宿主机目录属主不一致时改成宿主机的 uid/gid |
| `TZ` | `Asia/Shanghai` | 容器时区 |

数据库变量统一在 `.env.example` 的「数据库」段，不再按实现拆分：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `EXTERNAL_DB_TYPE` | `mysql` | `mysql` / `mariadb` / `postgres` / `sqlite`；TiDB 填 `mysql`；仅外部库编排读取 |
| `EXTERNAL_DB_HOST` / `EXTERNAL_DB_PORT` | `host.docker.internal` / `3306` | 仅外部库编排读取（内置库由编排固定主机与端口） |
| `EXTERNAL_DB_USER` / `EXTERNAL_DB_PASSWORD` | `gopanel` / `gopanel-change-me` | 内置库与外部库共用 |
| `EXTERNAL_DB_NAME` | `gopanel_statistics` | 内置库与外部库共用 |
| `EXTERNAL_DB_CHARSET` | `utf8mb4` | MySQL / MariaDB / TiDB 使用 |
| `EXTERNAL_DB_ROOT_PASSWORD` | `root-change-me` | 仅内置 MySQL / MariaDB 的 root 密码；外部库不需要 |

统计端还使用以下与面板相同的键（由编排注入，不在 `.env` 里配）：

| 变量 | 说明 |
| --- | --- |
| `GOPANEL_DB_TYPE` | `sqlite` / `mysql` / `mariadb` / `postgres` |
| `GOPANEL_DB_HOST` / `GOPANEL_DB_PORT` | 数据库地址与端口 |
| `GOPANEL_DB_USER` / `GOPANEL_DB_PASSWORD` | 账号与密码 |
| `GOPANEL_DB_DATABASE` | 数据库名 |
| `GOPANEL_DB_DATABASE` | SQLite 数据文件路径 |
| `GOPANEL_DB_RETRY` / `GOPANEL_DB_RETRY_INTERVAL` | 建连重试次数 / 间隔 |

密码含 `$` 时在 `.env` 里写成 `$$`（Compose 会先做插值）。

## 非 root 运行与目录属主

统计端镜像**全程以普通用户运行**（`Dockerfile.statistics` 里 `USER gopanel`，uid/gid 默认 1000），
容器内没有可登录的 root 身份，也不需要任何特权（只监听 12396）。由此带来一条部署前提：

- **bind mount 的宿主机目录属主必须是 `GOPANEL_UID:GOPANEL_GID`**（默认 `1000:1000`），
  否则 SQLite 建库会失败（`连接数据库失败` / `数据库迁移失败`）；日志目录会做真实写权限
  探测，自动回退到 `/app/data/logs` 或 `/tmp/gopanel-logs`，并输出 `日志链路降级` 告警；
- 首次部署按「快速开始」里的 `mkdir -p` + `chown -R 1000:1000` 处理即可；
- 宿主机的用户 uid 不是 1000（如某些云主机默认 1000 被占用）时，用 `.env` 覆盖：

  ```bash
  GOPANEL_UID=1001
  GOPANEL_GID=1001
  ```

  或用 `id -u` / `id -g` 取当前用户的值，然后同样 `chown -R 1001:1001` 数据目录。
- 旧部署（此前容器以 root 写的 `./data/statistics-*`）升级到本版本后，一次性
  `sudo chown -R 1000:1000 data/statistics-*` 即可；确实需要沿用 root 属主目录时，
  临时 `GOPANEL_UID=0 GOPANEL_GID=0 docker compose ... up -d` 可退回以 root 运行
  （不推荐，仅作迁移兜底）。

自查：

```bash
docker compose -f docker-compose.mysql.yml exec statistics id     # uid=1000(gopanel)
docker compose -f docker-compose.mysql.yml exec statistics sh -c 'ls -ld /app/data /app/logs'
```

## 日志与启动自检

统计端启动时按阶段输出日志，容器里用 `docker compose ... logs -f statistics` 就能判断
「走到哪一步、卡在哪一步」：

| 日志 | 含义 |
| --- | --- |
| `统计端启动自检` | 版本 / 配置文件是否存在 / 监听端口 / 数据库摘要（脱敏）/ `assets`（`embed`、`disk:…` 或 `missing`）/ 日志链路（`log_output`、`log_dir`、`log_file`、`log_file_active`） |
| `数据库就绪` | 建连与迁移耗时（`open=…` / `migrate=…`）；外部库连不上时这段最费时间 |
| `HTTP 服务已监听` | 进程真正开始接受连接（`addr=0.0.0.0:12396`）——没有这一行就说明没绑上端口 |
| `HTTP 监听失败` | 端口被占用 / 无权限绑定，日志里带原因与提示 |
| `连接数据库失败` / `数据库迁移失败` | 启动中断（退出码非 0，`restart: unless-stopped` 会重试），日志带排查 hint |
| `日志链路降级` | 日志目录 / 文件不可写，已自动回退；`detail` 带原路径与失败原因 |
| `统计端配置生效` | 环境变量与配置文件合并后的最终 DB 主机 / 端口 / 库名 / 用户（密码仅 `****(len=N)`）、统计端口、日志级别与上限 |
| `统计端启动环境变量自检` | 仅原始环境变量：未设置的显示 `(unset)`，密码脱敏；用于判断变量是否真正传进容器，生效值看上一行 |

落盘位置（正常情况下容器内 `/app/logs`，宿主机 `./data/statistics-<变体>/logs`；
属主不对时会自动回退到 `/app/data/logs` 或 `/tmp/gopanel-logs`，以启动自检的 `log_dir` 为准）：

- `gopanel.log`：主日志（info 起，含启动自检、监听地址、访问日志与错误）
- `db-init.log`：每次启动覆盖写，数据库初始化全过程（首个失败原因在最前面）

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
- 三个组件的镜像版本在 `docker-compose.tidb.yml` 里固定为同一 tag（默认
  `v8.5.1`）；需要换版本时一起改该文件的三个 `image` 默认值，保持版本一致。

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
7. **容器起来了但没有日志、也访问不了**：按顺序查
   ① `docker compose -f <文件> ps` 看容器是 `Up` 还是 `Exited(1)`；
   ② `docker compose -f <文件> logs --tail=50 statistics`（启动自检 + 监听地址）；
   ③ `docker compose -f <文件> exec statistics wget -q -O- http://127.0.0.1:12396/healthz`
   确认容器内自通（宿主机不通则是 `ports` 映射 / 防火墙问题）；
   ④ 宿主机 `tail data/statistics-<变体>/logs/gopanel.log`（`GOPANEL_LOG_OUTPUT` 含 `file` 时才有）。
8. **`permission denied` / 数据库或日志写不进去**：容器以非 root（默认 uid/gid 1000）运行，
   bind mount 目录属主必须与之一致：`sudo chown -R 1000:1000 data/statistics-<变体>`；
   uid 不同则用 `GOPANEL_UID` / `GOPANEL_GID` 覆盖（详见「非 root 运行与目录属主」）。
9. **`exec format error` / 容器立即退出**：统计端镜像目前只发布 `linux/arm64`，
   amd64 主机（`uname -m` 为 `x86_64`）上无法直接运行。本地自建 amd64 镜像：

   ```bash
   GOOS=linux GOARCH=amd64 go build -o GoPanel-statistics-linux-amd64 ./cmd/statistics
   docker build -f Dockerfile.statistics -t gopanel-statistics:local \
     --build-arg TARGETARCH=amd64 .
   GOPANEL_STATISTICS_IMAGE=gopanel-statistics:local \
     docker compose -f docker-compose.sqlite.yml up -d
   ```

   （`Dockerfile.statistics` 按 `TARGETARCH` 取镜像内二进制，构建上下文里文件名须与之一致。）
