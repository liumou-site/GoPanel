---
layout: home

hero:
  name: "GoPanel"
  text: "面向站长的全能 Web 服务管理面板"
  tagline: 站点管理、SSL 证书、DNS、数据库、容器、服务器运维…集成到一个面板里，一个二进制文件即可跑起来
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
    details: Docker / Kiri 双引擎适配一键切换，容器 / 镜像 / 网络 / 卷图形化管理，容器一键导出 compose，应用商店一键安装
  - icon: 🗄️
    title: 数据库管理
    details: 本机容器 / 宿主机 / 远程三类实例统一纳管，库与账号管理、参数调优、备份恢复一键完成
  - icon: 🌍
    title: DNS 账号托管
    details: 五家云厂商凭据加密托管，配置页测试连接，直接作为证书 DNS-01 自动签发的验证凭据
  - icon: 🚄
    title: 大陆网络专项优化
    details: Docker 镜像面板加速 / 系统加速与并行多站竞速拉取、GitHub 下载加速默认开启，安装升级走国内渠道，证书走云厂商通道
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

## 🚄 为大陆网络环境专项优化

GitHub 拉不动、Docker 镜像源失效、公网 CA 申请不稳——这些国内网络的常见痛点，
GoPanel 在**下载、拉取、签发**三条链路上做了专项优化，全部开箱即用：

| 场景 | 专项优化 | 实测效果 |
| --- | --- | --- |
| Docker 镜像拉取 | **并行多站竞速**（默认）：多个镜像站同时拉，首个成功者胜出 | 230MB 镜像：串行最慢 3 分 53 秒 → 竞速 5.9 秒 |
| GitHub Release 下载 | 内置镜像 + 动态节点**测速择优**，失败自动回退直连 | 直连 33.8 秒 → 加速 3.92 秒 |
| 镜像加速源配置 | **面板加速**（立即生效）/ **系统加速**（daemon.json + 安全重启）一键应用 | 自动聚合实时可用的国内加速源 |
| 安装与升级 | cnb.cool 默认下载源 + Gitee 备用源 | 全程不依赖 GitHub 直连 |
| SSL 证书签发 | 云厂商自有接口（阿里 / 腾讯 / 华为） | 不经公网 CA，国内申请更稳 |

详见 [功能总览 · 大陆网络环境专项优化](/guide/features#🚄-大陆网络环境专项优化)。

## 🐳 多容器引擎适配

Docker 之外适配 **Kiri**（Docker Engine API 兼容运行时），同一套图形化界面通吃两种引擎：

- **面板内一键切换**：系统设置 → 容器引擎，保存前连通性探测，切换后立即生效
- **三级端点优先级**：`DOCKER_HOST` > 系统设置 > `config.toml`，自定义 socket 路径自动识别引擎类型
- **引擎专属配置各管各的**：Docker 管 `daemon.json`、Kiri 管 `~/.kiri/daemon.json`（保存即热加载），互不越界
- **能力一致**：应用商店安装、容器编排、镜像拉取加速在两种引擎下行为一致

详见 [功能总览 · 多容器引擎适配](/guide/features#🐳-多容器引擎适配)。
