---
layout: home

hero:
  name: "GoPanel"
  text: "面向站长的全能 Web 服务管理面板"
  tagline: 站点管理、计划任务、数据库、云存储、服务器运维…集成到一个面板里，一个二进制文件即可跑起来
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
    details: React 19 + antd 6 单页应用 + Go JSON API，界面现代化，明暗主题一键切换
  - icon: 📦
    title: 单文件交付
    details: 前端产物 go:embed 嵌入 Go 二进制，部署只需要一个可执行文件，systemd 常驻开箱即用
  - icon: 🌐
    title: 网站服务管理
    details: 以 Caddy 为内核的站点服务，站点分组、反向代理与负载均衡、HTTPS 证书一键签发
  - icon: 🖥️
    title: 服务器运维
    details: 服务器信息与实时性能、端口监控、防火墙、SSH 与堡垒机、进程值守
  - icon: 🐳
    title: 容器与应用商店
    details: Docker 容器 / 镜像 / 网络 / 卷图形化管理，容器一键导出 compose，应用商店一键安装
  - icon: 🔐
    title: SSL 证书中心
    details: 面板私有 CA 一键签发通配符证书，云平台 ACME + DNS-01 自动签发与续签
  - icon: ⏰
    title: 计划任务
    details: crontab 的图形化替代，分组管理、执行日志、失败邮件告警、进程值守
  - icon: 🌍
    title: DNS 与云存储
    details: 云厂商 DNS 凭据托管与解析联动，兼容 S3 的对象存储备份与一键恢复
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
管理站点、跑定时任务、连数据库、备份文件、看服务器状态……都用图形界面完成，不用再记一堆命令行参数。

本项目基于原 [nging](https://github.com/admpub/nging) V5 构建，将服务端渲染页面重构为
**React 单页应用 + Go JSON API** 的前后端分离架构，并打包成**单个可执行文件**分发。

> 部署方式、初始化向导、升级备份等操作请看 [安装部署](/deploy/quickstart)；
> 各功能模块的说明请看 [功能总览](/guide/features)。
