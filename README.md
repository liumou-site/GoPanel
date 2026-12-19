<div align="center">

<a href="https://cnb.cool/liumou178/GoPanel">
  <img src="https://cnb.cool/liumou178/GoPanel/-/git/raw/master/logo.png" alt="GoPanel" width="110" />
</a>

# GoPanel

**面向站长与运维的 Web 服务管理面板 · 前后端分离 · 单二进制交付**

站点、证书、DNS、数据库、容器与服务器运维，一个面板全部搞定。

<p>
  <img src="https://img.shields.io/badge/license-AGPL--3.0-blue.svg" alt="License" />
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=white" alt="React" />
  <img src="https://img.shields.io/badge/TypeScript-7-3178C6?logo=typescript&logoColor=white" alt="TypeScript" />
  <img src="https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=white" alt="Vite" />
  <img src="https://img.shields.io/badge/antd-6-1677FF?logo=antdesign&logoColor=white" alt="antd" />
</p>

<p>
  <a href="https://cnb.cool/liumou178/GoPanel/-/badge/star"><img src="https://cnb.cool/liumou178/GoPanel/-/badge/star" alt="Stars" /></a>
  <a href="https://cnb.cool/liumou178/GoPanel/-/badge/fork"><img src="https://cnb.cool/liumou178/GoPanel/-/badge/fork" alt="Forks" /></a>
  <a href="https://cnb.cool/liumou178/GoPanel/-/badge/release"><img src="https://cnb.cool/liumou178/GoPanel/-/badge/release" alt="Release" /></a>
  <a href="https://cnb.cool/liumou178/GoPanel/-/builds"><img src="https://cnb.cool/liumou178/GoPanel/-/badge/git/latest/ci/pipeline-as-code?branch=master" alt="Pipeline" /></a>
</p>

