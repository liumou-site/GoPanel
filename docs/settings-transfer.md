# 系统配置导入导出

「系统设置 → 配置导入导出」用于**迁移面板设置**：换机器、复制一套同配置的面板、
或者改配置前留一份可读的档。

## 一. 覆盖范围

| 项 | KV 键 | 说明 |
| --- | --- | --- |
| 访问地址 | `system.access` | 已安装应用端口跳转用的面板地址 |
| 自定义 DNS | `system.dns` | 启用状态 + 服务器列表；导入后立即写入 `resolv.conf` |
| 登录背景 | `system.login_bg` | 启用状态 / 来源 / 外链地址 / 遮罩浓度 |
| 时间同步 | `system.timesync` | 只带 NTP 服务器列表，**不含**上次同步记录 |
| 镜像站 | `system.docker_image_mirror` | 面板拉取镜像时使用的镜像站主机 |

**刻意不导出**（导出包与页面都会回显原因）：

1. `config.toml` 里的安全边界配置：`[terminal] allow_ips`、`[filemanager] root`、
   `[pathguard] dirs`、`[bastion] enabled`。这些按安全边界**只能由宿主机 shell /
   后台终端修改**（见 `internal/app/guards.go`），网页端不提供写入通道，配置包也不带。
   其中堡垒机开关默认关闭，开启后允许面板向受管主机发起 SSH，关闭会立即终止在线会话。
2. 凭据类设置：安全入口路径、IP 白名单、宿主机终端安全码、堡垒机凭据、API 密钥。
3. 业务数据：站点、证书、数据库、用户、任务记录等 —— 用「系统管理 → 导入导出」
   （仅资产档搬业务资产，全量档整库迁移 / 恢复）。
4. 登录背景的上传图片文件：只导出配置引用，换机后需重新上传。

## 二. 协议

导出包是纯 JSON（上限 1MB），结构见 `internal/model/settings/transfer.go`：

```json
{
  "kind": "gopanel-settings",
  "version": 1,
  "exported_at": 1750000000,
  "panel_version": "v0.x.y",
  "source": { "db_type": "sqlite", "os": "linux", "arch": "amd64" },
  "settings": {
    "access": { "address": "https://panel.example.com" },
    "dns": { "enabled": true, "servers": ["1.1.1.1"] },
    "login_bg": { "enabled": true, "source": "url", "url": "https://…/bg.png", "file": "", "mask": 40 },
    "time_sync": { "servers": ["ntp.aliyun.com"] },
    "image_mirror": { "mirrors": ["docker.1ms.run"], "custom": true }
  },
  "excluded": ["…不导出项及原因…"]
}
```

三个接口（均需登录）：

| 接口 | 说明 |
| --- | --- |
| `GET /api/manager/settings/transfer/export` | 导出为 JSON 附件 |
| `POST …/transfer/preview` | 上传包 → 逐项 `update / same / skip`（**只读**，不写库、不改系统） |
| `POST …/transfer/import` | 上传包 + `keys`（逗号分隔，留空=全部）→ 应用 |

`kind` / `version` 不匹配一律 400：不同面板的配置文件长得像，静默忽略身份校验
就是把别人的设置往本机灌。

## 三. 语义要点

- **两阶段**：预览只读；应用前会把选中项重新校验一遍，预览说能导的，点下去不会
  因为「值非法」失败 —— 失败只可能是落库或系统调用出错。
- **逐项应用**：每一项都复用该设置组自己的保存函数（校验 + 缓存刷新），
  导入不绕过任何既有约束；某项失败不影响其它项，未应用的项带回原因。
- **本机条件不满足时跳过**，不强行导入：例如登录背景为「本地上传」但目标机没有
  那张图（配置包不含图片文件），会明确提示重新上传，而不是导出一个 404 的背景。
- **时间同步只保存列表**（`TimeSyncSaveServers`），不会顺带校准本机时钟 ——
  导入的是配置，不是「现在就对时」的指令。
- **自定义 DNS 会真的应用**（写 `resolv.conf`，与在设置页保存一致）；
  `resolv.conf` 是符号链接（systemd-resolved 托管）时预览与应用结果都会提示。

## 四. 自检清单

| 场景 | 预期 |
| --- | --- |
| 导出 | 得到 `gopanel-settings-<时间戳>.json`，含 5 项设置与「不导出项」说明 |
| 上传非本面板的包 | 400（kind 不符） |
| 上传版本更高的包 | 400（version 不支持） |
| 上传超过 1MB | 400（不读进内存） |
| 包内某值为非法（如镜像站带空格） | 该项 `skip` 并给出原因，其它项照常可导 |
| 登录背景为上传图、目标机无此文件 | 该项 `skip`，提示重新上传 |
| 只勾选访问地址导入 | 仅访问地址被改写，其余保持本机值 |
| 导入 DNS | `resolv.conf` 出现自定义块；符号链接时给出警告 |
| 导入时间同步 | NTP 列表被保存，本机时钟不变 |
| 再次导入同一份包 | 全部 `same`，`applicable=false` |

对应自动化测试：`internal/service/settings/transfer_test.go`、
`internal/handler/settings/transfer_test.go`。
