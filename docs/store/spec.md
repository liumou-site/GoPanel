# 应用商店规范（gopanel.store/v1）

GoPanel 的应用商店不是「内置的一批应用」，而是一套**开放的仓库规范**：
任何人只要按本规范提供一个仓库（或一个目录），在
「设置 → 应用商店 → 仓库源」里填上地址，即可成为商店源。

- 应用元数据、安装参数、编排模板全部由仓库中的 **TOML** 描述
- 前端根据描述中的参数定义**自动渲染表单**，新增应用无需改动面板代码
- 仓库地址既可以是 `http(s)` 远端地址，也可以是**本地目录**

---

## 一、仓库结构

一个最小可用的仓库只需两个部分：

```
<仓库根>
├── index.toml            # 索引：本仓库收录了哪些应用（必需）
└── apps/
    ├── mysql.toml        # 应用描述（文件名可自定义，由索引引用）
    └── redis.toml
```

### 1.1 index.toml

```toml
schema      = "gopanel.store/v1"          # 规范版本
key         = "official"                  # 仓库唯一 KEY（appid，可选，见下方说明）
name        = "GoPanel 中心商店"           # 商店名称
description = "收录遵循规范的常用应用"       # 商店简介（可选）
homepage    = "https://example.com"       # 商店主页（可选）

[[apps]]
ident = "mysql"                # 应用唯一标识（必填）
name  = "MySQL"                # 展示名称（可选，缺省取描述文件中的 name）
file  = "apps/mysql.toml"      # 描述文件路径：仓库内相对路径，或应用自注册文件的绝对地址
config_type = "auto"           # 配置注册类型：auto（默认）/ store / repository

```

> `ident` 在**同一个仓库内**必须唯一；跨仓库出现同名应用时，两个应用都会展示，
> 互不覆盖。
>
> `file` 支持两种写法：
>   - **仓库内相对路径**（如 `apps/mysql.toml`），文件随商店仓库维护；
>   - **应用自注册文件的绝对地址**（如
>     `https://cnb.cool/owner/repo/-/git/raw/main/gopanel.toml`），
>     商店只登记地址、不保存副本，见 1.3。
>
> `config_type` 可选，用于显式声明配置来源：
>   - `auto`（缺省）：按 `file` 是否为 `http(s)` 地址自动判断；
>   - `store`：配置随商店仓库维护，`file` 必须是相对路径；
>   - `repository`：配置由应用仓库自注册，`file` 必须是绝对地址。
>
> 绝对地址可以是浏览器里的 CNB 文件页（`.../-/blob/<分支>/gopanel.toml`），
> 面板同步时会自动换算为 `.../-/git/raw/<分支>/gopanel.toml`；GitHub /
> GitLab / Gitee 的 `blob` 页面地址也会按各自 raw 规则换算。

#### 唯一 KEY（key，可选）

KEY 是仓库源在面板内的稳定标识（appid）：**应用登记与安装目录
`data/store/<key>/<应用 ident>` 都以它为准**，不随仓库地址写法变化。

- 由商店作者在 index.toml 顶层声明，**面板只读采用，界面不可修改**；
- 取值规则：1-120 位，仅允许字母、数字和 `. _ -`，且同一符号不能连续出现
  （面板统一转小写）；
- 未声明时面板按仓库地址自动生成兜底（同一地址恒定同一 KEY）；
- KEY 被修改后重新同步，面板自动把该仓库的应用与安装记录迁移到新 KEY 下，
  已安装应用建议重装一次以切换到新目录。

### 1.2 仓库地址写法

| 场景 | 填写示例 | 说明 |
|------|---------|------|
| 静态直链根目录 | `https://example.com/store` | 自动请求 `<地址>/index.toml` |
| 直链到索引文件 | `https://example.com/store/index.toml` | 原样请求 |
| cnb 仓库地址 | `https://cnb.cool/owner/repo`、`https://cnb.cool/org/sub/repo` | 整条路径即仓库（cnb 命名空间可多级），按仓库源的分支补全为 `/-/git/raw/<分支>/index.toml` |
| 代码托管平台目录页 | `https://cnb.cool/owner/repo/-/tree/main` | 自动换算为 `/-/git/raw/<分支>/<相对路径>`；仓库内有子路径时用此形式（如 `/-/tree/main/sub/index.toml`） |
| 本地目录 | `/data/mystore` 或 `./mystore` | 直接读取文件系统中的文件 |

> cnb.cool 的 `/-/raw/` 只返回网页外壳，因此 cnb 地址统一换算为
> `/-/git/raw/<分支>/...`；分支取自地址中的 `/-/tree/<分支>`，
> 仓库地址形式则取「仓库源」中配置的分支（缺省 `main`）。

### 1.3 应用自注册（gopanel.toml）

**统一规范**：应用项目在**仓库根目录**放一份 `gopanel.toml`，
内容与 2.x 描述的 `app.toml` 完全一致（同一套 `gopanel.store/v1` 字段）。
商店索引只需登记它的地址：

```toml
# 商店仓库的 index.toml
[[apps]]
ident = "dns-go"
name  = "DNS-Go"
config_type = "repository"
file  = "https://cnb.cool/owner/dns-go/-/blob/master/gopanel.toml"
```

这样做的好处：

- **单一数据源**：应用元数据、编排模板、安装参数都在应用自己的仓库里维护，
  改完推上去、面板点一次「同步仓库」即生效，商店侧无需改动；
- **第三方接入简单**：只要给一个仓库地址（根目录有 `gopanel.toml`）即可登记；
- 商店仓库仍可放描述文件（如上游没有独立仓库的镜像类应用），两种方式共存。

> 建议应用把 `gopanel.toml` 放在根目录并纳入版本控制；面板按
> 「索引条目 → 该地址」直接拉取，因此地址必须可匿名访问。浏览器里的
> CNB `/-/blob/<分支>/gopanel.toml` 文件页地址可直接登记，同步时自动
> 换算为 `/-/git/raw/<分支>/gopanel.toml`。

---

## 二、应用描述（app.toml）

### 2.1 元数据

```toml
schema     = "gopanel.store/v1"
ident      = "mysql"
name       = "MySQL"
version    = "8.4"
category   = "数据库"            # 缺省归入「其他」
icon       = "https://..."        # 缺省时按 website → homepage 推导 favicon
website    = "https://www.mysql.com"      # 应用官网（官方产品站，可选，见下方说明）
homepage   = "https://www.mysql.com"      # 应用主页（项目页 / 文档站，可选）
repository = "https://hub.docker.com/_/mysql"
open_source = false                       # 是否开源应用（缺省 false，见下方说明）
license    = "GPL-2.0"
author     = "Oracle"            # 作者 / 团队名称，卡片与安装向导都会展示
author_url = "https://www.oracle.com"  # 作者 / 团队主页（可选，卡片上作者名可点击）
publisher     = "GoPanel 商店"   # 发布者（应用发布主体名称，可选）
publisher_url = "https://example.com"  # 发布者主页（可选，卡片上发布者名可点击）
summary    = "一句话简介，用于卡片展示"
tags       = ["数据库", "SQL"]
description = """
支持多行 Markdown 风格的详细介绍。
"""
requires   = ["docker"]          # 运行前置条件（展示用）
type       = "docker"            # 应用类型：docker（缺省，compose 编排）/ binary（systemd 管理）/ package（原生安装包，见 2.2）
arch       = ["amd64", "arm64"]  # 支持的 CPU 架构；缺省或空 = 不限架构
updated    = "2026-09-22"        # 应用最后更新时间（可读日期，见下方回退规则）
```

> `type` 接受 `docker` / `binary` / `package` 三档，**缺省 `docker`**（存量应用不受影响）。
> 二进制应用（`type = "binary"`）不使用 compose，改由 `[binary]` 段描述；
> 原生包应用（`type = "package"`）使用 `[package]` 段，安装包自带 systemd 单元。
> 安装与生命周期见 2.2 章节末尾「二进制应用」与「原生包应用」。

> `arch` 取值与 Go 的 `GOARCH` 一致（`amd64` / `arm64` / `arm` / `386`），
> 也接受常见别名（`x86_64`、`aarch64`、`armv7` 等，自动归一）。
> 应用市场可据此筛选「支持本机架构」的应用，安装前后端会再次校验当前主机架构。

> `updated` 是应用的**最后更新时间**，界面用它展示「最后更新」
> （卡片显示相对时间，详情显示精确日期）。支持 `2026-09-22`、
> `2026-09-22 10:30:00`、RFC3339 等写法；**未声明或不可解析时自动回退**：
>
> 1. 描述文件的修改时间（本地目录仓库取文件 mtime；远端取 HTTP `Last-Modified`，
>    cnb 的 `/-/git/raw` 不返回该响应头）；
> 2. 索引文件的修改时间（同上）；
> 3. 本次同步时刻。

