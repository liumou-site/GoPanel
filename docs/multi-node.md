# 多主机节点（子节点 agent 与资源切换）

多主机节点把「一台 GoPanel 管一台机器」扩展为「一台主节点 + N 台受管节点」。
两端跑的是**同一个二进制**：任何一台 GoPanel 都可以做主节点，也都可以被接入成子节点。

- 主节点：**只签发注册命令**（不添加节点）、管理已注册节点、状态监控，并把资源请求反代到目标节点
- 子节点：保管接入令牌、应答 agent 协议、对主节点开放资源接口

## 一. 组成与代码位置

| 关注点 | 主节点侧 | 子节点侧 |
| --- | --- | --- |
| 领域模型 | `internal/model/hostnode`（含时序样本 `Metric.go`） | `internal/model/nodeagent` |
| 业务服务 | `internal/service/hostnode`（`agent.go` 通信 / `metric.go` 采样聚合） | `internal/service/nodeagent` |
| 数据仓储 | `internal/repository/hostnode`（`metric.go` 时序读写） | KV（`gopanel_kv`） |
| 路由处理 | `internal/handler/hostnode` | `internal/handler/nodeagent` |
| 资源反代 | `internal/service/nodegateway` + `internal/handler/nodegateway` | — |
| 命令行 | — | `internal/app/nodejoin.go`（注册命令） |
| 前端 | `views/HostNodes`（含监控抽屉与趋势图）、`components/NodeSwitcher`、`context/NodeContext`、`api/client/node.ts`、`utils/panelURL.ts` | 同左（「本机接入」面板） |

装配入口：`internal/server/routes_agent.go`（三条链路的挂载点与白名单都在这一处）。

## 二. 协议

子节点对外只暴露一组端点，统一走 `X-Node-Token` 头鉴权：

| 端点 | 说明 |
| --- | --- |
| `GET /api/agent/status` | 返回 `{version, os, arch}`，主节点在线探测用 |
| `GET /api/agent/hello` | 返回 `{hostname, version, os, arch, protocol}`，握手用 |
| `GET /api/agent/metrics` | 返回本机实时性能指标，主节点采样数据源 |
| `GET /api/agent/upgrade` | 返回本机升级状态（当前/最新版本、是否可升级、进度） |
| `POST /api/agent/upgrade` | 受理升级指令：后台检查并下载，`restart=true` 时完成后自动重启 |
| `POST /api/agent/config` | 接收主节点推送的配置，落盘到 `data/node-config/<类型>/` |
| `ANY /api/agent/<资源域路径>` | 资源接口，路径与主节点本机接口**完全同形** |
| `POST /api/agent/register` | **节点自助注册**（节点 → 主节点方向）：令牌走 `X-Node-Token`，请求体自报 `hostname/version/os/arch/address`；校验通过才创建 `host_node` 记录。见「三. 注册」 |

本机接入（面板自身功能，走会话登录）：
`GET /api/nodeagent/self`（含已接入主节点地址）、`PUT`（保存地址 + 令牌）、
`DELETE`（解除接入）。

协议版本常量：`nodeagent.ProtocolVersion`（当前 `v1`）。

## 三. 注册：只能由节点自己完成

**主节点不添加节点。** 主节点唯一的前置动作是「签发注册命令」——生成一枚
32 字节随机令牌（`crypto/rand`，64 位十六进制，密文落 `node_join` 表，
明文只返回一次），不创建任何节点记录。节点记录只能由节点自己产生：

```
子节点执行注册命令（或填「本机接入」表单）
  → 保存接入信息到本机 KV（SetJoin，令牌密文 + 主节点地址明文）
  → 带 X-Node-Token 调主节点 POST /api/agent/register 自报身份
     （hostname / version / os / arch / address）
  → 主节点校验令牌：命中未消费令牌才创建 host_node 记录
```

要点：

1. 令牌明文只在「签发注册命令 / 重置令牌」的响应里返回**一次**，库中仅存密文
   （`internal/secret`，context 为 `ContextHostNodeToken`）；
