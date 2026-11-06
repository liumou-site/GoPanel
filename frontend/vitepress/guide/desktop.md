# 远程桌面

「远程桌面」把**宿主机已运行的图形桌面**（X11，默认 `:0`）转发到浏览器：
在网页里用鼠标键盘直接操作物理机桌面，支持双向文本剪贴板，无需安装客户端。

它与「Web 终端」是同一套准入模型（一次性票据 + 来源 IP 白名单 + 安全入口），
但风险更高：**能进桌面就等于坐在机器前**，因此页面常驻风险提示，且未在白名单内的
来源既不能签发票据、也不能建立连接。

## 能做什么

- 画面转发：宿主机桌面实时画面，自适应浏览器窗口，等比缩放留黑边，不拉伸
- 键鼠控制：键盘按 X11 keysym 直通、鼠标坐标按缩放比例折算
- 文本剪贴板：双向同步（远端复制可落到本机；本机文本可发送到远端按 `Ctrl+V` 粘贴）
- 环境自检：运行环境 / 桌面会话 / 屏幕采集 / 远程桌面网关 / 画面链路五项状态，缺依赖时给命令
  （「画面链路」用真实握手判断画面能否出来，容器化的 guacd 连不到采集端时直接报出原文）
- 审计：会话建立与断开写日志（来源 IP、显示号、采集地址、guacd 视角采集地址、网关地址、时长、
  结束方向与两侧错误原文）

## 前置依赖

面板**不会**自动安装系统包，需要管理员在宿主机上装好下面三项（缺哪项，管理页会指出来）：

| 依赖 | 作用 | 安装 |
|------|------|------|
| 图形桌面（X11 / Wayland） | 被转发的桌面会话 | 安装并启动桌面环境：X11 确认 `/tmp/.X11-unix/X0` 存在；Wayland 确认 `/run/user/<uid>/wayland-*` 存在 |
| 屏幕采集端 | 抓取桌面画面（`x11vnc` / `x0vncserver` / `wayvnc` / `krfb`） | 见下文「屏幕采集端部署」 |
| `guacd` ≥ 1.5.0 | 协议转换网关（RFB ↔ Guacamole） | 推荐：管理页「应用商店」安装 **guacd** 应用（容器化部署，宿主机端口默认仅绑 127.0.0.1）；也可 `apt install guacd`，或容器 `docker run -d --name guacd --network host guacamole/guacd:1.6.0`（**不要用桥接网络 + `-p`**，原因见下方「guacd 跑在容器里」） |

::: warning Wayland 需要「会话内采集端」
`x11vnc` 抓不到 Wayland 画面，而 Wayland 的采集端必须运行在图形会话内部（依赖该会话的
`XDG_RUNTIME_DIR` 与 `WAYLAND_DISPLAY`），面板以 root 身份**无法代为拉起**。
因此 Wayland 下只支持「复用管理员自建的采集端」：自检把「桌面会话」标为黄色，
整体可用性由「屏幕采集」一项决定，详见下文「方案 B」。
:::

## 一键快捷配置（Debian / Ubuntu）

管理页「打开远程桌面」左侧的 **快捷配置** 按钮，可一键装齐依赖并完成服务配置，适合首次部署：

1. 点击后弹窗先拉取「预检计划」：展示发行版、root 状态、各组件是否已装、将执行的命令，以及风险提示（桌面环境约数百 MB、会启用 lightdm 显示管理器）。
2. 确认后创建后台任务，进度与命令输出实时刷新；任务完成即自动刷新自检。
3. 任务依次执行：`apt-get update` → 安装 `xorg lightdm xfce4 xfce4-terminal x11-xserver-utils` → 安装 `x11vnc` → 校验 guacd 网关 → 启用 `lightdm` / `guacd` 并等待 `:0` 与 `4822` 就绪 → 合并写入 `[desktop]` 段并热加载。

::: tip guacd 由应用商店提供
`guacd`（远程桌面网关）**不在一键配置的安装范围内**：请先在管理页「应用商店」安装
**guacd** 应用（容器化部署、版本可控，宿主机端口默认仅绑 `127.0.0.1`）。
预检弹窗与自检卡片检测到 guacd 缺失时，会给出「前往应用商店安装」的直达按钮。