> `website` 是应用的**官网**（官方产品站，如 `https://www.mysql.com`），
> `homepage` 是**应用主页**（项目页 / 文档站 / 仓库页，如
> `https://github.com/owner/repo`）。两者语义不同、互不覆盖：
>
> - 「应用信息」里的**「访问官网」**按钮按 `website` → `homepage` → `repository`
>   依次回退，三者都为空时不显示该按钮；
> - 没有独立产品站的工具类 / 自研项目，把项目或文档地址写进 `homepage` 即可，
>   `website` 留空照样能跳到官网；
> - 缺省 `icon` 时的 favicon 推导同样按 `website` → `homepage` 取值，
>   官网是产品站时推出来的图标比仓库页更贴近品牌。

> `open_source` 声明应用是否为**开源项目**（缺省 `false`）：
>
> - 声明 `open_source = true` 时，`repository` **必须**填写，且必须是
>   **GitHub（github.com）、Gitee（gitee.com）、CNB（cnb.cool）** 三平台之一的
>   项目地址（支持带/不带协议、带 `.git` 后缀、CNB 多级 namespace 与
>   `/-/tree/<分支>` 等页面地址），否则描述文件无法通过同步校验；
>   开源且地址不受支持 / 缺失时，面板会拒绝该描述并提示作者修正；
> - 非开源应用（闭源 / 仅 Docker Hub 分发等）保持缺省 `false` 即可。
>
> **版本列表**（安装向导「安装版本」下拉）与 `open_source` 无关，取数来源按
> 部署类型分流：
>
> - **Docker 应用只认镜像标签**（2026-11-21 起的口径）：从渠道镜像 / 编排
>   `image` 行解析镜像引用，到对应镜像仓库查实际存在的 tag——CNB 制品库
>   （`docker.cnb.cool`）走 OpenAPI（需配置 `GOPANEL_CNB_TOKEN` 或
>   `GOPANEL_UPGRADE_TOKEN`，私有镜像可读），其余镜像源（Docker Hub / GHCR /
>   自建 Registry）走标准 Registry v2 `tags/list`（公开镜像匿名可读，CNB 公开
>   镜像未配置令牌时同样可用）；**项目 Git tag 完全不参与**——镜像被清理但
>   仓库 tag 还在的版本不会再出现在列表里，Docker 应用也不再要求可识别的
>   项目地址；
> - **二进制应用按项目 Git tag**（GitHub / Gitee 走公开 REST 接口，CNB 走官方
>   SDK），最新在前，无需在描述里手工维护版本清单；取数顺序为 `repository` →
>   描述文件所在仓库主页（自注册方式）→ `homepage`；
> - **本地快照优先**（2026-11-24 起）：版本列表由面板**每天同步一次**并落库到
>   `store_app_tag`，安装向导直接读本地、展示「最后更新」时间，进页面不再实时
>   请求远端；快照超过一天或应用描述（镜像 / 仓库地址）变更后自动重新取数，
>   过期时先返回旧列表再后台刷新；点「刷新版本」立即重新取数并更新快照；
> - 展示数量按「应用商店 → 商店设置 → 版本显示数量」（默认 3、最多 10）收敛，
>   落库保留全量 tag，调整数量后立即生效；
> - 默认选中**最新发布的 tag**（排序首位；同一版本的纯版本号优先于 `-alpine`
>   / `-otel` 等变体），与商店描述版本对应的 tag 标注「商店版本」；离线导入
>   应用与本地目录源不拉取；
> - 镜像仓库 / 平台不可用、列表为空时先保留上一次成功同步的列表，首次取不到
>   才**回退应用注册的 `version`**，安装向导只提示不阻断。
>
> **按 tag 安装**：选定 tag 随安装请求提交（`version` 字段），面板校验该 tag
> 确实存在于平台 tag 列表，并把安装版本覆盖为该 tag —— 模板中的
> `${STORE_APP_VERSION}` / `${STORE_IMAGE_TAG}` 都会解析为所选 tag，安装记录
> 同样落该版本。因此**上游发布了新版本（如 dns-go 在 CNB 发布 1.9.1）而商店
> 描述的 `version` 未同步时，用户无需等商店更新即可安装最新版**。
>
> 未提交 `version` 时，后端同样取平台最新 tag（与应用是否引用版本占位符无关）。
> **版本即镜像 tag 是唯一口径**：应用描述必须让镜像引用 `${STORE_IMAGE_TAG}`——
> 这是唯一推荐的写法。
>
> **硬编码 tag 的兜底（2026-11-24 起）**：仍有历史描述把版本号直接写进
> `image`（如 `image = "2fauth/2fauth:8.0.2"`）。这类应用在向导里选 / 填版本后，
> 面板会把渲染出的 `CHANNEL_IMAGE` 的 tag 段**改写为本次安装版本**（滚动标签渠道
> 优先取滚动标签；版本未知——平台 tag 列表不可用且无滚动标签——保持描述原样不动），
> 使预览、第 2 步编排 / `.env` 与真正拉取的镜像三处一致。改写发生时：
> 安装向导第 1 步的镜像预览会提示「已按所选版本改写」，安装计划同时给出一条
> 「应用描述未引用 `${STORE_IMAGE_TAG}`」的告警。**兜底不是推荐写法**：
> 地址与仓库 tag 的对齐（含 `v` 前缀）仍由应用作者负责，请尽早把描述改成占位符写法。
>
> **开发版例外**：渠道声明了滚动标签（`dev_tag`）时，镜像 tag 固定跟随滚动标签，
> 安装版本 tag 不参与渲染（见 2.3「开发版与滚动标签」）。
>
> **应用卡片版本展示**（2026-12-01 起）：卡片版本标签优先展示 `store_app_tag`
> 每日快照里的**平台最新版本**（版本形 tag 排序首位：Docker 应用取镜像仓库
> 实际 tag，二进制应用取项目 Git tag；`latest` / `dev` 等滚动标签不参与排序）。
> 快照缺失、应用描述（镜像 / 仓库地址）变更或平台取数失败时，才回退应用描述
> 里的 `version` 作为兜底。商店同步本身只读清单、不实时查 tag；快照由每日同步
> 与安装向导「刷新版本」更新。GitHub 匿名访问限流 60 次/小时，商店源应用较多时
> 建议配置 `GOPANEL_GITHUB_TOKEN` 提升额度；GitHub / Gitee 请求统一带
> `per_page=100`（Gitee 按最旧在前返回，tag 总数超过单页容量的仓库可能取不到
> 最新 tag）。

### 2.2 编排模板

`compose` 为多行字符串，其中 `${变量}` 会在安装时被替换：

```toml
compose = """
services:
  mysql:
    image: mysql:${STORE_IMAGE_TAG}
    container_name: ${STORE_APP_IDENT}
    ports:
      - "${HOST_PORT}:3306"
    environment:
      MYSQL_ROOT_PASSWORD: "${ROOT_PASSWORD}"
    volumes:
      - ./data:/var/lib/mysql
"""
```

系统会自动注入以下内置变量：

| 变量 | 含义 |
|------|------|
| `${STORE_APP_IDENT}` | 应用标识 |
| `${STORE_APP_NAME}` | 应用名称 |
| `${STORE_APP_VERSION}` | 应用版本 |
| `${STORE_IMAGE_TAG}` | 本次安装的镜像标签：渠道声明滚动标签（开发版）时取该标签，否则取安装版本 tag（见 2.3） |
| `${CHANNEL}` | 本次安装选择的版本类型名（`stable` / `beta` / `dev`） |
| `${CHANNEL_LABEL}` | 版本类型展示名（稳定版 / 测试版 / 开发版） |
| `${CHANNEL_IMAGE}` | 该版本类型声明的镜像（见 2.3） |

> 未定义的变量渲染为空字符串，不会导致安装中断。
>
> **生成的编排文件保留 `${VAR}` 变量占位**：安装落盘时模板里的每个 `${VAR}`
> 原样保留（不内联实际值），配合同目录的明文 `.env`（见
> [环境变量统一规范](env-file.md)）使用：
>
> - 实际取值（安装参数、渠道镜像 `CHANNEL_IMAGE`、数据库注入 `DB_*`/`CACHE_*`
>   等）全部写入 `.env`；docker compose 创建/重建容器时自动读取项目目录 `.env`
>   完成插值——用户在 `.env` 中修改同名键即覆盖生效，**改配置无需重装**；
> - `.env` 缺失的键插值为空字符串，行为与旧版「未定义变量渲染为空串」一致；
> - 手工向 `.env` 追加模板未引用的键同样进入容器（安装时不再把未知 `${VAR}`
>   固化为空字符串）。
>
> ```yaml
> services:
>   mysql:
>     image: ${CHANNEL_IMAGE}
>     environment:
>       MYSQL_ROOT_PASSWORD: "${ROOT_PASSWORD}"
> ```

#### 二进制应用（type = "binary"）

