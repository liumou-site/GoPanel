# 系统体检

「主机管理 → 系统体检」把接手一台机器时最先要看的几件事压成一页：
**数据盘重启后还在不在、防火墙有没有真的开、磁盘够不够、inode 够不够、
引导分区还能不能升级内核**。

页面纯只读，不提供任何改动宿主机的动作——发现问题后按「处理建议」自行处理，
或转到对应的功能页（防火墙管理 / 文件管理）操作。

## 分值体系

体检结论除了「有没有问题」，还给一个 **0~100 的总分**——接管一批机器时，
二值的 healthy 看不出「只是提示」和「随时会炸」的差别，也没法在节点之间排序。

扣分制，几个口径必须说清：

| 项 | 口径 | 理由 |
| --- | --- | --- |
| 满分 | 100 | 只有扣分项，没有加分项，取值有上界与下界 |
| 单条扣分 | error 12 / warning 5 / info 1 / ok 0 | 严重程度差一个量级，不是线性排队 |
| 同类封顶 | fstab 25 / firewall 30 / boot 30 / disk 25 / inode 15 | 20 个挂载点全超线的机器不该因此判 0 分——那比的是挂载点数量 |
| 等级 | ≥90 优秀 / ≥75 良好 / ≥60 及格 / <60 不及格 | 阈值集中在 `score.go` 常量区，与阈值判定分离 |
| 采集降级 | `available=false`、`grade=unknown`、`score=0` | 非 Linux 采不到状态，「采不到」与「满分」绝不可混淆 |

接口里 `score` 字段与 `healthy` **不同源也不互相推导**：

```json
"score": {
  "score": 78,
  "grade": "good",
  "available": true,
  "deduction": 22,
  "dimensions": [
    { "category": "disk", "score": 83, "penalty": 17, "error": 1, "warning": 1, "info": 0, "capped": false },
    { "category": "inode", "score": 95, "penalty": 5, "error": 0, "warning": 1, "info": 0, "capped": false }
  ]
}
```

`dimensions` 按扣分从多到少排列：用户先看到「分数丢在哪一类」，
再往下看明细表里那一条的具体处理建议。`capped=true` 表示该类已触顶，
再增加同类问题不会继续降分（排查时不要以为「再加一条也不掉分就是没问题」）。

阈值与权重都在代码常量区，不从前端传：分值口径必须全局统一，
可配置的分值体系迟早出现「这台机器按 A 口径 92、那台按 B 口径 88」。

## 多节点体检

`GET /api/system/check/nodes` 返回「本机 + 全部在线受管节点」的横向总览：

- 主节点**逐节点取各节点自己的** `/api/agent/system/check`——节点侧跑的是同一份
  GoPanel，判定口径天然一致，主节点不重算分数；
- **单节点失败不拖垮整体**：离线 / 不可达只让那一行带 `message`，其余照常返回。
  多点部署里总有机器不通，一次全红等于没有信息；
- 只查**在线**节点：离线节点的请求必然超时，白等一轮没有任何信息增量；
- 并发上限 8（与批量升级检查同量级）：每台节点体检要 statfs 全部挂载点，
  全量并发会打满出口并让对端短暂变慢；
- 总览结果缓存 15 秒：每台节点的 agent 调用单次超时 10 秒，节点多且不通时
  一次采集能卡到接近十秒，而首页卡片一挂载就会取它——**首页不该被体检拖住**。
  整轮全失败时不写缓存，否则刚恢复的节点还要等过期才会重新出现。

总览的两个统计口径：

| 字段 | 口径 | 理由 |
| --- | --- | --- |
| `avg_score` | 成功采集节点的**平均分**，不含失败节点 | 失败节点没有分值，按 0 计入会把「连不上」误当「零分」 |
| `grade` | 取**最低分节点**的等级（木桶口径） | 一台机器开不了机，不该被其余九台的满分抬成「优秀」 |

一台都没采到时 `grade=unknown` 且不给平均分——「全离线」显示成「优秀」是最坏的结果。

前端：体检页在多节点形态下多一块「多节点体检总览」表（单机部署只有本机一行时
整块不渲染）；首页的体检总分卡片点击直达体检页。