一键配置对 guacd 只做校验与启用：宿主机已有 `guacd` 二进制（apt 安装）则启用 systemd 服务；
商店容器已在 `127.0.0.1:4822` 监听则直接放行；两者皆无时任务会报错并引导安装。
:::

::: warning 适用范围
快捷配置**仅支持 Debian / Ubuntu 及其衍生版**，且需要面板以 **root** 运行；其它发行版（RHEL 系、麒麟、openEuler 等）、非 root、或纯容器形态下按钮会被禁用并给出原因。这类环境请按下文「屏幕采集端部署」手动配置。
:::

## 屏幕采集端部署

屏幕采集有两条路线，二选一：

- **面板托管**（默认，`auto_start_vnc = true`）：`vnc_addr` 未监听时由面板拉起 `x11vnc`，
  随机口令、只监听本机、面板退出时回收。
- **自建采集**（`auto_start_vnc = false`）：你用自己的 VNC 服务抓取 `:0` 并监听在 `vnc_addr` 上，
  面板只复用、不接管，需要在配置里填 `vnc_password`。

### 先看仓库里有哪个采集端

```bash
command -v x11vnc x0vncserver
dnf list x11vnc tigervnc-server        # Debian/Ubuntu: apt-cache policy x11vnc tigervnc-standalone-server
```

部分发行版（如麒麟 V10、openEuler 的 aarch64 源）**不提供 `x11vnc` 包**，
此时改用 `tigervnc-server` 提供的 `x0vncserver`：它和 `x11vnc` 一样抓取**已存在的物理桌面**。
注意区分：`Xvnc` / `vncserver` 建的是独立虚拟桌面，转发出来不是控制台上的那个画面。

### 方案 A：用 x0vncserver 自建采集

```bash
dnf install -y tigervnc-server         # Debian/Ubuntu: apt install tigervnc-standalone-server
```

**1. 生成口令文件**（VNC 协议只认前 8 位，多填的部分被忽略）

```bash
install -d -m 700 /root/.vnc
printf 'YourPass8\n' | vncpasswd -f > /root/.vnc/passwd && chmod 600 /root/.vnc/passwd
```

**2. 找到图形会话的 Xauthority**

root 自己的 `~/.Xauthority` 与桌面会话那份不是同一个，必须取 Xorg 启动参数里的 `-auth` 值：

```bash
PID=$(pgrep -x Xorg | head -1)
tr '\0' ' ' < /proc/$PID/cmdline; echo
# 典型输出：/usr/libexec/Xorg ... :0 ... -auth /run/lightdm/root/:0
```

::: tip 别用 grep 直接匹配
`/proc/PID/cmdline` 里参数以 `\0` 分隔，`grep -- '-auth [^ ]*'` 匹配不到「`-auth` + 空格」这种写法，
先用 `tr '\0' ' '` 转成空格再读。
:::

**3. 验证 cookie 有效**（能打印版本号即为正确路径）

```bash
DISPLAY=:0 XAUTHORITY=/run/lightdm/root/:0 xdpyinfo | head -3
```

`xdpyinfo` 未安装时用 `DISPLAY=:0 XAUTHORITY=... xset q | head -3` 代替。

**4. 启动采集端并写成常驻服务**

```bash
XAUTHORITY=/run/lightdm/root/:0 x0vncserver -display :0 -rfbport 5900 -localhost=1 \
  -SecurityTypes VncAuth -PasswordFile /root/.vnc/passwd -AlwaysShared
```

`/etc/systemd/system/x0vnc.service`：

```ini
[Unit]
Description=x0vncserver (X11 :0 -> 127.0.0.1:5900)
After=lightdm.service graphical.target
Requires=lightdm.service

[Service]
Type=simple
Environment=XAUTHORITY=/run/lightdm/root/:0
ExecStart=/usr/bin/x0vncserver -display :0 -rfbport 5900 -localhost=1 \
          -SecurityTypes VncAuth -PasswordFile /root/.vnc/passwd -AlwaysShared
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
```

```bash
systemctl daemon-reload && systemctl enable --now x0vnc
ss -lntp | grep 5900
```

**5. 面板改为复用外部采集端**

```toml
[desktop]
vnc_addr = "127.0.0.1:5900"
auto_start_vnc = false
vnc_password = "YourPass8"
```

