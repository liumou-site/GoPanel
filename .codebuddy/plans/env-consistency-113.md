---
name: env-consistency-113
overview: 收敛 GoPanel 后端的环境变量口径，使「后端源码 / Dockerfile / docker-compose / 1Panel 模板 / 文档」五方对同一批 GOPANEL_* 变量达成一致：悬空变量接线、无效变量下线、构建期注入符号修正、连接参数真正落地。
todos:
  - id: config-aliases
    content: internal/config 接线别名（DB_NAME / DB_PORT / PORT / ENV / 裸名）并修容器形态 Unmarshal
    status: completed
  - id: config-dsn
    content: 拆分 dsn.go，Endpoint/EndpointWithDefault 实现 host:port 与 DB_PORT 语义
    status: completed
  - id: store-params
    content: internal/store 落地连接池 / 建连超时 / 失败重试
    status: completed
  - id: bootstrap
    content: 新增 internal/bootstrap 收口构建期信息，修正 -X 符号与 -version
    status: completed
  - id: images-compose
    content: Dockerfile / dev 脚本 / 全部编排 / 1Panel 模板变量统一
    status: completed
  - id: docs
    content: README / README_docker / docker-compose README / 配置样例 / CHANGELOG 口径收敛
    status: completed
  - id: tests
    content: 补齐 config / store / bootstrap 单测
    status: completed
---

## 背景

ISSUE #113 静态交叉核对发现：文档与编排声明的多个环境变量在后端代码里不存在或未被消费，
同时代码读取的部分变量在文档里缺失。典型问题：

1. `GOPANEL_DB_NAME` 悬空（`DB.Database` 的 tag 是 `database`，`db.name` 映射不到）
2. `GOPANEL_DB_PORT` 无处落地（`DSN()` 只用 host 字符串，不读 `Port` 字段）
3. 连接池 / 建连超时 / 失败重试只写在 `env.1panel` 与 README，代码硬编码 50/10 且无重试
4. `-X main.VERSION` 符号不存在（`main` 包只有 `var version`），`./GoPanel -version` 恒输出 `dev`
5. `GOPANEL_HTTP_PORT` / `HTTPS_PORT` / `ROOT` / `HTTP2` / `QUIC` / `GRACE` / `HOST` /
   `GOPANEL_CORS*` / `GOPANEL_ACCESS_LOG` / `GOPANEL_DB_CHARSET` / `GOPANEL_DB_PREFIX` /
   `GOPANEL_AGENT_TOKEN` / `GOPANEL_DNS_API_*`：代码零引用却被镜像与编排广泛声明

## 收敛原则

- **代码是唯一事实来源**：文档只描述代码真实读取的变量
- **别名显式接线**：长期使用的历史名（`GOPANEL_PORT` / `GOPANEL_ENV` / `GOPANEL_DB_NAME`）保留为
  兼容别名并在 `applyEnvAliases` 显式接线，不做「靠注释暗示」的隐式映射
- **无效变量下线**：框架不读取的展示型变量从镜像、编排、模板、文档中一并移除，避免部署方
  按文档配置却无效果
- **命名常量收口**：`internal/config/env.go`、`internal/log/env.go`、`internal/bootstrap` 三处
  集中声明变量名，杜绝字符串散落导致再次漂移

## 关键实现

### 配置层

```mermaid
graph LR
A[GOPANEL_DB_NAME / DB_NAME] --> D[applyEnvAliases]
B[GOPANEL_DB_PORT] --> D
C[GOPANEL_PORT / GOPANEL_ENV] --> D
D --> E[viper 显式 Set，优先级最高]
E --> F[Unmarshal 到 Config]
F --> G[DB.EndpointWithDefault]
G --> H[DSN]
```

- 容器形态（无配置文件）也必须 `Unmarshal`：旧实现只在有文件时 `Unmarshal`，
  无文件时仅 `Validate()`，导致 `GOPANEL_DB_*` 全部丢失
- `GOPANEL_DB_HOST=host:port` 与 `GOPANEL_DB_PORT` 的语义冲突按
  「host 自带端口 > DB_PORT > 类型默认端口」裁定，两边文档同步改写

### 连接层

- `pool.go`：`GOPANEL_DB_MAX_IDLE` / `MAX_OPEN` 真正作用于 `sql.DB`
- `retry.go`：`GOPANEL_DB_CONNECT_TIMEOUT` 限制单次建连；`GOPANEL_DB_RETRY` /
  `RETRY_INTERVAL` 仅对网络型数据库的连接类错误重试（SQLite 本地文件库不重试），
  环境变量为空或非法一律回退内置默认值

### 构建期信息

- ldflags 目标由 `main.VERSION`（不存在）改为
  `cnb.cool/liumou.site/GoPanel/internal/bootstrap.Build.Version`
- `main.go` 启动即 `bootstrap.Apply()`，把版本 / 发行包标识注入「检查更新」模块，
  `-version` 读同一来源，修复「恒输出 dev」

## 验证

- 新增单测：`internal/config/config_env_test.go`（别名优先级、裸名兼容、端口/运行模式别名）、
  `internal/config/db_dsn_test.go`（Endpoint / EndpointWithDefault / DSN）、
  `internal/store/store_env_test.go`（整型/时长解析、重试判定、类型不支持立即失败、SQLite 不重试、连接池生效）、
  `internal/bootstrap/bootstrap_test.go`
- 文档-代码一致性用 grep 交叉核验：文档声明的 `GOPANEL_*` 全部能在代码中命中
- 编排 YAML 结构校验（缩进、环境变量条目计数）

## 范围外

- 未恢复 history 版本的 `-rp` / `-se` / `-sr` / `-ul` / `-install` 等 CLI 功能，
  仅在文档中如实标注「当前入口不存在该参数」
