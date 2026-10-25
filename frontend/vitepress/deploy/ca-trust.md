# HTTPS 与自建 CA 信任

GoPanel 开启 HTTPS（`[server] tls_enable = true`）后，面板使用**自建 CA 签发的证书**：
首次启动自动生成 CA 与服务端证书（默认在 `/opt/gopanel/data/tls/`，证书源可在
「系统设置 → HTTPS」切换为自定义证书或从证书资产选择）。

自建证书不在公共信任链里，浏览器首次访问会提示「您的连接不是私密连接」——
这是预期行为。把自建 CA 导入系统 / 浏览器的受信任区域后，提示即消失，
且面板重启、证书自动换发都不需要重新导入（CA 长期有效，只有 CA 文件被删除
才会重新生成、需要再次导入）。

## CA 证书在哪里

| 文件 | 路径 | 用途 |
|------|------|------|
| CA 证书 | `/opt/gopanel/data/tls/ca.crt` | 导入到系统 / 浏览器信任的就是它 |
| 服务端证书 | `/opt/gopanel/data/tls/server.crt` | 面板自己使用，无需导入 |

服务端证书的 SAN 覆盖安装时本机全部 IPv4 与主机名；之后新增网卡 / 变更 IP
会在下次启动自动换发（CA 不变）。

::: tip 找不到文件？
`data/` 在安装目录下（默认 `/opt/gopanel`）；`gopanel -se` 也会打印当前入口
地址。Windows / macOS 上自行源码运行时在工作目录的 `data/tls/`。
:::

## Windows

1. 把 `ca.crt` 拷到本机（scp / 共享均可）；
2. 双击 `ca.crt` → 「安装证书」；
3. 存储位置选「**当前用户**」（仅自己使用）或「本地计算机」（全机生效，需管理员）；
4. 选择「**将所有的证书都放入下列存储**」→ 浏览 → 「**受信任的根证书颁发机构**」→ 完成；
5. 重启浏览器（Chrome / Edge 走系统信任 store，重启即生效）。

命令行方式（管理员 PowerShell）：

```powershell
Import-Certificate -FilePath .\ca.crt -CertStoreLocation Cert:\LocalMachine\Root
```

## macOS

双击 `ca.crt` 导入「钥匙串访问」后，还需**手动标记信任**：

1. 打开「钥匙串访问」→ 找到 `GoPanel Root CA`；
2. 双击 → 「信任」一栏 → 「使用此证书时」改为「**始终信任**」；
3. 关闭窗口输入密码确认。

命令行方式：

```bash
sudo security add-trusted-cert -d -r trustRoot \
  -k /Library/Keychains/System.keychain ca.crt
```

## Linux（面板所在服务器 / 同网段 Linux 客户端）

Debian / Ubuntu：

```bash
sudo cp ca.crt /usr/local/share/ca-certificates/gopanel-ca.crt
sudo update-ca-certificates
```

RHEL / CentOS / Rocky / Alma / openEuler（firewalld 系）：

```bash
sudo cp ca.crt /etc/pki/ca-trust/source/anchors/gopanel-ca.crt
sudo update-ca-trust
```

Arch：

```bash
sudo trust anchor --store ca.crt
```

导入后 `curl https://<面板地址>:12395/healthz` 不再需要 `-k`。

## Firefox（独立信任库）

Firefox 使用自带证书库（不完全跟随系统），版本差异较大，通用做法：

1. 设置 → 隐私与安全 → 证书 → 查看证书 → 「证书颁发机构」；
2. 「导入…」选择 `ca.crt`，勾选「**信任由此证书颁发机构来标识网站**」。

新版 Firefox（96+）在 Windows / macOS 上默认启用「由系统根证书导入」，
按系统导入后重启浏览器即可；Linux 上部分发行版需要 `p11-kit` 配置或按上
述手动导入。

## Chrome / Edge / Safari

完全使用操作系统信任 store：按上面 Windows / macOS 的系统级导入后重启
浏览器即可，无需单独设置。

## 常见问题

**导入后仍提示不受信任？**

- 确认导入的是 `ca.crt`（CA 证书），不是 `server.crt`；
- 确认导入到了「受信任的根证书颁发机构」（不是「中间证书颁发机构」或「个人」）；
- 访问地址要在证书 SAN 里：用面板打印的地址访问；换新域名 / 新 IP 访问会
  告警（证书未覆盖该名字），在「系统设置 → HTTPS」换用覆盖该域名的证书；
- 浏览器缓存了旧的错误判定：完全退出浏览器进程后重开，或换隐私窗口验证。

**多台面板怎么办？**

每台面板有独立的自建 CA，需要分别导入；或统一使用同一张（自定义 / 证书资产）
证书——在「系统设置 → HTTPS」切换证书源即可。

**不想导入 CA？**

也可以：改用公共 CA 签发的证书（在面板「证书」页申请 ACME 证书，再到
「系统设置 → HTTPS」从证书资产选择），或经反向代理终止 TLS（面板回 HTTP，
`cookie_secure` 随之外部反代方案调整）。

## 相关

- [HTTPS 证书设置](/deploy/binary#安装完成后的访问地址)（安装文档中的 HTTPS 说明）
- [一键脚本安装](/deploy/binary)