容器编排之外的第二种部署形态：`type = "binary"` 的应用不使用 compose，
改由 `[binary]` 段描述，安装时下载 .tar.gz 归档 → 解压到工作目录 →
定位可执行文件（chmod +x）→ 可选软链接 → 注册 systemd 单元，
服务全程由 systemd 管理（启停 / 日志 / 状态 / 卸载均按类型分派）。

```toml
schema     = "gopanel.store/v1"
type       = "binary"
ident      = "demo"
name       = "Demo"
compose    = ""            # binary 应用必须留空（与 [binary] 段互斥）

[binary]
url         = "https://example.com/demo-linux-${ARCH}.tar.gz"  # 仅支持 .tar.gz 归档；${ARCH} 按主机架构解析
binary_path = "demo-linux-${ARCH}"                             # 解压后可执行文件相对路径（同样支持 ${ARCH}）
symlink     = true                                             # 软链接到 /usr/local/bin
version_arg = "-v"                                             # 可选：执行 -v 取实际版本（应用内自更新后仍能正确比对）
unit        = """
[Unit]
Description=Demo

[Service]
ExecStart=${BINARY} --config ${WORKDIR}/config.toml
Restart=on-failure
"""
```

字段与校验：

| 字段 | 说明 |
|------|------|
| `type` | 应用类型：`docker`（缺省）或 `binary`；未声明归 docker，存量应用不受影响 |
| `[binary].url` | 归档下载地址，**必须以 `.tar.gz` 结尾**（面板只按 tar 处理，其余后缀拒绝）；支持 `${ARCH}` 架构占位符与 `${STORE_APP_VERSION}` 版本占位符（见下） |
| `[binary].binary_path` | 解压后可执行文件的相对路径（相对解压根），只允许字母数字 `. _ -` 与单层 `/` 子目录，禁止 `../` 与空白；同样支持 `${ARCH}` 占位符 |
| `[binary].symlink` | `true` 时安装把可执行文件软链接到 `/usr/local/bin`（命令行可直接调用） |
| `[binary].unit` | 应用自带的 systemd 单元配置，**必须包含 `[Service]` 段**；支持 `${WORKDIR}` / `${BINARY}` 占位符，落盘时替换为工作目录与可执行文件绝对路径 |
| `[binary].version_arg` | 可选。**当前版本输出参数**（如 `-v` / `--version` / `version`）：面板执行 `<binary_path> <version_arg>` 并从输出里提取第一个 `v?x.y.z` 形态版本号，作为「当前版本」用于可升级判定与界面展示。必须是单个参数（仅字母数字与 `. _ + - : = /`，不含空白与引号）。适配**应用内自更新**：应用自己升级后安装记录仍是旧版本，声明该字段后面板按实际运行版本比对 |

**多架构二进制（`${ARCH}` 占位符）**：归档地址与包内文件名按架构分发的应用
（如 Release 产物 `PasswordReset-server-linux-${ARCH}.tar.gz` 内装
`PasswordReset-server-linux-${ARCH}`），在 `url` / `binary_path` 里写
`${ARCH}`，安装时面板把它替换为当前主机架构（GOARCH 写法：`amd64` / `arm64` /
`arm` / `386`…，与顶层 `arch` 列表同一口径）。解析只发生在安装计划与预览里，
描述原文保持模板不变——同一份描述在 amd64 与 arm64 主机上各自解析出各自的
归档地址，配合 `arch = ["amd64", "arm64"]` 的架构门禁即可一份描述服务多架构。
**建议同时声明 `arch` 列表**：没有门禁兜底时，未发布对应架构归档的主机会在
下载 404 处失败，且日志里看不出原因（面板会在安装计划里提示）。

**版本占位符**：归档地址需要按版本分目录时写 `${STORE_APP_VERSION}`（选定 tag
优先，未选时取描述的 `version`）。**下载地址里**硬编码版本号的写法面板**不改写**
（硬编码兜底只作用于 Docker 应用的渠道镜像 tag，见 2.1「硬编码 tag 的兜底」）——
按 tag 安装仍会下载描述里那个旧版本，需要版本跟随时请改用占位符。

安装链路（后台任务逐步执行）：

1. 渲染安装计划（校验通过后才落盘；`url` / `binary_path` 里的 `${ARCH}`
   架构占位符在此按主机解析）→ 检查 `[[ports]]` 默认宿主机端口是否已被占用
   （冲突中止）→ 落 `.env` / `.env.example`（与 docker 类型统一的明文 .env
   规范，见 [env-file.md](env-file.md)）
2. 下载归档（curl -fsSL，失败回退 wget）→ `tar -tzf` 预检（拒绝 `../` 与
   绝对路径条目，防路径穿越）→ 解压到工作目录
3. 定位可执行文件 `chmod +x` → `symlink = true` 时软链接 → 渲染单元（替换
   `${WORKDIR}` / `${BINARY}`）→ 写入 `/etc/systemd/system/gopanel-<ident>.service`
   + `daemon-reload` → 勾选「自动启动」时 `enable` + `start`
4. 防火墙按 `[[ports]]` 声明放行；安装记录登记（`type` 落库）

启停 / 日志 / 状态 / 卸载按类型分派：电源 `systemctl start|stop|restart`、
日志 `journalctl -u gopanel-<ident> --no-pager`、状态 `systemctl is-active`
（running / stopped / failed / unknown）；卸载 `disable --now` → 删软链接
（仅当链接解析目标在应用工作目录内才删，防误删用户同名命令）→ 删单元文件 →
可选删目录 → 删安装记录。运行状态探测：工作目录不存在 `compose.yaml` 时按
systemd 处理；已安装列表的二进制应用端口取 `[[ports]]` 声明。

> `type = "binary"` 与 `compose` 互斥：同时声明时面板解析即拒绝；声明了
> `[binary]` 段但 `type` 非 `binary` 同样拒绝。

#### 原生包应用（type = "package"）

第三种部署形态：`type = "package"` 的应用不使用 compose，也不写自定义 systemd
单元。面板按 `[package].types` 与本机包管理器选格式，下载 `.deb` / `.rpm`
安装包并交给 `dpkg` / `rpm` 本地安装，服务由安装包自带的 systemd 单元管理。

```toml
schema     = "gopanel.store/v1"
type       = "package"
ident      = "demo"
name       = "Demo"
version    = "v0.3.2"
repository = "https://github.com/owner/demo"  # 版本检测取自该项目的 tag
open_source = true

[package]
types   = ["rpm", "deb"]   # 必填：仅 rpm / deb，去重保序
name    = "demo"           # 系统包名（版本查询 / 卸载用）
service = "demo"           # 包自带 systemd 单元名（不含 .service）
deb_url = "https://github.com/owner/demo/releases/download/${STORE_APP_VERSION}/demo_${STORE_APP_VERSION_CORE}_${ARCH}.deb"
rpm_url = "https://github.com/owner/demo/releases/download/${STORE_APP_VERSION}/demo-${STORE_APP_VERSION_CORE}-1.${RPM_ARCH}.rpm"
```

字段与校验：

| 字段 | 说明 |
|------|------|
| `[package].types` | **必填**，仅接受 `rpm` / `deb`，去重保序；缺失或含其它值直接判非法 |
| `[package].name` | 系统包名，只允许字母数字开头与 `. _ + -`；用于版本查询与卸载 |
| `[package].service` | 包自带 systemd 单元名，只允许字母数字开头与 `. _ @ -`；不含 `.service` |
| `[package].deb_url` / `rpm_url` | 必须为 `https`，后缀分别为 `.deb` / `.rpm`；声明了哪种格式就必须有对应地址，未声明格式的地址同样判非法 |
| 占位符 | `${ARCH}`=GOARCH（`amd64` / `arm64`，DEB 口径）；`${RPM_ARCH}`=`x86_64` / `aarch64`；`${STORE_APP_VERSION}`=原始 tag（`v0.3.2`，用于 `/releases/download/` 路径）；`${STORE_APP_VERSION_CORE}`=去 `v` 的 `0.3.2`（用于资产文件名）。其它 `${VAR}` 判非法 |

**版本对应**：非容器类型的安装版本来自项目 Git tag，因此地址模板里的 tag 段
与资产文件名会同步解析。注册前请确认官网安装包与 GitHub Release 资产同名、
同 SHA256；若两者脱节，应修正描述而不是回退到商店转存。

**无依赖约束**：只接受除系统基础库外无外部依赖的自包含安装包。面板执行
`dpkg -i` / `rpm -Uvh` 本地安装，**不解析、不自动补装依赖**；依赖缺失时安装
失败并在任务日志里给出包管理器原始输出。安装计划、向导与商店检查脚本均提示
该约束。

约束的另一层原因在离线链路：离线导出只打包主包本身、不含依赖，导到没有外网
也没有内网软件源的目标设备后无从补装。带外部依赖的包一旦进内网就是「装不上」，
因此这类应用不进商店。