2. 未执行的令牌只是一行未消费的 `node_join`，**不出现在节点列表里**；
3. 同一枚命令重复执行 = 刷新既有节点（幂等，不新建号）；重名主机名自动加
   `-2` / `-3` 序号；地址以节点自报为准，重注册时不覆盖主节点侧已改过的地址；
4. 任意非签发令牌一律 401（`berrors.ErrUnauthorized`）——主节点无法被凭空添加；
5. 重置令牌 / 删除节点会作废该节点的注册令牌，旧命令随之彻底失效；
6. 子节点保存接入信息与向主节点注册是两步：主节点暂不可达时接入信息仍生效，
   表单以 `registered=false + warning` 提示，CLI 退出码为 1（重跑同一条命令即可，
   幂等）。

两端 context 是硬边界，不得互换解密。

### 注册命令

```
gopanel -node-join=<主节点当前访问地址> -node-token=<一次性令牌> [-node-address=<本机面板地址>]
                                                                     # 在子节点上执行
```

- **地址取当前浏览器访问的 URL**（`window.location.origin` + 部署前缀）：
  反代、自定义前缀（`VITE_BASE=/admin/`）、纯 IP + 端口等形态下，只有浏览器
  自己知道哪个地址真的能通，后台无法凭空推断；
- `-node-address` 可选：主节点访问本机面板的地址。缺省时节点自行推断
  （站点地址 `GOPANEL_BASE_URL` 优先，否则取到主节点的出口 IP + 面板端口）；
  多网卡 / NAT 场景推断不准时，用该参数显式指定，或事后在主节点侧改节点地址；
- 退出码：`0` 成功（含注册）/ `1` 失败（含「已保存接入信息但注册失败」）/
  `2` 用法错误（会被脚本调用，必须能感知失败，与 `-rp` 这类恒定退 0 的
  排障命令不同）；
- 三个参数**只用 `=` 传值**：地址含冒号与斜杠，写成 `-node-join <地址>` 会明确
  报用法错误退出，而不是静默忽略（静默忽略会让命令「执行成功但没接入」）；
- 命令实现见 `internal/app/nodejoin.go`，其中两个必须卡死的前置条件：
  1. **主密钥同源**——默认密钥文件 `data/master.key` 是相对路径，而本命令常在
     任意目录执行；`secret` 在「无环境变量 + 无密钥文件」时会**自动生成一把新密钥**，
     用它加密的令牌服务端解不开（表现为「注册成功、探测一直离线」且无报错）。
     因此这里按安装目录重锚，**找不到就报错、绝不新建**；
  2. **SQLite 相对路径同源**——复用 `-rp` 的 `anchorSQLitePath`。
- 写入后运行中的面板最长 10 秒（令牌缓存 TTL）读到新配置；面板未运行则下次启动生效。
- 重置令牌会让子节点上的旧令牌**立即失效**，需用新命令重新接入。

## 四. 资源切换怎么走

```
浏览器  GET /api/node/<uuid>/proxy/sites
  └─ 主节点网关（handler/nodegateway）改写为
      GET <节点地址>/api/agent/proxy/sites   + X-Node-Token
```

- **前端**：`api/client/node.ts` 维护「当前节点」，请求拦截器只对
  `RESOURCE_PREFIXES` 白名单内的 URL 加 `/node/<uuid>` 前缀，业务模块零改动；
- **后端**：资源接口与 agent 路由路径同形，网关只替换主机与前缀；
- **节点管理页**「管理资源」按钮 = 切当前节点 + 跳资源页；资源页顶部出现节点提示条
  （`NodeBanner`），随时可一键回本机。

前端白名单必须与 `routes_agent.go` 的 `registerAgentResources` 保持一致：
前端加了而后端没挂 → 404；后端挂了前端没加 → 切了节点仍看本机（静默错）。

**单机形态**：没有纳管任何子节点时，「综合视图」没有意义——节点上下文默认停在本机，
头部节点下拉整块不渲染（连「全部节点（综合）」选项都不出现），避免单机用户
看到一个切了也不会变的汇总视图。节点清单拉取失败时同样归位本机：此时右侧控件
不可见，不能把人留在一个切不回来的远端节点上。

