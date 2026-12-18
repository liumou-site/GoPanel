# 新增内置应用

商店数据与面板本体**分仓维护**：面板仓库（GoPanel）只放代码与规范文档，
应用描述放在官方商店仓库 [PanelStore](https://cnb.cool/liumou_site/Panel/PanelStore)。

新增一个应用 = **新增一份描述文件 + 在索引登记**，
不需要改动任何面板代码，也无须发版。登记有两种方式（详见[商店规范 1.3](spec.md)）：

- **应用自注册（推荐）**：应用项目根目录放一份 `gopanel.toml`，商店索引只登记它的地址；
- **商店内描述**：直接在 PanelStore 的 `apps/<ident>.toml` 写描述（上游没有独立仓库时用）。

## 一、三步落地

### A. 在应用自己的仓库（推荐）

1. 在应用项目**根目录**新建 `gopanel.toml`（内容见下方模板）
2. 在 PanelStore 的 `index.toml` 追加 `[[apps]]`，声明 `config_type = "repository"`，
   `file` 填该文件的地址（cnb 可直接填浏览器里的
   `https://cnb.cool/<组织>/<仓库>/-/blob/<分支>/gopanel.toml`，面板同步时自动换算为 raw）
3. 推送后在面板「设置 → 应用商店 → 仓库源 → 同步仓库」验证

### B. 直接写进商店仓库

1. 在 PanelStore 新建 `apps/<ident>.toml`
2. 在 PanelStore 的 `index.toml` 追加 `[[apps]]`（`file = "apps/<ident>.toml"`，
   `config_type = "store"`）
3. 推送后在面板「设置 → 应用商店 → 仓库源 → 同步仓库」验证

## 二、应用描述模板

```toml
# ============================================================
#  应用描述 — <应用名>
#  规范版本：gopanel.store/v1
# ============================================================
schema     = "gopanel.store/v1"
ident      = "example"                       # 全小写，建议与文件名一致
name       = "Example"                       # 卡片标题
version    = "1.2.3"                         # 不带 v 前缀（前端渲染为 v1.2.3）
category   = "数据库"                         # 应用市场的筛选分组
icon       = "https://example.com/icon.png"  # 缺省时按 homepage 推导 favicon
homepage   = "https://example.com"
repository = "https://github.com/owner/repo"
license    = "Apache-2.0"
author     = "owner"                          # 作者 / 团队名称（卡片展示，可留空）
author_url = "https://github.com/owner"  # 作者 / 团队主页（可选，卡片上作者名可点击）
summary    = "一句话简介，用于卡片展示"
tags       = ["数据库", "工具"]
type       = "docker"             # 应用类型：docker（缺省，compose 编排）/ binary（systemd 管理）/ package（原生安装包，见 spec 2.2）
arch       = ["amd64", "arm64"]   # 支持的 CPU 架构；缺省或空 = 不限
updated    = "2026-09-23"         # 应用最后更新时间，界面展示「最后更新」（可留空自动回退）

description = """
支持多行 Markdown 风格的详细介绍，展示在应用详情弹窗。
"""

# compose 模板：${VAR} 会被安装时填写的变量替换
compose = """
services:
  example:
    image: ${CHANNEL_IMAGE}
    container_name: ${STORE_APP_IDENT}
    restart: unless-stopped
    ports:
      - "${HOST_PORT}:8080"
    environment:
      PASSWORD: "${PASSWORD}"
      TZ: "${TIMEZONE}"
    volumes:
      - ./data:/app/data
"""

# 开发版：是否发布开发版与默认滚动标签（两者必须成对声明）
dev     = true
dev_tag = "dev"                     # 须是合法镜像 tag（如 dev / nightly）

# 版本类型（渠道）：安装时由用户选择，取值固定 stable / beta / dev
[[channels]]
name        = "stable"
label       = "稳定版"
image       = "${IMAGE}:${STORE_IMAGE_TAG}"  # 稳定版跟随版本 tag，开发版跟随滚动标签
default     = true
description = "生产环境推荐"

# 开发版渠道可省略：dev = true 时面板自动补充并沿用稳定版镜像模板
[[channels]]
name  = "dev"
label = "开发版"
image = "${IMAGE}:${STORE_IMAGE_TAG}"

# 安装 / 卸载由面板统一执行：应用描述不允许携带任何脚本
#（install / uninstall / upgrade 段已废弃并彻底移除，残留配置不再解析执行）
# 安装时勾选「自动启动」→ 面板执行 docker compose -f compose.yaml up -d
# 卸载时 → 面板执行 docker compose down（数据卷默认保留，可勾选一并删除）

# 安装参数：仅需在此声明，前端自动生成表单
# 镜像 tag 由 ${STORE_IMAGE_TAG} 统一决定（稳定版跟随版本 tag、开发版跟随滚动标签），
# 不要再声明「镜像版本 / 镜像标签」这类独立参数
[[options]]
name        = "IMAGE"
label       = "镜像源"
type        = "select"
default     = "owner/example"
description = "国内服务器建议选择加速源，镜像内容一致"
options = [
  { value = "owner/example", label = "官方源（Docker Hub）" },
  { value = "registry.example.com/owner/example", label = "国内加速" },
]

[[options]]
name        = "HOST_PORT"
label       = "宿主机端口"
type        = "port"
default     = "8080"
required    = true

[[options]]
name        = "PASSWORD"
label       = "登录密码"
type        = "password"
required    = true
min_length  = 16
charset     = "alphanumeric"
description = "生产环境务必设置"

[[options]]
name     = "TIMEZONE"
label    = "时区"
type     = "string"
default  = "Asia/Shanghai"
advanced = true

# 建议的卷与端口（实际以 compose 模板为准）
# uid / gid：镜像内进程的运行用户 / 组（Dockerfile 里的 USER）。声明后安装前会补齐
#      该目录并把属主递归调整为 uid:gid，容器内非 root 进程才能写入；支持数字 ID
#      或英文名称（如 uid = "www-data"，须在本机存在，名称不含特殊符号）；
#      两者都缺省表示不处理。
[[volumes]]
host      = "./data"
container = "/app/data"
uid       = 10001
gid       = 10001

# 配置类挂载（nginx / caddy / prometheus 等）建议再声明 [volumes.sync]：
# 宿主机路径不存在时，安装时由面板从容器里取出默认配置写进去，
# 用户不必先手工创建文件；宿主机已有文件不覆盖。
[[volumes]]
host      = "./conf.d"
container = "/etc/nginx/conf.d"

[volumes.sync]
from = "/etc/nginx/conf.d"   # 容器内源路径（文件或目录，绝对路径）

[[ports]]
host        = "8080"
container   = "8080"
type        = "http"
description = "Web 管理界面"
```

索引登记（PanelStore 的 `index.toml`）：

```toml
[[apps]]
ident = "example"
name  = "Example"
file  = "apps/example.toml"
```

## 三、编写要点

- **仓库唯一 KEY（appid）**：自建商店仓库建议在 `index.toml` 顶层声明
  `key = "..."`（1-120 位，仅字母、数字和 `. _ -`，同一符号不能连续出现）——
  面板用它登记应用与创建安装目录（`data/store/<key>/<ident>`），不随仓库
  地址写法变化；声明后面板只读采用，界面不可修改。未声明时按仓库地址自动生成。
- **`ident`**：同一个仓库内必须唯一，建议与描述文件名一致。
- **`version`**：写 `1.2.3` 而非 `v1.2.3`——前端统一渲染为 `v{version}`。
- **`category`**：决定应用市场的筛选分组；留空归入「其他」。
- **容器名**：统一用 `${STORE_APP_IDENT}`，避免与应用标识脱节。
- **持久化**：统一用绑定挂载 `./data:/<容器内目录>`，
  面板卸载只 `down` 不删数据（不勾选「删除数据卷」时），重装即可还原。
- **配置初始化**：应用自带一份可用的默认配置（`/etc/nginx/conf.d`、`Caddyfile`、
  规则文件等）时，在对应 `[[volumes]]` 声明 `[volumes.sync]`（`from` = 容器内源路径）。
  安装时面板按「`docker compose create`（不启动）→ `docker compose cp` → `up -d`」
  把默认配置落到宿主机缺失的路径，用户不必预先创建文件；宿主机已有内容一律不覆盖。
  目录与单文件都支持：`from` 在容器路径之下时只取该文件（如挂载
  `/etc/nginx/conf.d`、`from = "/etc/nginx/conf.d/default.conf"`）。
  失败缺省只告警（容器按现有配置启动），配置是启动硬前提时再声明 `require = true`。
  详见 [规范 · 配置初始化](spec.md#配置初始化-volumessync可选)。
- **挂载属主**：镜像里写了 `USER <uid>`（非 root）时，必须在对应 `[[volumes]]` 声明
`uid`（必要时再声明 `gid`），否则面板创建的宿主机目录容器进程写不进去；`uid` / `gid`
既支持数字 ID 也支持英文名称（须在本机存在，且名称不含特殊符号）；官方数据库镜像
（MySQL / PostgreSQL / Redis 等）会自行处理数据目录属主，无需声明。
- **变量**：模板里用到的每个 `${VAR}` 都必须先在 `[[options]]` 声明；
  系统另外注入 `${STORE_APP_IDENT}`、`${STORE_APP_NAME}`、`${STORE_APP_VERSION}`、
  `${STORE_IMAGE_TAG}`（镜像 tag，稳定版跟随版本 tag、开发版跟随滚动标签）
  以及 `${CHANNEL}`、`${CHANNEL_LABEL}`、`${CHANNEL_IMAGE}`。
  落盘时编排文件**原样保留 `${VAR}` 占位**（不内联实际值），取值只写同目录
  `.env`：docker compose 启动时自动读取 `.env` 插值，用户在 `.env` 修改同名键
  即覆盖生效（改配置无需重装）；`.env` 缺失的键插值为空字符串。
- **端口与防火墙**：模板里映射的宿主机端口务必在 `[[ports]]` 声明，且 `host`
  直接写 compose 里对应的 `${VAR}`（如 `${HOST_PORT}`），同时给出容器端口、访问
  类型 `type`（http / https / tcp / udp）与必填的 `description`（端口作用说明）。
  安装向导会把 `description` 显示在端口行下方，并支持逐行
  勾选「同步开放防火墙」——安装时面板按 `.env` 实际值调用系统防火墙放行
  （未启用 / 无权限自动跳过，不阻塞安装）；Docker 形态还可按行删除不需要的端口
  映射，删除后面板在渲染安装计划时把对应 compose `ports` 条目一并移除；
  不声明则端口区为空、无法联动放行。
- **特殊权限**：应用使用 `network_mode: host` / `privileged: true` /
  `cap_add` / 只读挂载宿主系统文件的，**必须**声明 `[permissions]`——
  `host_network` / `privileged` / `cap_add` / `system_files` 声明相应用途，
  `description` 写风险提示文案。安装向导会展示风险确认卡片，用户**未确认时安装
  被拒绝**（预览同样拦截）；实际权限授予以 compose 模板为准。
- **数据库关联**：需要数据库的应用（WordPress、Nextcloud 等）不要让用户手填
  连接信息——声明 `[database]` 段（`types` + 默认库名 `name`，可选再加 `user`
  默认账号用户名，安装表单会预填这两个默认值），安装时用户选择已有实例；
  需要同时关联多类实例（如堡垒机同时依赖 PostgreSQL 与 Redis）时改用多组写法
  `[[databases]]`，各组绑定互不冲突的变量名（默认名冲突会在解析时拒绝）。
  `types` 支持 `mysql` / `mariadb` / `postgresql` / `redis` / `valkey`
  （mariadb 归 mysql 组、valkey 归 redis 组，同组互相兼容；缺省 mysql+mariadb）。
  **SQL 类实例**（mysql/mariadb/postgresql）安装时面板自动创建库与随机账密；
  **Redis/valkey 实例**没有独立的库与账号概念，不建任何资源，应用直接使用实例的
  访问密码连接，面板仅注入 host / port / password 三个槽位变量（name/user 为空）。
  **必须关联**的应用（没有内置存储，连不上就起不来）
  加 `required = true`；**自带内置存储**（如 SQLite）的应用保持缺省 `false`，
  安装表单会出现「使用外部数据库」勾选，用户按需启用。
  **应用镜像读取的环境变量名各不相同时**，用 `[database.env]` 把 host / port / name /
  user / password 分别绑定到实际变量名（如 `name = "IPAM_GO_DB_NAM"`），
  面板把「变量名 = 值」写入 `.env`；未绑定的槽位回退默认名
  `DB_HOST` / `DB_PORT` / `DB_NAME` / `DB_USER` / `DB_PASSWORD`。
- **健康检查与多容器依赖**：需要展示「启动中 / 健康异常」状态或实现
  「前端等后端健康后再启动」时，声明 `[[healthchecks]]`（按服务给出
  http / cmd 探测），面板安装时注入编排、运行时感知健康；模板内配合
  `depends_on: { 服务名: { condition: service_healthy } }` 声明依赖顺序。
  详见 [规范 · 健康检查](spec.md#27-健康检查可选)；
  详见 [规范 · 数据库关联](spec.md#29-数据库关联可选)；
  注意声明后 `[[options]]` 不允许再定义与这些注入变量同名的参数。
- **自定义网络与固定 IP**：需要把容器放进确定网段、或给容器分配固定地址的应用
  （内网 IPAM、按网段放行防火墙、多容器固定互访地址），声明 `[[networks]]`——
  `name` 为网络名，`subnet` 为 IPv4 CIDR；要给某个服务固定地址时再写
  `service` 与 `static_ip`（须落在 `subnet` 内），需要稳定域名别名时写
  `aliases`；同名 `[[networks]]` 可重复出现，用于给同一自定义网络上的多个
  服务分别配置固定 IP / 别名（网络级配置以首条为准，后续只写挂载信息）；
  `attach_all = true` 可把该网络接入编排里的全部服务。面板安装时把声明注入
  编排顶层 `networks:`，并把固定 IP / 别名写进对应服务的 `networks.<名>`；
  服务间通信优先使用 compose 服务名（容器名）或 `aliases`，固定 IP 仅用于
  必须确定性地址的场景。编排里已声明同名网络时以模板为准（描述声明被忽略并
  告警）。
  **官方商店的应用不用写这一段**：安装向导默认使用引擎默认网络（不注入
  自定义网络）；面板同步时仍会为没有网络声明的官方应用补写 `gopanel-net`
  （网段按引擎固定：Docker `172.1.0.0/16`、Kiri `172.2.0.0/16`、
  Podman `172.3.0.0/16`），供用户在向导「选择网络」步骤中改选——选中时面板
  确保网络存在并把全部服务接入。只有你确实需要别的网段或固定地址时，才在
  自己描述里声明 `[[networks]]`（面板不会覆盖作者的声明）。
  详见 [规范 · 自定义网络](spec.md#28-自定义网络官方商店默认第三方可选)。
- **版本类型（渠道）**：可声明多个渠道并在安装时选择，镜像建议写在渠道的
  `image` 里、模板中统一用 `${CHANNEL_IMAGE}` 引用；渠道名只接受
  `stable` / `beta` / `dev`，未声明时视为单个「稳定版」。
- **多平台镜像源**：同一镜像在多个 registry 分发（Docker Hub + CNB / CCR 加速）
  时，只需一个「镜像源」select 参数，渠道 `image` 写成
  `image = "${DBX_IMAGE}:${STORE_IMAGE_TAG}"`——源由下拉决定，tag 由安装版本
  （开发版按滚动标签）决定，不要再声明独立的「版本 / 镜像标签」参数。面板会把
  引用**全量展开**后写入 `.env` 的 `CHANNEL_IMAGE`，安装向导第 2 步也会把最终
  镜像地址显示出来，用户选哪个源就拉哪个源。
- **支持架构**：多架构镜像（如官方 MySQL / Redis / PostgreSQL / DBX）建议显式写
  `arch = ["amd64", "arm64"]`；留空表示不限架构。当前主机架构不在列表内时，
  面板会拒绝安装，并可在应用市场按「仅支持本机架构」筛选。
- **最后更新**：发版或有意义的改动后更新 `updated`（如 `updated = "2026-09-23"`），
  面板卡片会显示「N 天前更新」、详情显示精确日期；留空时自动回退到文件时间/同步时间。
- **自注册文件**：放在应用仓库根目录并纳入版本控制；若应用仓库同时提供 GoPanel 商店
  索引，也可以让商店只登记地址（见第一节方式 A）。
- **`select`**：必须声明候选项，且 `default` 必须命中候选项。
- **密码类参数**：建议 `required = true`。规范不支持按条件省略环境变量，
  留空会把空串写进编排文件，多数镜像会因此启动失败或失去保护。
- **镜像源**：默认使用上游官方镜像；如需国内加速，按上面的
  「镜像源 select + 版本 select」范式把地址拆成两个变量。
- **容器生命周期**：由面板统一管理，无需应用脚本——安装勾选「自动启动」时面板执行
  `docker compose up -d`；卸载时面板执行 `docker compose down`（停止并删除容器），
  勾选「删除数据卷」时追加 `-v` 删除 compose 声明的卷。应用只需提供合规的 compose 模板。

### 参数类型速查

| type | 前端控件 | 校验 |
|------|---------|------|
| `string` / `url` / `email` / `path` | 单行输入框 | 必填 / 正则 |
| `text` | 多行文本域 | 必填 / 正则 |
| `password` | 密码框 | 必填 / 正则 |
| `number` | 数字输入框 | 数值范围 / 正则 |
| `port` | 数字输入框 | 1–65535 |
| `boolean` | 开关 | `true` / `false` |
| `select` | 下拉选择 | 必须命中候选项 |

> 未识别的 `type` 会降级为 `string`，`select` 未声明候选项时同样降级，
> 保证前端始终可以渲染（但请按规范书写，降级往往意味着配置写错了）。

## 四、校验与提交

```bash
# 1. 本地 TOML 语法自检（可选）
python3 -c "import tomllib,glob;[tomllib.load(open(f,'rb')) for f in ['index.toml']+glob.glob('apps/*.toml')]"

# 2. 提交并推送到 PanelStore（master 分支）
git add -A && git commit -m "feat: 新增 <应用名> 应用描述" && git push origin master
```

推送后回到面板：

1. 「设置 → 应用商店 → 仓库源」点击「同步仓库」
2. 同步成功 → 「应用市场」即可看到新应用并安装
3. 同步失败 → 「仓库源」列表会显示失败原因（解析失败 / 拉取失败），按提示修正

## 四点五、原生包应用接入

`type = "package"` 的应用使用 `[package]` 段：`types` 必填（仅 `rpm` / `deb`），
每种声明的格式必须有对应 `deb_url` / `rpm_url`；地址模板用
`${STORE_APP_VERSION}` 指向 GitHub Release tag，`${STORE_APP_VERSION_CORE}`
指向资产文件名版本，`${ARCH}` / `${RPM_ARCH}` 分别按 DEB 与 RPM 架构命名解析。
版本检测来自 `repository` 的 Git tag，注册前请确认官网包与发布资产同名同哈希。

仅登记除系统基础库外无外部依赖的自包含安装包；面板不解析或补装依赖。
完整字段与生命周期见 [spec.md](spec.md) 的「原生包应用」。

## 五、远端仓库源怎么被拉到

商店仓库既可以用本地目录，也可以用代码托管平台地址。面板会自行换算：

| 填写形式 | 实际拉取地址 |
|---------|-------------|
| cnb 仓库地址 `https://cnb.cool/<命名空间…>/<仓库>` | `https://cnb.cool/<命名空间…>/<仓库>/-/git/raw/<仓库源分支>/index.toml` |
| cnb 目录页 `https://cnb.cool/<命名空间…>/<仓库>/-/tree/<分支>[/子路径]` | `https://cnb.cool/<命名空间…>/<仓库>/-/git/raw/<分支>/...` |
| 静态直链 `https://example.com/store` 或 `.../store/index.toml` | `<地址>/index.toml`、`<地址>/apps/<ident>.toml` |
| 本地目录（如 `/data/mystore`） | 直接读文件系统 |

> cnb.cool 的 `/-/raw/` 只返回网页外壳，原始内容须走 `/-/git/raw/`，
> 所以 cnb 地址会被统一换算为该形式；目录页形式的分支取自地址本身，
> 仓库地址形式的分支取「仓库源」中配置的分支（缺省 `main`）。
>
> cnb 的命名空间层数不定（官方商店即三级 `liumou_site/Panel/PanelStore`），
> 仓库地址形式的整条路径都视为仓库；仓库内子路径请用目录页形式表达。
