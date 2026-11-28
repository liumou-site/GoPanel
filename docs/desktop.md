# 宿主机远程桌面实现说明

把宿主机桌面（X11 / Wayland）转发到浏览器的实现要点，面向后续维护者。
代码位置：`internal/service/desktop`、`internal/handler/desktop`、`frontend/management/src/views/Desktop`。

## 链路

```
浏览器（@hobbyfarm-org/guacamole-common-js）
   │  WS /api/desktop/ws?ticket=…  (subprotocol guacamole)
   ▼
面板 desktop.bridge        ← 一次性票据 + 终端白名单
   │  TCP 127.0.0.1:4822    Guacamole 指令
   ▼
guacd（远程桌面网关）
   │  RFB/VNC
   ▼
采集端（127.0.0.1:5900）
   │
   ├─ X11：x11vnc（面板按需拉起，随机口令、退出回收）
   └─ Wayland：wayvnc / krfb（会话内自建，面板只复用，见「Wayland 分支」）
   ▼
宿主机桌面（:0 / Wayland 合成器）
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

`connect` 的**首个值必须是协议版本**（回显 `args[0]`），其后才是各参数值。
这是 guacd 源码里的硬校验（`libguac/user-handshake.c`：先 `send_ready`，再校验
`parser->argc == num_args + 1`），漏掉时现象极具迷惑性 —— 客户端能收到 `ready`，
但参数计数校验失败只写进 guacd 日志，浏览器侧表现就是画面永不出现。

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
- 拉起后写 `data/desktop/x11vnc.pid`：面板被 `kill -9` 会留下 x11vnc 孤儿进程，
  它持有的是上一进程的随机口令，直接复用必然认证失败（现象是黑屏且无报错）。
  重启后按 PID 文件识别并回收自家孤儿（同时校验 PID 的 cmdline 确实是 x11vnc
  且带目标端口），管理员自建实例没有 PID 文件，不会被误杀。
  回收触发点是**惰性**的：下一次链路自检（`/desktop/status` 的 `link` 项）或
  连接建连时执行——链路探测发现「认证被拒」且监听者正是 PID 文件在案的自家
  孤儿时，会当场回收并把卡片转为 warn（「已回收面板重启前遗留的采集端」），
  连接按钮保持可用，下次连接自动拉起新实例；否则「口令不一致」的 fail 会禁用
  连接按钮，而回收只发生在连接路径上，形成只能手工 pkill 的死锁。
- `vncParams` 固定 `disable-display-resize=true`：guacd 1.6 的 VNC 插件在用户加入
  或客户端声明 `size` 时会向 VNC 端发 `SetDesktopSize`，x11vnc 对不支持该扩展的
  情形会回错误帧，libvncclient 收到后直接断开内部 VNC 客户端
  （guacd 日志：`Error handling message from VNC server.`），画面随即定格。
  面板的画面适配本来就在浏览器端等比缩放，不需要改远端分辨率。

## Wayland 分支

Wayland 的画面由合成器独占持有，采集端（`wayvnc` / `krfb`）必须运行在图形会话内部，
依赖该会话的 `XDG_RUNTIME_DIR` 与 `WAYLAND_DISPLAY`；面板以 root fork 拿不到这两个变量，
**因此不代为拉起**，只复用管理员自建并在 `vnc_addr` 上监听的采集端：

- `sessionType()`（`wayland.go`）统一判定 `x11` / `wayland` / `none`：X11 socket 优先，
  其次 `XDG_SESSION_TYPE` / `WAYLAND_DISPLAY` / `/run/user/*/wayland-*`；
- 自检里 `display` 对 Wayland 记 **warn**（无 X11 socket 属正常），可用性由 `vnc` 一项决定；
- `preflight` / `ensureVNC` 在 Wayland 且端口未监听时直接返回 `ErrWaylandCaptureMissing`，
  避免落到 `x11vnc` 分支拉一个抓不到画面的进程；
- `waylandHint()` 按合成器（`/proc/*/comm`）给命令：wlroots → `wayvnc`，KDE → `krfb`，
  GNOME → 提示改用 Xorg 会话（Wayland 下 `gnome-remote-desktop` 只出 RDP）。

## 准入与审计

- 签发与建连都先过 `sshs.TerminalIPAllowed`（与宿主终端同一份 `[terminal] allow_ips`）；
  未配置时桌面页会给出红色提示，配置示例见「连不上时按这个顺序排查」；
- **宿主机终端安全码不覆盖远程桌面**：安全码只解决「终端（root Shell）白名单外
  的本人在用设备」，桌面链路仍只认 IP 白名单（`security_available=false`）。
- 票据 60 秒有效、单次核销（`consumeTicket`），WS 路由挂在 `api` 组维持 EntranceGuard；
- 会话建立/断开写日志：来源 IP、显示号、采集地址、**guacd 视角采集地址**、网关地址、时长、
  结束方向（`ended_by`）、最后一条指令（`last_opcode`）、两侧错误原文（`guacd_error` /
  `ws_error`）；不记录口令。

## 自检项

`GET /desktop/status` 返回五项检查，前端按 `key` 渲染：

| key | 含义 | 失败处理 |
|-----|------|----------|
| `system` | Linux + root + 开关 | 提示以 root 运行或开启 `[desktop] enabled` |
| `display` | X11 socket 是否存在 / Wayland 判定 | 提示启动桌面或改 `display`；Wayland 记 warn 并给会话内采集端指引 |
| `vnc` | 已监听取用 / 未监听待拉起 / x11vnc 缺失 / Wayland 采集端缺失 | X11 给 `apt`/`dnf` 安装命令；Wayland 给 `wayvnc`/`krfb` 启动命令 |
| `guacd` | 可达性与版本 | 缺失给「应用商店安装 guacd」直达入口（低版本提示升级） |
| `link` | **真实链路**：用正式连接的同一套参数走一遍握手并读到首帧；`error` 原文写进卡片 | `fail` 直接给修法；采集端尚未监听时记 `warn`（未验证），不参与可用性判定 |

前四项只看**宿主视角**（端口 / X11 socket / 版本），它们能全绿而画面出不来 ——
判据缺口不是「少了一项」，而是「问的不是同一个 netns 里的事实」。第五项 `link`
存在的唯一理由就是补上这条边。

## 连不上时按这个顺序排查

实测（面板 + guacd 1.6.0 容器 + Xorg `:0`）最先撞上的两个坑：

### 1. `[terminal] allow_ips` 没有放行来源 IP（最常见）

桌面签票与建连复用宿主终端的 IP 白名单。名单为空时，桌面页会直接出现红色提示，
点「打开远程桌面」要么不弹标签页，要么弹出后立刻断开，服务端日志只有会话建立与
结束（`duration=0s`）。**这与 guacd 容器的网络配置无关**，容器怎么配都不会好。
先把来源 IP 加进去：

```toml
[terminal]
# 本机自测填回环；局域网填网段；反向代理之后填真实客户端 IP
allow_ips = ["127.0.0.1", "::1", "192.168.1.0/24"]
```

保存后数秒内热生效，无需重启面板。宿主机终端安全码**不覆盖**远程桌面，桌面链路
只认 IP 白名单（`security_available=false`）；经过反向代理时，面板看到的可能是
代理地址或 `X-Forwarded-For` 透传的真实地址，两者至少有一个要落在名单内。

### 2. guacd 与面板不在同一个 netns

容器里的 `127.0.0.1` 指向容器自身。按下一节的三种配法之一处理：优先
`--network host`，否则显式设置 `[desktop] vnc_addr_for_guacd`。

### 快速自检

1. `GET /desktop/status`：`system` / `display` / `guacd` 均为 ok；
2. 桌面页信息行显示「宿主机桌面 :0 / 网关 127.0.0.1:4822 / 采集 127.0.0.1:5900」；
3. 点「打开远程桌面」，新标签页显示「已连接」，画布出现真实桌面（登录界面也算）。
   若已连接但画布全黑，回到第 2 条核对 guacd 视角的采集地址。
4. `ss -lntp | grep 5900`：guacd 在容器里时，这里不能是 `127.0.0.1:5900`——
   要么 guacd 用了 `--network host`，要么采集地址已改成容器可达的网关并重启了面板。

## guacd 跑在容器里（跨 netns）

`guacd` 与面板不在同一个 netns 时，**面板能连通的地址不等于 guacd 能连通的地址**：

- 面板把 `[desktop] vnc_addr`（默认 `127.0.0.1:5900`）原样作为 `connect` 的
  `hostname` / `port` 交给 guacd；
- 容器里的 `127.0.0.1` 指向容器自身，宿主 5900 不可达；
- guacd 的 `ready` 在参数校验与 VNC 建连之前就发出，所以握手「成功」，
  随后才回 `error` 并断开 —— 浏览器立刻 `disconnect()`，服务端日志只有
  `远程桌面会话建立` 与 `远程桌面会话结束 duration=0s`。

三种正确配法（按省事程度排序）：

1. **让 guacd 与宿主共用 netns**（推荐，零配置）：
   `docker run -d --name guacd --network host guacamole/guacd:1.6.0`。
   容器里的 `127.0.0.1:5900` 就是宿主 5900，`vnc_addr` 保持默认即可。
2. **显式声明 guacd 视角的地址**：`[desktop] vnc_addr_for_guacd = "172.17.0.1:5900"`
   （docker0 网关）。面板拉起的 x11vnc 会自动改为 `-listen 172.17.0.1`
   （只绑该网卡，不会绑 0.0.0.0）；复用管理员自建的实例时，需要它自己监听该地址。
3. **端口映射 + `host.docker.internal`**：`vnc_addr_for_guacd = "host.docker.internal:5900"`，
   只有在采集端自己监听 `0.0.0.0` 时可用（面板不会替你绑 0.0.0.0）。

### Kylin（麒麟）/ Podman 环境

麒麟等国产系统常把 `docker` 指向 Podman（`docker info` 里能看到 `podman`），默认
网桥网关不是 `172.17.0.1`，而是 `10.88.0.1` 一类地址。照抄 `172.17.0.1` 会落到
「本机没有这块网卡 → `vncBindHost()` 回退 `-localhost` → guacd 依旧 519」。
先确认运行时和实际网关：

```bash
docker info --format '{{.Name}} {{.ServerVersion}}'   # Podman 会显示 podman
docker network inspect bridge -f '{{range .IPAM.Config}}{{.Gateway}}{{end}}' 2>/dev/null \
  || podman network inspect podman -f '{{range .Subnets}}{{.Gateway}}{{end}}'
