# 容器管理

内置容器图形化管理，覆盖容器 / 镜像 / 网络 / 卷，并支持**把容器导出成 compose 配置**。
默认连接本机 Docker，也可切换到 Kiri 或 Podman（均为 Docker Engine API 兼容）来纳管其容器。

## 纳管 Kiri 容器

Kiri 提供 Docker Engine API，面板沿用同一套容器 / 镜像 / 网络 / 卷界面，不新增私有协议。
Linux 上建议保留 Docker 默认 context，只为 CLI 补一个 Kiri context：

```bash
# 以 Debian amd64 为例：直接取 GitHub Release 官方包并校验（0.3.2）
curl -fsSL https://github.com/libracoder/kiri/releases/download/v0.3.2/kiri_0.3.2_amd64.deb -o kiri.deb
curl -fsSL https://github.com/libracoder/kiri/releases/download/v0.3.2/SHA256SUMS -o SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS
sudo dpkg -i kiri.deb && sudo systemctl enable --now kiri
docker context create kiri --docker host=unix:///run/kiri/docker.sock
docker --context kiri version   # 不影响默认 docker context
```

应用市场中 Kiri 注册为 `package`（原生安装包）类型：`types = ["rpm", "deb"]`，
地址模板直接指向上述 GitHub 资产（RPM 为 `kiri-<版本>-1.<架构>.rpm`），安装版本
跟随该项目的 GitHub tag，安装包与版本检测一一对应。面板只安装单个包，不解析或
补装依赖；请确认目标主机除系统基础库外无缺失依赖。

在「系统设置 → 容器引擎」选择 Kiri 预设（`unix:///run/kiri/docker.sock`）并保存，
保存前会做一次连通性探测；切换后面板立即刷新概览缓存，无需重启或改环境变量。
优先级：`DOCKER_HOST` 环境变量 > 系统设置中的端点 > `config.toml` 的 `[container_engine]` 默认值。

注意：

- `kiri` 用户组等同 root，面板进程需能读写 `/run/kiri/docker.sock`；不要随意把普通用户加组。
- Kiri 不读 Docker 的 `/etc/docker/daemon.json`。Kiri 模式下「配置」Tab 显示的是 Kiri 专属配置：
  镜像源（`registry-mirrors`）、不安全仓库（`insecure-registries`）与镜像拉取安全策略，保存即写入 daemon 服务的
  `~/.kiri/daemon.json` 并自动热加载；Docker 的 daemon.json 配置与安全重启入口会被隐藏，服务端也会拒绝直接调用。
  Docker 模式下则只显示原有的 daemon.json 配置，不显示 Kiri 专属项。
- 镜像拉取安全策略用于处理 Kiri 的安全限制：Kiri 跟随 HTTPS→HTTP 跳转时，目标主机必须在
  `insecure-registries` 中，否则报 `https to http, to a host not listed in insecure-registries`
  （腾讯云 CCR 的 blob 可能跳转到 `ccr-maz-*.cos.*.myqcloud.com`）。
  - **严格（默认）**：不自动放宽，拉取失败时原样返回错误并提示目标主机；
  - **兼容（推荐）**：自动把错误中明确出现的跳转主机追加到不安全仓库，并重试一次拉取。
  兼容模式只会追加错误里出现的主机，不会放开其它地址；切回严格模式不会删除已追加的条目，需要时在上方列表手动移除。
  拉取仍失败时，面板会记录 Kiri 原始错误与本次自动追加动作，便于核对跳转主机是否被正确放行。
- 与 Docker 同时运行时，若 Kiri 容器网络异常（容器内 DNS / ICMP 失败），检查 `DOCKER-USER`
  iptables 链是否拦截了 `kiri0` / `kiri+` 网桥，按需放行。

## 纳管 Podman 容器

Podman 同样提供 Docker Engine API 兼容 socket，面板沿用同一套界面，不新增私有协议。
先开启 Podman 的 API socket，再在面板里切换：

```bash
# 开启 Docker 兼容 API（socket 路径 unix:///run/podman/podman.sock）
sudo systemctl enable --now podman.socket
podman --url unix:///run/podman/podman.sock version
```

在「系统设置 → 容器引擎」选择 Podman 预设（`unix:///run/podman/podman.sock`）并保存，
保存前会做一次连通性探测；切换后面板立即刷新概览缓存，无需重启或改环境变量。

注意：