## 五类体检项

| 类别 | 查什么 | 判定 |
| --- | --- | --- |
| 挂载持久化 | 当前挂载的块设备 / 网络存储是否写入 `/etc/fstab`；fstab 里是否留有失效条目 | 漏配 → 建议处理；无 fstab → 建议处理；fstab 声明未挂上 → 建议处理 |
| 防火墙 | 是否有防火墙实现且处于开启状态 | 未开启 → 建议处理 |
| ESP / 引导 | EFI 系统分区的容量、挂载权限、引导目录 | 见下方「特殊分区」 |
| 磁盘容量 | 各挂载点使用率与可用余量（`/boot` 用专用阈值） | ≥80% 或余量 <1 GiB → 建议处理；≥90% → 必须处理 |
| inode | 各文件系统 inode 使用率 | ≥80% → 建议处理；≥95% → 必须处理 |

判定细节：

- **fstab 比对是双向的**：已挂载但没写进 fstab（重启会掉）与写了但没挂上
  （挂载失败）都会报出来，后者多半是设备改名、UUID 写错或挂载点被删。
- 设备写法与挂载点写法任一能对上即视为「已声明」，避免 `/data` 与 `/data/`
  这种无关差异被误报。
- `noauto` 条目、swap、虚拟文件系统（proc / tmpfs / cgroup…）、`overlay`、
  loop 设备（snap）不参与判定——它们本来就不需要或不该写进 fstab。
- 磁盘与 inode 分开判定：磁盘先满、inode 后满，而 inode 耗尽的症状最误导
  （`df` 显示还有空间，写文件却报 `No space left on device`）。
- 文件系统不提供 inode 数量（如 XFS 的动态分配）时自动跳过该项。

## 特殊分区（/boot、/boot/efi）

启动链路的分区不能套用数据盘的阈值：ESP 常见只有 100~512 MiB，`/boot` 也就
500 MiB~1 GiB，「剩余不足 1 GiB 就提醒」在它们身上等于永远提醒，提醒一多整页
就没人看了。所以它们单独一套口径——**判据是「放不放得下一份内核 / 固件」**：

| 分区 | 类别 | 容量判定 | 额外核对 |
| --- | --- | --- | --- |
| ESP（`/boot/efi`、`/efi`，或 vfat 挂在 `/boot`） | `boot`（ESP / 引导） | ≥75% 建议处理；≥90% 或剩余 <8 MiB 必须处理 | fstab 缺 `umask=` / `fmask=` → 建议处理；`EFI` 引导目录缺失 → 提示 |
| `/boot`（单独分区） | `disk`（磁盘容量） | ≥75% 建议处理；≥90% 或剩余 <8 MiB 必须处理；剩余 <128 MiB 装不下新内核 → 提示 | fstab 带 `noexec` → 建议处理 |

几条取舍：

- **ESP 单独成类**，因为处理动作和数据盘完全不同：清 `fwupd` 历史固件残留
  （`/boot/efi/EFI/*/*.cap`）而不是清日志；`/boot` 则是清旧内核（保留 2 个）。
- **不按绝对容量判**：512 MiB 的 ESP 剩 8 MiB 已经等于废了，永远到不了 1 GiB。
- **ESP 权限**只查「有没有 `umask` / `fmask`」，不校验具体值——值错了和没写
  一样都得改，让用户看一长串八进制数字没意义。
- **引导目录**只查 `/boot/efi/EFI` 在不在，不判 secure boot / dbx 这类细节：
  要读 efivars、依赖发行版，误报代价大于漏报。缺失时给「提示」而非告警，
  避免把 chroot、双系统这类环境误判成故障。
- 这些分区**不再进入通用容量判定**，所以同一挂载点不会出现两条互相矛盾的结论。

## 接口

```
GET  /api/system/check        读取体检结果（服务端缓存 30 秒）
POST /api/system/check        忽略缓存重新采集（页面「重新体检」按钮）
GET  /api/system/check/nodes  多节点体检总览（本机 + 全部在线受管节点）
GET  /api/dashboard/check     首页体检总分卡片
```

