# 快速上手

从零到能用的最短路径：**一条命令安装 → 打开浏览器 → 走一遍安装向导 → 用管理员账号登录**。

## 一分钟跑起来

```bash
# 安装并注册 systemd 服务（开机自启）后自动启动
# 默认 latest：自动解析仓库最新正式 tag（vX.Y.Z）；仓库尚无正式 tag 时
# 会明确报错并提示改用 -v dev（开发版，master 每次 push 构建）
curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/install.sh | bash -s -- -install
```

脚本自动完成：判断 CPU 架构 → 下载 Release 压缩包并 SHA256 校验 → 解压安装 →
生成默认配置（SQLite）→ 注册 systemd 服务并启动 → **自动放行防火墙端口** →
打印本机所有可访问的完整 URL：

```
[GoPanel] 访问面板   :
[GoPanel]   https://10.0.0.2:12395
[GoPanel]   https://127.0.0.1:12395
```

浏览器打开打印出来的任一地址（新装默认 HTTPS，本机试用即
<https://localhost:12395/>；自建 CA 签发，首次访问的「不受信任」提示属预期，
导入 CA 后消除，见 [HTTPS 与自建 CA 信任](/deploy/ca-trust)）：

1. 系统尚未初始化时，根路径会**直接跳到安装向导**（`/#/setup`）；
2. 在向导里设置管理员账号密码——数据库默认 SQLite、无需提前部署，
   要改用 MySQL / MariaDB / PostgreSQL 见 [环境要求](/deploy/requirements)；
3. 完成后用该账号登录即可。

> 为什么第一次打开不是登录页：此时系统内还没有任何可用账号，先设置好账号再登录才不会卡在登录表单上。

## 需要准备什么？

| 项目 | 要求 |
|------|------|
| 运行方式 | Linux root + systemd（脚本自动注册 `gopanel.service` 常驻，无需手写 unit） |
| 数据库 | 默认 SQLite（个人与小规模首选，无需单独部署）；也可换 MySQL 5.7+ / MariaDB / PostgreSQL |
| 端口 | 默认 `12395`，可自定义；安装时自动在防火墙放行 |
| 系统 | Linux（amd64 / arm64 / arm 软浮点）；Windows / macOS 可自行编译 |

完整说明见 [环境要求](/deploy/requirements)。

## 其他安装方式

[安装方式总览](/deploy/quickstart) 里列出了几种方式，按场景挑一种即可：

- **一键脚本安装**（推荐）—— 版本 / 目录 / 下载源等参数见 [一键脚本安装](/deploy/binary)
- **手动运行二进制** —— 自己下载、自己跑，适合临时试用，见 [手动运行二进制](/deploy/manual-binary)
- **从源码构建** —— 需要 Go ≥ 1.26 与 Node.js ≥ 22，仓库根 `go build -o GoPanel .` 即可，见 [从源码构建](/deploy/build)

## 下一步

- 部署自检与排障 → [部署自检与排障](/deploy/troubleshooting)
- 打不开后台 / 忘记入口 → [常用地址与安全入口](/deploy/access)
- 忘记管理员密码 → [安装向导与账号](/deploy/setup)
