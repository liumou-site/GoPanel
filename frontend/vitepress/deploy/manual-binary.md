# 手动运行二进制

适合临时试用、快速验证，或不想注册系统服务时使用。

## 下载

到仓库 Releases 页面下载对应平台的压缩包：

<https://cnb.cool/liumou178/GoPanel/-/releases>

| 架构 | 压缩包名 |
|------|----------|
| x86_64 / amd64 | `GoPanel-linux-amd64.tar.gz` |
| aarch64 / arm64 | `GoPanel-linux-arm64.tar.gz` |

> 32 位 ARM（armv7 / armhf）自 2026-11-14 起不再提供官方包：依赖链（eino→bytedance/sonic）不支持 32 位架构。

也可以直接命令行下载（把 `<tag>` 换成具体版本号）：

```bash
curl -fLO https://cnb.cool/liumou178/GoPanel/-/releases/download/<tag>/GoPanel-linux-amd64.tar.gz
tar -xzf GoPanel-linux-amd64.tar.gz
```

## 启动

```bash
chmod +x GoPanel-linux-amd64
./GoPanel-linux-amd64
```

默认监听 `12395` 端口。**HTTPS 默认开启**：主配置 `/etc/gopanel/config.toml`
缺失时程序会在启动前自动按默认模板生成（含 `tls_enable = true` 与
`cookie_secure = true`），首次启动自动生成自建 CA 证书（`data/tls/`），
浏览器首次访问的「不受信任」提示属预期，见 [HTTPS 与自建 CA 信任](/deploy/ca-trust)；
改 `tls_enable = false` 并重启即回 HTTP。

**默认数据库是 SQLite**：生成的配置把数据文件写在**可执行文件所在目录**的
`data/gopanel.db`（绝对路径，任意工作目录启动都读写同一个库），首次启动自动创建，
无需安装 MySQL / PostgreSQL。

## 配置文件

宿主机直接部署使用 **TOML** 格式配置，主配置固定在 **`/etc/gopanel/config.toml`**：
缺失时程序启动前自动生成，之后手工编辑即可（改完重启生效）。
也可以用 `-c=` / `GOPANEL_CONFIG` 指定其它路径（指定的路径缺失时同样自动生成）。
全部参数均可由环境变量提供（`GOPANEL_DB_TYPE` 未设置时默认 SQLite），配置文件为可选。

## 常用命令

```bash
./GoPanel -version          # 打印版本号后退出
./GoPanel -h                # 帮助
./GoPanel -se               # 打印安全访问入口 URL
./GoPanel -sr               # 重置安全入口随机路径
./GoPanel -rp               # 重置管理员密码（随机值）
./GoPanel -c=config/config.toml   # 指定配置文件
```

完整参数说明见 [命令行参数](/reference/cli)。

## 安装向导（命令行方式）

首次启动后可以直接在浏览器里走向导，也可以用命令行初始化：

```bash
# MySQL
./GoPanel init --user=root --password="root" --host="127.0.0.1:3306" \
  --database=gopanel --adminUser=admin --adminPass="admin123"

# SQLite
./GoPanel init --type=sqlite --database="config/gopanel.db" \
  --adminUser=admin --adminPass="admin123"
```

## 后台常驻

二进制内置 systemd 服务管理（基于 glsm）：`-install` 注册 `gopanel.service`
并启动（开机自启），`-uninstall` 卸载，`-service status|start|stop|restart` 日常管理；
需要 root 权限（非 root 会明确报错）。

```bash
sudo ./GoPanel -install              # 注册服务并启动（ExecStart=当前二进制，WorkingDirectory=其所在目录）
sudo ./GoPanel -service status       # 查看服务状态
sudo ./GoPanel -service restart      # 重启服务
sudo ./GoPanel -uninstall            # 卸载服务（不删程序与数据）
```

一键脚本 `scripts/install.sh -install` 下载安装后即调用主程序完成注册
（示例见 [一键脚本安装（二进制）](/deploy/binary)）；也可自行编写 unit，
示例见 [手动编写 systemd 服务](/deploy/binary#手动编写-systemd-服务)。

想在任何目录直接敲命令，可加一条软链（脚本安装会自动创建 `/usr/bin/gopanel`）：

```bash
sudo ln -sf /opt/gopanel/GoPanel /usr/bin/gopanel   # 之后 gopanel -service status 可直接用
```

## 相关

- [环境变量](/reference/env)
- [配置文件](/reference/configuration)