[官网与文档](https://docs.gopanel.liumou.site/#/docs/index) · [核心亮点](#-核心亮点) · [为什么再造一个面板](#-为什么再造一个面板) · [安装](#-安装) · [功能总览](#-功能总览) · [应用商店](#-应用商店仓库即商店) · [网络加速](#-大陆网络专项优化) · [多容器引擎](#-多容器引擎) · [技术栈](#-技术栈)

</div>

---

## 📖 关于 GoPanel

GoPanel 是一个**前后端分离的 Web 服务管理程序**：把站点、证书、DNS、数据库、容器和服务器运维收进同一个界面，日常操作不再靠记忆堆命令行。

- 🎨 **现代后台** — React 19 + antd 6，响应式布局，明暗主题切换
- 📦 **单文件交付** — 前端产物嵌入 Go 二进制，部署只需一个可执行文件
- 🧩 **业务重写** — 基于 nging V5 的站长场景重构，服务端 gin + GORM，前端 SPA + JSON API
- 🤖 **100% AI 开发** — 项目代码全部由 AI 生成与维护，无任何人工代码添加

> 本项目 Fork 自 [admpub/nging](https://github.com/admpub/nging) V5，遵循 AGPL-3.0 协议。

---

## 🤔 为什么再造一个面板

面板产品并不少，GoPanel 没有重复造轮子的兴趣——它存在的理由，是几个长期被主流面板当成「边缘场景」或干脆留白的问题。这些问题在 GoPanel 里不是插件或教程里的手动步骤，而是核心链路：

1. **大陆网络被当作「用户自己的问题」** — Docker Hub 镜像源频繁失效、GitHub Release 拉不动、公网 CA 申请超时，在国内是日常而非例外。多数面板的答案是「请自行配置镜像源」。GoPanel 把这三条链路做进产品：镜像多站并发竞速（230 MB 镜像冷启动 **3 分 53 秒 → 5.9 秒**）、GitHub Release 测速择优加直连兜底（**33.8 秒 → 3.92 秒**）、证书走阿里云 CAS / 腾讯云 SSL / 华为云 CCM 厂商接口直签，不绕公网 CA；面板自身安装与升级默认走 cnb.cool，全程不依赖 GitHub 直连。

2. **面板与引擎深度绑定，换引擎等于换面板** — 常见面板要么只认 Docker，要么把 Web 引擎焊死在某一个上。现实是服务器上往往 Docker、Podman、LXC 并存，Nginx 与 Caddy 也在不同项目里交替出现。GoPanel 让 **Docker / Kiri / Podman / nerdctl / LXC** 五种容器引擎与 **Nginx / OpenResty / Caddy** 三种网关同屏纳管、随时切换，用户级 rootless 引擎也能按用户纳管。

3. **应用商店是生态围墙** — 多数商店的应用要经过面板作者上架审核，第三方想分发自己的应用只能等。GoPanel 的商店是一套公开规范（`gopanel.store/v1`）：任何仓库或目录填上地址就能成为商店源，应用用 `app.toml` 自描述、动态参数表单自动渲染，**不经过任何人的审核**。版本也不经过商店——不转存应用包，安装向导的版本列表直接从上游镜像仓库的 tag 和项目 Git tag 取，**上游发版即可安装，不必等任何人同步**。

4. **故障时刻面板先失能** — 最需要面板的场景恰恰是系统出问题时：sshd 被误配挂掉、网关配置写坏服务起不来。很多面板的 Web 终端依赖 sshd，此时也一起失联。GoPanel 的宿主机终端**直接 fork PTY 跑本机 Shell，不依赖 sshd**；网关配置即时写盘、**语法检查失败自动回滚**；SSH 守护进程内监控 sshd 可用性并自动恢复。

5. **架构停留在上一个时代** — 模板渲染、jQuery、部署时拖一堆模板和静态目录，二次开发门槛高。GoPanel 前后端彻底分离（后端只输出 JSON），React 19 + antd 6 单页应用，前端产物 `go:embed` 嵌入 Go 二进制——**部署与升级只需一个可执行文件**，数据库默认 SQLite 零外部依赖。

一句话：**GoPanel 不是又一个面板，而是把「大陆网络、引擎自由、开放商店、故障可用、现代架构」这五件主流面板没做完的事做完。**

具体的差异化能力见下一节 [核心亮点](#-核心亮点)。

---

## ✨ 核心亮点

> 常见面板都有的能力，这里不逐一展开。真正拉开差距的是下面六件事：**商店不锁生态、网络不靠运气、容器不止 Docker，终端不求 sshd、网关不被单一引擎绑定、证书不绕公网 CA。**

<table>
<tr>
<td width="33%" valign="top">

<h3>🛒 仓库即商店</h3>

<ul>
<li>远端地址、本地目录都能当商店源，<strong>多源并存</strong></li>
<li>应用用 <code>app.toml</code> 自描述，<strong>动态参数表单</strong></li>
<li>一套规范覆盖 <strong>compose / 二进制 / deb·rpm</strong> 三种形态</li>
<li>后台安装、实时进度、安装预览与<strong>强制终止</strong></li>
</ul>

</td>
<td width="33%" valign="top">

<h3>🚀 大陆网络专项优化</h3>

<ul>
<li><strong>Docker 镜像加速</strong>：面板级 / 系统级一键启用</li>
<li>多镜像站<strong>并发竞速</strong>，失败自动串行兜底</li>
<li><strong>GitHub Release 加速</strong>：测速择优、失败回退直连</li>
<li>安装与升级走 cnb.cool，<strong>不依赖 GitHub 直连</strong></li>
</ul>

</td>
<td width="33%" valign="top">

<h3>🐳 多容器引擎</h3>

<ul>
<li>Docker、Kiri、Podman、nerdctl、LXC <strong>同屏纳管</strong></li>
<li>一键切换默认引擎，保存前<strong>连通性探测</strong></li>
<li>引擎专属配置各管各的，支持<strong>用户级 rootless 引擎</strong></li>
<li>容器、镜像与<strong>编排项目均按引擎区分</strong></li>
</ul>

</td>
</tr>
<tr>
<td width="33%" valign="top">

<h3>🖥️ 宿主机终端</h3>

<ul>
<li><strong>不依赖 sshd</strong>：面板直接 fork PTY 跑本机 Shell，SSH 服务挂了照样能进</li>
<li>WebSocket + <strong>一次性票据</strong>鉴权，票据短时有效、用完即废</li>
<li>终端访问走<strong>独立 IP 白名单</strong>，与远程桌面共用同一套准入策略</li>
</ul>

</td>
<td width="33%" valign="top">

<h3>🌐 多网关并存</h3>

<ul>
<li>Nginx、OpenResty、Caddy <strong>同屏纳管</strong>，不再绑定 Nginx</li>
<li>宿主机直装与容器内运行的网关都能适配，建站时按站点选择部署服务</li>
<li>配置即时写盘，<strong>语法检查失败自动回滚</strong>，通过后自动 reload</li>
</ul>

</td>
<td width="33%" valign="top">

<h3>🔐 云厂商证书</h3>

<ul>
<li>阿里云 CAS、腾讯云 SSL、华为云 CCM <strong>原生接口签发</strong></li>
<li>域名校验与签发都在厂商后端完成，<strong>不绕公网 CA</strong></li>
<li>减少国内网络访问海外 CA 的<strong>超时与失败</strong>，证书结果直接回到面板</li>
</ul>

</td>
</tr>
</table>

---

## 🚀 安装

一键脚本自动判断架构、下载并 SHA256 校验、生成配置、注册 systemd、放行端口：

**正式版**（默认取仓库最新正式 tag）：

```bash
curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/install.sh | bash
```

**开发版**（跟随 master 最新构建）：

```bash
curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/install.sh | bash -s -- -v dev
```

打开脚本打印的地址即可（新装默认 HTTPS，本机为 <https://localhost:12395/>；证书由面板自建 CA 签发，首次访问提示「不受信任」属预期，导入 CA 后消除）。系统未初始化时根路径会直接进入安装向导，设置管理员账号后登录；数据库默认 SQLite，无需额外部署。

更多方式（手动二进制、源码构建、升级备份）见 [官网安装部署](https://docs.gopanel.liumou.site/#/docs/deploy/quickstart)。

---

## 🧭 功能总览

除上述差异化能力外，GoPanel 也覆盖站长日常所需。以下仅列清单，具体用法见 [官网功能说明](https://docs.gopanel.liumou.site/#/docs/guide/features)。

| 模块 | 能力清单 |
|------|----------|
| **Web 服务** | nginx / Caddy 站点、反向代理与负载均衡、SSL 证书（私有 CA / ACME / 云厂商）、DNS 解析 |
| **数据库** | MySQL / MariaDB / PostgreSQL / Redis / Valkey / MongoDB 纳管、备份恢复、网页终端 |
| **服务器运维** | 资源监控、端口与防火墙、路由管理、服务管理、systemd 服务与定时任务（.service / .timer 枚举、启停与日志）、计划任务、文件管理、远程桌面（宿主机桌面转发到浏览器） |
| **容器管理** | Docker / Kiri / Podman / nerdctl / LXC 多引擎适配、容器与 Compose 编排、镜像 / 网络 / 卷管理、Docker Buildx 构建器管理（列表 / 新建 / 切换 / 启停 / 清理缓存 / 删除） |
| **安全与访问** | SSH 管理、SSH 守护（sshd 可用性监控与自动恢复）、堡垒机、Web 终端、IP 白名单、安全入口、登录失败锁定 |
| **系统能力** | 任务中心、API Key、全量备份迁移、在线升级、站内通知 |

---

## 🛒 应用商店：仓库即商店

GoPanel 的商店**不是内置一批固定应用**，而是一套开放规范：任何人按规范提供仓库或目录，填上地址就能成为商店源。

- **规范公开** — `gopanel.store/v1`，索引 `index.toml` + 应用描述 `app.toml`，字段与模板全部可读可改
- **仓库源开放** — 支持 `http(s)` 直链、CNB / GitHub / Gitee 仓库地址、本地目录；可同时挂多个源，同名应用互不覆盖
- **应用可自注册** — 应用在自己的仓库根目录放一份 `gopanel.toml`，商店索引只登记地址；推更新后同步一次即生效
- **表单自动生成** — 应用声明字符串 / 端口 / 密码 / 枚举等参数，前端按描述渲染，新应用无需改面板代码

### 版本跟着上游走，不等商店同步

多数面板的商店是「应用包转存 + 人工上架」：上游发了新版，要先等面板方同步、审核、重新打包，用户才能在商店里看到 `vX.Y.Z`。GoPanel 不托管应用包，版本列表按部署类型直接从上游取：

| 部署类型 | 版本来源 |
|----------|----------|
| `docker` | 镜像仓库里**实际存在的 tag**：标准 Registry v2 `tags/list`（Docker Hub / GHCR / 自建 Registry），CNB 制品库走 OpenAPI，私有镜像配 `GOPANEL_CNB_TOKEN` 即可读 |
| `binary` / `package` | 项目 **Git tag**：GitHub / Gitee 走公开 REST 接口，CNB 走官方 SDK，最新在前 |

- **快照 + 手动刷新**：版本列表每天自动同步一次并落库，安装向导直接读本地、显示「最后更新」时间；点「刷新版本」立即重新取数
- **发版即可装**：上游发布 `dns-go 1.9.1`、而商店描述里的 `version` 还停在旧值时，安装向导照样能选到 1.9.1 并装上，不用等商店改描述
- **列表即上游实况**：内容就是 `tags/list` / Git tag 的实测结果，镜像被清理、tag 被删掉的版本自然不在列表里，不需要谁去手动下架
- **取不到不阻断**：镜像仓库或 Git 平台不可用时保留上一次成功列表，首次取不到才回退描述里的 `version`，安装向导只提示不拦截

> 展示条数在「应用商店 → 商店设置 → 版本显示数量」调整（默认 3、最多 10）。GitHub 匿名访问限流 60 次/小时，商店源应用较多时建议配置 `GOPANEL_GITHUB_TOKEN`。

### 支持的应用类型

| 类型 | 适用场景 | 安装方式 |
|------|----------|----------|
| `docker`（缺省） | 绝大多数 Web 应用 | 渲染 compose 模板 → 注入变量 → 拉取镜像 → `docker compose up -d` |
| `binary` | 单文件二进制 / Go 应用 | 下载 `.tar.gz` → 解压 → 写 systemd 单元 → `systemctl` 管理 |
| `package` | 官方提供原生包、且**自包含**（无外部依赖）的应用 | 按本机包管理器选择 `.deb` / `.rpm`，走 `dpkg` / `rpm` 安装与卸载 |

> `package` 只登记**除系统基础库外无外部依赖**的自包含安装包。原因在两条链路上：面板执行 `dpkg -i` / `rpm -Uvh` 时不解析、也不补装依赖；离线导出同样只打包主包本身、不带依赖。这样的包一旦被导到没有外网、也没有内网软件源的目标设备，缺依赖就意味着装不上——所以带外部依赖的包不进商店。

### 安装体验

- **预览后安装**：落盘前先展示渲染结果，变量与端口一目了然
- **后台任务**：安装即返回，镜像逐层进度、命令输出实时可见，大镜像不会把请求拖到超时
- **可终止**：安装类属于无害任务，任务中心与进度弹窗都能强制终止，失败或终止后可重装
- **版本与来源**：stable / beta / dev 三档渠道；安装包下载支持 GitHub / Gitee / CNB，可走 GitHub 加速链路
- **完整生命周期**：安装记录、启停、日志、卸载与关联清理都在面板内完成

规范与示例见 [应用商店规范](docs/store/spec.md)。

---

## 🚄 大陆网络专项优化

国内环境最常见的三道路障——**Docker 镜像源失效、GitHub 拉不动、公网 CA 申请不稳**——在 GoPanel 里都有专门链路。

| 链路 | 做法 | 实测 / 效果 |
|------|------|-------------|
| **Docker 镜像加速** | 聚合公开镜像站并实时探测可用性；**面板加速**只影响面板拉取、立即生效；**系统加速**写入 `daemon.json` 并安全重启，失败自动回滚 | 面板内一键切换，不动业务容器 |
| **多站并发竞速** | 拉取时最多 3 个候选站同时竞速，首个成功即胜出，其余取消并清理临时标签；可切回串行兜底 | 230 MB 镜像冷启动：**3 分 53 秒 → 5.9 秒** |
| **GitHub Release 加速** | 内置镜像 + 公开节点 API 动态补充；下载前并发测速，按排名尝试，失败自动回退直连；`binary` 与 `package` 安装包共用 | Release 资产：**33.8 秒 → 3.92 秒** |
| **安装与升级** | 一键脚本与面板自升级默认走 cnb.cool，Gitee 作备用源 | 全程不依赖 GitHub 直连 |
| **SSL 签发通道** | 阿里云 CAS / 腾讯云 SSL / 华为云 CCM 厂商接口签发，域名校验由厂商完成；也支持 ACME DNS-01 | 国内网络下申请更稳 |

配置入口：**容器管理 → 镜像加速**（面板加速 / 系统加速与拉取策略）· **应用商店 → GitHub 加速**（节点管理与测速）。

---

## 🐳 多容器引擎

Docker 之外，GoPanel 同时适配 **Kiri、Podman、nerdctl 与 LXC**。Kiri / Podman 原生提供 Docker Engine API；nerdctl 与 LXC 通过面板内置的 Docker API 适配桥转换命令。

- **一键切换** — 「容器管理 → 引擎」选择预设，保存前探测连通性，切换后立即生效、无需重启面板
- **多引擎强制选择** — 本机检测到 ≥2 个引擎且从未显式选择时，引导先选默认引擎，不静默默认 Docker
- **端点优先级** — `DOCKER_HOST` > 面板保存的设置 > `config.toml` 默认值；自定义 socket 路径也能识别引擎类型
- **用户级引擎** — 普通用户的 rootless Kiri / Podman 可按所属用户初始化并纳管，界面标注归属用户
- **专属配置各管各的** — Docker 管 `daemon.json`，Kiri 管 `~/.kiri/daemon.json`（镜像源 / 不安全仓库 + 拉取安全策略）；Podman 无 daemon，相关入口自动隐藏，跨引擎调用由服务端拒绝
- **按引擎区分** — 容器、镜像与**编排项目**都按引擎聚合并支持筛选；启停、日志、文件、环境变量、端口与重建全部路由到项目所属端点
- **行为一致** — 保留 API 版本协商，应用商店安装、Compose、镜像加速在 Docker / Kiri / Podman / nerdctl 下保持一致
- **LXC 系统容器** — 支持列表、详情、启停、日志、终端、从模板镜像创建（容器页「创建容器」入口）与网站识别；独立镜像页管理 download 缓存、本地上传归档与 PVE 模板目录

---

## 🧱 技术栈

<details>
<summary><b>前端</b>（<code>frontend/management/</code>）— React 19 SPA</summary>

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

</details>

<details>
<summary><b>后端</b> — Go 单一二进制</summary>

| 类别 | 技术 | 版本 |
|------|------|------|
| 语言 | Go（`go.mod` 工具链指令） | 1.27.5 |
| Web 框架 | gin | 1.12 |
| 配置 / 日志 | viper · zap | 1.21 · 1.28 |
| ORM | GORM | 1.31 |
| 数据库驱动 | glebarez/sqlite（纯 Go SQLite） | 1.11 |
| API 文档 | swaggo/swag（OpenAPI 注解，构建时生成 `docs/swagger.json`） | 1.16 |
| 证书签发 | mholt/acmez/v3（ACME DNS-01） · caddyserver/certmagic | 3.1 · 0.25 |
| 容器 | moby client（Docker Engine API，api / client） | 1.57 / 0.6 |
| 终端 | creack/pty · gorilla/websocket（Web SSH / 容器终端） | 1.1 · 1.5 |
| SSH / 终端加密 | golang.org/x/crypto | 0.60 |
| SSH 守护 | ssh-guardian（sshd 可用性监控与自动恢复） | 1.5.10 |
| 数据库兼容 | SQLite（默认，纯 Go 驱动，零外部依赖）/ MySQL 5.7+ / MariaDB / PostgreSQL 18+ | — |
| 模块路径 | `cnb.cool/liumou178/GoPanel` | — |
| 代码质量 | gvt 钩子（格式化 / 行数 / lint / 类型 / 构建） | — |

</details>

<details>
<summary><b>官网与文档</b>（<code>site/</code>）— React + Vite</summary>

| 类别 | 技术 |
|------|------|
| 站点框架 | React 19.3 + Vite 8.4 + TypeScript 7.0（落地页与文档同站） |
| 文档正文 | `site/docs/*.md`，目录配置 `site/src/data/docs.ts`，站内 `#/docs/...` 路由 |
| 部署 | `.cnb/site.yml` 在 `master` push 且命中 `site/**` 时发布到 EdgeOne Pages |
| 本地预览 | `cd site && pnpm install && pnpm run dev` |
| 图标与配色 | `brand/`（唯一来源，`python3 brand/export.py` 导出各处位图） |

</details>

> 版本细节见官网 [技术栈](https://docs.gopanel.liumou.site/#/docs/reference/tech-stack)。

---

## 🔄 与原项目的差异

| 方面 | 原 nging V5 | 本项目 |
|------|-------------|--------|
| 前端渲染 | 服务端模板渲染 | React 19 单页应用（后端仅输出 JSON，模板渲染已彻底移除） |
| 前后端关系 | 一体 | 分离（单页应用 + JSON API） |
| 后端框架 | webx-top/echo + coscms/webcore | gin + GORM 四层架构（基础设施完全重写） |
| UI 库 | HTML + jQuery + Bootstrap | antd 6 |
| 部署方式 | 可执行文件 + 模板/静态目录 | 单一可执行文件（前端已嵌入，无模板/静态资源目录） |
| 界面体验 | 传统后台 | 明暗主题、懒加载、响应式布局 |

nging 的数据采集、FRP 内网穿透、离线下载、FTP、云存储、用户角色权限等业务不再保留；当前功能以本 README 与官网功能说明为准。在此基础上新增了 IP 白名单与安全入口、全量备份迁移、容器编排导出、开放应用商店、私有 CA / ACME 证书中心、SSH 守护、主机节点、命令行 API Key 与双通道更新检测等能力。

---

## 📚 文档索引

| 文档 | 位置 |
|------|------|
| 官网与文档站（推荐） | <https://docs.gopanel.liumou.site/#/docs/index> |
| 安装与部署 | <https://docs.gopanel.liumou.site/#/docs/deploy/quickstart> |
| 功能说明 | <https://docs.gopanel.liumou.site/#/docs/guide/features> |
| 命令行 / 环境变量 / 配置 | <https://docs.gopanel.liumou.site/#/docs/reference/cli> |
| 更新日志 | [CHANGELOG.md](CHANGELOG.md) |
| 开发指引 | [docs/developer.md](docs/developer.md) |
| 应用商店规范 | [docs/store/spec.md](docs/store/spec.md) |
| 环境变量统一规范 | [docs/store/env-file.md](docs/store/env-file.md) |
| 官网与文档源码 | [site/](site/)（文档正文在 [site/docs/](site/docs/)） |
| 图标与配色（品牌资源） | [brand/README.md](brand/README.md) |

---

## 🤝 参与贡献

欢迎提交 Issue 与 Pull Request。

- 确认能编译：`go build -o GoPanel ./.`（入口在 `.`）
- 提交前请通过 `gvt hook -t` 代码质量检查
- 开发规范与目录结构参见 [docs/developer.md](docs/developer.md)

---

## 📄 许可证

本项目基于 **AGPL-3.0** 协议发布，与原项目一致。无论使用完整代码还是部分代码，都请遵循 AGPL 协议。

> **GoPanel 完全免费**：不收取任何授权费用，不需要序列号 / 订阅，不设 Pro / 企业版，所有功能对所有用户一致开放，没有任何功能授权限制；商用部署同样免费。AGPL-3.0 的开源合规义务（如对外提供网络服务时提供对应源码）不是付费要求。
> 上游原项目 `admpub/nging` 如有商业双授权需求，由其原作者决定，与使用 GoPanel 无关。

---

<div align="center">

**原项目**：[github.com/admpub/nging](https://github.com/admpub/nging) ｜ **本仓库**：[cnb.cool/liumou178/GoPanel](https://cnb.cool/liumou178/GoPanel)

<sub>如果这个项目对你有帮助，欢迎点个 Star ⭐</sub>

</div>