- Podman 无 daemon 进程，Docker 专属的 `daemon.json` 配置与安全重启在 Podman 模式下
  不可用（入口自动隐藏，服务端对直接调 API 也会拒绝）。
- rootless Podman 的 socket 在用户运行时目录（`$XDG_RUNTIME_DIR/podman/podman.sock`），
  面板进程需以同一用户运行或有权限访问该 socket；server 部署一般用 rootful Podman
  （`systemctl enable --now podman.socket`）即可。
- 面板客户端保留 API 版本协商，Podman 3.4+ 的兼容 API 可正常纳管；个别
  Docker 专属接口（如 daemon 配置）在 Podman 下不提供，属预期行为。

## 多引擎并存：强制选择默认引擎

本机同时安装多个引擎（如 Docker + Podman + Kiri）时，为避免容器操作落到错误的引擎上：

- 面板只做 socket / 端点存在性探测（不发网络请求）。**检测到 ≥2 个引擎且从未显式选择**时，
  容器相关接口会拒绝服务并提示「请先在系统设置 → 容器引擎中选择默认引擎」，
  设置页顶部同时给出强提示，选择并保存后立即恢复。
- **只检测到 1 个引擎**时自动采用该引擎；一个都没检测到时回退默认端点。
- 一旦在设置页保存过选择，或设置了 `DOCKER_HOST` 环境变量，即以显式来源为准，不再提示。
- 「本机引擎」列表展示 Docker / Kiri / Podman / nerdctl / LXC 五个候选及安装状态，可逐个「测连通」后一键「使用」。

## LXC 镜像与系统容器

LXC 是系统容器，不复用 Docker 镜像接口；面板在「容器管理 → 镜像」Tab 提供独立的 LXC 镜像页。

- **远程缓存**：从国内高校镜像站拉取，归档落在
  `/opt/gopanel/data/lxc/images/<发行版>/<版本>/<架构>/<变体>/rootfs.tar.xz`；程序启动后
  会在后台扫描本地镜像并刷新列表缓存，页面「刷新」会强制重扫。
- **面板上传**：上传 `.tar` / `.tar.gz` / `.tgz` / `.tar.xz` / `.tar.zst` rootfs 归档（上限 2 GiB），
  保存为 `local/<名称>`，并写入 `meta.json`。
- **宿主机本地模板**：面板同时扫描以下目录根层的裸归档，像 PVE 的 CT 模板一样直接列出：
  - `/opt/gopanel/data/lxc/images/local`（可用 `GOPANEL_LXC_IMAGE_DIR` 覆盖）；
  - `/var/lib/vz/template/cache`（PVE 默认 local 存储的 `vztmpl` 目录，不存在时自动跳过）；
  - `GOPANEL_LXC_IMAGE_DIRS` 指定的额外目录（多个路径用系统路径分隔符分隔，Linux 为 `:`）。
- 支持的文件名与上传一致；镜像名取归档文件名去掉扩展名，例如
  `ubuntu-22.04-standard_22.04-1_amd64.tar.zst` 显示为
  `local/pve/ubuntu-22.04-standard_22.04-1_amd64`。
- **从镜像创建容器**：远程缓存与本地模板都可直接「创建容器」；本地模板走
  `lxc-create -t none`，再把归档解包到新容器 `rootfs`。
- **删除**：远程镜像删除对应缓存目录；面板上传镜像删除 `local/<名称>` 目录；
  PVE / 自定义目录中的模板删除对应宿主机归档文件。删除模板不会删除已有容器。

> 创建 LXC 容器的入口在「容器」Tab 的「创建容器」按钮：先选镜像，再走预检 →
> 创建 → 启动确认；镜像页每行也保留同一流程的快捷入口。两者都要求当前引擎为
> LXC，仅查看和删除镜像不要求当前引擎是 LXC。

创建容器的「网卡」支持两种宿主接入方式：

- **Linux 桥（veth）**：容器通过 `lxcbr0` / `vmbr0` 等桥接入，默认 DHCP；适合需要访问宿主机服务或由面板统一分配地址的场景。
- **物理网卡（macvlan）**：容器直接挂到 `enp4s3` 等物理网卡上，默认 DHCP，也可填 IPv4 CIDR + 网关使用静态地址；容器会获得局域网地址，但与宿主机本机 IP 相互隔离，且不支持 VLAN ID。

### LXC 开机自启与启动顺序

