# 安装方式总览

GoPanel 仅支持**二进制宿主机安装**：把单一可执行文件放到宿主机上运行，
面板与 Docker 守护进程同机，直接管理本机防火墙 / SSH / 端口 / 容器。
所有安装方式最终跑起来的都是同一个管理后台（默认端口 `12395`），
首次访问根路径会自动跳转安装向导。

## 选哪种方式？

| 场景 | 推荐方式 | 跳转 |
|------|----------|------|
| 想用 systemd 常驻、快速安装 | 一键脚本安装 | [一键脚本安装](/deploy/binary) |
| 只想临时试用、自己下载二进制 | 手动运行二进制 | [手动运行二进制](/deploy/manual-binary) |
| 想二次开发 / 自定义构建 | 从源码构建 | [从源码构建](/deploy/build) |

## 最小可用示例

```bash
# 下载并运行（以 amd64 为例，详见「一键脚本安装」）
curl -fsSL -o GoPanel.tar.gz https://<release>/GoPanel-linux-amd64.tar.gz
tar -xzf GoPanel.tar.gz
./GoPanel
```

浏览器打开 <http://localhost:12395/>，按向导设置数据库与管理员账号。

## 安装前的准备

1. **环境要求**：见 [环境要求](/deploy/requirements)
2. **数据库**：**默认 SQLite**（零外部依赖，直接可安装）；也可选 MySQL 5.7+ / MariaDB / PostgreSQL 18+
3. **端口**：默认 `12395`，可用环境变量 `GOPANEL_PORT` 或配置文件 `server.port` 修改
4. **访问地址**：安装完成后脚本 / 主程序会按本机各网卡 IPv4 逐个打印完整 URL；
   域名 / 反代部署用 `GOPANEL_BASE_URL` 指定站点地址（见 [一键脚本安装](/deploy/binary)）

## 下载地址

| 类型 | 地址 |
|------|------|
| 二进制 | 仓库 Releases 页面的 `GoPanel-linux-<arch>.tar.gz`（压缩包，amd64 / arm64 / armv7） |

## 安装完成之后

- [安装向导与账号](/deploy/setup) —— 设置数据库与管理员账号
- [常用地址与安全入口](/deploy/access) —— 登录入口、引导页、随机路径
- [部署自检与排障](/deploy/troubleshooting) —— 连不上、看不到数据时怎么查
- [升级与备份](/deploy/upgrade) —— 后续维护
