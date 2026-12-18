---
layout: home

hero:
  name: "GoPanel"
  text: "面向站长的全能 Web 服务管理面板"
  tagline: 站点管理、SSL 证书、DNS、数据库、容器与服务器运维，外加 Git / Docker 双加速，全部集成进一个二进制面板
  image:
    src: /logo.png
    alt: GoPanel
  actions:
    - theme: brand
      text: 快速上手
      link: /guide/quickstart
    - theme: alt
      text: 安装部署
      link: /deploy/quickstart
    - theme: alt
      text: 功能总览
      link: /guide/features

features:
  - icon: 🧩
    title: 前后端分离
    details: React 19 + antd 6 单页应用 + Go JSON API（gin 后端），界面现代化，明暗主题一键切换
  - icon: 📦
    title: 单文件交付
    details: 前端产物 go:embed 嵌入 Go 二进制，部署只需要一个可执行文件，systemd 常驻开箱即用
  - icon: 🌐
    title: 网站服务管理
    details: 站点配置存库按需渲染 nginx / Caddy 并即时落盘，负载均衡与上游健康检查，HTTPS 证书一键签发
  - icon: 🔐
    title: SSL 证书中心
    details: 面板私有 CA 签发通配符证书；云平台签发双通道 —— 云厂商自有接口（网络最稳）+ ACME 标准协议，自动签发与续签
  - icon: 🖥️
    title: 服务器运维
    details: 服务器信息与实时性能、端口监控、防火墙、SSH 管理与守护、堡垒机、Web 终端
  - icon: 🐳
    title: 容器与应用商店
    details: Docker / Kiri / Podman / nerdctl / LXC 五引擎适配一键切换，容器 / 镜像 / 网络 / 卷图形化管理，容器一键导出 compose，应用商店一键安装
  - icon: 🗄️
    title: 数据库管理
    details: 本机容器 / 宿主机 / 远程三类实例统一纳管，库与账号管理、参数调优、备份恢复一键完成
  - icon: 🌍
    title: DNS 账号托管
    details: 五家云厂商凭据加密托管，配置页测试连接，直接作为证书 DNS-01 自动签发的验证凭据
  - icon: 🚄
    title: Git 下载加速
    details: 应用商店 GitHub Release 下载默认走加速：内置镜像 + 动态节点测速择优，可选双路竞速，失败自动直连兜底，全程 SHA256 校验
  - icon: 🐳
    title: Docker 镜像加速
    details: 面板加速即时生效、系统加速一键写入 daemon.json；默认最多 3 站并行竞速，镜像层自动合并，失败可切串行兜底
  - icon: 🔒
    title: 容器禁止外网
    details: 容器列表一键切换“出站访问”，只阻断主动发起的新连接，不影响外部访问映射端口；Docker 与 Kiri / Podman 等按各自规则落点执行
---