LXC 容器支持与 PVE 类似的启动策略：容器「更多 → 启动策略」可设置是否在宿主机启动时自动拉起，以及启动顺序（1-100，数字越小越先启动）。创建容器时也可在高级选项中直接填写。

- 开启后写入 `lxc.start.auto = 1`、`lxc.start.order = <顺序>` 与 `lxc.start.delay`，由宿主机 `lxc-autostart` 读取，按 order 升序启动；
- 关闭后移除上述 `lxc.start.*` 配置，宿主机下次启动时不再自动拉起；
- 调整只修改容器 config，不会立即启动或停止容器；宿主机重启后生效。

### LXC 容器磁盘

新建 LXC 容器的 rootfs 与数据磁盘统一放在 `/opt/gopanel/data/lxc/disk/<容器数字 ID>/` 下：

- `rootfs/`：容器系统盘目录；
- `<磁盘名>/`：通过「容器 → 更多 → 磁盘管理」创建的附加目录卷，例如 `disk/106/data`。

附加磁盘与 PVE 的目录型 `mp` 类似：创建后可在磁盘管理中填写容器内路径（如 `/mnt/data`）挂载；通过 API 创建容器时给 `disks[].target` 也会自动挂载，配置写入 `lxc.mount.entry`，卸载会移除对应挂载项。运行中的容器在挂载 / 卸载时会自动停止并重新启动，使配置立即生效；目录卷不做硬配额，容量受宿主文件系统可用空间限制，列表展示实际占用。删除磁盘前必须先卸载。

### LXC 网络与云平台联网

LXC 没有 Docker 的「引擎内网络对象」，容器网卡直接桥到宿主 Linux 桥（默认 `lxcbr0`）。网络页在 LXC 下展示宿主桥的地址、状态与接入容器，并提供**网络自检 / 一键创建或修复**：检查桥、IPv4、DHCP、IPv4 转发、FORWARD 放行与 MASQUERADE 六项。

云平台常见故障是容器能由 dnsmasq 拿到地址、能 ping 通桥，却无法访问 DNS 或外网。原因是 `lxc-net` 写入的 nft 表与 iptables-nft 的 `ip filter FORWARD`（默认 DROP）/ `ip nat POSTROUTING` 处于同一 hook 优先级，后者的 verdict 先返回，LXC 的放行与 NAT 规则不会命中。面板修复时统一用 `iptables` 在 iptables-nft 链补：

```bash
iptables -I FORWARD -i lxcbr0 -j ACCEPT
iptables -I FORWARD -o lxcbr0 -j ACCEPT
iptables -t nat -I POSTROUTING -s 10.0.3.0/24 -j MASQUERADE
```

创建容器前会自动执行该修复，预检里也可手动点「修复网络」。若宿主启用了 iptables-persistent，修复后的规则会同步写入 `/etc/iptables/rules.v4`，避免重启后复发。卷 / compose 在 LXC 下没有 Docker 等价语义，对应页面隐藏；Docker 专属镜像接口返回 501。

## 容器

- **列表**：名称筛选、运行状态、端口映射
- **详情**：点击容器名（或操作列「更多 → 详情」）展开详情抽屉——状态 / 退出码 /
  重启次数、镜像与镜像 ID、创建与启停时间、平台、主机名、工作目录、运行用户、
  特权模式、重启策略、网络模式、入口点与启动命令、环境变量、标签，以及端口映射、
  挂载与加入的网络端点
- **操作**：启动 / 停止 / 重启 / 删除
- **日志**：面板内直接读取容器最近日志（含多路复用帧头清洗，可读性更好）
- **终端**：Web 终端进入容器（WebSocket）
- **实时统计**：容器 CPU / 内存使用率，以及网络累计收发流量与实时收发速率（速率按两次采样差分，首次采样为 0）
- **禁止主动出站**：容器列表「出站访问」列一键切换，规则落点与适用边界见下文

## 禁止主动出站（快捷配置）

「容器管理 → 容器列表 → 出站访问」列提供快捷开关，不需要进入容器执行命令，也不用手写 iptables：

- **允许（默认）**：容器可正常主动访问外部。
- **禁止**：只阻断容器主动发起的新连接；外部访问容器映射端口的入站请求与回包不受影响。
- 规则匹配容器源 IP 且 `conntrack` 状态为 `NEW` 的包，`ESTABLISHED` / `RELATED` 放行。开启瞬间已建立的连接不会被强制断开；需要立即彻底隔离时，开启后重启容器。
- 运行中的容器立即下发规则；停止的容器只保存策略，启动 / 重启后自动重放。
- 容器删除、改名后自动清理或迁移规则；面板启动、Docker 重启后按数据库策略对账。

