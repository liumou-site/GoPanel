# 环境变量

本项目所有环境变量统一使用 **`GOPANEL_` 前缀**，不存在历史别名或裸名兜底。
当前 RBAC 使用 `auth_role` / `auth_role_permission` / `auth_user_role`；仍在线上的 `gopanel_user` 等业务表是现行契约，旧任务/旧配置/旧角色表在启动迁移时清理。

> 取值优先级：**端口** `命令行 -p` > `GOPANEL_SERVER_PORT` > 配置文件 > 内置 `12395`；
> **其它配置** 环境变量 > 命令行参数 > 配置文件 > 内置默认值。
> 配置文件路径特殊：`GOPANEL_CONFIG` > `-c=路径` > 默认路径。

## 基础运行

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `GOPANEL_SERVER_PORT` | `12395` | 管理后台监听端口，等价 `GOPANEL_SERVER_PORT` / 配置文件 `server.port`；默认监听所有接口 `0.0.0.0/::` |
| `GOPANEL_SYS_ENV` | `prod` | 运行模式，等价 `GOPANEL_SYS_ENV` / `sys.env` |
| `GOPANEL_CONFIG` | `/etc/gopanel/config.toml` | 配置文件路径，优先于命令行 `-config`/`-c`；面板自身状态（升级通道 / 忽略清单）固定存放在 `/etc/gopanel`（不存在自动创建） |
| `GOPANEL_LOG_LEVEL` | `info` | 日志级别 |
| `GOPANEL_LOG_FILE_LEVEL` | 随级别 | 日志文件级别 |
| `GOPANEL_LOG_OUTPUT` | console + file | 日志输出目标 |
| `GOPANEL_LOG_DIR` | `/var/log/gopanel` | 日志文件目录（主日志与 db-init / upgrade / install 专用日志所在；不可写自动回退 `data/logs`） |
| `GOPANEL_SERVER_COOKIE_SECURE` | — | 置真值时 Cookie 只走 HTTPS（反代 HTTPS 场景建议开启） |
| `GOPANEL_BASE_URL` | — | 站点访问地址（如 `https://panel.example.com`），等价配置文件 `server.site_url`；域名 / 反代部署时「安装完成后打印的访问地址」用它（那种场景下网卡 IP 拼出的地址一律不通），也用于 `-se` 打印入口 URL |

## 数据库

`GOPANEL_DB_*` 优先于配置文件 `db` 段；只认带 `GOPANEL_` 前缀的变量名，不兼容裸名（`DB_TYPE` / `DB_HOST` 等）。

| 变量 | 说明 |
|------|------|
| `GOPANEL_DB_TYPE` | `sqlite` / `mysql` / `mariadb` / `postgres`，**未设置时默认 `sqlite`**（零外部依赖，数据文件见下） |
| `GOPANEL_DB_HOST` | 主机，可写 `host:port`（如 `127.0.0.1:3306`） |
| `GOPANEL_DB_PORT` | 端口，仅在主机未带端口时生效（默认 3306 / 5432） |
| `GOPANEL_DB_USER` | 用户名 |
| `GOPANEL_DB_PASSWORD` | 密码 |
| `GOPANEL_DB_DATABASE` | 数据库名；SQLite 形态下即数据文件路径，默认 `data/gopanel.db`（相对工作目录；install.sh 生成的配置写绝对路径，宿主机安装建议绝对路径） |
| `GOPANEL_DB_CHARSET` | 字符集 |
| `GOPANEL_DB_PREFIX` | 表名前缀 |
| `GOPANEL_DB_DEBUG` | SQL 调试日志 `true` / `false` |
| `GOPANEL_DB_MAX_IDLE` | 连接池空闲连接数 |
| `GOPANEL_DB_MAX_OPEN` | 连接池最大连接数 |
| `GOPANEL_DB_CONNECT_TIMEOUT` | 单次建连超时（如 `10s`） |
| `GOPANEL_DB_RETRY` | 建连失败重试次数（仅连接错误） |
| `GOPANEL_DB_RETRY_INTERVAL` | 重试间隔（如 `3s`） |

