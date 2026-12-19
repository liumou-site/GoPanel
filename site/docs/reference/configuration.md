# 配置文件

**宿主机二进制部署**使用 TOML 格式配置；全部参数也可由环境变量提供（优先于配置文件）。

## 用法

主配置固定为 `/etc/gopanel/config.toml`：**缺失时程序在启动前自动按默认模板
生成**（HTTPS 默认开启，sqlite 数据文件为安装目录绝对路径），之后手工编辑即可；
`/etc` 不可写时回退到工作目录的 `config/config.toml`（相对路径）。

自定义路径：

```bash
./GoPanel -c=/etc/gopanel/config.toml
# 或
GOPANEL_CONFIG=/etc/gopanel/config.toml ./GoPanel
```

指定的路径缺失时同样自动生成默认模板。

## 示例

```toml
# ---------- 服务 ----------
[server]
port = 12395                # 等价 GOPANEL_SERVER_PORT
site_url = ""               # 站点访问地址（域名 / 反代部署填 https://panel.example.com），
                            # 仅用于「安装完成后打印访问地址」，等价 GOPANEL_BASE_URL
tls_enable = true           # 面板端口 HTTPS 直出（默认开启，显式 false 才关），
                            # 首启自动生成自建 CA 证书；等价 GOPANEL_SERVER_TLS_ENABLE
cookie_secure = true        # HTTPS 下会话 Cookie 仅经加密通道传输（默认开启）

# ---------- 数据库连接 ----------
[db]
type = "sqlite"             # 默认 sqlite；可选 sqlite / mysql / mariadb / postgres
database = "data/gopanel.db"  # SQLite 数据文件（相对工作目录）

# 以下四项仅 mysql / mariadb / postgres 时生效
user = "root"
password = ""
host = "127.0.0.1"          # 可写 host:port
port = 3306
database = "gopanel"
prefix = ""
debug = false               # true 时打印每条 SQL

[db.options]
charset = "utf8mb4"

# ---------- 系统 ----------
[sys]
env = "prod"                # prod / dev

# ---------- 堡垒机功能开关（默认关闭） ----------
[bastion]
enabled = false             # true 开启堡垒机；只能登录宿主机后台终端修改本文件，
                            # 网页端 / API / 文件管理均无修改入口；保存后热加载生效
```

## 默认使用 SQLite

**不写 `db.type`（或写空字符串）时默认按 SQLite 处理**：零外部依赖、单文件落盘，
宿主机复制示例文件后直接 `./GoPanel` 就能起服务，数据落在 `data/gopanel.db`。

```toml
[db]
type = "sqlite"
database = "data/gopanel.db"  # 相对工作目录；留空即用 data/gopanel.db
```

切换到 MySQL / PostgreSQL 时显式写 `type` 并补上连接信息即可：

```toml
[db]
type = "mysql"
host = "127.0.0.1"
port = 3306
user = "root"
password = ""
database = "gopanel"
```

## 取值优先级

```text
端口：命令行 -p > GOPANEL_SERVER_PORT > config.toml > 内置 12395
其它：环境变量 > 命令行参数 > config.toml > 内置默认值
```

例如同时存在 `GOPANEL_SERVER_PORT=8080` 与 `server.port = 9000` 时，默认最终为 `8080`；若另加 `-p=9090`，则以 `9090` 为准。

启动自检日志会打印 `listen_port` 与 `listen_port_source`，指出最终端口及其来源。

## 环境变量与配置键的对应

环境变量名 = `GOPANEL_` + 配置键大写（`.` 换成 `_`）：

| 配置键 | 环境变量 |
|--------|----------|
| `server.port` | `GOPANEL_SERVER_PORT` |
| `sys.env` | `GOPANEL_SYS_ENV` |
| `db.type` | `GOPANEL_DB_TYPE` |
| `db.host` | `GOPANEL_DB_HOST` |
| `db.database` | `GOPANEL_DB_DATABASE` |
| `db.debug` | `GOPANEL_DB_DEBUG` |
| `bastion.enabled` | `GOPANEL_BASTION_ENABLED` |

完整清单见 [环境变量](/reference/env)。

## 堡垒机功能开关（仅配置文件可改）

`[bastion] enabled` 控制网页面板是否开放堡垒机功能，**默认 `false`（fail-closed）**。
堡垒机可以直接使用面板托管的凭据向远端主机发起 SSH，属于横向移动高风险入口；
因此该开关只接受宿主机侧配置：

- 必须登录宿主机后台终端编辑配置文件（或设置等价环境变量 `GOPANEL_BASTION_ENABLED`）
- 网页端不提供开关入口，配置 API 与文件管理均无法改写配置文件
- 修改后由配置热加载自动生效，无需重启面板
- 关闭时立即终止全部在线堡垒机会话、清空未使用票据，并拒绝所有堡垒机接口与 WebSocket 连接

```toml
[bastion]
enabled = true   # 默认 false；保存后自动热加载
```

## 关于「站点端口」类配置

本程序是**单一监听端口**的管理后台，除管理后台端口外不提供任何监听能力。
因此「站点 HTTP/HTTPS 端口、站点根目录、HTTP/2、QUIC、可配置优雅退出时长」
这一类参数**不存在**（启动参数与配置键均已移除，不再声明）。

需要站点 / HTTPS / HTTP-3 时，由外部 Nginx / Caddy 反代管理后台端口承载。

## 相关

- [环境变量](/reference/env)
- [命令行参数](/reference/cli)