`guacd` 与采集端同机部署时，采集端只监听 `127.0.0.1` 即可，无需对外暴露 5900。

### 方案 B：Wayland 会话（wayvnc / krfb）

Wayland 的画面由合成器独占持有，采集端只能跑在图形会话内部，**面板不能代为拉起**，
只复用你自己启动的采集端。

| 桌面 | 采集端 | 说明 |
|------|--------|------|
| sway / wayfire / labwc / river | `wayvnc` | wlroots 系首选，直接输出 RFB |
| KDE Plasma | `krfb` | 也可在「系统设置 → 共享」里启用 VNC |
| GNOME | 无 VNC 通道 | `gnome-remote-desktop` 在 Wayland 下只提供 RDP；请登录时选择「GNOME on Xorg」，或改用其他桌面 |

**1. 在图形会话内启动采集端**（不要用 root 直接跑，拿不到会话环境）

```bash
# 在桌面里的终端执行；X 下的 SSH 会话需要显式带上这两个变量
export XDG_RUNTIME_DIR=/run/user/$(id -u)
export WAYLAND_DISPLAY=wayland-0        # 以 /run/user/<uid>/wayland-* 实际文件名为准
wayvnc 127.0.0.1 5900                   # KDE: krfb
```

**2. 面板配置改为复用**

```toml
[desktop]
vnc_addr = "127.0.0.1:5900"
auto_start_vnc = false        # Wayland 下必须关闭，打开也不会拉起任何进程
# vnc_password = ""           # krfb 等启用认证时填写
```

::: tip 认证差异
`wayvnc` 的认证走 PAM（`~/.config/wayvnc/config` 里 `enable_auth=true`，需要用户名 + 口令），
而 guacd 的 VNC 插件只传口令，因此推荐保持「只监听 `127.0.0.1` + 不启用认证」——
链路全程在本机回环内。`krfb` 的口令在图形界面设置，面板侧填 `vnc_password` 即可。
:::

**3. 自检预期结果**：`桌面会话` 显示黄色（Wayland 无 X11 socket 属正常），
`屏幕采集` 变绿（`已检测到 Wayland 采集端`）即表示链路可用。

### 方案 C：源码编译 x11vnc

想保留「面板按需拉起、退出回收」又确实没有该包时：

```bash
dnf install -y gcc gcc-c++ make autoconf automake libtool pkgconf-pkg-config \
  libX11-devel libXext-devel libXtst-devel libXfixes-devel libXdamage-devel \
  libXrandr-devel libXi-devel libXinerama-devel xorg-x11-proto-devel \
  zlib-devel openssl-devel libjpeg-turbo-devel
curl -LO https://github.com/LibVNC/x11vnc/releases/download/v0.9.16/x11vnc-0.9.16.tar.gz
tar xf x11vnc-0.9.16.tar.gz && cd x11vnc-0.9.16
./configure --without-test && make -j"$(nproc)" && make install
x11vnc -version
```

仓库无 `libvncserver-devel` 时，`configure` 会自动使用源码树内附带的 bundled 版本，无需额外处理。
装好后把配置恢复成 `auto_start_vnc = true` 并删除 `vnc_password`（每次由面板随机生成）。

## guacd 跑在容器里（跨 netns）

`guacd` 与面板不在同一个网络命名空间时，**面板能连通的地址不等于 guacd 能连通的地址**。
这是「所有状态卡片都绿，画面却出不来」最常见的原因：

- 面板把 `vnc_addr`（默认 `127.0.0.1:5900`）原样作为 `connect` 的 `hostname` / `port` 交给 guacd；
- 容器里的 `127.0.0.1` 指向容器自身，宿主机的 5900 不可达；
- guacd 的 `ready` 在真正连 VNC 之前就发了，所以握手「成功」，随后才回 `error` 并断开 ——
  浏览器立刻断开，服务端日志只有建立与 `duration=0s` 的结束。

::: tip 三种正确配法（按省事排序）
1. **共用宿主网络（推荐）**：`docker run -d --name guacd --network host guacamole/guacd:1.6.0`，
   容器里的 `127.0.0.1:5900` 就是宿主机 5900，配置不用改。
2. **声明 guacd 视角的采集地址**：`[desktop] vnc_addr_for_guacd = "172.17.0.1:5900"`（docker0 网关）。
   面板拉起的 `x11vnc` 会自动改为只绑定该网卡；复用自建采集端时，需要它自己监听该地址。