ip -4 addr | grep -E 'docker0|podman|cni'
```

然后二选一：

1. **首选仍是用 host 网络**（不依赖网桥，也不受 firewalld 影响）：
   `docker run -d --name guacd --restart=always --network host guacamole/guacd:1.6.0`
2. 只能端口映射时，把上面查到的网关写进配置，并**重启面板**：

   ```toml
   [desktop]
   vnc_addr_for_guacd = "10.88.0.1:5900"
   ```

   桌面配置**不做文件热加载**（避免重建采集端影响进行中的会话），`/etc/gopanel/config.toml`
   改完必须 `systemctl restart gopanel`，并清掉旧的回环实例：
   `pkill -f 'x11vnc.*rfbport 5900'`。重连后 `ss -lntp | grep 5900` 应显示网关地址，
   仍是 `127.0.0.1:5900` 就说明配置没被加载（路径/段名不对或面板没重启）。

**回环（默认 `127.0.0.1`）和 `--network host` 都不过防火墙，不需要任何放行。**
只有上面第 2 种「端口映射 + 网关绑定」才需要放行容器网段访问宿主 5900，否则绑定
正确也会 519：

```bash
firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address=10.88.0.0/16 port port=5900 protocol=tcp accept'
firewall-cmd --reload
```

无论哪种方式，x11vnc 仍使用面板生成的随机口令。

### 已经是 host 网络，仍然 519

host 模式只保证 guacd 与**面板所在 netns** 一致。按顺序核对：

1. **5900 已被别的 VNC 占用，面板只是「直接复用」**（麒麟/UKUI 上最常见）：
   `ss -lntp | grep 5900` 看 PID/进程名。若是 `vino-server`、`gnome-remote-desktop`
   或 UKUI 自带的远程桌面，或一个不是当前面板拉起的旧 x11vnc，面板并不知道它的
   口令，guacd 会以 `Authentication failure` / `No supported security type` 失败。
   先停掉它再重连，让面板自己拉起：
   `systemctl --user stop vino-server 2>/dev/null; pkill -f x11vnc`
   （外部 VNC 无法关停时，才需要把 `[desktop] vnc_password` 配成它的实际口令。）
2. **面板自己也在容器里**（安装脚本的 Docker 形态常见）：
   `docker ps --format '{{.Names}}\t{{.Image}}' | grep -i gopanel`
   有输出说明 x11vnc 起在面板容器内，它的 `127.0.0.1` 对 host 网络的 guacd 不可见。
   让 guacd 复用面板 netns（`--network container:<面板容器名>`），或把面板也改成
   host 网络。面板原生运行在宿主时不存在这个问题。
3. **`vnc_addr_for_guacd` 残留了旧值**：例如照旧文档填了 `172.17.0.1:5900`，而麒麟
   用 Podman 根本没有这块网卡 → `vncBindHost()` 回退 `-localhost`，guacd 却仍去连
   172.17.0.1。临时注释掉该行、重启面板，让两边都回到 `127.0.0.1` 再试。
4. **看 guacd 原文，不要只看 519**：`docker logs <guacd> --tail 30`
   - `Connection refused` → 地址或 netns 不一致，回到第 2/3 条；
   - `Authentication failure` → 口令不一致，回到第 1 条；
   - `No supported security type` → 外部 VNC 服务不支持标准 VNC 认证，同样回到第 1 条。
5. `ss -lntp | grep 5900` 与 guacd 实际连接地址必须是同一个视角。

两个地址的分工：`vnc_addr` 是**面板视角**（探测、拉起 x11vnc 都用它），
`vnc_addr_for_guacd` 只用于拼装 `connect` 参数，留空即沿用 `vnc_addr`。
`vncBindHost()` 的判据收得很紧：只认显式配置 + 该地址确实是本机网卡 +
非回环非 0.0.0.0，其余一律回到 `-localhost`。

## 测试

- `protocol_test.go`：长度前缀按字节、跨分块、空元素、畸形长度与超限
- `guacd_test.go`：本地假 guacd 校验握手顺序与 connect 参数；`error` 指令透传；
  `AwaitFirstFrame` 的三种结局（跳过 nop 读到画面 / error 带原文 / 沉默按超时）
- `link_test.go`：链路卡三态（读到首帧 → ok；网关回 error → fail 且带原文；
  采集端未监听 → warn「未验证」且不建连）+ 10 秒缓存与 `Configure` 失效
- `vnc_test.go`：监听策略（默认 `-localhost`、显式本机非回环改 `-listen`、
  `0.0.0.0`/外部主机名一律拒绝）、双地址回落与口令来源
- `ticket_test.go` / `probe_test.go`：票据单次与过期、版本门槛、显示号推导、本机地址判定、
  Wayland 会话判定与提示、PID 文件回收的误杀防护
- `e2e_chain_test.go`（构建标签 `e2e_chain`，不进 CI）：真实进程联调 ——
  `go test -tags e2e_chain -v ./internal/service/desktop/`，需要本机具备
  guacd ≥ 1.5、x11vnc、带 `-auth` 的 X11 显示（Xvfb 需 `-auth $XAUTHORITY`，
  否则 `x11vnc -auth guess` 定位不到 cookie）。覆盖：
  X11 直连（自检 → 拉起 x11vnc → 真实 RFB → 指令样本）、
  WS 桥（签票 → 升级 → 首帧 uuid → 画面指令 → 上行键鼠 → 票据一次性）、
  双地址（`vnc_addr_for_guacd` 指向本机非回环网卡 → x11vnc 只绑该网卡、
  回环不再监听 → guacd 仍能拿到首帧 → 链路卡 ok）、
  Wayland 分支（造 socket → 判定 → 自检降级 → preflight/ensureVNC 短路且不拉起进程）

## 一键快捷配置（Debian / Ubuntu）

面向首次部署的「一键配置」入口（`GET /desktop/setup/plan` + `POST /desktop/setup`），
管理员在管理页点「快捷配置」→ 确认弹窗（展示将执行的命令与风险）→ 后台任务实时日志。

实现分层（均在 `internal/service/desktop`）：

- `setup_plan.go`：解析 `/etc/os-release` 判定 Debian/Ubuntu 系、检查 root 与 `apt-get`、
  探测各组件已装状态，组装计划（命令清单来自 `setup_cmd.go`，单一事实来源）；
  guacd 组件带 `store_ident`（前端据此跳应用商店安装页），缺失时追加商店引导提示。
- `setup_cmd.go`：包名与命令常量（桌面 `xorg lightdm xfce4 xfce4-terminal x11-xserver-utils`、
  `x11vnc`），plan 与任务共用。guacd 不在安装清单内 —— 由「应用商店」的 guacd 应用提供。
- `setup_task.go`：任务编排。`CreateSetupTask` 经 `task.Svc.Start` 创建
  `type=desktop / operate=desktop_setup / ResourceUuid=desktop` 的任务（防重入、`ForceStop`）。
  步骤：apt 安装（已满足项跳过）→ `stepEnsureGuacd`（只校验不安装：宿主机二进制则启用
  systemd 并核对版本；商店容器已在 `127.0.0.1:4822` 监听则放行；两者皆无报错并引导安装）→
  `stepEnableServices`（enable lightdm/guacd、等待 `:0` socket 与 `4822` 端口）→ `stepWriteConfig`。
- `setup_exec.go`：`systemctl` 命令包装，安装命令一律走 `task.RunStreamed`
  把输出逐行写进任务日志（apt 耗时久，避免一次性回显）。流式执行在 `internal/service/task/task_streamed.go`
  统一实现：`RunStreamed` 接收最小 `StreamLogger` 接口便于单测注入，`(*Runner).RunStreamed` 为薄包装；
  `servicemgr.runStreamed` 也委托同一份实现，日志与错误文案保持不变。
- `setup_services.go`：`waitDisplay` / `waitPort` 带超时的就绪等待。
- `setup_config.go`：文本级合并 `[desktop]` 段（保留 `vnc_password` 等未涉及键）、写前备份、
  临时文件 + rename 原子替换，并 `Configure` 热加载，规避「改完必须重启面板」。

边界：非 Debian/Ubuntu、非 root、无 `apt-get` 时计划 `supported=false`，按钮禁用并给原因；
配置文件缺失（容器 / 纯环境变量形态）时跳过写配置并提示改用 `GOPANEL_DESKTOP_*` 环境变量。

## 一键安装适配脚本（X11 / Wayland，多发行版）

面板快捷配置只覆盖 Debian / Ubuntu；其余发行版 / Wayland 会话用仓库里的两个
shell 脚本补齐（`scripts/desktop-setup-x11.sh`、`scripts/desktop-setup-wayland.sh`）：

- **X11 脚本**：装 Xorg + lightdm(+greeter) + XFCE4 + x11-xserver-utils + x11vnc，
  随后 `set-default graphical.target` 并 `enable --now lightdm`，等待 `:0` socket。
  包名清单与 `pkgDesktop`（`setup_cmd.go`）保持同一链路口径；x11vnc 仍由面板按需拉起，
  脚本不启动它。
- **Wayland 脚本**：两种栈，`--stack lite|kde|auto`（默认 auto，lite 全组件可用则
  轻量优先）——
  - `lite`：wlroots 合成器 labwc（回落 sway）+ wayvnc + sddm；
  - `kde`：KDE Plasma (Wayland) + krfb + sddm；
  - GNOME Wayland 不支持（`gnome-remote-desktop` 只出 RDP），脚本不提供该栈；
  - 显示管理器用 sddm（gdm 回落）——只有它们能在登录界面列出
    `/usr/share/wayland-sessions`，lightdm 不行；
  - 结束时按探测到的 socket 打印**会话内**采集端启动命令
    （`wayvnc 127.0.0.1 5900` / `krfb`，SSH 启动需带 `XDG_RUNTIME_DIR` /
    `WAYLAND_DISPLAY`），并提示 `[desktop] auto_start_vnc = false`，
    与 `wayland.go` 的 `waylandHint()` 同口径。

两个脚本的公共能力（同一套实现口径）：

- 发行版自适应：逐词匹配 `/etc/os-release` 的 `ID` / `ID_LIKE`（Debian 系 /
  EL 系含 TencentOS、openEuler / openSUSE / Arch），认不出时按可用包管理器兜底；
- 包名映射按家族收口；EL 系自动引导 EPEL（尽力而为，失败不阻断）；
- 幂等：已装跳过、源里没有的逐项点名，致命缺项结尾汇总并非零退出；
- 事务化安装 + 失败逐包重试定位坏包；`--dry-run` 演练、`--no-services` 只装包、
  `-y` 跳过确认（非交互终端本就不询问）；
- 结束时校验 guacd（二进制或 `127.0.0.1:4822` 监听），缺失引导「应用商店」——
  与面板 `stepEnsureGuacd` 同口径，脚本不安装 guacd；
- 面板配置（`config.toml` `[desktop]` 段）不由脚本代写，只输出下一步指引。

典型用法：

```bash
# X11 会话（Debian/Ubuntu/EL 系/openSUSE/Arch 通用）
curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/desktop-setup-x11.sh | bash -s -- -y

# Wayland 会话（默认自动选栈；或显式 --stack lite / --stack kde）
curl -fsSL https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/desktop-setup-wayland.sh | bash -s -- --stack lite -y
```

### 离线环境获取（脚本随二进制嵌入）

脚本以 `go:embed` 随面板二进制交付（`scripts/embed.go`，与前端 SPA 同一
「单文件交付」口径），编译期打进产物，构建流水线无需做任何准备。

- 管理页入口：远程桌面页「依赖未就绪」指引卡提供「下载 X11 / Wayland 会话脚本」
  按钮（`GET /desktop/setup/script/:kind`，需登录），后端直出脚本原文
  （`text/x-shellscript` 附件），下载后拷到目标宿主机以 root 执行；
- 直连取用（面板本机 curl 场景可走已登录会话的 Cookie / Token）：
  `GET /desktop/setup/script/x11` 与 `GET /desktop/setup/script/wayland`。

脚本源码与嵌入产物是同一批文件（embed 指令直接引用 `scripts/` 下脚本，
无「复制进 embed 目录」的同步步骤），改脚本重新编译即生效。

执行完成后回到面板「远程桌面」页点「重新检测」；`link` 自检项通过即链路就绪。
