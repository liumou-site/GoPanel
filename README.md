<div align="center">

<picture>
  <source srcset="brand/gopanel-icon.svg" type="image/svg+xml" />
  <img src="./logo.png" alt="GoPanel" width="120" />
</picture>

# GoPanel

**面向站长的全能 Web 服务管理面板 · 前后端分离版**

集成站点管理、计划任务、数据库、云存储、服务器运维于一体，一个二进制文件即可跑起来。

[![License](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)
[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=white)](https://react.dev/)
[![TypeScript](https://img.shields.io/badge/TypeScript-7-3178C6?logo=typescript&logoColor=white)](https://www.typescriptlang.org/)
[![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=white)](https://vitejs.dev/)
[![antd](https://img.shields.io/badge/antd-6-1677FF?logo=antdesign&logoColor=white)](https://ant.design/)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)

[官网与文档](https://docs.gopanel.liumou.site) · [功能总览](#-功能总览) · [安装部署](#-安装与部署) · [界面预览](#-界面预览) · [技术栈](#-技术栈)

</div>

---

## 📖 关于 GoPanel

GoPanel 是一个面向站长和运维的**网站服务管理程序**，把日常服务器运维中零散的工具集中到一个 Web 面板里：管理站点、跑定时任务、连数据库、备份文件、看服务器状态……都用图形界面完成，不用再记一堆命令行参数。

本项目基于原 [nging](https://github.com/admpub/nging) V5 构建，将服务端渲染的页面重构为 **React 单页应用 + Go JSON API** 的前后端分离架构，并打包成**单个可执行文件**分发，**部署时只需要一个二进制**：

- 🎨 **现代化后台界面** — React 19 + antd 6，响应式布局，明/暗主题一键切换
- 📦 **单文件交付** — 前端产物嵌入 Go 二进制，告别「传一堆静态文件」
- 🧩 **功能完整** — 保留原有后端业务能力，并新增 IP 白名单、配置导入导出等实用功能

> 本项目为 [admpub/nging](https://github.com/admpub/nging) 的 Fork，遵循 AGPL-3.0 协议。

---

## ✨ 功能总览

<table>
<tr><td width="50%" valign="top">

### 🌐 Web 服务管理

图形化站点管理，配置存库、按需渲染，一键落盘到目标 Web 服务并重载生效。

- 站点类型：反向代理 / 静态网站 / 子网站 / TCP-UDP 四层代理
- **落盘部署**：站点配置写入目标服务配置目录，语法检查失败自动回滚，通过后自动重载
  - 适配**宿主机直接安装**的 nginx / openresty / caddy（本机 `nginx -t` + `systemctl reload`）
  - 适配**容器安装**的 openresty / nginx / caddy（`docker exec` 容器内检查与重载，配置目录取挂载映射）
- 全量落盘：全部站点一次写入目标（未变更的跳过）；删除站点自动清理配置文件
- 现网配置扫描导入：解析本机 nginx / caddy 生效配置，存量站点平滑接管
- HTTPS 证书：面板私有 CA 一键签发 / 云平台 ACME 自动签发与续签 / 托管证书复用（见 🔐 SSL 证书）
- 反向代理与负载均衡（轮询 / IP 哈希 / 最少连接）、上游健康检查
- 授权访问（Basic Auth）、高级配置片段（缓存、限流、WebSocket 头、Lua 等）

</td><td width="50%" valign="top">

### ⏰ 计划任务

crontab 的图形化替代方案。

- 可视化配置定时任务，无需手写 crontab
- 任务分组管理，支持启停与立即执行
- 完整执行日志与日志详情查看
- 失败自动发送邮件告警
- 邮件通知测试

</td></tr>
<tr><td valign="top">

### 🗄️ 数据库管理

统一纳管**本机容器 / 宿主机安装 / 远程**三类数据库实例（MySQL / MariaDB / PostgreSQL / Redis / Valkey / MongoDB）。

- **宿主机服务纳管**：自动探测本机 systemd 安装与容器运行的数据库服务，一键注册为实例，宿主机实例支持面板内重启 / 重载
- **商店自动注册**：应用商店安装 MySQL / MariaDB / PostgreSQL / Redis / Valkey 后自动注册实例，无需手工录入连接信息
- **MySQL / MariaDB**：建库删库、账号创建改密、按库授权与回收、运行状态与参数在线调整、同步实例已有库
- **PostgreSQL / MongoDB / Redis**：库与账号管理、配置与持久化调优、运行状态
- **备份与恢复**：mysqldump / pg_dump / mongodump / RDB 一键备份（gzip 压缩）与一键恢复；容器实例在容器内执行，宿主机无需装客户端

</td><td valign="top">

### ☁️ 云存储与备份

- 管理所有兼容 **Amazon S3 API** 的对象存储：阿里云 OSS、腾讯云 COS、七牛云、华为云 OBS、网易云 NOS、百度云 BOS 等
- 将指定目录自动备份到云存储
- 备份记录与日志、一键恢复
- CORS 跨域配置、存储文件浏览

</td></tr>
<tr><td valign="top">

### 🖥️ 服务器运维

- **服务器信息**：仪表盘展示宿主机运行环境（操作系统、内核、CPU 型号与核心数、主机名、默认出口 IP、容器/物理机）与实时性能数据（负载、CPU、内存、Swap、硬盘使用率），默认 5 秒自动刷新
- **端口监控**：列出主机监听端口，展示端口号、协议（可按 tcp/udp 筛选）、监听地址、进程号、进程路径与所属用户，并标注该端口在防火墙中是否已放行（暴露但未放行的端口会高亮提示）
- **监听端口**：仪表盘展示本机监听端口，含端口号、协议（tcp/tcp6/udp/udp6）、监听地址与关联进程（进程号、进程名、可执行文件路径），支持按协议筛选与关键字过滤
- **防火墙管理**：自动识别 firewalld / ufw / nftables / iptables，图形化增删规则与启停；iptables 直接读取主机现存的全部表与链（含自定义链）并按「表 / 链 / 规则序号」展示；规则列表标注生效状态（已生效 / 已配置未生效）；执行前先做权限检测，权限不足不下发命令；支持一键体检现有规则（重复规则 / 宽放行 / 永不生效的影子规则 / 已配置未生效）
- **SSH 管理**：密钥（authorized_keys）增删与启停、在线生成密钥对、登录日志（secure / auth.log / wtmp）、root 登录权限三档切换、登录白名单（AllowUsers / DenyUsers）
- **堡垒机**：集中托管远端 SSH 主机（密码 / 密钥登录），凭据加密存储、不回传明文，支持分组、连通性检测与安全码防护（开启后连接需校验）；支持上传本地 SSH 配置（`~/.ssh/config`）或自建清单批量导入主机，并可按筛选条件导出为 `ssh_config` / 逐行清单
- **执行命令**：类似聊天窗口的命令行交互，支持权限控制
- **服务管理**：Web 服务（nginx / openresty / caddy，含容器形态）与数据库服务（MySQL / MariaDB / PostgreSQL / Redis / Valkey / MongoDB）的安装探测、状态总览与启停 / 重载 / 自启管理
- **进程值守**：进程异常退出自动拉起，支持重试次数与心跳检测

</td><td valign="top">

### 📁 文件管理

- 内置文件浏览器，管理本机与云存储文件
- 在线编辑、上传下载、目录操作
- **FTP 服务**：创建 FTP 账号与分组，面板内开关 FTP 服务
- **SSH 管理**：Web 版 SSH 终端 + SFTP 文件传输

</td></tr>
<tr><td valign="top">

### 🕷️ 数据采集

强大的可视化采集引擎。

- 无限级页面层级，支持 HTML / JSON / Text
- 多种匹配规则：CSS 选择器、Go 正则、Perl5/.NET 兼容正则
- 浏览器引擎：standard / chromedp / webdriver
- 入口网址支持数字范围与模板语法批量生成
- 三种去重机制、代理支持、过滤器与验证器
- 采集结果自动导出到数据库或 WebAPI
- 支持定时采集

</td><td valign="top">

### 🔌 内网穿透 FRP

- 服务端 / 客户端双模式，全图形化配置
- 轻松把内网服务暴露到公网
- 与 FRP 原生配置兼容

</td></tr>
<tr><td valign="top">

### 🌍 DNS 账号与解析记录

- 云厂商凭据托管：阿里云 DNS / DNSPod / Cloudflare / 华为云 DNS / NameSilo
- 凭据 AES-GCM 加密落库，界面只显示脱敏预览
- **证书平台可指定**：账号可绑定签发渠道（ACME 标准协议 / 云厂商证书服务 / 自定义 ACME 网关），
  直接作为 SSL 证书 DNS-01 自动签发的验证凭据
- 解析记录联动 dns-go（跨域名模糊查询、记录编辑），可用于反代域名快速选择

</td><td valign="top">

### ⬇️ 离线下载

- 支持并行下载多任务
- 大文件后台下载，关闭浏览器不影响进度
- 下载任务管理与进度查看

</td></tr>
<tr><td valign="top">

### 🛒 应用商店

开放的商店仓库规范，**填一个仓库地址就能装应用**。

- **仓库即商店**：支持远端地址与本地目录，可同时挂多个源
- **TOML 描述应用**：元数据、安装参数、编排模板全在 `app.toml` 里
- **动态参数表单**：应用声明参数类型（字符串/端口/密码/枚举…），前端自动适配，无需逐个应用开发表单
- **一键安装**：渲染 `compose` 模板 → 注入变量 → 面板原生启动容器（`docker compose up -d`）→ 记录日志
- **安装前可预览**渲染结果，支持卸载与安装记录管理
- 内置中心商店示例仓库（MySQL / Redis / PostgreSQL），规范见 [docs/store/spec.md](docs/store/spec.md)

</td><td valign="top">

### 👥 用户与权限

- 用户管理：增删改查、角色分配（**账号仅能由管理员创建，不开放注册**）
- 角色管理：操作权限 + 命令权限双层控制
- 短信 / 邮箱验证码记录
- 登录日志、操作日志
- 两步验证（TOTP）与安全密钥（WebAuthn）
- OAuth2 服务端与外部账号绑定，多后台快捷登录
- 个人资料、头像、密码修改

</td></tr>
<tr><td valign="top">

### ⚙️ 系统设置与安全

- **系统设置**：API 密钥、调试模式、SMTP 邮件、日志策略
- **登录页背景**：系统设置 → 登录背景，支持**上传图片**（PNG/JPG/WebP/GIF/AVIF/BMP/SVG，≤8MB）或**外链 URL**（仅 http/https 或站内绝对路径），可调遮罩浓度并带效果预览；图片同时用于登录页与安全入口拦截页，保存即生效
- **配置导入导出**：YAML 配置一键备份/恢复，导入前自动留档
- **安全入口**：为登录页生成随机访问路径，启用后直接访问端口根路径或 `/login` 不再进入登录页；未登录访问时显示不含随机路径的引导页，并给出后台查看/重置入口
- **首次部署引导**：尚未完成管理员账号密码初始化时，根路径直接跳转安装向导（而非登录页），初始化完成后自动恢复「未登录跳转登录页」
- **IP 白名单**：支持单 IP 与 CIDR 网段，登录/安装页自动豁免，避免管理员被锁
- **IP 黑名单**：同一 IP 连续登录失败 3 次自动锁定 5 分钟（失败计数窗口 10 分钟），数据仅存内存；后台「设置 → IP 黑名单」可查看与解锁
- **自动更新检查**：仪表盘「检查更新」一键检测新版本（优先 CNB Releases 接口，可拿到发布说明），展示更新内容并支持忽略某版本；可直接下载升级包，**重启面板后自动替换**（旧程序保留为 `GoPanel.bak`）。详见 [升级与备份](https://docs.gopanel.liumou.site/deploy/upgrade)
- **附件管理**、**系统告警**

</td><td valign="top">

### 🔐 SSL 证书

- **面板私有 CA**：内置根证书（10 年），根证书可下载导入浏览器 / 系统信任区，内网自签站点不再告警
- **一键签发**：支持通配符（`*.example.com`）与 IP，密钥位数 2048 / 3072 / 4096
- **云平台自动签发**：走 ACME 协议 + **DNS-01** 验证，不锁死 CA ——
  目录地址可指向 Let's Encrypt / ZeroSSL / Google，也可填**国内云厂商或自建 ACME 网关**，
  避免服务器直连境外 CA 的网络问题
- **自动续签**：到期前 **7 天 / 3 天**两档节点可选，7 天节点失败由 3 天节点兜底重试
- **证书复用**：证书独立成实体，可被多个反向代理站点引用，续期一次全局生效
- **有效期跟踪**：展示签发者、序列号、SHA-256 指纹与剩余天数，30 天内到期高亮提醒
- **一键续期 / 导出**：私有 CA 证书可原序列号重签，云平台证书可随时重新签发，证书链可导出
- **私钥保护**：私钥不入库，以 `0600` 权限落盘于 `data/ssl/keys/`，接口不回传私钥

</td></tr>
<tr><td valign="top">

### 🐳 容器管理

内置 Docker 图形化管理（容器 / 镜像 / 网络 / 卷），并支持**把容器导出成 compose 配置**。

- **容器列表**：名称筛选、运行状态、端口映射，启动 / 停止 / 重启 / 删除
- **日志查看**：面板内直接读取容器最近日志（含多路复用帧头清洗）
- **镜像管理**：镜像列表与删除，支持上传 `docker save` 归档直接导入（`.tar` / `.tar.gz` / `.tgz` / `.tar.zst`，服务端不留存副本）
- **网络与卷**：查看 Docker 网络与命名卷清单
- **导出为 compose**：单个容器一键导出配置。容器由 compose 编排创建时直接导出**完整原始 yml**（含项目内全部服务，原文不改写），否则按 `docker inspect` 反推 `<容器名>-compose.yml`；反推保留镜像、命令、环境变量、端口映射、挂载、网络、重启策略、健康检查、日志驱动与 CPU/内存限制，可直接 `docker compose up -d` 重建
- **编排项目**：列表 / 启停 / 文件与目录管理；**环境变量** Tab 直接编辑项目根目录的明文 `.env`，保存时同步刷新 `.env.example`。手动添加的服务与商店安装的服务共用同一套 `.env` 规范（同名键覆盖、注释与自定义键保留），详见[环境变量统一规范](docs/store/env-file.md)
- **全量导出**：一键把全部容器打成 ZIP，可选择跳过面板自身容器。编排项目按项目聚合导出原始 yml + `.env`（同项目只出现一次，多文件编排按 `-f` 顺序合并并标注来源），独立容器逐份反推 YAML；包内附 README 清单（文件清单、已跳过容器、需人工确认项）。运行态信息（IP、状态）不导出，绑定挂载与命名卷会列出「需人工确认」项

</td><td valign="top">

### 📚 相关文档（跳转官网）

- [官网首页](https://docs.gopanel.liumou.site/) · [安装部署](https://docs.gopanel.liumou.site/deploy/quickstart)
- [功能说明](https://docs.gopanel.liumou.site/guide/features) · [界面预览](https://docs.gopanel.liumou.site/guide/preview)
- [命令行 / 环境变量参考](https://docs.gopanel.liumou.site/reference/cli)
- 仓库内文档：[应用商店规范](docs/store/spec.md) · [环境变量统一规范](docs/store/env-file.md) · [开发指引](docs/developer.md)

</td></tr>
</table>

### 🧰 工具箱

| 工具 | 说明 |
|------|------|
| 编码解码 | Base64 / URL / HTML / Unicode / Hex 等常用编解码，附随机密码生成 |
| IP 查询 | 查询 IP 归属地等网络信息 |
| 时间戳转换 | Unix 时间戳与日期时间互转 |
| 正则测试 | 在线验证正则表达式匹配结果 |
| URL 替换 | 批量替换 URL 中的内容 |

---

## 🚀 安装与部署

**完整安装文档已独立成册，请按部署方式跳转官网：**

| 部署方式 | 适用场景 | 文档 |
|----------|----------|------|
| 一键脚本安装（二进制） | systemd 常驻，最省事 | <https://docs.gopanel.liumou.site/deploy/binary> |
| 手动运行二进制 | 临时试用、快速验证 | <https://docs.gopanel.liumou.site/deploy/manual-binary> |
| 从源码构建 | 二次开发、自定义构建 | <https://docs.gopanel.liumou.site/deploy/build> |

### 源码构建（速查）

入口分两处、**互为等价的薄壳**，任选其一：

- 仓库根 `main.go` —— 在仓库根直接 `go build -o GoPanel .`（最短路径）
- `cmd/gopanel/main.go` —— 历史构建脚本沿用的入口，`go build -o GoPanel ./cmd/gopanel`

两者都转发到同一份启动实现 `internal/app`，行为完全一致。

```bash
git clone https://cnb.cool/liumou_site/GoPanel.git && cd GoPanel

# 1. 构建前端（产物直接落在 go:embed 目标目录，无需任何复制）
# 2. 编译后端（SPA 随二进制一起发布）
cd frontend/management && npm ci && npm run build && cd ../..
go build -o GoPanel .        # 或在任意目录用 ./GoPanel 部署时改用 ./cmd/gopanel
```

需要 **Go ≥ 1.26** 与 **Node.js ≥ 22**；完整说明（交叉编译、ldflags 版本注入、
数据库标签）见 <https://docs.gopanel.liumou.site/deploy/build>。

启动不需要任何数据库：**默认使用 SQLite**（纯 Go 驱动、零外部依赖），
首次运行自动在工作目录创建 `data/gopanel.db`，浏览器直接访问 `http://localhost:12395/` 即可。
需要 MySQL / MariaDB / PostgreSQL 时，在 `config/config.toml` 写 `db.type` 或设置
`GOPANEL_DB_TYPE` / `DB_TYPE` 环境变量覆盖。

- 安装方式总览：<https://docs.gopanel.liumou.site/deploy/quickstart>
- 环境要求：<https://docs.gopanel.liumou.site/deploy/requirements>
- 安装向导与账号：<https://docs.gopanel.liumou.site/deploy/setup>
- 常用地址与安全入口：<https://docs.gopanel.liumou.site/deploy/access>
- 部署自检与排障：<https://docs.gopanel.liumou.site/deploy/troubleshooting>
- 常见问题：<https://docs.gopanel.liumou.site/deploy/faq>

### 最短路径

直接下载二进制（单文件，前端已嵌入），以 amd64 为例：

```bash
curl -fLO https://cnb.cool/liumou_site/GoPanel/-/releases/download/<tag>/GoPanel-linux-amd64.tar.gz
tar -xzf GoPanel-linux-amd64.tar.gz
chmod +x GoPanel-linux-amd64
./GoPanel-linux-amd64
```

打开 <http://localhost:12395/>：系统尚未初始化时根路径会**直接跳转安装向导**，
设置数据库与管理员账号后即可登录。

> 开发版：master 每次 push 构建三架构二进制并覆盖发布到 **dev** 版本，
> `bash scripts/install.sh -install -v dev`（在线脚本：`| bash -s -- -install -v dev`）即可安装；
> 下载地址 `https://cnb.cool/liumou_site/GoPanel/-/releases/download/dev/GoPanel-linux-<arch>.tar.gz`
> （Release 附件为 `.tar.gz` 压缩包，安装脚本自动下载、SHA256 校验并解压）。

### 参考手册

- 命令行参数：<https://docs.gopanel.liumou.site/reference/cli>
- 环境变量：<https://docs.gopanel.liumou.site/reference/env>
- 配置文件：<https://docs.gopanel.liumou.site/reference/configuration>
- 接口约定：<https://docs.gopanel.liumou.site/reference/api>

> 从源码构建与 CI 二进制发布说明见官网 [从源码构建](https://docs.gopanel.liumou.site/deploy/build)。
> （2026-09-30 起仓库不再制作 / 推送任何 Docker 镜像，面板仅以二进制交付。）

---

## 🖼️ 界面预览

<div align="center">

| 登录页 | 系统信息 |
|:---:|:---:|
| ![登录页](preview/preview_login.png) | ![系统信息](preview/preview_sysinfo.png) |

| 列表页 | 文件编辑 |
|:---:|:---:|
| ![列表页](preview/preview_listtable.png) | ![文件编辑](preview/preview_editfile.png) |

| 安装向导 | 计划任务 |
|:---:|:---:|
| ![安装向导](preview/preview_install.png) | ![计划任务](preview/preview_task.png) |

| 命令行 | 移动端适配 |
|:---:|:---:|
| ![命令行](preview/preview_cli.png) | ![移动端](preview/mobile/menu.png) |

</div>

> 更多界面与功能说明见官网 [界面预览](https://docs.gopanel.liumou.site/guide/preview)
> 与 [功能总览](https://docs.gopanel.liumou.site/guide/features)。

---

## 🧱 技术栈

<details>
<summary><b>前端</b>（<code>frontend/management/</code>）— React 19 SPA</summary>

| 类别 | 技术 | 版本 |
|------|------|------|
| 框架 | React | 19 |
| 构建工具 | Vite | 8 |
| 语言 | TypeScript | 7 |
| UI 组件库 | antd | 6 |
| 图标 | @ant-design/icons | 6 |
| 路由 | react-router-dom | 7 |
| HTTP 客户端 | axios | 1.20+ |
| 图表 | echarts | 6 |
| 日期处理 | dayjs | 1.11+ |
| 进度条 | nprogress | 0.2 |
| 数据校验 | zod | 4 |
| 加密 | sm-crypto | 0.5 |
| Lint / 格式化 | oxlint · prettier | — |

</details>

<details>
<summary><b>后端</b> — Go 单一二进制</summary>

| 类别 | 技术 |
|------|------|
| 语言 | Go 1.26 |
| Web 框架 | webx-top/echo |
| 核心库 | coscms/webcore |
| ORM | GORM |
| API 文档 | swaggo/swag（Swagger UI） |
| 数据库 | SQLite（默认，纯 Go 驱动，零外部依赖）/ MySQL 5.7+ / MariaDB / PostgreSQL 18+ |
| 模块路径 | `cnb.cool/liumou.site/GoPanel` |
| 代码质量 | gvt 钩子（格式化 / 行数 / lint / 类型 / 构建） |

</details>

<details>
<summary><b>官网与文档</b>（<code>frontend/vitepress/</code>）— VitePress</summary>

| 类别 | 技术 |
|------|------|
| 站点框架 | VitePress 1.6 |
| 部署 | 腾讯云 EdgeOne Pages（CNB 流水线 master push 时构建部署） |
| 本地预览 | `cd frontend/vitepress && npm install && npm run dev` |
| 图标与配色 | `brand/`（唯一来源，`python3 brand/export.py` 导出各处位图） |

</details>

> 版本细节见官网 [技术栈](https://docs.gopanel.liumou.site/reference/tech-stack)。

---

## 🔄 与原项目的差异

| 方面 | 原 nging V5 | 本项目 |
|------|-------------|--------|
| 前端渲染 | 服务端模板渲染 | React 19 单页应用（后端仅输出 JSON，模板渲染已彻底移除） |
| 前后端关系 | 一体 | 分离（单页应用 + JSON API） |
| UI 库 | HTML + jQuery + Bootstrap | antd 6 |
| 部署方式 | 可执行文件 + 模板/静态目录 | 单一可执行文件（前端已嵌入，无模板/静态资源目录） |
| 界面体验 | 传统后台 | 明暗主题、懒加载、响应式布局 |

后端业务能力与原项目保持一致，并在此基础上持续增加实用功能。

---

## 📚 文档索引

| 文档 | 位置 |
|------|------|
| 官网与文档站（推荐） | <https://docs.gopanel.liumou.site> |
| 安装与部署 | <https://docs.gopanel.liumou.site/deploy/quickstart> |
| 功能说明 | <https://docs.gopanel.liumou.site/guide/features> |
| 命令行 / 环境变量 / 配置 | <https://docs.gopanel.liumou.site/reference/cli> |
| 更新日志 | [CHANGELOG.md](CHANGELOG.md) |
| 开发指引 | [docs/developer.md](docs/developer.md) |
| 应用商店规范 | [docs/store/spec.md](docs/store/spec.md) |
| 环境变量统一规范 | [docs/store/env-file.md](docs/store/env-file.md) |
| 官网源码 | [frontend/vitepress/](frontend/vitepress/) |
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

> 如需更宽松的商业授权，请联系原作者购买授权。

---

<div align="center">

**原项目**：[github.com/admpub/nging](https://github.com/admpub/nging) ｜ **本仓库**：[cnb.cool/liumou_site/GoPanel](https://cnb.cool/liumou_site/GoPanel)

<sub>如果这个项目对你有帮助，欢迎点个 Star ⭐</sub>

</div>