3. **端口映射 + `host.docker.internal`**：`vnc_addr_for_guacd = "host.docker.internal:5900"`，
   仅在采集端自己监听 `0.0.0.0` 时可用（面板不会替你绑 `0.0.0.0`）。
:::

两个地址的分工：`vnc_addr` 是**面板视角**（探测端口、拉起 `x11vnc` 都用它），
`vnc_addr_for_guacd` 只用于拼装交给 guacd 的连接参数，留空即沿用 `vnc_addr`。
状态卡片里的「画面链路」会用正式连接的同一套参数真实握手一次，地址不对时直接红掉并
显示 guacd 的原文，不再出现「全绿但没画面」。

## 配置

远程桌面的准入名单**复用** `[terminal] allow_ips`，本功能只新增 `[desktop]` 段：

```toml
[terminal]
# 远程桌面与宿主终端共用这一份白名单；不配置则两者都拒绝所有来源
allow_ips = ["192.168.1.10", "10.0.0.0/8"]

[desktop]
enabled = true                  # 关闭后管理页只展示自检结果，不再签发票据
display = ":0"                  # 目标 X11 显示号
vnc_addr = "127.0.0.1:5900"     # 采集地址（面板视角；未监听时由面板拉起 x11vnc）
auto_start_vnc = true           # 按需拉起 x11vnc，面板退出时回收
guacd_addr = "127.0.0.1:4822"   # 远程桌面网关
# vnc_addr_for_guacd = "172.17.0.1:5900"  # guacd 视角的采集地址（容器化 guacd 必填，留空沿用 vnc_addr）
# vnc_password = ""             # 仅复用「已在运行」的 VNC 服务时需要填
```

对应的环境变量：`GOPANEL_DESKTOP_ENABLED`、`GOPANEL_DESKTOP_DISPLAY`、
`GOPANEL_DESKTOP_VNC_ADDR`、`GOPANEL_DESKTOP_VNC_ADDR_FOR_GUACD`、
`GOPANEL_DESKTOP_VNC_PASSWORD`、`GOPANEL_DESKTOP_AUTO_START_VNC`、
`GOPANEL_DESKTOP_GUACD_ADDR`。

修改后需重启面板生效；访问白名单同样只能在宿主机 shell 修改配置文件，网页端不提供入口。

## 使用流程

1. 打开「主机管理 → 远程桌面」，确认五项状态卡片：运行环境、桌面会话、屏幕采集、
   远程桌面网关、画面链路。屏幕采集显示「连接时由面板拉起」、画面链路显示「未验证」
   都是正常状态（黄色），不是故障 —— 采集端尚未拉起时无法提前验证画面。
2. 页面头部的「网关视角采集」是真正交给 guacd 的地址：容器化部署时它与「采集」不同，
   两者不一致不一定是问题，但必须以它为准排查链路。
3. 点击「打开远程桌面」，面板先做一次真实链路握手（不通就直接在管理页提示原因），
   再签发一张 **60 秒有效、单次使用**的票据，并在新标签页全屏打开。
4. 页面顶部状态徽标从「正在建立通道」变为「已连接」后即可操作；关闭标签页即断开。
5. 需要粘贴长文本到远端时，点顶部「发送剪贴板」→「读取本机剪贴板」或手动粘贴 →「发送到远端」。

## 安全说明

- **等价 root**：桌面会话里可以打开终端、执行任意操作，请把 `allow_ips` 收敛到运维网段。
- **采集不暴露**：`x11vnc` 默认只监听 `127.0.0.1`，并使用每次启动生成的随机口令
  （写入 `data/desktop/vnc.passwd`，权限 `0600`），口令不出现在进程参数里。
  只有显式配置了本机非回环的 `vnc_addr_for_guacd`（如 docker0 网关）时，才会改为
  `-listen <该网卡>`，且拒绝绑定 `0.0.0.0` / `::`。
  自建采集端同理：监听 `127.0.0.1` + `-SecurityTypes VncAuth` + `0600` 口令文件，
  切勿把 5900 直接暴露到公网（VNC 认证只 8 位口令、无传输加密）。