安装链路：渲染计划（架构 / 渠道 / 必填项门禁 + 按 `types` 声明顺序选择本机
首个可用包管理器）→ 下载安装包（GitHub Release 资产可走现有加速链路）→
`dpkg -i` / `rpm -Uvh` → 勾选自动启动时 `enable` + `start` 包自带单元 →
防火墙 / 登记。状态、日志、启停、升级（只替换包并按原状态恢复服务）与卸载
（`disable --now` → `dpkg -r` / `rpm -e`）均按 `package` 类型分派，包自带
unit 与配置文件由包管理器处理，面板不删除系统单元文件。

> 面板写入的 `.env` 不注入包自带服务单元，仅作配置记录；需要改服务参数请用
> `systemctl edit <service>` drop-in。

### 2.3 版本类型（渠道）与支持架构

一个应用可以声明多个**版本类型**，安装时由用户选择；每个版本类型可对应不同镜像
（开发版追新、稳定版求稳）。取值固定三档：`stable`（稳定版）/ `beta`（测试版）/
`dev`（开发版），未声明时视为单个「稳定版」。

```toml
dev     = true                            # 是否发布开发版（见下方「开发版与滚动标签」）
dev_tag = "dev"                           # 开发版默认滚动标签（dev = true 时必填）

[[channels]]
name        = "stable"                    # 稳定版（缺省）
label       = "稳定版"                     # 可选，缺省用内置中文名
image       = "mysql:${STORE_IMAGE_TAG}"   # 镜像标签跟随安装版本 / 滚动标签（见下）
default     = true                        # 缺省渠道（有且仅有一个）
description = "生产环境推荐"                # 可选，鼠标悬停提示

[[channels]]
name    = "dev"
label   = "开发版"
image   = "mysql:${STORE_IMAGE_TAG}"      # 也可省略该渠道，dev = true 时面板自动补充
```

**开发版与滚动标签**：开发版跟随主线滚动构建，镜像 tag 通常不是版本号（`dev` /
`nightly`），因此规范用两个顶层字段声明「是否发布开发版」与「开发版默认滚动标签」：

```toml
dev     = true     # 是否发布开发版：开启后「版本类型」出现开发版
dev_tag = "dev"    # 开发版默认滚动标签（须是合法镜像 tag）
```

两者**必须成对声明**：`dev = true` 缺 `dev_tag`、或只写 `dev_tag` 不写 `dev`，
描述解析都会直接报错——只允许一种开发版写法，避免半套配置。

渠道镜像统一引用 `${STORE_IMAGE_TAG}`，**不需要再声明独立的「镜像标签」参数**：

- **稳定版 / 测试版**：`${STORE_IMAGE_TAG}` 取用户选定的版本 tag（未选时取应用
  注册的 `version`）——即「选择哪个版本，镜像 tag 就是哪个」；
- **开发版**：`${STORE_IMAGE_TAG}` 固定取该渠道的滚动标签（`dev_tag`），安装向导
  不再展示「安装版本」下拉，安装记录版本同样落该滚动标签（如 `dev`）；
- 也可在 `[[channels]]` 上单独写 `tag = "nightly"` 为某渠道指定滚动标签
  （开发版渠道未写时自动取 `dev_tag`）；未声明滚动标签的渠道，镜像 tag 跟随版本 tag；
- `dev = true` 而渠道列表未写开发版时，面板自动补一个开发版渠道并沿用缺省渠道的
  镜像模板。

编排模板中通过 `${CHANNEL_IMAGE}` 引用选中渠道的镜像：

```toml
compose = """
services:
  mysql:
    image: ${CHANNEL_IMAGE}
    ...
"""
```

要点：

- `name` 只接受 `stable` / `beta` / `dev`，其他取值会被忽略；
- 未标记 `default` 时取第一个渠道为缺省；
- **镜像 tag 只有 `${STORE_IMAGE_TAG}` 一种写法**（`${STORE_APP_VERSION}` 仅用于
  二进制下载地址）；`image` 里的镜像源等其它维度仍可引用安装参数；
- **多平台分发镜像**：同一应用在多个 registry 分发（如上游 Docker Hub + CNB
  加速源）时，把地址拆成 `[[options]]` 的「镜像源」下拉，再让渠道 `image`
  引用它 —— 用户选哪个源，`CHANNEL_IMAGE` 就渲染成哪个地址：

  ```toml
  [[options]]
  name    = "DBX_IMAGE"
  label   = "镜像源"
  type    = "select"
  default = "t8y2/dbx"
  options = [
    { value = "t8y2/dbx", label = "官方源（Docker Hub）" },
    { value = "docker.cnb.cool/dbxio.com/dbx", label = "国内加速（CNB）" },
  ]

  [[channels]]
  name    = "stable"
  image   = "${DBX_IMAGE}:${STORE_IMAGE_TAG}"
  default = true
  ```

- **展开是全量的**：`image` 里引用的变量若其值本身还含 `${...}`（如上例的
  `DBX_IMAGE` 也可由别的变量拼出），面板会**反复展开直到结果不再变化**
  （最多 8 轮，防变量间循环引用）。因为 docker compose 只对编排文件做一次
  变量插值、**不会对 `.env` 里的值再插值**，`CHANNEL_IMAGE` 落盘时必须是
  一条可直接使用的镜像地址，否则容器会拿带 `${...}` 的字面量去拉取；
- 单渠道应用也建议显式声明，便于在应用市场展示版本类型标签；
- **安装记录版本**：显式选择的版本 tag 优先，其次渠道滚动标签（开发版），
  再次从最终渲染的镜像地址提取版本形 tag（如 `postgres:18` → 18），最后才是
  描述的 `version`；因此已安装列表展示的就是实际安装的版本。

### 2.4 安装 / 卸载行为（由面板统一执行，应用不携带脚本）

应用描述**不允许携带任何脚本**：`install` / `uninstall` / `upgrade` 段已废弃并
彻底移除，描述中即使残留相关配置也不会被面板解析或执行。安装与卸载由面板原生执行：

- **安装**：面板写入渲染后的 `compose.yaml` 与 `.env`，勾选「安装后自动启动」时
  执行 `docker compose -f compose.yaml up -d`；
- **卸载**：面板执行 `docker compose -f compose.yaml down`（停止并删除容器），
  **数据卷默认保留**，勾选「删除数据卷」时追加 `-v` 一并删除 compose 声明的卷。

应用只需提供 `compose` 模板与 `[[options]]` 参数定义，容器生命周期完全由面板管理。

### 2.5 参数定义（前端自动渲染表单）

**这是本规范的核心**：应用只需声明参数，前端自动适配控件与校验。

```toml
[[options]]
name        = "HOST_PORT"        # 变量名（模板中的 ${HOST_PORT}）
key         = "PORT"             # 变量 key，缺省等于 name
label       = "宿主机端口"        # 表单标签，缺省等于 name
type        = "port"             # 控件类型，见下表
default     = "3306"             # 默认值
required    = true               # 是否必填
recommended = "3306"             # 推荐值（仅展示提示）
placeholder = "请输入 1-65535"
description = "请确认端口未被占用" # 帮助提示
group       = "网络"              # 分组名，同组参数聚在一起
advanced    = false              # 是否高级参数
pattern     = "^[a-z0-9-]+$"     # 额外正则校验
min         = 1                  # number 类型最小值
max         = 65535              # number 类型最大值
min_length  = 32                 # password 类型最小长度（按字节）
max_length  = 64                 # password 类型最大长度（按字节）
charset     = "alphanumeric"     # password 允许字符集（见下方说明）
visible_when = "ENABLE_TLS=true" # 条件显示（预留）

# type = "select" 时的候选项
options = [
  { value = "8.4", label = "8.4（推荐，LTS）" },
  { value = "8.0", label = "8.0" },
]
```

#### 支持的参数类型

| type | 前端控件 | 校验 |
|------|---------|------|
| `string` | 单行输入框 | 必填 / 正则 |
| `text` | 多行文本域 | 必填 / 正则 |
| `password` | 密码框 | 必填 / 正则 / 长度 / 字符集 |
| `number` | 数字输入框 | 数值范围 / 正则 |
| `port` | 数字输入框 | 1–65535 |
| `boolean` | 开关 | `true` / `false` |
| `select` | 下拉选择 | 必须命中候选项 |
| `url` | 单行输入框 | 必填 / 正则 |
| `email` | 单行输入框 | 必填 / 正则 |
| `path` | 单行输入框 | 必填 / 正则 |

> 未识别的 `type` 会**降级为 `string`**，保证前端始终可以渲染；
> `select` 未声明候选项时同样降级为 `string`。

#### 密码参数约束（JWT 密钥 / 会话密钥等）

`password` 类型额外支持 `min_length`、`max_length` 与 `charset`，用于声明
应用镜像对密钥的硬性要求。安装向导的「生成随机密码」会按这些约束生成，
提交前后端还会再校验一次：