### 规则落点

- **Docker**：规则插在宿主机 `DOCKER-USER` 链，按容器 IPv4 / IPv6 地址分别用 `iptables` / `ip6tables` 下发；Docker 重启不会清空自定义规则，面板启动后再次对账。
- **Kiri / Podman / nerdctl / LXC**：进入容器网络命名空间的 `OUTPUT` 链下发规则，不依赖各引擎的 bridge-netfilter 开关；Kiri 默认关闭 `nf_call_iptables` 时同样生效。
- 非 Docker 引擎需要宿主机具备 `nsenter`；有 IPv4 / IPv6 地址时分别需要 `iptables` / `ip6tables`。

### 适用边界

- 仅支持宿主机本地引擎（`unix://` 端点）；远程节点上的容器不支持。
- 容器必须有独立网络命名空间；`host`、`none`、`container:` 共享网络命名空间的模式不支持。
- Docker 仅支持 `bridge` / `nat` 网络驱动；`overlay` 等其他驱动会被拒绝。
- 运行中的容器必须能拿到至少一个 IPv4 / IPv6 地址；停止的容器可以只保存策略，启动后再下发。
- 这是“禁止主动出站”，不是完整网络隔离：不阻断外部访问容器端口，不强制断开已有连接，也不替代更细粒度的网络策略。

### 操作路径

1. 打开「容器管理 → 容器列表」。
2. 找到目标容器，把「出站访问」切换为「禁止」。
3. 提示「已禁止主动出站」即已生效；切回「允许」恢复主动出站。
4. 若提示不支持，检查容器网络模式、引擎类型，以及 `iptables` / `ip6tables` / `nsenter` 是否可用。

## 镜像

- 镜像列表与删除、未使用镜像清理
- **详情**：点击镜像标签展开详情抽屉——标签与摘要、总大小、构建时间、架构与变体、
  操作系统、作者、注释、最近打标签时间、入口点与启动命令、工作目录、默认用户、
  环境变量、标签、暴露端口与声明的卷
- **导入**：支持上传 `docker save` 归档直接导入（`.tar` / `.tar.gz` / `.tgz` / `.tar.zst`），服务端不留存副本

## 网络

- **列表**：名称 / 内置标识 / 驱动 / 作用域 / IPAM 子网 / IPv4 / IPv6 / 内部网络 / 已接入容器数，
  支持名称与子网关键字搜索、驱动筛选与一键刷新
- **内置网络保护**：`bridge` / `host` / `none` 标记为「内置」，改配置与删除按钮直接禁用，避免误操作
- **网络详情**：点击网络名展开详情抽屉——驱动与作用域、创建时间、
  IPv4 / IPv6 / 内部网络 / 可手动接入 / Ingress / 仅配置等开关、IPAM 驱动与子网
  （子网 / 地址范围 / 网关）、驱动选项与 IPAM 选项、标签，以及**已连接容器端点**
  （容器名 / IPv4 / IPv6 / MAC）与**子网地址分配状态**（已占用 / 剩余可分配）
- **操作**：创建（IPv4 / IPv6 双栈）、更新配置（改开关 / 子网 / 网关 / 选项，Docker 语义为重建）、
  接入 / 断开容器（含指定静态地址与别名）、删除、未使用网络批量清理

## 卷

- **列表**：名称 / 驱动 / 挂载点 / 占用空间 / 引用容器数 / 使用状态 / 创建时间，
  支持卷名与挂载点关键字搜索、一键刷新
- **创建卷**：指定卷名、驱动（默认 `local`，可填 nfs / cifs 等插件驱动）、驱动选项与标签；
  同名卷在提交前直接拒绝，不会静默复用已有卷
- **删除**：未使用的卷直接确认删除；**使用中的卷会明确提示数据丢失与挂载失效**，
  需二次确认后才强制删除（不默认强制）
- **卷详情**：点击卷名展开详情抽屉——驱动、作用域、宿主机挂载点、创建时间、
  驱动选项、标签与驱动回报的底层状态，并附**引用容器数与占用空间**、
  **正在使用该卷的容器**（容器名 / 状态 / 容器内路径 / 读写权限，点容器名可直接打开容器详情）
