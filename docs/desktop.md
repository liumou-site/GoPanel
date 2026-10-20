# 宿主机远程桌面实现说明

把宿主机 X11 桌面转发到浏览器的实现要点，面向后续维护者。
代码位置：`internal/service/desktop`、`internal/handler/desktop`、`frontend/management/src/views/Desktop`。

## 链路

```
浏览器（@philipab/guacamole-common）
   │  WS /api/desktop/ws?ticket=…  (subprotocol guacamole)
   ▼
面板 desktop.bridge        ← 一次性票据 + 终端白名单
   │  TCP 127.0.0.1:4822    Guacamole 指令
   ▼
guacd（远程桌面网关）
   │  RFB/VNC
   ▼
x11vnc（127.0.0.1:5900，面板按需拉起）
   │  X11
   ▼
宿主机桌面 :0
```

## 为什么握手在服务端

`guacamole-common-js` 的 `Guacamole.Client` **不处理** `select` / `args` / `ready`：
它只负责交互阶段（绘图、输入、剪贴板），握手由官方 Java 端负责。
因此 Go 侧必须完成：

```
客户端 → guacd: select,vnc  /  size,W,H,DPI  /  image,image/png
guacd → 客户端: args,<版本>,<参数名…>
客户端 → guacd: connect,<按 args 顺序的参数值…>
guacd → 客户端: ready,<连接ID>
```

`args` / `ready` **不能**转发给浏览器（客户端无对应分支），桥接层直接吞掉。
连接参数（`hostname` / `port` / `password` / `security`）全部由服务端配置拼装，
浏览器只能传票据与受限的 `width`/`height`/`dpi`，避免 WS 变成任意 TCP 代理。

版本边界：`connect` 式握手自 guacd **1.5.0** 起提供，低版本会在自检阶段被拦下。

## 隧道内部帧

`WebSocketTunnel` 在应用层有一套内部消息：**空 opcode**（编码为 `0.`）承载会话 uuid
与 500ms 保活 ping。桥接层需要：

- 建连后立即下发 `0.,<uuid>;` —— 客户端收到首条指令才把隧道置为 OPEN，否则键鼠事件全被丢弃；
- 上行遇到 `0.` 前缀的帧直接丢弃，不能写进 guacd。

## 成帧与背压

- 下行：guacd 的字节流与指令边界无关，必须按长度前缀（`LEN.VALUE`，LEN 是 UTF-8 **字节数**）
  切成完整指令再写 WS 文本帧，否则多字节字符被截断会产生非法 UTF-8。
- 上行：浏览器每帧就是一条完整指令，原样转发，避免键鼠高频路径上重复编解码。
- WS 写操作串行化（画面转发 + 保活 ping 两个写入来源），Gorilla 不允许并发写。

## 进程与凭据

- 启动前先探测 `vnc_addr`：已监听则复用（不接管管理员实例），未监听且
  `auto_start_vnc = true` 时由面板拉起 `x11vnc`，退出时只回收自己拉起的进程。
- 采集口令每次启动随机生成，写入 `data/desktop/vnc.passwd`（`0600`），
  通过 `-rfbauth` 传给 x11vnc，不进 argv、不进日志。
- `-auth guess` 用于定位图形会话的 Xauthority（面板以 root 运行，root 自己的不是同一份）。

## 准入与审计

- 签发与建连都先过 `sshs.TerminalIPAllowed`（与宿主终端同一份 `[terminal] allow_ips`）；
- 票据 60 秒有效、单次核销（`consumeTicket`），WS 路由挂在 `api` 组维持 EntranceGuard；
- 会话建立/断开写日志：来源 IP、显示号、采集地址、网关地址、时长；不记录口令。

## 自检项

`GET /desktop/status` 返回四项检查，前端按 `key` 渲染：

| key | 含义 | 失败处理 |
|-----|------|----------|
| `system` | Linux + root + 开关 | 提示以 root 运行或开启 `[desktop] enabled` |
| `display` | X11 socket 是否存在 / Wayland 判定 | 提示启动桌面或改 `display`；Wayland 提示不支持 |
| `vnc` | 已监听取用 / 未监听待拉起 / x11vnc 缺失 | 给 `apt`/`dnf` 安装命令 |
| `guacd` | 可达性与版本 | 给 `systemctl`/容器命令，低版本提示升级 |

## 测试

- `protocol_test.go`：长度前缀按字节、跨分块、空元素、畸形长度与超限
- `guacd_test.go`：本地假 guacd 校验握手顺序与 connect 参数；`error` 指令透传
- `ticket_test.go` / `probe_test.go`：票据单次与过期、版本门槛、显示号推导、本机地址判定