```toml
[[options]]
name        = "JWT_SECRET"
label       = "JWT 密钥"
type        = "password"
required    = true
min_length  = 32          # 至少 32 字节
max_length  = 64          # 至多 64 字节
charset     = "alphanumeric" # 不能有特殊符号
placeholder = "可点击右侧按钮生成，或执行 openssl rand -hex 32"
```

- 长度按**字节**计算；纯 ASCII 密钥与字符数一致。
- `charset` 取值：`alphanumeric`（字母+数字）、`letters`（字母）、
  `digits`（数字）、`hex`（十六进制）、`base64`（Base64 字符）；
  留空表示输入不限制字符集，但「生成随机密码」仍默认用字母数字。
- 只声明 `min_length` 时，生成器生成长度 = `max(min_length, 16)`；
  同时声明 `max_length` 时按 `max_length` 生成（须落在范围内）。
- 这些约束只对 `password` 类型生效；`pattern` 仍然可用，且会同时校验。

#### 示例：JWT 密钥最小长度

```toml
[[options]]
name       = "JWT_SECRET"
label      = "JWT 密钥"
type       = "password"
required   = true
min_length = 32
charset    = "alphanumeric"
```

### 2.6 卷与端口建议（可选）

```toml
[[volumes]]
host      = "./data"             # 相对路径基于应用工作目录
container = "/var/lib/mysql"
read_only = false                # 挂载权限：缺省 false（可读写）；只读必须显式声明 true
uid       = 999                  # 属主：数字 UID 或英文用户名（空 = 不调整属主）
gid       = 999                  # 属组：数字 GID 或英文组名（空 = 缺省取 uid）

# 可选：配置初始化。宿主机路径不存在时从容器内复制这份默认配置过来
# （已存在的宿主机文件不覆盖），见 2.6 的「配置初始化」小节
[volumes.sync]
from = "/etc/nginx/conf.d"

[[ports]]
host        = "${HOST_PORT}"    # 宿主机端口：数值或 ${VAR} 安装参数占位（按 .env 实际值放行）
container   = "80"
protocol    = "tcp"              # 发布协议：tcp（缺省）/ udp
type        = "http"             # 访问类型：http / https / tcp / udp（缺省 tcp）
description = "Web 管理界面"      # 必填：端口作用说明，安装向导逐行展示

[[ports]]
host        = "5353"
container   = "5353"
protocol    = "udp"              # 协议为 udp 时 type 缺省按 udp 处理
type        = "udp"
description = "DNS 服务端口"      # 必填：说明这个端口给用户做什么
```

这两段用于界面展示与规划提示，实际以 `compose` 模板为准：

- **端口段**：每个 `[[ports]]` 必须声明 `description`（端口作用说明，如
  「Web 管理界面」「数据库连接端口」「HTTP/3 QUIC」），安装向导会把它显示在
  对应端口行下方，帮助用户判断哪些端口需要开放或创建上游；缺少 `description`
  的模板会被商店模板仓库（PanelStore）的规范检查 `scripts/store-spec-check.py`
  判红。安装向导
  据此渲染端口行（宿主机端口可编辑、支持 `${VAR}` 安装参数占位），并可逐行
  选择「同步开放防火墙」——安装执行时面板按 `.env`
  变量表求值（`${VAR}` 替换为实际值）后调用系统防火墙放行该宿主机端口
  （参考 1Panel 安装表单的 allowPort 交互）；未启用防火墙 / 无可用实现 /
  权限不足时自动跳过并提示，**不阻塞安装**。Docker 形态还支持逐行删除端口
  映射：安装计划会从 compose 中移除该 `[[ports]]` 对应的 `ports` 条目，只保留
  用户留下的端口；未在 `[[ports]]` 声明的边车端口不受影响。因此 `host` 建议
  直接写 compose 里对应的 `${VAR}`（如 `${HOST_PORT}`），用户修改端口参数后
  放行条目自动跟随，避免「展示 80、实际 8080」错位；安装任务还会在落盘前
  检查这些宿主机端口是否已被本机其它进程 / 容器占用（只有 `EADDRINUSE` 判为
  冲突，非 root 绑定低端口的权限错误不算；本应用自身容器占用放行），冲突即
  中止安装并提示修改端口，避免启动阶段才失败；被删除的端口不参与该检查；
- 其中 `type` 为**访问类型**，决定已安装列表里端口卡片的行为：
  - `http` / `https`：Web 端口。已安装列表把端口渲染为可点击链接，拼接规则为
    `http(s)://<面板访问地址>:<宿主端口>`（协议与访问地址无关，由 `type` 决定），
    如 DBX、2FAuth 等管理界面；
  - `tcp`：数据库等非 Web 端口（如 MySQL 3306），只展示不跳转；
  - `udp`：DNS 等 UDP 服务端口（如 53），只展示不跳转；
  - 缺省 / 未知取 `tcp`（不跳转，安全兜底）。协议为 `udp` 且未声明 `type` 时按
    `udp` 处理。应用未覆盖到的实际发布端口同样按 `tcp` 处理。
- **`read_only`**（布尔，缺省 `false`）：挂载权限。**默认可读写**；需要只读挂载
  （如配置文件、静态资源等容器内不应改写的目录）时必须**显式声明
  `read_only = true`**。声明后，安装时面板会把编排文件中对应容器路径的卷条目
  改写为只读（短语法补 `:ro` 后缀、长语法补 `read_only: true`），模板自带的
  `:ro` 不受影响；安装向导的挂载配置行会回填只读标记，用户可逐行调整。
- **`uid` / `gid`**：镜像内进程若以非 root 用户运行（例如 `USER 10001`），
面板创建的宿主机目录它无法写入。声明后，**安装前**面板会：
1. 补齐缺失的挂载目录（`0755`）；
2. 递归把目录及其内容属主调整为 `uid:gid`（含上次安装留下的数据）。

`uid` / `gid` 既可以是数字 ID（`uid = 10001`），也可以是英文用户名 / 组名
（`uid = "www-data"`）——英文名称会在面板所在宿主机解析，因此名称必须已存在。
名称只允许英文字母、数字、下划线与中划线（且不能以数字 / 中划线开头），**禁止
其他特殊符号**，校验不过的应用描述在解析阶段就会被拒绝。只声明 `uid` 时 `gid`
缺省取 `uid`；只声明 `gid` 时保留原属主、仅调整属组；两者都为空表示不调整。

安装日志会回显处理结果（`[挂载目录权限] ...`）；面板非 root 运行时调整失败只提示
告警与手工命令，不阻断安装。仅处理**相对路径**挂载，宿主机绝对路径只做提示。
官方 MySQL / PostgreSQL / Redis 等镜像会自行处理数据目录属主，无需声明。

#### 配置初始化 `[volumes.sync]`（可选）

挂载有两个方向，配置文件类挂载最怕走成第一个：

| 宿主机状态 | 行为 |
| --- | --- |
| 宿主机已有文件 / 目录 | 挂载**覆盖**容器内的同名路径（容器自带默认配置看不见了） |
| 宿主机路径不存在（或是一个空目录） | 容器里的默认配置被空目录盖住，镜像可能直接启动失败 |

nginx / caddy / prometheus 这类应用随身带着一份能跑的默认配置，让用户先在宿主机
手工创建文件（还得知道该写什么）才能安装，显然不合理。声明 `[volumes.sync]` 后，
安装时面板替你补上这一步：

```toml
[[volumes]]
host      = "./conf.d"
container = "/etc/nginx/conf.d"

[volumes.sync]
from    = "/etc/nginx/conf.d"   # 容器内源路径（文件或目录，必填，绝对路径）
# skip  = false                 # 显式关闭同步（缺省关闭即不写这一段）
# require = false               # 同步失败是否中断安装（缺省 false：仅告警）
```

行为与边界：

- **只在宿主机缺失时复制**：目标路径已存在（文件或目录）就完全不碰——用户改过的
  配置是用户资产，升级时同样不覆盖；
- **不启动镜像也能取文件**：面板按「`docker compose create`（仅创建容器，不执行
  镜像入口）→ `docker compose cp` 复制 → `up -d` 启动」的顺序执行，因此
  「配置缺失就退出」的镜像一样适用；对已存在的容器（重装 / 升级）直接 `cp`，
  不再重建；
- **同步范围按容器路径推导**：容器路径就是 `from`，或 `from` 在容器路径之下
  （如挂载 `/etc/nginx/conf.d`、`from = "/etc/nginx/conf.d/default.conf"`，
  只取这一个文件）都支持；两者没有包含关系的声明在解析阶段被拒绝；
- **用户改写的宿主机路径优先**：安装向导里改了宿主机路径，同步落到用户选定的位置；
- **失败不阻断**：缺省只告警（容器按现有配置启动，用户可在日志里看到原因并手工
  补文件）；确实需要「没同步成功就不该继续」的场景（配置是启动硬前提）声明
  `require = true`，此时同步失败中断安装。`require` 与 `optional` 不能同时为真；
