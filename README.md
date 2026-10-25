<div align="center">

<picture>
  <source srcset="brand/gopanel-icon.svg" type="image/svg+xml" />
  <img src="./logo.png" alt="GoPanel" width="120" />
</picture>

# GoPanel

**面向站长的全能 Web 服务管理面板 · 前后端分离版**

集成站点管理、SSL 证书、DNS、数据库、容器与服务器运维于一体，一个二进制文件即可跑起来。

[![License](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)
[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=white)](https://react.dev/)
[![TypeScript](https://img.shields.io/badge/TypeScript-7-3178C6?logo=typescript&logoColor=white)](https://www.typescriptlang.org/)
[![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=white)](https://vitejs.dev/)
[![antd](https://img.shields.io/badge/antd-6-1677FF?logo=antdesign&logoColor=white)](https://ant.design/)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)

[官网与文档](https://docs.gopanel.liumou.site) · [功能总览](#-功能总览) · [安装部署](#-安装与部署) · [技术栈](#-技术栈)

</div>

---

## 📖 关于 GoPanel

GoPanel 是一个面向站长和运维的**网站服务管理程序**，把日常服务器运维中零散的工具集中到一个 Web 面板里：管理站点、签发证书、跑定时任务、管数据库、盯服务器状态……都用图形界面完成，不用再记一堆命令行参数。

本项目 Fork 自原 [nging](https://github.com/admpub/nging) V5，但**服务端已用 gin + GORM 彻底重写**（原 echo / webcore 基础设施与服务端模板渲染全部移除），前端重构为 **React 单页应用 + Go JSON API** 的前后端分离架构，并打包成**单个可执行文件**分发，**部署时只需要一个二进制**：

- 🎨 **现代化后台界面** — React 19 + antd 6，响应式布局，明/暗主题一键切换
- 📦 **单文件交付** — 前端产物嵌入 Go 二进制，告别「传一堆静态文件」
- 🧩 **业务按需重写** — 覆盖站长高频场景（站点、证书、DNS、数据库、容器、SSH、防火墙等）；nging 未迁移的业务（数据采集、FRP 内网穿透、离线下载、FTP 等）不再提供

> 本项目为 [admpub/nging](https://github.com/admpub/nging) 的 Fork，遵循 AGPL-3.0 协议。

---

## ✨ 功能总览

<table>
<tr><td width="50%" valign="top">

### 🌐 Web 服务管理

站点配置存库、按需渲染成 **nginx / Caddy** 配置并**即时落盘**到目标 Web 服务，语法检查失败自动回滚，通过后自动重载。

- 站点类型：反向代理 / 静态网站 / 子网站 / TCP-UDP 四层代理
- **同步模型**：新增 / 编辑站点即时写盘并重载（无独立「落盘」动作）；停用自动把配置改名 `.disabled` 下线，删除站点自动清理配置文件
- 适配**宿主机直接安装**的 nginx / openresty / caddy（本机 `nginx -t` + `systemctl reload`），也适配**容器安装**（`docker exec` 容器内检查与重载，配置目录取挂载映射）
- **库与磁盘双向同步**：启动扫描 + 手动扫描，外部创建的站点自动入库纳管，配置文件已消失的记录一并清理
- 反向代理与负载均衡（轮询 / IP 哈希 / 最少连接）、上游健康检查；后端节点为基础资源（可被多个上游绑定复用，权重在绑定上配置），上游与节点实体独立管理
- 授权访问（Basic Auth）、高级配置片段（缓存、限流、WebSocket 头、Lua 等）

</td><td width="50%" valign="top">

### 🔐 SSL 证书

- **面板私有 CA**：内置根证书（10 年），可下载导入浏览器 / 系统信任区，内网自签站点不再告警；一键签发支持通配符（`*.example.com`）与 IP，密钥位数 2048 / 3072 / 4096
- **云平台自动签发（两条通道）**：**云厂商自有接口**（阿里云 CAS / 腾讯云 SSL / 华为云 CCM，由厂商后端完成域名校验与签发，不经公网 CA，国内网络下申请异常概率大幅降低）+ **ACME 标准协议**（DNS-01 验证，目录可指向 Let's Encrypt / ZeroSSL / Google 或自建网关）；厂商通道不串台，官方 CA 对任意厂商账号开放
- **自动续签**：到期前 **7 天 / 3 天**两档节点可选，7 天节点失败由 3 天节点兜底重试
- **证书导入**：粘贴或读取证书 + 私钥 PEM（支持证书链、证书与私钥混排自动拆分、PKCS8 / PKCS1 / EC 明文私钥，加密私钥拒绝），自动校验二者匹配后入库
- **证书导出**：证书链 + 私钥合并 PEM 下载，可再导入本面板或供 Nginx 等使用
- **证书复用**：证书独立成实体，可被多个反向代理站点引用，续期一次全局生效
- **有效期跟踪**：展示签发者、序列号、SHA-256 指纹与剩余天数，30 天内到期高亮提醒
- **私钥保护**：私钥不入库，以 `0600` 权限落盘于 `data/ssl/keys/`，接口不回传私钥

</td></tr>
<tr><td valign="top">

### 🌍 DNS 账号与解析记录

- 云厂商凭据托管：阿里云 DNS / DNSPod / Cloudflare / 华为云 DNS / NameSilo
- 凭据 AES-GCM 加密落库，界面只显示脱敏预览
- **测试连接**：配置页保存前即可校验凭据连通性（对厂商 API 只读探测，返回厂商错误摘要与耗时；编辑时新填凭据优先、留空沿用已保存值）
- **签发渠道随厂商收敛**：账号可绑定签发渠道（云厂商证书服务 / ACME 标准协议 / 自定义 ACME 网关），有自有证书服务的厂商**默认走自家接口**；别家云厂商的通道不出现在候选里，官方 CA 则对任意厂商账号开放
- 解析记录联动 dns-go（跨域名模糊查询、记录编辑），可用于反代域名快速选择

</td><td valign="top">

### 🗄️ 数据库管理

统一纳管**本机容器 / 宿主机安装 / 远程**三类数据库实例（MySQL / MariaDB / PostgreSQL / Redis / Valkey / MongoDB）。

- **宿主机服务纳管**：自动探测本机 systemd 安装与容器运行的数据库服务，一键注册为实例，宿主机实例支持面板内重启 / 重载
- **商店自动注册**：应用商店安装 MySQL / MariaDB / PostgreSQL / Redis / Valkey 后自动注册实例，无需手工录入连接信息
- **MySQL / MariaDB**：建库删库、账号创建改密、按库授权与回收、运行状态与参数在线调整、同步实例已有库
- **PostgreSQL / MongoDB / Redis**：库与账号管理、配置与持久化调优、运行状态
- **备份与恢复**：mysqldump / pg_dump / mongodump / RDB 一键备份（gzip 压缩）与一键恢复；容器实例在容器内执行，宿主机无需装客户端

</td></tr>
<tr><td valign="top">

### 🛒 应用商店

开放的商店仓库规范，**填一个仓库地址就能装应用**。

- **仓库即商店**：支持远端地址与本地目录，可同时挂多个源
- **TOML 描述应用**：元数据、安装参数、编排模板全在 `app.toml` 里
- **动态参数表单**：应用声明参数类型（字符串/端口/密码/枚举…），前端自动适配，无需逐个应用开发表单
- **完全后台安装**：渲染 `compose` 模板 → 注入变量 → **预拉取镜像（逐层实时进度）** → 面板原生启动容器（`docker compose up -d`）→ 记录日志；安装是**任务中心任务**，创建即返回、前端只弹出后台实时进度，再大的镜像也不会把请求拖到超时
- **安装可终止**：安装类属于「无害任务」，任务中心与进度弹窗都支持**强制终止**——正在拉取的镜像 / 执行中的命令当场结束，不必等当前步骤跑完；失败或终止后应用卡片显示为可重装状态
- **安装前可预览**渲染结果，支持卸载与安装记录管理
- 内置中心商店示例仓库（MySQL / Redis / PostgreSQL），规范见 [docs/store/spec.md](docs/store/spec.md)

</td><td valign="top">

### 🐳 容器管理

内置 Docker 图形化管理（容器 / 镜像 / 网络 / 卷），并支持**把容器导出成 compose 配置**。

- **容器列表**：名称筛选、运行状态、端口映射，启动 / 停止 / 重启 / 删除；**Web 终端**进入容器、实时资源统计（CPU / 内存 / 网络）
- **日志查看**：面板内直接读取容器最近日志（含多路复用帧头清洗）
- **镜像管理**：镜像列表与删除、镜像清理，支持上传 `docker save` 归档直接导入（`.tar` / `.tar.gz` / `.tgz` / `.tar.zst`，服务端不留存副本）
- **网络与卷**：查看 Docker 网络与命名卷清单；**创建网络**支持 IPv4 / IPv6 双栈与指定子网、网关、驱动选项，**更新网络配置**（改开关 / 子网 / 网关 / 选项，Docker 语义为重建，需二次确认）可接入 / 断开容器（含指定静态地址与别名），未使用网络一键清理
- **自定义网络与固定 IP**：创建容器时可指定自定义网络并填入**固定 IPv4**，网络选单直接标注各网络已声明的 IPAM 子网；提交前校验网络存在、驱动支持（bridge / overlay）、地址落在子网内且未被占用，避免创建阶段才报错。应用商店的 `app.toml` 也能用 `[[networks]]` 声明网络与固定地址，安装时自动注入编排（详见[商店规范 · 自定义网络](docs/store/spec.md#28-自定义网络可选)）
- **导出为 compose**：单个容器一键导出配置。容器由 compose 编排创建时直接导出**完整原始 yml**（含项目内全部服务，原文不改写），否则按 `docker inspect` 反推，可直接 `docker compose up -d` 重建
- **编排项目**：列表 / 启停 / 文件与目录管理；**环境变量** Tab 直接编辑项目根目录的明文 `.env`，保存时同步刷新 `.env.example`，详见[环境变量统一规范](docs/store/env-file.md)
- **全量导出**：一键把全部容器打成 ZIP；包内附 README 清单与「需人工确认」项
- **Daemon 配置**：Docker daemon 配置在线查看修改，含**IPv6 支持**（`ipv6` / `enable-ipv6` / `ip6tables` / 地址池 `fixed-cidr-v6` / `experimental`），保存后重启 Docker 生效。开启 IPv6 必须填地址池、开 `ip6tables` 必须同时开 `experimental`——这两条是 dockerd 的启动硬约束，面板在**写盘前**即拦下（勾 `ip6tables` 自动带上 `experimental`），不留到重启失败；**按引擎版本校验配置项**（最低支持 Docker 26，低版本不写高版本才支持的字段、高版本不写已移除字段，已废弃项只提醒不拦），避免写坏配置导致 Docker 起不来
- **可执行的报错**：网络操作失败不再抛引擎原话。引擎报错统一翻译成「为什么 + 怎么办」并附**业务错误码**，如地址池耗尽 `DOCKER.NETWORK.IPV6_POOL_EXHAUSTED`、网络被占用 `DOCKER.NETWORK.IN_USE`；勾选 IPv6 而 daemon 未开启时**提交前**即拦下并指明去处，不必等吃一句报错再回来找

</td></tr>
<tr><td valign="top">

### 🖥️ 服务器运维

- **服务器信息**：仪表盘展示宿主机运行环境（操作系统、内核、CPU 型号与核心数、主机名、默认出口 IP、容器/物理机）与实时性能数据（负载、CPU、内存、Swap、硬盘使用率），默认 5 秒自动刷新
- **监听端口**：仪表盘展示本机监听端口，含端口号、协议（tcp/tcp6/udp/udp6）、监听地址与关联进程，支持筛选与关键字过滤
- **端口监控**：列出主机监听端口并标注该端口在防火墙中是否已放行（暴露但未放行的端口高亮提示）
- **路由管理**：内核路由表（IPv4 / IPv6、全部表）与策略路由（`ip rule`）可视化；默认网关、网卡直连路由、静态路由一眼看清，静态路由与策略路由可按需增删，并可写入系统网络配置（重启后保留）；执行前权限检测
- **防火墙管理**：自动识别 firewalld / ufw / nftables / iptables，图形化增删规则与启停；iptables 展示全部表与链；规则体检（重复规则 / 宽放行 / 影子规则）；socat 端口转发管理（源端口占用预检、单条启停、systemd unit / 面板托管双恢复）；执行前权限检测
- **服务管理**：Web 服务与数据库服务（MySQL / MariaDB / PostgreSQL / Redis / Valkey / MongoDB）的安装探测、状态总览与启停 / 重载 / 自启管理；未安装且无容器的服务不展示
- **主机节点**：主节点只签发注册命令，节点在子节点上自助注册接入；在线状态探测与配置推送，节点令牌加密存储
- **站内通知**：升级链路等事件的顶栏通知铃铛（内存环形缓冲，最近 200 条）

</td><td valign="top">

### 🖧 SSH 与堡垒机

- **SSH 管理**：密钥（authorized_keys）增删与启停、在线生成密钥对、登录日志（secure / auth.log / wtmp）、root 登录权限三档切换、登录白名单（AllowUsers / DenyUsers）
- **Web 终端**：面板 fork PTY 直接运行本机 Shell（不依赖 sshd），WebSocket + 一次性票据鉴权
- **SSH 守护**：基于 ssh-guardian 的 sshd 可用性守护，**面板进程内监控循环**（无独立 systemd 服务）——监控 sshd 端口 / 服务 / 配置完整性，异常自动恢复（多版本备份还原）；守护统计（监控周期、成功恢复次数、最近恢复时间）随面板启动自动恢复并持久化
- **堡垒机**：集中托管远端 SSH 主机（密码 / 密钥登录），凭据加密存储、不回传明文，支持分组、连通性检测与安全码防护（开启后连接需校验）；上传本地 `~/.ssh/config` 或自建清单批量导入，可按筛选条件导出；**在线会话监控与强制下线**

</td></tr>
<tr><td valign="top">

### 📁 文件管理

- 内置本机文件浏览器：目录浏览、在线编辑、上传 / 下载 / 打包下载
- 新建 / 重命名 / 复制 / 移动 / 删除、压缩与解压、权限（chmod）修改

</td><td valign="top">

### ⏰ 计划任务

宿主机 crontab 的图形化管理，配置最终落回系统 crontab 文件，行为与手写完全一致。

- 统一浏览与编辑：当前用户 crontab、`/etc/crontab`、`/etc/cron.d/*`
- 任务新增 / 编辑 / 启停（禁用 = 行首注释），Cron 表达式可视化配置
- 文件原子写入 + inotify 变化感知，外部改动实时反映到面板
- 面板不代执行任务：执行仍由系统 crond 完成，无面板侧执行日志

</td></tr>
<tr><td valign="top">

### 🛡️ 安全防护

- **安全入口**：为登录页生成随机访问路径，未登录访问显示不含路径的引导页；CLI 可取回（`-se`）/ 重置（`-sr`）
- **IP 白名单**：支持单 IP 与 CIDR 网段，登录/安装页自动豁免，避免管理员被锁
- **登录失败锁定**：同一 IP 连续登录失败 3 次自动锁定 5 分钟（数据仅存内存），后台可查看与解锁
- **CORS 跨域设置**：面板内直接配置
- **登录安全**：密码 SM2 国密加密传输 + 图形验证码，会话与 Bearer 令牌双通道鉴权
- **首次部署引导**：尚未初始化管理员账号时，根路径直接跳转安装向导

</td><td valign="top">

### ⚙️ 系统管理

- **任务中心**：后台任务（应用安装 / 证书签发 / 容器编排 / 镜像导入 / 数据备份等）统一展示——状态 / 进度 / 实时日志 / 取消 / **强制终止** / 删除，任务终态自动推送站内通知；强制终止只对无害任务开放（安装类等），升级这类中途终止会留下半成品状态的任务保持「只能等」
- **任务日志即文件**：每个任务在 `data/task-log/<任务ID>_<类型>.task` 有一份**实时日志文件**（如 `…_docker.task`），前端直接读文件渲染进度——拉取超大镜像、载入大归档时打开任务中心就能看到当前实时输出，不必等任务结束；目录内默认保留 **200** 份，超出删最旧完成轮转（`[task].max_log_files` 可调）
- **系统设置**：API 密钥管理、登录页背景（上传图片或外链 URL，可调遮罩浓度并预览）、自定义 DNS 解析器（含 DNS 服务器连通测试）
- **全量备份与迁移**：`data/` + `config/config.toml` 打包 ZIP 导出 / 导入恢复（跨机迁移 / 重装）；两个方向都是**后台任务**——创建后返回任务 ID，打包与解压进度在任务中心实时可见，包再大也不会把请求拖到前端超时
- **软件升级**：仪表盘「检查更新」检测新版本（稳定版 / dev 双通道，可获取发布说明），**发现新版本自动推送站内通知**；下载升级包**重启面板后自动替换**（旧程序保留为 `GoPanel.bak`）；命令行同样可用（`gopanel -upgrade` 检查并下载，重启后生效）
- **账号**：管理员账号在安装向导创建，**不开放注册**；忘记密码可用 CLI 一键重置（`-rp`）

</td></tr>
<tr><td valign="top">

### 📚 相关文档（跳转官网）

- [官网首页](https://docs.gopanel.liumou.site/) · [安装部署](https://docs.gopanel.liumou.site/deploy/quickstart)
- [功能说明](https://docs.gopanel.liumou.site/guide/features) · [界面预览](https://docs.gopanel.liumou.site/guide/preview)
- [命令行 / 环境变量参考](https://docs.gopanel.liumou.site/reference/cli)
- 仓库内文档：[应用商店规范](docs/store/spec.md) · [环境变量统一规范](docs/store/env-file.md) · [开发指引](docs/developer.md)

</td><td valign="top">

### 🧰 开发者接口

- 全部路由走统一 REST 风格（`/api/...`），响应信封 `{code, message, data, timestamp, request_id}`
- 接口以 swaggo 注解描述，构建时生成 OpenAPI 文档（`docs/swagger.json` / `swagger.yaml`）
- 代码按 `handler → service → repository → model` 四层组织，参见 [开发指引](docs/developer.md)

</td></tr>
</table>

---

## 🚀 安装与部署

**完整安装文档已独立成册，请按部署方式跳转官网：**

| 部署方式 | 适用场景 | 文档 |
|----------|----------|------|
| 一键脚本安装（二进制） | systemd 常驻，最省事 | <https://docs.gopanel.liumou.site/deploy/binary> |
| 手动运行二进制 | 临时试用、快速验证 | <https://docs.gopanel.liumou.site/deploy/manual-binary> |
| 从源码构建 | 二次开发、自定义构建 | <https://docs.gopanel.liumou.site/deploy/build> |

### 源码构建（速查）

唯一入口为仓库根 `main.go`（薄壳，转发到启动实现 `internal/app`）：

```bash
git clone https://cnb.cool/liumou178/GoPanel.git && cd GoPanel

# 1. 构建前端（产物直接落在 go:embed 目标目录，无需任何复制）
# 2. 编译后端（SPA 随二进制一起发布）
cd frontend/management && npm ci && npm run build && cd ../..
go build -o GoPanel .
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

一键脚本安装（推荐，自动判断架构、下载校验、生成配置、注册 systemd 服务、
放行防火墙端口并打印访问地址）。

**正式版**（默认解析仓库最新正式 tag vX.Y.Z）：

```bash
curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/install.sh | bash -s -- -install
```

**开发版**（master 每次 push 构建三架构二进制并覆盖发布到 `dev` 版本，
跟随最新提交；仓库尚无正式 tag 时用这条）：

```bash
curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/install.sh | bash -s -- -install -v dev
```

打开脚本打印的任一地址（本机即 <http://localhost:12395/>）：系统尚未初始化时
根路径会**直接跳转安装向导**，设置管理员账号后即可登录（数据库默认 SQLite，无需提前部署）。

> 开发版下载地址 `https://cnb.cool/liumou178/GoPanel/-/releases/download/dev/GoPanel-linux-<arch>.tar.gz`
> （Release 附件为 `.tar.gz` 压缩包，安装脚本自动下载、SHA256 校验并解压）。
>
> 不想跑脚本（临时试用 / 无 systemd）：手动下载二进制，以 amd64 为例：
>
> ```bash
> curl -fLO https://cnb.cool/liumou178/GoPanel/-/releases/download/<tag>/GoPanel-linux-amd64.tar.gz
> tar -xzf GoPanel-linux-amd64.tar.gz && chmod +x GoPanel-linux-amd64
> ./GoPanel-linux-amd64
> ```

### 参考手册

- 命令行参数：<https://docs.gopanel.liumou.site/reference/cli>
- 环境变量：<https://docs.gopanel.liumou.site/reference/env>
- 配置文件：<https://docs.gopanel.liumou.site/reference/configuration>
- 接口约定：<https://docs.gopanel.liumou.site/reference/api>

> 从源码构建与 CI 二进制发布说明见官网 [从源码构建](https://docs.gopanel.liumou.site/deploy/build)。
> （2026-09-30 起仓库不再制作 / 推送任何 Docker 镜像，面板仅以二进制交付。）

---

## 🖼️ 界面预览

管理后台的主要界面截图随版本更新，请移步官网
[界面预览](https://docs.gopanel.liumou.site/guide/preview) 与
[功能总览](https://docs.gopanel.liumou.site/guide/features)。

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
| 终端 | @xterm/xterm | 5 |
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
| Web 框架 | gin v1.12+ |
| 配置 / 日志 | viper · zap |
| ORM | GORM |
| API 文档 | swaggo/swag（OpenAPI 注解，构建时生成 `docs/swagger.json`） |
| 数据库 | SQLite（默认，纯 Go 驱动，零外部依赖）/ MySQL 5.7+ / MariaDB / PostgreSQL 18+ |
| 终端 | creack/pty + gorilla/websocket（Web SSH / 容器终端） |
| 证书签发 | mholt/acmez（ACME DNS-01） |
| 容器 | moby client（Docker Engine API） |
| SSH 守护 | ssh-guardian（sshd 可用性监控与自动恢复） |
| 模块路径 | `cnb.cool/liumou178/GoPanel` |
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
| 后端框架 | webx-top/echo + coscms/webcore | gin + GORM 四层架构（基础设施完全重写） |
| UI 库 | HTML + jQuery + Bootstrap | antd 6 |
| 部署方式 | 可执行文件 + 模板/静态目录 | 单一可执行文件（前端已嵌入，无模板/静态资源目录） |
| 界面体验 | 传统后台 | 明暗主题、懒加载、响应式布局 |

业务范围与原项目不同：nging 的部分业务（数据采集、内网穿透 FRP、离线下载、
FTP、云存储、用户角色权限体系等）**不再保留**，当前功能以 [功能总览](#-功能总览) 为准；
在此之上持续新增：

- IP 白名单、安全入口与登录失败锁定
- 全量数据备份导出 / 导入（ZIP 跨机迁移）
- 容器编排导出（单容器预览导出 + 全量 ZIP）
- 应用商店（TOML 规范，面板原生 compose 启停）
- 证书中心（私有 CA / ACME 双通道 + 自动续签 + 导入导出）
- SSH 守护（面板进程内监控循环）、主机节点管理
- 命令行重置后台密码（`-rp`）、安全入口取回 / 重置（`-se` / `-sr`）
- 更新检测双通道（稳定版 / 开发版）与站内通知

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

**原项目**：[github.com/admpub/nging](https://github.com/admpub/nging) ｜ **本仓库**：[cnb.cool/liumou178/GoPanel](https://cnb.cool/liumou178/GoPanel)

<sub>如果这个项目对你有帮助，欢迎点个 Star ⭐</sub>

</div>