- **不接管他人实例**：若宿主机已有 VNC 服务在 `vnc_addr` 上监听，面板只复用、不重启，
  此时需在配置里填 `vnc_password` 才能连上。
- **剪贴板依赖安全上下文**：浏览器只在 HTTPS（或 localhost）下允许写入系统剪贴板；
  非安全上下文时远端剪贴板会转为「点击复制到本机」的手动按钮。
- **审计日志**：建立与断开会写 `session established/closed` 日志，包含来源 IP 与时长，不含口令。

## 常见问题

| 现象 | 原因与处理 |
|------|-----------|
| 状态卡片全绿，新标签页却「连接失败」并带 guacd 原文 | 多半是 `guacd` 跑在桥接网络的容器里：容器内的 `127.0.0.1` 指向它自己。改成 `--network host` 重跑，或配置 `vnc_addr_for_guacd`（见「guacd 跑在容器里」） |
| 「画面链路」卡片失败 | 卡片里就是 guacd 的原文：`Unable to connect to VNC server` 看地址（跨 netns / 采集端没起），`Authentication failure` 看 `vnc_password` 是否与该实例一致 |
| 「画面链路」卡片显示「未验证」 | 采集端尚未监听，面板会在连接时拉起 —— 这是正常状态，不是故障 |
| 状态卡片「桌面会话」失败 | 宿主机没有运行中的 X11 桌面，或 `display` 写的不是实际显示号；先登录桌面再重试 |
| 「桌面会话」提示 Wayland | 属正常提示（Wayland 没有 X11 socket）：按「方案 B」在会话内启动 `wayvnc` / `krfb`，或登录时改选 Xorg / X11 会话 |
| 「屏幕采集」提示 Wayland 需要外部采集端 | `vnc_addr` 上没有监听：启动会话内采集端，并把 `auto_start_vnc` 设为 `false`（面板不会代为拉起 Wayland 采集端） |
| 状态卡片「远程桌面网关」失败 | `guacd` 未安装或未运行：`systemctl enable --now guacd`，容器部署检查端口 `4822` |
| 提示 guacd 版本过低 | 握手协议需要 ≥ 1.5.0，升级或改用 `guacamole/guacd:1.6.0` |
| 状态卡片「屏幕采集」提示 `x11vnc` 缺失 | 该发行版源里没有此包（如麒麟 V10 / openEuler aarch64），按「屏幕采集端部署」用 `x0vncserver` 自建采集，并把 `auto_start_vnc` 设为 `false` |
| `x0vncserver` 报 `X server not accessible` / `No matching security types` | `XAUTHORITY` 指向的不是桌面会话那份 cookie，重新按 Xorg 的 `-auth` 参数取路径 |
| `x0vncserver` 报 `Unrecognized option: PasswordFile` | 旧版 TigerVNC 用 `-rfbauth /root/.vnc/passwd` 等价替代 |
| 连接后黑屏 | 面板托管时查看 `data/desktop/x11vnc.log`（采集日志），常见原因是 Xauthority 不匹配；自建采集端看 `journalctl -u x0vnc` |
| 面板被强杀重启后黑屏 | 上一进程遗留的 `x11vnc` 仍占着 5900，但它持有的是旧随机口令。面板已按 `data/desktop/x11vnc.pid` 识别并回收自家孤儿；若仍是黑屏，手动结束该 `x11vnc` 进程后重连 |
| guacd 日志出现 `Error handling message from VNC server.` | guacd 与 VNC 端协商显示尺寸/编码失败，内部 VNC 客户端被断开。升级到当前版本（已固定 `disable-display-resize`），并确认 guacd ≥ 1.5.0 |
| 键鼠无响应 | 点击一下画面让画布获得焦点；页面刚打开时隧道尚未 OPEN，稍等状态变「已连接」 |
| 「当前 IP 不在白名单内」 | 修改 `[terminal] allow_ips` 并重启面板，注意不允许填 `0.0.0.0` / `::` |

## 限制

- X11 由面板托管 `x11vnc`；Wayland 只支持复用会话内采集端（`wayvnc` / `krfb`），
  面板不代为拉起；GNOME Wayland 无 VNC 通道（只提供 RDP），需改用 Xorg 会话
- 不支持音频转发与文件传输（需要时请用「文件管理」）
- 单会话独占剪贴板；多人同时连接会互相覆盖（VNC 的共享语义）