### 资源覆盖矩阵

| 资源页 | 路由 | 切到具体节点 | 综合视图（存在子节点时） |
| --- | --- | --- | --- |
| 网站管理 | `/manager/proxy` | 数据与写操作都落在该节点 | 本机 + 各节点并行汇总，可按节点筛选；写操作按行所属节点执行 |
| 防火墙 | `/manager/firewall` | 同上 | 访问规则 / 端口转发汇总；体检与写操作需先筛到具体节点 |
| 数据库监控 | `/manager/database`「监控」标签 | 该节点的实例 | 汇总各节点实例卡片并标注来源节点；单节点失败不影响其余；实例 / 库管理仍为主节点口径 |
| 首页资源统计 | `/dashboard` | 该节点资源规模 | 各节点计数合计（单个节点失败只丢弃它自己） |
| 系统体检 | `/manager/system-check` | 该节点结论 | 专有「多节点体检总览」（`/system/check/nodes`） |
| WAF | `/manager/waf` | 该节点的 nginx 配置与 `data/waf` | 默认主节点；规则 / 引擎 / CRS 属机器资源，先切节点再操作 |
| Docker / 证书 / DNS / 上游 / 端口 / 定时任务 / 服务 / 路由 / SSH / 商店 / 任务中心 | 对应资源路由 | 该节点数据，写操作在该节点执行 | 默认主节点口径（尚未做只读汇总，页面提示条会说明） |
| 文件管理 | `/manager/file` | 该节点文件系统 | 默认主节点（路径浏览天然是单机语义） |
| 备份 / 堡垒机 / 远程桌面 / 通知 / 操作日志 / 设置 / 升级 / 用户 | 面板自身域 | 恒本机 | — |

汇总口径的原则：**只读概览才做跨节点合并**；带写操作的列表（启动/停止、删除、
续签等）必须落到某台具体节点，不做「看起来能批量、实际指代不明」的伪汇总。

## 五. 节点性能监控与历史数据

**实时性能**：节点侧复用面板自身的采集实现（`service/sysinfo`），主节点反代
`/api/node/<uuid>/system/*` 取数。因此「主节点看到的节点指标」与「节点自己仪表盘上
的指标」同源同口径。

两条前端入口：

- **仪表盘**：把 `/system` 加入资源域白名单后，选中节点即展示该节点的运行环境与
  实时性能；`/dashboard` 也在节点提示条的覆盖范围内，避免「以为在看本机」。
- **节点管理 → 监控**：抽屉里同时给实时指标（10 秒轮询 `/node/<uuid>/system/overview`）
  与历史曲线，且**不受全局当前节点影响**（URL 写死全路径，不看全局状态）。

> **WebSocket 反代**：指标流 `/system/metrics_stream` 与容器终端 / 容器日志流
> 均由主节点网关把 Upgrade 透传到节点 agent（自动附加 `X-Node-Token`），
> 票据仍由目标节点签发与核销——选中节点即收到该节点的实时数据，不做轮询兜底
> （`useHostMetricsStream` 断开自动重连，失败明示错误状态）。

**历史数据**：主节点侧时序表 `node_metric`（`internal/model/hostnode/Metric.go`）。

| 项 | 取值 | 说明 |
| --- | --- | --- |
| 采样间隔 | 60 秒 | 与状态探测同周期，先探测后采样 |
| 采样对象 | 仅在线节点 | 离线节点白等超时，且全 0 样本会污染曲线 |
| 采集时刻 | 主节点接收时间 | 不用节点上报时间戳：节点时钟漂移会让曲线回退、乱序 |
| 保留窗口 | 7 天 | 60s × 7d ≈ 每节点 1 万行；清理按小时节流 |
| 查询聚合 | 最多 240 点 | 桶宽取采样间隔的整数倍（1h→60s、7d→42min） |
| 网络速率 | 相邻桶末尾累计值差分 | 1h 区间每桶只有一个样本，桶内差分恒为 0 |

配套行为：