- `uninstall` 不会删除这些文件（数据目录保留由 `down` 语义决定，与同步无关）。

> 挂载单位的建议：需要整套配置目录时按目录挂载（`host = "./conf.d"`、
> `container = "/etc/nginx/conf.d"`）；只想取其中一份时把 `host` 与 `container`
> 都指到那个文件（如 `host = "./nginx.conf"`、`container = "/etc/nginx/nginx.conf"`，
> `from` 指向容器内对应的一份）。同步是「宿主机缺什么补什么」，与挂载单位无关——
> 目录挂载同步整目录，文件挂载同步单个文件。

### 2.7 健康检查（可选）

```toml
[[healthchecks]]
service      = "backend"           # 服务名（compose services 键，必填）
type         = "http"              # http / cmd（缺省 http）
port         = "${BACKEND_PORT}"   # http：容器内探测端口，支持安装参数
path         = "/health"           # http：探测路径（缺省 /health）
host         = "127.0.0.1"         # http：探测地址（缺省 127.0.0.1）
# command    = "wget -q -O /dev/null http://127.0.0.1:12389/health"
                                    # cmd：完整探测命令（在容器内执行）
interval     = 30                  # 检查间隔秒（缺省 30）
timeout      = 10                  # 单次超时秒（缺省 10）
retries      = 3                   # 判定不健康所需失败次数（缺省 3）
start_period = 60                  # 启动宽限期秒（缺省 0）
```

声明的作用（安装时与运行时两段）：

- **安装时注入**：面板把声明写入编排文件对应服务的 `healthcheck` 段
  （`type=http` 自动生成 wget/curl 双回退探测命令；`type=cmd` 原样执行声明命令）。
  服务在编排里已自带 `healthcheck` 时跳过注入并告警（模板优先）；
- **运行时状态感知**：已安装列表的运行状态会读取容器健康结果——
  `running`（全部健康或未声明健康检查）/ `starting`（健康检查尚在启动宽限）/
  `unhealthy`（任一容器不健康）；
- **多容器依赖编排**：配合编排模板里的 `depends_on` 健康条件，可实现
  「依赖服务健康后再启动」的启动顺序：

  ```yaml
  frontend:
    depends_on:
      backend:
        condition: service_healthy
  ```

  面板执行的 `docker compose up -d` 会等待 `backend` 健康后再创建 `frontend`。

声明字段支持 `${VAR}` 安装参数（如 `port = "${BACKEND_PORT}"`）；同一服务重复
声明取第一条；服务不存在、`http` 缺端口、`cmd` 缺命令或类型未知的声明在解析
阶段被丢弃，不影响安装。

### 2.8 自定义网络（官方商店默认补写，第三方可选；安装向导可改选）

需要把容器放进确定网段、并为其分配固定地址的应用（内网 IPAM、按网段放行
防火墙、多容器固定互访地址），用 `[[networks]]` 声明网络。

> **安装默认使用引擎默认网络，gopanel-net 已存在时可选**：安装向导新增
> 「选择网络」步骤，默认「引擎默认网络」——编排不注入任何自定义网络，容器
> 落在 compose 项目网络；第二步只列出当前引擎实际存在的网络，`gopanel-net`
> 已存在时可直接选择（面板会在安装前确保并校正其网段），其它已存在网络也可
> 选择。改选后编排以 external 方式引用所选网络并接入全部服务；未列出的网络
> 不会被选中，安装不会引用不存在的网络。
>
> 面板同步官方商店时仍会为没有声明网络的应用补写 `gopanel-net` 声明（幂等，
> 只在向导选中它时生效，默认选择会被渲染期剥离）；应用作者自己声明了
> `[[networks]]` 的应用原样保留（作者更清楚该放哪个网段），作者声明与向导
> 选择可并存（同名时引用合并、作者的静态 IP 语义不变）。
>
> ```toml
> [[networks]]
> name     = "gopanel-net"
> external = true                # 面板统一创建，编排只引用
> official = true                # 面板补写标记；应用作者无需手写
> ```
>
> gopanel-net 的网段由面板按当前引擎在运行期决定，不在描述里写死：
> Docker `172.1.0.0/16`、Kiri `172.2.0.0/16`、Podman `172.3.0.0/16`——同一台
> 机器上三个引擎各占一段，互不冲突，也不占用 Docker 给自定义网络自动分配的
> `172.17`-`172.31` 与应用作者常用的 `172.30`；网段被宿主机占用时回退引擎
> 自动分配。
>
> 选 gopanel-net 时面板在安装前确保该网络存在，并把编排里**所有未使用
> `network_mode` 的服务**显式接入；已有的 `gopanel-net` 若是面板写过的旧网段
> （`10.99.0.0/16`、`172.30.0.0/16` 或其它引擎的段），面板会尝试按当前引擎的
> 网段重建；网络仍被容器占用时本次沿用旧网段并在任务日志中提示，不会阻断
> 安装。补写与替换都认 `official` 标记（也认「`gopanel-net` + 面板写过的子网」
> 的老描述），手写的声明一条不动。

```toml
[[networks]]
name       = "app-net"         # 网络名（compose networks 键，必填）
driver     = "bridge"          # 驱动：bridge（缺省）/ overlay
subnet     = "172.20.0.0/16"   # IPAM 子网（IPv4 CIDR，固定 IP 时必须声明）
gateway    = "172.20.0.1"      # 网关（可空，缺省取子网首个可用地址）
external   = false             # 是否外部已存在网络（true 时不创建、不改配置）
attach_all = false             # 是否把该网络接入编排里的全部服务（跳过 network_mode 服务）
service    = "backend"         # 接入网络/分配固定 IP 的服务名（compose services 键，可空）
static_ip  = "172.20.0.9"      # 该服务的固定 IPv4（须落在 subnet 内，可空）
aliases    = ["api"]           # 该服务在此网络上的别名（可空，容器名/DNS 别名互通）
```

声明的作用：

- **安装时注入顶层 `networks:`**：面板把声明写入编排文件的顶层 networks 段
  （`driver`、`ipam.config.subnet` / `gateway`）；`external = true` 只写
  `external` 与 `name`，要求网络已存在（面板不创建该网络）；
- **同一网络可挂多个服务（各自固定 IP）**：同名 `[[networks]]` 允许多条，
  网络级配置（`driver` / `subnet` / `gateway` / `external`）以首条为准、后续
  条目省略的字段自动继承，显式冲突直接报错；顶层网络声明只写一次，每条按
  `service` 把对应服务接入网络并写入各自的 `static_ip` / `aliases`：

  ```toml
  [[networks]]
  name      = "netconverge-net"
  subnet    = "10.202.0.0/24"
  attach_all = true             # 所有服务（含未单独列出的）都接入该网络
  service   = "backend"
  static_ip = "10.202.0.10"
  aliases   = ["api"]

  [[networks]]
  name      = "netconverge-net" # 同名：只写挂载信息，网络配置继承上一条
  service   = "frontend"
  static_ip = "10.202.0.11"
  aliases   = ["web"]
  ```

- **服务接入与固定 IP / 别名**：声明了 `service` 的服务会在其 `networks` 段
  以长语法 `{ <网络>: { ipv4_address, aliases } }` 接入；`static_ip` 写入
  `ipv4_address`，`aliases` 合并进服务的网络别名（保留模板已有别名）。服务
  原本用短语法列出网络时整个列表升级为长语法（compose 不允许混用两种写法）；
  `attach_all = true` 时该网络接入全部非 `network_mode` 服务，服务之间可直接
  使用 compose 服务名（容器名）通过内置 DNS 通信，无需固定 IP；
- **模板优先**：编排文件里已声明同名网络时，描述文件的同名声明被忽略并告警，
  避免覆盖作者手写的完整网络配置；

> 建议应用间的服务发现优先使用 compose 服务名（如 `http://backend:12339`）
> 或 `aliases` 声明稳定别名，固定 IP 仅用于确实需要确定性地址的场景（如
> IPAM 初始化、按地址放行的防火墙）。

声明字段支持 `${VAR}` 安装参数；运行时网络由 `docker compose` 按声明创建。
`official = true` 是**面板补写标记**，应用描述里手写它没有意义（会被规范化与
校验丢弃重写）。
校验在解析阶段完成，以下情形直接报错（不等到安装才失败）：非法网络名被丢弃、
子网不是合法 IPv4 CIDR、网关不在子网内、声明了固定 IP 却缺 `service` 或
`subnet`、固定 IP 不在子网内、同一网络对同一服务重复声明、同一网络两个服务
占用同一固定 IP、同名网络的网络级配置冲突、声明 `aliases` 缺 `service` 或
别名非法。`external = true` 与 `subnet` 同时声明时以 `external` 为准
（不写 ipam）。