- 用量与引用数取自 `docker system df` 与容器列表；拿不到时显示「未统计」，不影响其余字段展示

## 导出为 compose

**单个容器一键导出**，先在弹窗内预览内容，再选择复制或下载：

- 容器由 compose 编排创建时，直接导出**完整原始 yml**（含项目内全部服务，原文不改写）
- 否则按 `docker inspect` 反推 `<容器名>-compose.yml`
- 反推保留镜像、命令、环境变量、端口映射、挂载、网络、重启策略、健康检查、日志驱动与 CPU / 内存限制，可直接 `docker compose up -d` 重建
- 预览弹窗提供**重新获取 / 一键复制 / 下载文件**，文件名取自服务端响应头

## 编排项目

- 项目列表、启停
- 项目文件与目录管理
- **环境变量**：在面板内直接编辑项目根目录的明文 `.env`，保存时同步刷新 `.env.example`
  （手动添加的服务与商店安装的服务共用同一套 `.env` 规范：同名键覆盖、注释与自定义键保留）

## 全量导出

一键把全部容器打成 ZIP：

- 编排项目按项目聚合导出原始 yml + `.env`（同项目只出现一次；多文件编排按 `-f` 顺序合并并标注来源）
- 独立容器逐份反推 YAML
- 包内附 README 清单（文件清单、已跳过容器、需人工确认项）
- 运行态信息（IP、状态）不导出；绑定挂载与命名卷会列出「需人工确认」项

## Docker daemon 配置

「容器管理 → 配置」可在线查看与修改 Docker daemon 配置（`daemon.json`），
保存后需重启 Docker 服务生效。

镜像加速的两种落点（面板加速 / 系统加速）、并行多站竞速与适用边界见
[Git 与 Docker 加速](/guide/acceleration)。

## 多引擎资源归属

面板可同时纳管 Docker / Kiri / Podman / nerdctl 的 Docker API 端点。引擎身份以
**端点**（`unix:///...` 或 `tcp://...`）为准，同种引擎也可有多个端点（例如多个
rootless Podman）。LXC 没有镜像 / 网络 / 卷的 Docker 语义，不参与以下能力。

- **镜像仓库绑定引擎**：「镜像仓库」新增 / 编辑时可多选绑定引擎。凭据只对绑定
  引擎生效；未绑定任何引擎时只对当前默认引擎生效（与旧行为一致）。连接检测的
  网络探测只做一次，登录校验按绑定引擎逐个执行，全部成功才算成功，失败信息会
  列出各引擎的原因；「测试连接」同理。
- **网络与卷按引擎展示**：两张列表按引擎聚合，每条带「归属」列（引擎类型 +
  非 root 所属用户，悬浮显示端点），顶部可按引擎筛选；创建、详情、删除、接入 /
  断开、更新都按该行的端点路由。清理候选同样按引擎聚合，提交时携带端点。
- **用户级引擎（非 root）**：「引擎」Tab 可把已有系统用户的 Kiri / Podman
  纳管为独立引擎（仅可选择已有用户，面板不创建用户；添加前请先以该用户启动
  `kiri daemon` 或 `podman system service`，socket 不可连会被拒绝）。纳管后
  引擎进入「本机引擎」列表，可测连通、设为默认引擎，并参与多引擎聚合与
  按端点操作；移除仅解除纳管，不停止引擎。
- **商店安装网络选择**：应用安装向导新增「选择网络」步骤，默认「引擎默认
  网络」（容器落在 compose 项目网络），其余选项实时读取当前引擎实际网络；
  `gopanel-net` 已存在时可直接选择（面板按引擎固定网段，安装前确保并校正）。
  未列出的网络不会被选中，安装不会引用不存在的网络。
- **镜像同步**：存在多个 Docker 兼容引擎时，镜像列表行操作与多选批量栏出现
  「同步」按钮。选择目标引擎后创建后台任务：源引擎 `ImageSave` 经流式管道
  直接交给目标引擎 `ImageLoad`，不落盘、不经镜像仓库，因此本地构建与离线
  导入的镜像也能同步。无标签镜像不参与同步；目标已有同名 tag 时会被覆盖，
  任务日志会提示旧镜像可能悬空。

## 相关

- [应用商店](/guide/store)
- [环境变量统一规范](/reference/store-env)