- 手动「检查」探到在线会**异步补采一次**，刚接入的节点不必干等一个采样周期；
- 删除节点连带清理其历史样本（避免残留幽灵曲线）；
- 指标不可用时按 0 记录（`Available=false` 的字段），文档与前端提示里都不做掩饰。

接口：`GET /hostnode/:id/metrics?range=1h|6h|24h|7d`（缺省 `1h`；非法区间 400 而不是
静默回退——区间决定横轴口径，静默换区间会让标签与数据对不上）。

## 六. 节点 Agent 版本与批量升级

**执行在节点侧，主节点只下指令**：节点用自己的更新通道、代理与制品源下载，
与「人在节点上点升级」以及命令行 `gopanel -upgrade` 是**同一套实现**
（`service/upgrade` 的 `CheckAndDownload`），主节点不传输升级包、不碰节点二进制。

### 可升级判定

```
upgradable = has_update && !ignored && method != manual
```

三个条件缺一不可：没有新版本、版本被节点侧忽略（用户意图）、或没有可用附件
（只能手工下载）都不该允许一键升级。判定在**节点侧**完成——更新通道、忽略清单、
附件形态只有节点自己清楚；主节点只做透传与聚合。

列表展示口径：`upgrade_check_at == 0` 显示「未检查」，可升级显示
「可升级 → 最新版本」，否则「已是最新」。三种状态不合并，避免把「没查过」
显示成「已是最新」。

### 采样与缓存

| 项 | 做法 | 理由 |
| --- | --- | --- |
| 何时查 | 用户点「检查更新」/ 单个节点检查时 | 每次检查都会访问发布源，不能塞进 60 秒探测 |
| 缓存落点 | `host_node` 的 `latest_version` / `upgradable` / `upgrade_check_at` | 列表页直接展示，不必逐台点开 |
| 批量检查 | 只查在线节点，并发上限 8 | 离线必然超时；全量并发会打满出口并触发对端限流 |
| 批量升级 | 指定 uuid 时逐条如实报失败；未指定时只挑「在线且缓存可升级」的 | 没检查过的节点不会被顺带重启 |

### 接口

| 接口 | 说明 |
| --- | --- |
| `GET /hostnode/:id/upgrade` | 单节点查升级状态（节点不可达 502） |
| `POST /hostnode/:id/upgrade` | 单节点下发升级（body `{restart}`，可省） |
| `POST /hostnode/upgrade/check` | 批量检查全部在线节点 |
| `POST /hostnode/upgrade` | 批量下发（body `{uuids, restart}`；无目标 400） |

批量端点用静态段 `upgrade`：gin 同层支持静态段与参数段共存且静态优先，
因此 `/hostnode/upgrade` 不会被 `:id` 吃掉（已实测确认，见 `handler/hostnode/upgrade.go`）。

**重启语义**：`restart=false` 只下载到待替换位置，版本不变——这是个容易误判的
中间态，因此前端固定按 `restart=true` 下发（用户点「更新 Agent」的意图就是升上去）；
节点侧下载完成后延迟 3 秒重启，给调用方留出收响应与刷新列表的窗口。

## 七. 硬边界（明确不支持，不做静默降级）

1. **HTTP 与 WebSocket 均反代，但只反代资源域**。实时指标、容器终端、容器日志流等
   WebSocket 通道经主节点隧道透传到节点 agent；用户 / 升级 / 设置 / 备份 / 安全入口 /
   通知 / 堡垒机 / 远程桌面 / 节点自身管理属于「面板自身域」——不挂到 agent 链上。
2. **凭据不外泄**。反代时剥离 `Authorization` / `Cookie` / `EntranceCode`，
   节点只认 `X-Node-Token`。
3. **不做本地兜底**。节点离线或令牌失效时直接把错误回给调用方（502 / 401），
   不会悄悄在本机执行。
4. **入口与不变量**
   - agent 链**不走 EntranceGuard**：主节点不可能持有子节点的安全入口路径；
   - `/api/agent` 在**访问 URL 白名单**里豁免（机器对机器，主节点按 IP 访问，
     Host 头必然不在节点的白名单内），但在 **IP 白名单**里不豁免 ——
     需要按需把主节点 IP 加入子节点白名单；
   - 节点令牌的强度（32 字节随机 + 常数时间比对）与安全入口等价，不因豁免而放宽。

