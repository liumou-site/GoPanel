# 业务错误码

接口失败时，响应信封的 `message` 是**给用户看的**一句话（说清「为什么 + 怎么办」），
背后另有一个稳定的业务错误码用于检索与分支。

```json
{
  "code": 400,
  "message": "DOCKER.NETWORK.IPV6_POOL_EXHAUSTED: Docker 找不到可用的 IPv6 网段：默认地址池已用尽或未配置。请为本次创建显式填写 IPv6 子网（如 fd00:abcd::/64），或在「Docker 配置」中设置 IPv6 地址池后重启 Docker",
  "timestamp": 1760000000000,
  "request_id": "333d51ee83b4f52948ae473567895f8e"
}
```

> `message` 里 6 位是错误码，后面是用户文案。**不含引擎原文** —— 引擎那句
> 「could not find an available, non-overlapping IPv6 address pool」对站长没有
> 可操作性，正是本次要消灭的东西。引擎原话仍留在服务端日志（`detail` 字段）里，
> 用同一个 `request_id` 就能捞到。

## 编码规则

```
<域>.<场景>.<原因>
```

全大写下划线分段。域是业务模块（`DOCKER` / `GOPANEL`），场景是资源类型
（`NETWORK` / `DAEMON`），原因是具体成因。

只给「**用户能自救**」的错误发码。引擎内部异常、IO 失败之类统一归到
`GOPANEL.INTERNAL` —— 给每种底层报错编一个号，得到的是长到没人读的码表。

## 通用

| 错误码 | 描述 |
| --- | --- |
| `GOPANEL.INTERNAL` | 服务内部错误，请查看日志或联系管理员 |
| `GOPANEL.INVALID_INPUT` | 参数不合法 |

## Docker 网络

| 错误码 | 描述 | 用户可执行的动作 |
| --- | --- | --- |
| `DOCKER.NETWORK.IPV6_DISABLED` | Docker 未启用 IPv6 | 到「Docker 配置」开启 IPv6 并重启 Docker |
| `DOCKER.NETWORK.IPV6_POOL_EXHAUSTED` | 默认 IPv6 地址池已无可用网段 | 显式指定 IPv6 子网，或设置 daemon 的 IPv6 地址池 |
| `DOCKER.NETWORK.SUBNET_OVERLAP` | 子网与已有网络重叠 | 换一个未被占用的网段 |
| `DOCKER.NETWORK.SUBNET_INVALID` | 子网或网关不合法 | 检查 CIDR 写法（如 `172.30.0.0/24`） |
| `DOCKER.NETWORK.NAME_CONFLICT` | 网络名已存在 | 换名或先删除已有网络 |
| `DOCKER.NETWORK.IN_USE` | 网络正被容器使用 | 先断开网络内所有容器 |
| `DOCKER.NETWORK.NOT_FOUND` | 网络不存在 | 刷新列表后重试 |
| `DOCKER.NETWORK.RECREATE_FAILED` | 网络已删除但重建失败 | 按原配置重新创建（原网络已不存在） |
| `DOCKER.DAEMON.UNAVAILABLE` | Docker 引擎不可用 | 确认 Docker 已启动且 socket 可访问 |

## 设计取舍

**错误码不是哨兵错误的替代品。** 仓库里两者并存，各管一段：

- 哨兵（`internal/errors/errors.go` 的 `ErrNotFound` 等）用于**同进程内**判定
  「这是哪一类问题」，handler 靠 `errors.Is` 映射 HTTP 状态码。它的生命周期跟着
  重构走 —— 重构后可以整个消失。
- 错误码是**对外契约**：要写进文档、要被前端分支、要在日志里检索。它的生命周期
  跟着接口走 —— 一旦发布就不能随意改名。

两者合成 `internal/errors.Error`（`码 + 用户文案 + 原始原因`），既能
`errors.Is(err, &Error{Code: X})` 判定，也能 `errors.As` 取码，`%w` 包住引擎原文
供排障。用户看的是「为什么 + 怎么办」，我们排障要的是引擎原话，少一个都不行。

**未命中的报错原样透传。** 引擎报错按文本关键词分类
（`internal/service/docker/network_error.go`）。Docker 改了措辞就会分类失败，此时
保留引擎原文，而不是硬塞一个错误码。把未知错误伪装成已知错误，会把用户引到错误的
自救方向 —— 那比一句难懂的报错更糟。

**能预检就预检。** 引擎报错是**结果导向**的：「找不到可用地址池」既可能是 daemon
没开 `ipv6`、也可能是默认池分完了，光看报错分不清。凡是能确定性判断的（如
daemon.json 里 `ipv6` 是否开启）都在发请求前拦下
（`internal/service/docker/network_ipv6.go`）；需要猜的一律不猜 —— 比如「地址池
够不够用」要模拟 Docker 的分配算法，猜错比不猜更糟，交给引擎 + 分类器兜底。

新增错误码时，在 `internal/errors/code.go` 登记并补上 `codeDescriptions` 中文描述；
`TestCodeDescribe` 会把「加了码忘了写描述」钉成测试失败。