> 面板的「容器 → 网络与命令」也能在**手动创建容器**时选择自定义网络并填写
> 固定 IP，与这里的声明走同一套校验口径（网络存在、驱动为 bridge / overlay、
> 地址在子网内且未被占用）。

### 2.9 数据库关联（可选）

需要数据库的应用可以声明 `[database]` 段：安装时用户从「数据库管理」中选择
一个已有实例进行关联，并把连接信息按绑定的变量名写入 `.env`、渲染进
compose 模板。按实例类型分两种语义：

- **MySQL / MariaDB / PostgreSQL**：面板在该实例上**同步创建数据库与专属
  账号**（用户名 / 密码默认随机生成，均可修改）；
- **Redis / valkey**：没有独立的库与账号概念，**不创建任何资源**——应用直接
  使用实例自身的访问密码（requirepass）连接，面板仅注入地址 / 端口 / 密码
  三个槽位的变量（`name` / `user` 槽位为空时不注入，避免覆盖镜像内合理缺省），
  安装期确认实例连通，密码为空视为免密实例。

一个应用需要**同时关联多类实例**时（如堡垒机同时依赖 PostgreSQL 与 Redis），
改用多组写法 `[[databases]]`，每组声明各自的 `types` / `name` / `required`，
并按需绑定变量名：

```toml
[[databases]]
types    = ["postgresql"]   # 第 1 组：SQL 类，面板自动建库建号（默认 DB_* 变量名）
name     = "jumpserver"
required = true

[[databases]]
types    = ["redis", "valkey"]  # 第 2 组：Redis 类，复用实例访问密码
required = true

[databases.env]                 # 多组时必须绑定互不冲突的变量名
host     = "REDIS_HOST"
port     = "REDIS_PORT"
password = "REDIS_PASSWORD"
```

`[database]` 与 `[[databases]]` 只能声明其一；多组时安装表单按组渲染、
逐组选择实例，`required` 按组生效。

```toml
[database]
types    = ["mysql", "mariadb"]  # 可关联的实例类型：mysql / mariadb / postgresql / redis / valkey
                                 # mariadb 归 mysql 组、valkey 与 redis 协议兼容归 redis 组（同组互相兼容）
                                 # 缺省 ["mysql", "mariadb"]
name     = "wordpress"           # 默认数据库名（仅 SQL 类），缺省取应用 ident；用户安装时可修改
user     = "wp_user"             # 默认数据库用户名（仅 SQL 类，可选），缺省随机生成；用户安装时可修改
required = true                  # 是否必须关联；缺省 false（见下方「关联方式」）
```

#### 绑定变量名（应用镜像读取的环境变量名各不相同时必须声明）

不同应用镜像读取数据库配置的环境变量名不一样（如 `IPAM_GO_DB_NAM` 表示数据库名）。
用 `[database.env]` 把五个连接参数分别绑定到应用实际读取的变量名上，
**面板负责把「变量名 = 值」生成到 `.env`**：

```toml
[database]
name = "ipam"

[database.env]
host     = "IPAM_GO_DB_HOST"   # 数据库地址绑定的变量名
port     = "IPAM_GO_DB_PORT"   # 端口绑定的变量名
name     = "IPAM_GO_DB_NAM"    # 数据库名绑定的变量名
user     = "IPAM_GO_DB_USER"   # 用户名绑定的变量名
password = "IPAM_GO_DB_PASSWORD" # 密码绑定的变量名
```

- 绑定后安装时 `.env` 中会出现 `IPAM_GO_DB_NAM=<面板创建的库名>` 等条目，
  compose 模板直接引用这些变量名（compose 会自动读取同目录 `.env`）；
- **未绑定的槽位回退内置默认名**：host → `DB_HOST`、port → `DB_PORT`、
  name → `DB_NAME`、user → `DB_USER`、password → `DB_PASSWORD`。
  因此应用完全控制 compose 与变量名时可以全部声明，简单应用则直接用默认名；
- 五个槽位只允许绑定不同的变量名（同名会在解析时报错）。

compose 模板直接引用绑定的变量名（默认名示例）：

```toml
compose = """
services:
  wordpress:
    image: ${CHANNEL_IMAGE}
    environment:
      WORDPRESS_DB_HOST: "${DB_HOST}"
      WORDPRESS_DB_PORT: "${DB_PORT}"
      WORDPRESS_DB_NAME: "${DB_NAME}"
      WORDPRESS_DB_USER: "${DB_USER}"
      WORDPRESS_DB_PASSWORD: "${DB_PASSWORD}"
"""
```

规则与行为：

- **关联方式**：`required = true`（如 WordPress 这类没有内置存储的应用）安装表单
  必须选择实例；缺省 `false`（如内置 SQLite 存储的 dns-go 类应用）安装表单出现
  「使用外部数据库」勾选，**默认不勾选**——不勾选时不注入任何数据库变量，
  应用回退内置存储，勾选后才创建库与账号并注入变量（无可用实例时先在
  「数据库管理」添加实例，或从商店安装数据库应用）；
- **幂等创建（SQL 类）**：MySQL/MariaDB 用 `CREATE DATABASE IF NOT EXISTS` +
  `CREATE USER IF NOT EXISTS` + 密码同步 + `GRANT ALL PRIVILEGES ON \`库名\`.*`；
  PostgreSQL 无 `IF NOT EXISTS` 形态，经 `pg_database` / `pg_roles` 系统表判存后
  `CREATE DATABASE` / `CREATE USER`（已存在则 `ALTER USER` 同步密码）+
  `GRANT ALL PRIVILEGES ON DATABASE`，重复安装 / 重新配置安全重跑；
- **账号授权主机**：MySQL/MariaDB 固定为 `%`，PostgreSQL 账号无主机维度
  （面板记录固定 localhost）；库名 / 用户名仅允许字母数字下划线，
  密码仅允许字母数字（8–64 位），由面板生成的随机值天然满足；
- **注入地址**：远程实例取实例配置的地址；本机容器与宿主机实例统一注入
  `host.docker.internal:端口`，并由面板**自动为编排文件每个服务补写
  `extra_hosts: ["host.docker.internal:host-gateway"]`**（模板已声明的服务
  跳过），应用容器经宿主机网关访问实例的映射端口。要求实例端口映射到
  `0.0.0.0` 或网关地址（商店数据库应用默认如此），宿主机实例需监听非回环
  地址；映射注入失败时安装计划给出告警，可手工补写；
- **保留变量**：声明数据库关联后，`[[options]]` 不允许再定义与注入变量同名的
  参数（各组默认与绑定的变量名，解析时拒绝）；**多组声明的注入变量名必须互不
  冲突**——恒为 Redis/valkey 的组只占 host / port / password 三槽，其余组占五槽，
  两组回退到同一默认名（如都用 `DB_HOST`）时解析拒绝，需用 `[databases.env]`
  显式区分；
- **面板登记（SQL 类）**：创建的库与账号会登记到「数据库管理」（描述标记
  「商店应用关联创建」），卸载应用**不会**删除已创建的库与账号，可随时在
  数据库管理中查看或清理；Redis/valkey 关联不产生库 / 账号记录。

### 2.10 特殊权限声明（可选）

需要突破容器隔离能力的应用（host 网络、特权容器、内核能力、系统文件挂载），
必须在 `[permissions]` 中**显式声明**：安装向导会展示风险提示并要求用户**勾选确认**，
**未确认时安装被拒绝**（预览同样拦截）。实际的能力授予仍以 `compose` 模板为准，
声明只用于风险提示与安装门禁：

```toml
[permissions]
host_network = true              # host 网络模式（network_mode: host）
privileged   = false             # 特权容器（privileged: true，等同于完整宿主机权限，慎用）
cap_add      = ["NET_RAW", "NET_ADMIN"]   # compose 的 cap_add 附加内核能力
system_files = ["/etc/machine-id", "/sys/class/dmi/id/product_uuid"]  # 只读挂载的系统文件（绝对路径）
description  = "授权指纹需读取宿主机网卡与机器标识：容器使用 host 网络模式直接监听宿主机端口，附加 NET_RAW / NET_ADMIN 能力用于 ARP 扫描与在线监测，只读挂载 /etc/machine-id 与 /sys/class/dmi/id/product_uuid 计算授权指纹；Web 端口即为宿主机端口，如需外部访问请在安装时勾选同步开放防火墙"
```

字段说明：

- `host_network`（布尔，缺省 `false`）：是否使用 `network_mode: host`；
- `privileged`（布尔，缺省 `false`）：是否以特权容器运行；
- `cap_add`（字符串数组，缺省空）：compose 中 `cap_add` 附加的内核能力
  （如 `NET_RAW`、`NET_ADMIN`、`SYS_ADMIN`，镜像默认能力之外的部分）；
- `system_files`（字符串数组，缺省空）：compose 中只读挂载的**宿主机系统文件**
  绝对路径（如 `/etc/machine-id`、`/sys/class/dmi/id/product_uuid`）；