## 八. 数据与迁移口径

- 节点表 `host_node`：`token` 列存密文；`uuid` 为全局标识（接口一律用 uuid 寻址）。
- 注册令牌表 `node_join`：`token` 列存密文；`used_at`/`node_uuid` 记录消费情况
  （未消费 = 还没节点用过这枚命令）。重置令牌 / 删除节点会级联作废对应行。
- 项目处于开发阶段，**不保留向后兼容**：旧版本里「用户手填令牌」产生的密文
  与本协议不通用，遇到旧数据请重置令牌后到子节点重新粘贴。
- 反代转发链路上，主节点是浏览器与节点之间唯一的鉴权点；节点侧不感知主节点的会话。

## 九. 自检清单

| 场景 | 预期 |
| --- | --- |
| 子节点未接入 | `/api/agent/*` 一律 401，主节点探测为 offline |
| 令牌错误 | 401（`X-Node-Token` 不匹配） |
| 签发注册命令 | 不产生任何节点记录；未执行的令牌不出现在节点列表 |
| 未知令牌调 register | 401（主节点无法被凭空添加） |
| 注册命令地址非法 / 缺参数 | 退出码 2（缺参数），且不写入任何接入信息 |
| 注册命令找不到主密钥 | 报错退出，**不新建密钥** |
| 注册命令连不上主节点 | 退出码 1（接入信息已保存，重跑同一条命令即可，幂等） |
| 主节点重置令牌 | 子节点旧令牌立即失效 → 探测 offline，需重新接入 |
| 主节点删除节点 | 资源网关按 uuid 寻址失败 → 404；该节点历史样本一并清空 |
| 节点离线 | 资源请求返回 502「节点不可达」；本轮不采样，曲线不出现全 0 假数据 |
| 查询非法时间区间 | 400（不静默回退到缺省区间） |
| 检查更新 | 只查在线节点；「未检查」与「已是最新」分开展示 |
| 升级不可达节点 | 502（网关错误，不是 500） |
| 批量升级点名不存在的节点 | 逐条报「节点不存在」，整体仍 200（不静默跳过） |
| 批量升级且无目标 | 400（前提未满足，不是「成功处理 0 台」） |
| 访问未开放的面板自身域 | 404（未挂到 agent 链） |
| 选中节点后看仪表盘 | 展示节点指标；经 WS 隧道实时推送（票据由节点签发并核销） |
| 选中节点后看容器日志 / 终端 | 经 WS 隧道连到节点（Upgrade 透传 + X-Node-Token） |
| 节点在 NAT / 防火墙背后（登记地址不可达） | 节点主动建立反向隧道后，探测 / 采样 / 反代 / WS 桥全链路可用 |
| 隧道端点无有效节点 Key | 403（令牌 + 可选来源 IP 双层校验） |
| 隧道可用但登记地址非法 | 仍走隧道（网关先查隧道再解析地址，不被坏地址挡掉） |
| 隧道在途请求超过 64 | 立刻报「在途请求过多」（不与「连接已关闭」混为一谈） |
| 解除接入 | 隧道主动断开，节点不可达反代回到 502（隧道是唯一通道时） |

对应自动化测试：`internal/server/hostnode_api_test.go`、
`internal/server/node_gateway_api_test.go`、`internal/server/node_tunnel_api_test.go`、
`internal/service/hostnode/metric_test.go`、
`internal/service/hostnode/upgrade_test.go`、`internal/service/hostnode/tunnel_test.go`、
`internal/service/nodetunnel/tunnel_test.go`（REST 往返 / 超时 / 注册表）、
`bridge_test.go`（WS 桥双向透传与断开收敛）、`transport_test.go`（传输超时）、
`internal/handler/nodetunnel/tunnel_test.go`（严格 IP 开关、IP 白名单）、
`internal/handler/nodegateway/nodegateway_test.go`（隧道优先于地址解析）、
`internal/service/nodeagent/*_test.go`、`internal/service/nodegateway/gateway_test.go`、
`internal/app/nodejoin_test.go`。