## 入口与安全

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `GOPANEL_ENTRY` | 未设置 | 置真值（`1`/`true`/`yes`/`on`）时等价 `./GoPanel -se`：打印安全入口 URL 后退出 |
| `GOPANEL_ENTRY_RESET` | 未设置 | 置真值时等价 `./GoPanel -sr`：重置安全入口随机路径并打印新地址 |
| `GOPANEL_RESET_PASSWORD` | 未设置 | 置真值时等价 `./GoPanel -rp`（随机密码）；其余取值等价 `-rp=<取值>` |
| `GOPANEL_BASE_URL` | 按主机名 + 端口推断 | `-se` / `-sr` 打印地址时使用的站点前缀，如 `https://panel.example.com` |
| `GOPANEL_BASTION_ENABLED` | `false` | 堡垒机功能开关，等价配置文件 `[bastion] enabled`。**默认关闭（fail-closed）**；与配置文件同属宿主机侧配置，需登录后台终端修改，网页端 / API 不提供入口。保存后热加载生效，关闭会立即终止在线会话并作废票据 |
| `GOPANEL_BASTION_KEY` | 自动生成 `data/master.key` | 凭据（堡垒机密码 / 私钥 / 口令、DNS 账号密钥）与安全码摘要的 AES-256-GCM 主密钥。未配置时首启生成随机密钥落盘 `data/master.key`（`0600`）并复用。**生产建议显式配置且保持稳定**，换了密钥旧密文与安全码需重置 |

## 宿主机与平台相关

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `GOPANEL_FIREWALL_BACKEND` | 自动探测 | 强制指定防火墙实现：`firewalld` / `ufw` / `nftables` / `iptables` |
| `GOPANEL_UPSTREAM` | — | 上游相关配置覆盖 |

## 版本与构建信息

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `GOPANEL_VERSION` | 构建期注入 | 版本号；置真值时等价 `-version` 打印版本退出；版本号字面量（如 `v1.0.0`）用作「检查更新」的对比基准 |
| `GOPANEL_COMMIT` | 构建期注入 | 提交哈希 |
| `GOPANEL_BUILD_TIME` | 构建期注入 | 构建时间 |
| `GOPANEL_BUILD_DATE` | 构建期注入（取自构建时间） | 构建日期，开发通道按发布上传时间判断新构建时作为对比基准 |
| `GOPANEL_PACKAGE` | `free` | 发行包标识 `free` / `pro`，用于「程序信息」展示 |

## 更新检查

| 变量 | 说明 |
|------|------|
| `GOPANEL_UPGRADE_REPO` | 检测更新所用的仓库（默认本仓库） |
| `GOPANEL_UPGRADE_WEB_HOST` | 更新页面站点地址 |
| `GOPANEL_UPGRADE_API_HOST` | 更新检查 API 地址 |
| `GOPANEL_UPGRADE_DOWNLOAD_BASE` | 下载地址前缀 |
| `GOPANEL_UPGRADE_TOKEN` | 访问私有 Release 所用令牌 |
| `GOPANEL_UPGRADE_PROXY` | 检查更新时的代理 |
| `GOPANEL_UPGRADE_DISABLED` | 置 `on` 关闭更新检查 |
| `GOPANEL_UPGRADE_CHANNEL` | 更新通道 `stable` / `dev`（优先级：面板内已保存的选择 > 本变量 > 构建期注入的版本类型 > 稳定版） |
| `GOPANEL_UPGRADE_INTERVAL` | `6h` | 自动检查更新周期（Go duration，如 `30m` / `6h`）；`0` / `off` 关闭。发现新版本 / 新构建推送站内消息（同一版本只通知一次，标记持久化在配置目录） |
| `GOPANEL_UPGRADE` | — | 置 `1` / `on` 等价 `-upgrade`（检查并下载升级包）；其余取值等价 `-upgrade=<取值>`（`check` 只检查 / `cancel` 取消待生效升级包），兼容旧名 `UPGRADE` |
| `GOPANEL_UPGRADE_CHECK` | — | 置 `on` 等价 `-upgrade=check`（只检查、不下载） |

## 相关

- [命令行参数](/reference/cli)
- [配置文件](/reference/configuration)
- [升级与备份](/deploy/upgrade)
