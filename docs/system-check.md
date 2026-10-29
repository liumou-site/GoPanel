# 系统体检

「主机管理 → 系统体检」把接手一台机器时最先要看的四件事压成一页：
**数据盘重启后还在不在、防火墙有没有真的开、磁盘够不够、inode 够不够**。

页面纯只读，不提供任何改动宿主机的动作——发现问题后按「处理建议」自行处理，
或转到对应的功能页（防火墙管理 / 文件管理）操作。

## 四类体检项

| 类别 | 查什么 | 判定 |
| --- | --- | --- |
| 挂载持久化 | 当前挂载的块设备 / 网络存储是否写入 `/etc/fstab`；fstab 里是否留有失效条目 | 漏配 → 建议处理；无 fstab → 建议处理；fstab 声明未挂上 → 建议处理 |
| 防火墙 | 是否有防火墙实现且处于开启状态 | 未开启 → 建议处理 |
| 磁盘容量 | 各挂载点使用率与可用余量 | ≥80% 或余量 <1 GiB → 建议处理；≥90% → 必须处理 |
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

## 接口

```
GET  /api/system/check    读取体检结果（服务端缓存 30 秒）
POST /api/system/check    忽略缓存重新采集（页面「重新体检」按钮）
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
  "notes": null
}
```

- `level`：`error` 必须处理 / `warning` 建议处理 / `info` 提示 / `ok` 正常。
- `healthy`：无 error 且无 warning 才为 true；非 Linux 宿主（`unsupported=true`）
  一律不为 true——采不到状态不等于没问题。
- 缓存 30 秒：页面刷新与多端同看不会反复 statfs；点「重新体检」走 POST 绕开缓存。

## 防火墙判定复用既有能力

体检不另起一套防火墙探测，直接读「防火墙管理」域的状态结论
（firewalld → ufw → nftables → iptables 的探测顺序与「已启用优先」的取舍）。
两处若各写一套，迟早出现「防火墙页说开着、体检说没开」的自相矛盾。

## 在子节点上使用

体检跟随多主机节点的路由前缀：选中某台子节点时访问的是该节点的 `/system/check`，
结论反映的是那台机器。注意 `/system` 域在节点反代白名单里以只读为主，
体检本身也只读，两者口径一致。

## 实现位置

- `internal/service/systemcheck/` 采集与判定（纯只读，依赖可注入，便于单测）
- `internal/handler/systemcheck/` gin 路由（挂在 `/api/system` 下，需登录）
- `frontend/management/src/views/SystemCheck/` 页面