<style>
:root {
  --vp-home-hero-name-color: transparent;
  /* 主色与图标同源：亮蓝 → 深靛蓝（见 brand/README.md 的取色表） */
  --vp-home-hero-name-background: -webkit-linear-gradient(120deg, #4C84FF 30%, #0B2E8A);
  --vp-home-hero-image-background-image: linear-gradient(-45deg, #1D5CE6 50%, #FFD84D 50%);
  --vp-home-hero-image-filter: blur(44px);
}

.VPFeatures .VPFeature {
  border-radius: 12px;
  transition: all 0.3s ease;
}
</style>

## 这是什么？

GoPanel 是一个面向站长和运维的**网站服务管理程序**，把日常服务器运维中零散的工具集中到一个 Web 面板里：
管理站点、签发证书、跑定时任务、管数据库、盯服务器状态……都用图形界面完成，不用再记一堆命令行参数。

本项目 Fork 自原 [nging](https://github.com/admpub/nging) V5，但服务端已用 gin + GORM 彻底重写
（原 echo / webcore 基础设施与模板渲染全部移除），前端重构为 **React 单页应用 + Go JSON API**，
并打包成**单个可执行文件**分发。

> 部署方式、初始化向导、升级备份等操作请看 [安装部署](/deploy/quickstart)；
> 各功能模块的说明请看 [功能总览](/guide/features)。

## 🚀 Git / Docker 双加速

国内部署最常卡住的两件事：GitHub Release 下载慢、Docker Hub 镜像拉不动。
GoPanel 把两条链路都做成**面板内可配置、默认可用、失败有兜底**的加速通道，而不是一次性脚本。

### 🚄 Git 加速：GitHub Release 下载

应用商店里的二进制应用，安装 / 升级时自动走加速链路：

1. 先用 GitHub API 解析 release 的权威资产直链，API 失败回退原始下载地址。
2. 内置 4 个实测镜像 + 公开节点 API 动态补充，合并后并发 HEAD 测速、按延迟排序并缓存。
3. 最多尝试排名前 3 的镜像，每个候选下载到独立 `.part` 文件；API 提供摘要时校验 SHA256，并校验 `tar.gz` 结构，成功后原子替换。
4. 全部镜像失败自动回退直连；可选双路竞速，先完成且校验通过者胜出。

站点健康巡检、失败冷却与半开恢复都在面板内完成；自定义站点、节点 API、测速间隔、下载超时均可调整。
单次实测：GitHub Release 资产 **直连 33.8 秒 → 加速 3.92 秒**。

### 🐳 Docker 加速：面板加速 / 系统加速

| 落点 | 作用范围 | 生效方式 |
| --- | --- | --- |
| **面板加速** | 只作用于面板发起的 Docker Hub 拉取 | 保存即生效，不重启 Docker |
| **系统加速** | 整台机器的 Docker 拉取 | 写入 `daemon.json` 的 `registry-mirrors`，安全重启后生效 |

面板加速会把镜像站作为**临时拉取入口**：拉完立即改回正式标签并清理临时引用，不污染本地镜像列表。
默认最多 **3 站并行竞速**，首个成功即取消其余站点；Docker 按层并发下载、多引用共享层自动合并，不会成倍浪费带宽。也可以在串行兜底和并行竞速之间切换。

系统加速只改 `registry-mirrors`，不会覆盖 `daemon.json` 里的其他字段；重启前需输入确认文案，失败自动回滚。
Docker 与 Kiri 各自管理自己的 daemon 配置，Kiri 保存即热加载；Podman 没有 daemon，系统加速入口自动禁用。

单次实测：230MB 镜像 **串行最慢 3 分 53 秒 → 并行竞速 5.9 秒**。

安装升级与证书签发仍走国内渠道：cnb.cool / Gitee 下载源，云厂商证书接口不经公网 CA。

完整实现、配置项与适用边界见 [Git 与 Docker 加速](/guide/acceleration)。

## 🔒 容器禁止主动出站

不想让某个容器主动访问外网，不必手写 iptables：容器列表每行都有「出站访问」开关，切换即生效。

- **只阻断新连接**：规则匹配容器源 IP 且 `conntrack` 状态为 `NEW` 的包，`ESTABLISHED` / `RELATED` 放行；外部访问容器映射端口的入站请求与回包不受影响。开启瞬间已建立的连接不会被强制断开，需要立即彻底隔离时重启容器。
- **多引擎同一开关**：Docker 规则落在宿主机 `DOCKER-USER` 链；Kiri / Podman / nerdctl / LXC 进入容器网络命名空间操作 `OUTPUT` 链，不依赖各引擎的 bridge-netfilter 开关。
- **策略跟随容器**：运行中立即下发；停止时只保存策略，启动 / 重启后自动重放；删除、改名自动清理或迁移。
- **边界明确**：仅支持宿主机本地引擎；`host` / `none` / `container:` 共享网络命名空间的容器不支持。宿主机需有 `iptables` / `ip6tables`，非 Docker 引擎还需 `nsenter`。

操作路径：容器管理 → 容器列表 → 「出站访问」列切换为「禁止」。详细规则见 [容器管理 · 禁止主动出站](/guide/container#禁止主动出站-快捷配置)。

## 🐳 多容器引擎适配

Docker 之外适配 **Kiri**（Docker Engine API 兼容运行时），同一套图形化界面通吃两种引擎：

- **面板内一键切换**：系统设置 → 容器引擎，保存前连通性探测，切换后立即生效
- **三级端点优先级**：`DOCKER_HOST` > 系统设置 > `config.toml`，自定义 socket 路径自动识别引擎类型
- **引擎专属配置各管各的**：Docker 管 `daemon.json`、Kiri 管 `~/.kiri/daemon.json`（保存即热加载），互不越界
- **能力一致**：应用商店安装、容器编排、镜像拉取加速在两种引擎下行为一致

详见 [功能总览 · 多容器引擎适配](/guide/features#🐳-多容器引擎适配)。
