# 项目介绍

GoPanel 是一个面向站长和运维的**网站服务管理程序**，把日常服务器运维中零散的工具集中到一个 Web 面板里：
管理站点、签发证书、跑定时任务、管数据库、盯服务器状态……都用图形界面完成，不用再记一堆命令行参数。

- 代码仓库：<https://cnb.cool/liumou178/GoPanel>
- 问题反馈：<https://cnb.cool/liumou178/GoPanel/-/issues>
- 许可证：AGPL-3.0（与原项目一致）

## 核心特点

### 🧩 前后端分离

后端只输出 JSON，页面渲染完全交给前端：

| 层次 | 实现 |
|------|------|
| 前端 | React 19 + antd 6 单页应用（`frontend/management/`），Vite 构建 |
| 后端 | Go 1.27.5 + gin + GORM（根 `main.go`、`internal/`） |
| 接口 | JSON API，统一响应信封 `{code, message, data, timestamp, request_id}` |

用户侧直接受益的点：明暗主题一键切换、路由懒加载、响应式布局、页面切换不再整页刷新。

### 📦 单文件交付

前端构建产物通过 `go:embed` 嵌入 Go 二进制，**部署时只需要一个可执行文件**，
不再需要单独上传模板与静态资源目录。

### 🚀 Git / Docker 双加速

国内网络下最影响部署体验的两条链路，面板内都有对应实现：

- **Git 加速**：应用商店二进制应用的 GitHub Release 下载，走镜像测速择优、双路竞速与直连兜底。
- **Docker 加速**：面板加速只改变面板自己的拉取路径，保存即生效；系统加速写入 `daemon.json`，影响整台机器。面板拉取默认多站并行竞速。

两条链路的完整实现与边界见 [Git 与 Docker 加速](/guide/acceleration)。

### 🔒 容器禁止主动出站

容器列表每行的「出站访问」开关可一键禁止容器主动访问外部：只阻断新建连接，外部访问容器映射端口不受影响；Docker 走宿主机 `DOCKER-USER`，Kiri / Podman 等进入容器 netns `OUTPUT`。策略随容器保存，启动后自动重放。详见 [容器管理 · 禁止主动出站](/guide/container#禁止主动出站-快捷配置)。

### 🧰 业务按需重写

覆盖站点、证书、DNS、数据库、容器、文件、SSH、防火墙等站长高频能力，
并在此基础上持续新增（安全入口、IP 白名单、全量备份迁移、容器编排导出、应用商店、SSH 守护等）。
原 nging 中未迁移的业务（数据采集、FRP、离线下载、FTP 等）不再提供，
当前功能以 [功能总览](/guide/features) 为准。

## 技术栈概览

| 类别 | 技术 |
|------|------|
| 后端语言 | Go 1.27.5 |
| Web 框架 | gin |
| ORM | GORM |
| 配置 / 日志 | viper / zap |
| 数据库 | SQLite（默认）/ MySQL / MariaDB / PostgreSQL |
| 前端框架 | React 19.3 |
| UI 组件库 | antd 6.7 |
| 构建工具 | Vite 8.4 |
| 语言 | TypeScript 7.0 |

更多版本细节见 [技术栈](/reference/tech-stack)。

## 下一步

- 想先看效果？→ [界面预览](/guide/preview) · [快速上手](/guide/quickstart)
- 想知道有什么功能？→ [功能总览](/guide/features)
- 想马上装上？→ [安装方式总览](/deploy/quickstart)
- 想参与开发？→ [开发指引](/developer) · [参与贡献](/contributing)