返回结构（`items` 已按「必须处理 → 建议处理 → 提示 → 正常」排序）：

```json
{
  "hostname": "srv-01",
  "collected_at": 1761793200000,
  "items": [
    {
      "category": "fstab",
      "level": "warning",
      "title": "/data 未写入 /etc/fstab",
      "detail": "当前由 /dev/vdb1（xfs）挂载，fstab 中没有对应条目，重启后可能不会自动挂上",
      "target": "/data",
      "advice": "补充 fstab 条目：/dev/vdb1 /data xfs defaults 0 2（建议用 UUID= 写法避免设备名漂移）"
    }
  ],
  "error": 0,
  "warning": 1,
  "info": 0,
  "healthy": false,
  "unsupported": false,
  "notes": null,
  "score": {
    "score": 83,
    "grade": "good",
    "available": true,
    "deduction": 17,
    "unsupported": false,
    "dimensions": [
      { "category": "fstab", "score": 83, "penalty": 17, "error": 0, "warning": 1, "info": 0, "capped": false }
    ]
  }
}
```

- `category`：`fstab` 挂载持久化 / `firewall` 防火墙 / `disk` 磁盘容量 /
  `inode` / `boot` ESP 引导分区。
- `level`：`error` 必须处理 / `warning` 建议处理 / `info` 提示 / `ok` 正常。
- `healthy`：无 error 且无 warning 才为 true；非 Linux 宿主（`unsupported=true`）
  一律不为 true——采不到状态不等于没问题。
- `score`：0~100 总分与各维度扣分明细，口径见上文「分值体系」；
  `available=false` 时 `score`/`grade` 无意义（采集降级）。
- 缓存 30 秒：页面刷新与多端同看不会反复 statfs；点「重新体检」走 POST 绕开缓存。

## 防火墙判定复用既有能力

体检不另起一套防火墙探测，直接读「防火墙管理」域的状态结论
（firewalld → ufw → nftables → iptables 的探测顺序与「已启用优先」的取舍）。
两处若各写一套，迟早出现「防火墙页说开着、体检说没开」的自相矛盾。

## 在子节点上使用

体检跟随多主机节点的路由前缀：选中某台子节点时访问的是该节点的 `/system/check`，
结论反映的是那台机器。注意 `/system` 域在节点反代白名单里以只读为主，
体检本身也只读，两者口径一致。

体检在 agent 链上只开放 `check`（GET / POST）两个端点，**不开放 `check/nodes`**：
后者是主节点视角的横向聚合，在子节点上再聚合一次会变成「节点的节点」，
与「最多两级节点」的硬边界冲突。

## 首页体检总分卡片

`GET /api/dashboard/check` 给首页一张体检总分卡（平均分 / 等级 / 最低分节点 /
必须处理与建议处理条数合计 / 采集失败台数），点击直达体检页。

**不并进 `/dashboard/summary`**：summary 每次刷新首页都会调，而体检要真的去采集
各节点（本机读 30 秒缓存，受管节点走 agent）。合在一起会让整个首页跟着体检变慢，
且任一节点探测慢都会拖累首页首屏。卡片自己按需加载、单独失败（失败只留空态）。

汇总口径与体检页**同一份实现**（`service/systemcheck/overview.go`）：
首页与体检页各算一遍均分，迟早出现「首页 92、体检页 88」。

## 实现位置

- `internal/service/systemcheck/` 采集与判定（纯只读，依赖可注入，便于单测）
  - `score.go` 分值体系（扣分/封顶/等级，阈值集中在此）
  - `nodes.go` 多节点聚合（并发采集 + 逐节点失败隔离 + 木桶等级）
  - `overview.go` 「本机 + 受管节点」总览装配（体检页与首页卡片同源）
- `internal/handler/systemcheck/` gin 路由（`/api/system` 本机链 + 节点 agent 链）
- `internal/service/hostnode/checknodes.go` 节点清单到总览的适配
- `frontend/management/src/views/SystemCheck/` 页面（摘要 / 总分 / 多节点 / 明细）
- `frontend/management/src/views/Dashboard/CheckCard.tsx` 首页体检总分卡片