## 十. 反向隧道（子节点主动连接）

默认链路是「主节点主动拨号子节点的登记地址」。当子节点位于 NAT / 防火墙 /
无公网地址之后、主节点无法主动连接时，链路必须反过来：**子节点主动向主节点
建立一条 WebSocket 长连接（隧道）**，之后的探测、采样、配置推送、资源反代与
嵌套其中的 WebSocket（实时指标 / 容器终端 / 日志流）全部复用这条隧道。

### 成立条件与重连

- 子节点面板启动后，若本机已接入某主节点（持有节点专属 API Key），即周期性
  拨号 `<master>/api/agent/tunnel`（携带 `X-Node-API-Key`）；拨号失败按
  `2s → 4s → … → 30s` 指数退避**无限重试**，网络恢复后自动恢复。
- 未接入任何主节点时静默等待，不产生网络流量；解除接入（`DELETE
  /api/nodeagent/self`）时立即主动断开隧道。
- 同一节点同时只保留一条活跃隧道：新连接会顶替并关闭旧连接（主节点注册表
  单连接约束，避免双通道状态分叉）。
- 隧道建立后主节点登记地址仍不可达时，一切请求**只走隧道**；没有隧道时回退
  「主动拨号」直连（历史部署行为不变，双向兼容）。

### 鉴权（令牌 + 来源 IP 双层）

纯 HTTP 环境下，节点间 WS 通讯采用「另类鉴权」：**IP 白名单 + 节点专属令牌**。

- 主节点受理端点先按令牌反查节点记录并常数时间比对，任何失败统一 `403`
  （不区分「节点不存在 / 密钥错」，防 UUID 枚举）；
- 可选严格模式 `GOPANEL_NODE_TUNNEL_STRICT_IP=1`：连接来源 IP 必须与节点
  登记地址的主机 IP 一致（「子节点的隧道只能从它登记的出口接入」）。默认关闭
  ——NAT 场景下子节点出口 IP 往往与登记地址（内网 IP）不同；
- 子节点侧：隧道请求在本进程内交回 `/api/agent/*` 链路执行，仍由 NodeTokenAuth
  用本机 Key 完成最后一公里校验，日志与审计不绕行；入站会话凭据
  （`Authorization` / `Cookie` / `EntranceCode` / `X-Node-API-Key`）一律不进隧道。

### 协议与代码位置

- 协议定义：`internal/model/nodetunnel`（`hello` / `req` / `resp` / `ws_open` /
  `ws_data` / `ws_close` 六类帧，JSON 文本帧，body 经 base64 保证二进制安全）；
- 主节点：`internal/service/nodetunnel`（`registry.go` 注册表、`conn.go` 连接与
  在途请求配对、`conn_bridge.go` 桥挂接、`bridge.go` 帧透传、`transport.go`
  `http.RoundTripper`）、`internal/handler/nodetunnel`（受理端点）；
- 子节点：`internal/service/nodeagent/tunnel.go`（拨号 + 退避重试）、
  `tunnel_exec.go`（进程内执行 REST / 回环拨号 agent WS）。
- 网关（`internal/handler/nodegateway`）与节点通讯层（`internal/service/hostnode`）
  在**有隧道时优先走隧道**，无隧道回退直连。

### 代价与限制（如实记录）

| 项 | 取值 | 说明 |
| --- | --- | --- |
| 在途 REST 上限 | 64 | 超限立刻拒绝（`在途请求过多`），不排队；排队只会让调用方超时且看不出是过载 |
| 请求体 / 响应体 | 整帧携带 | 一条 REST 的 body 在两端各驻留一份内存，大文件下载经隧道会有内存放大；需要传大文件时优先用直连链路 |
| WS 桥就绪前的下行帧 | 丢弃 | 协议面是 server-push 语义（节点总在桥就绪后才推首帧），不为握手期做缓冲 |
| 保活 | 各自 WS 栈 | ping/pong 不跨隧道转发，避免把心跳塞进数据通道 |