- `description`（字符串，可选，**建议必填**）：风险提示文案，展示在安装向导的
  权限确认卡片上（用户据此了解用途后再勾选）。

规则与行为：

- 声明只是风险提示与安装门禁，实际能力以 `compose` 模板为准（`network_mode: host`、
  `privileged: true`、`cap_add`、系统文件 `volumes` 挂载）；面板据此在安装向导
  渲染风险卡片并要求确认，**未确认时拒绝安装**（dry-run 同样拦截）；
- `host_network = true` 的应用没有「端口映射」语义——`[[ports]]` 里的 host 即
  宿主机实际监听端口，建议写成安装参数 `${VAR}`（如 `${HTTP_PORT}`）并引导用户
  勾选「同步开放防火墙」，见 [2.6 卷与端口建议](#26-卷与端口建议可选)。

### 2.11 卡片上的展示规则

应用列表卡片与安装向导会展示「项目地址」「作者 / 团队名称」与「发布者」，均可点击跳转：

- **版本标签**优先展示平台返回的最新版本（`store_app_tag` 每日快照中的版本形
  tag 排序首位，保留平台原始 `v` 前缀口径）；快照缺失、应用描述变更或平台
  暂不可读时才回退描述里的 `version`，避免固定清单版本长期压过上游新版本。
- **项目地址**按以下顺序回退，全部为空时不显示：
  1. `repository`（源码 / 项目仓库）；
  2. `homepage`（应用主页）；
  3. **描述文件所在仓库的主页**（自注册方式由
     `<仓库>/-/git/raw/<分支>/gopanel.toml` 换算得到）——点开就是应用项目，而不是一份 raw 文件；
  4. 该应用的**描述文件地址**（自注册绝对地址，或按仓库源拼出的仓库内路径）；
  5. 应用所属**仓库源地址**（本地目录 / 远端索引地址）。
- 「项目地址」在新标签页打开；缺少协议（如写成 `github.com/owner/repo`）时面板会自动补 `https://`；
- **官网**按钮只出现在「应用信息」弹窗（点击已安装应用名称打开），按
  `website` → `homepage` → `repository` 回退；回退到 `repository` 时按钮文案改为
  「访问项目主页」，不把仓库地址冒充成官网；三者都为空时不渲染该按钮；
- **作者 / 团队名称**取 `author`，为空时不显示；声明了 `author_url` 时作者名可点击；
- **发布者**取 `publisher`，为空时不显示；声明了 `publisher_url` 时发布者名可点击；
  发布者与作者相互独立（无缺省回退），由应用维护者在描述中按实际情况声明；
- 三者都空白的应用卡片不会多出空行。

**已安装应用详情**里同样支持跳转：工作目录可一键在「文件管理」中打开
（相对路径由后端换算为绝对路径），编排文件缺失时还能直接点开仓库中的应用描述对照。

因此**建议**至少声明 `repository` 或 `homepage` 之一，便于用户找到项目来源。

应用市场还支持**按作者筛选**：下拉选项由后端汇总（`overview.authors`，按应用数量降序），
选中后按作者名精确过滤，与分类 / 版本类型 / 架构筛选可叠加。

### 2.12 WAF 规则目录挂载（nginx 系应用约定）

GoPanel 面板的 WAF（coraza-nginx）以「面板工作目录的 `data/waf`」为规则源
（`waf.conf` 全局规则 / `custom.conf` 自定义规则 / `crs/` OWASP CRS 规则集 /
`audit/` 审计日志）。**容器模式的 nginx / openresty 应用**要把该目录挂载进
容器才能启用 WAF，约定挂载点为 **`/waf`**：

compose 模板里直接引用内置变量（面板安装时把 `data/waf` 的宿主机绝对路径
写入 `STORE_WAF_DIR`，随 .env 注入 compose）：

```yaml
    volumes:
      - ${STORE_WAF_DIR}:/waf
```

配套要求与行为：

- **镜像需自带 coraza 模块**：动态模块与 nginx 版本 ABI 耦合，官方镜像不带。
  请使用制品库专用镜像 `docker.cnb.cool/liumou_site/docker/nginx-waf`
  （构建期已编译 `ngx_http_coraza_module.so` 与 `libcoraza.so` 并注入
  `load_module`；见 https://cnb.cool/liumou_site/docker 项目）。注意同仓库另有
  `nginx-clean`，那是官方 nginx 的干净同步版、**不带** coraza，别拿它当 WAF 底座。
  普通 nginx / openresty 镜像的容器，面板 WAF 设置页会提示未内置模块；
- **`${STORE_WAF_DIR}` 为面板内置变量**（低版本面板不提供，模板引用它会
  因空值导致 compose 卷声明非法）：需要 WAF 的应用应在描述中注明面板
  版本要求；
- **未挂载时的行为**：面板检测到容器没有挂载 `data/waf` 时，站点配置不会
  注入 coraza 指令（避免 `coraza_rules_file` 指向不存在的路径导致
  `nginx -t` 失败、阻塞全部站点配置重载），并在 WAF 设置页与应用操作
  提示中说明原因；
- 审计日志仍由面板从宿主机 `data/waf/audit/` 读取，bind 挂载双向同源即可；
- 原生（宿主机直接安装）的 nginx / openresty 不受本节影响，WAF 引擎可由
  面板在本机编译安装。

---

## 三、安装流程

1. 前端读取应用详情，按 `options` 渲染表单并填入 `default`，同时展示可选版本类型；
   开源应用（见 2.1）额外实时拉取项目 tag 列表渲染「安装版本」下拉（默认最新 tag；
   选中声明了滚动标签的开发版渠道时不展示该下拉，镜像 tag 固定跟随滚动标签）；
   声明了 `[database]` 的应用会额外渲染数据库关联表单（选实例 + 库名 + 随机账密），
   声明了 `[permissions]`（见 2.9）的应用额外渲染**权限风险确认卡片**、
   声明了 `[[ports]]`（见 2.6）的应用渲染**端口与防火墙**行（逐行选择是否放行；
   Docker 形态可按行删除不需要的端口映射，删除后安装时不会写入编排文件）
2. 用户选择版本类型（及开源 tag 版本）并提交后，后端先做**架构支持 / 渠道合法 /
   版本 tag 存在性 / 必填 / 类型 / 范围 / 枚举 / 正则**校验；存在 `[permissions]`
   声明时，**未勾选确认直接拒绝**（dry-run 同样拦截）
3. 合并用户输入与默认值，注入 `STORE_*` 与 `CHANNEL*` 内置变量；
   声明了 `[database]` 的应用同时注入 `DB_*` 内置变量（关联实例时创建库与账号）
4. 渲染 `compose` 模板并写入应用工作目录（`compose.yaml` + 明文 `.env` + `.env.example`），
   同时把 `[[volumes]]` 声明的只读标记与用户改写的挂载注入编排文件、按 `uid`
   准备挂载目录属主；用户删除的 `[[ports]]` 映射同步从编排中移除（手工编辑过
   compose 时以用户内容为准）；声明了 `[volumes.sync]` 且宿主机缺失内容的挂载，
   在启动前由面板「创建容器 → 复制默认配置 → 启动」补齐（见 2.6）。
   `.env` 遵循[环境变量统一规范](env-file.md)：明文、`0600`、与 compose 文件同目录，
   与手动添加的服务共用同一份合并规则（同名键覆盖、其余键与注释保留）
5. 勾选「安装后自动启动」时，面板先为勾选「同步开放防火墙」的端口（按 `.env`
   实际值求值）调用系统防火墙放行（未启用 / 无权限自动跳过），再原生执行
   `docker compose -f compose.yaml up -d`（不依赖任何应用脚本）
6. 记录安装结果（版本、变量、目录、日志）到「已安装」列表

> 界面上的「预览编排」可以只做第 3–4 步（dry-run），确认无误后再真正安装；
> 当前主机架构不在应用的 `arch` 列表内时，预览与安装都会被拒绝。

---

## 四、快速开始：把自己仓库接入商店

1. 在仓库根目录新建 `index.toml`（参考 [PanelStore](https://cnb.cool/liumou_site/Panel/PanelStore)）
2. 为每个应用新建一份 `apps/<ident>.toml` 描述
3. 打开面板「设置 → 应用商店 → 仓库源 → 添加仓库」，填入仓库地址
4. 保存后系统会自动同步；之后点击「同步仓库」即可刷新内容

## 五、官方商店

GoPanel 的官方商店是**独立仓库** [PanelStore](https://cnb.cool/liumou_site/Panel/PanelStore)
（`master` 分支），商店数据只在其中维护，面板本体仓库不存放商店内容。
面板首次启动时会自动把该仓库预置为「仓库源」，因此开箱即可看到
DBX / MySQL / Redis / PostgreSQL 等应用，无需手动添加地址。

向官方商店贡献应用（或新增内置应用）的模板与步骤见 [新增内置应用](contributing.md)。
