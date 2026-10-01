# 堡垒机功能优化方案（对标 oneterm）

> 范围：**只对标「堡垒机功能实现」**，不涉及目录结构 / 分层风格。
> 参照项目：`D:\code\github\oneterm`（veops/oneterm，Go 1.23）@ `190d916`
> 被优化项目：GoPanel `internal/{handler,service,model,repository}/bastion` + `internal/repository/sshhost`
> 结论一句话：GoPanel 目前是**「主机资产台账 + 安全码门禁 + Web SSH 终端」**，oneterm 是**「会话代理 + 审计」**——差的不是代码量，是**会话（session）这一层抽象**。

---

## 一、GoPanel 现状盘点（功能视角）

已具备、且实现质量可接受的能力：

| 功能 | 实现位置 | 说明 |
|---|---|---|
| 主机资产 CRUD + 唯一名校验 | `internal/service/bastion/service.go:79-162` | `name/host/port/username/auth_type/group/remark` |
| 分组管理 | `internal/service/bastion/group.go`、`internal/model/bastion/model.go:19-27` | 独立实体 `ssh_host_group`，重命名级联更新、删除只清空主机分组 |
| 凭据托管加密 | `internal/secret/codec.go` + `internal/service/bastion/crypto.go` | AES-256-GCM，密钥 `HMAC-SHA256(主密钥, context)` 派生，密文前缀 `enc:v2:<keyid>:` |
| 「不记住凭据」临时输入 | `crypto` 不落库 + `terminal.go:96-142`（`ConnectRequest`） | 凭据随一次性票据留在内存，用完即销毁 |
| 安全码门禁 | `crypto.go:123-142`（盐 + 2 万次迭代 HMAC 哈希、常量时间比对）、`gate.go:12-71`（会话级 30min TTL 内存门禁） | 变更安全码时全清（`clearAllGatePassed`） |
| 连通性检测 | `client.go:91-126`（Dial + `echo` 探活）、`service.go:166-211`（含 `CheckAll` 周期巡检） | 回写 `status/last_check_at/last_error` |
| 表单预检 | `check_input.go:20-89` | 保存前实测，不落库、不回写状态 |
| Web SSH 终端 | `terminal.go:29-89`（一次性票据 60s / 32B hex / 单次核销）、`terminal_ws.go:40-160`（WS + PTY + 双泵 + resize + ping） | WS 走免登录路由 `bastion/terminal`，票据鉴权 |
| 主机清单导入导出 | `internal/service/bastion/{import*.go,export*.go}` | — |
| 错误可读化 | `client.go:129-150` | 连接被拒 / 认证失败 / 握手失败等翻译成中文提示 |

**关键缺口（全部为「会话层」缺失）**：

1. **没有会话概念**：终端连接只在 `terminal_ws.go` 的局部函数里存在，进程内没有任何注册表。断了就断了，无痕迹。
2. **没有录制与回放**：`terminal_ws.go` 的 stdout 泵直接丢弃历史，只做实时转发。
3. **没有在线会话管理**：无法列出谁在连哪台机、无法旁观、无法强制下线、无空闲超时。
4. **没有命令级审计与拦截**：完全依赖目标机自己的 history。
5. **没有细粒度授权**：`Register` 上的门禁只有「已登录 + 安全码」——任何登录用户可连任意主机、用任意账号。
6. **没有跳板/网关**：`client.go:83` 直接 `ssh.Dial` 目标 `host:port`，跨网段只能靠目标机自身可达。
7. **凭据无版本号**：`ssh_host.password/private_key` 原地覆盖，无轮换与回溯。
8. **主机指纹不校验**：`client.go:69` `ssh.InsecureIgnoreHostKey()`（注释已留「按需再扩展 known_hosts」的口子）。
9. **无访问时间窗**、**无文件传输审计**、**无会话分享**、**无配置变更审计**。

---

## 二、oneterm 值得借鉴的功能实现（逐项）

### 2.1 命令级管控：三段式（提取 → 匹配 → 拦截 + 落库）

这是 oneterm 最有价值的实现，也是最难抄对的部分。

**① 会话建立时算出「本会话的禁命令表」**
- `internal/service/command_analyzer.go:32-80`：把**资产级命令控制**（`analyzeAssetCommands`）与**授权规则级命令控制**（`analyzeAuthorizationCommands`）各自展开后 `lo.UniqBy` 合并去重，并对 `IsRe` 的命令**预编译正则**（`:60-71`）缓存到 `sess.SshParser.Cmds`。
- 支持两种配置粒度：直接命令 ID（`CmdIds`）与**命令模板**（`TemplateIds` → 展开成命令集合，`:221-251`）。
- 调用点：`internal/connector/handlers.go:209-217`，失败降级为空列表（=不限制），不阻断会话。

**② 从终端屏幕反推「用户真正敲了什么」**
- `internal/session/parser.go:41-53`：用 `veops/go-ansiterm` 建一个 `Screen(w,h)` + `ByteStream`，即**在服务端跑一个终端仿真器**。
- `parser.go:72-110`：输入累加到以 `\r` 结尾时，取屏幕渲染结果 `Display()`，用 **prompt 前缀剥离**得到命令行（`strings.TrimPrefix(currentOutput, p.prompt)`），而不是傻按空格切分。首次输入时用当前屏幕内容探测并缓存 prompt（`:76-85`）。
- `parser.go:320-355`：**全屏编辑模式豁免**——检测 `\x1b[?1049h` / `\x1b[?47h` / `\x1b[?25l` 等进入标记（vim/less/top），进入后 `isEdit=true`，期间**不拦截**；检测退出标记后恢复。这一条决定了「拦截」不会把 `vim` 用坏。
- `parser.go:257-318`：非 SSH 协议（Redis/MySQL）额外剥离自动补全提示的 ANSI 序列，避免把补全候选当命令。

**③ 拦截 + 审计落库**
- `connector/handlers.go:479-484`：`AddInput` 返回 `forbidden` 时，向浏览器回写 `xxx is forbidden`，再喂 `\x15\r`（清空当前行）**且不把该输入写进 SSH 通道**——用户看到命令被吃掉，绝不发到目标机。
- `parser.go:112-128`：匹配规则——`IsRe` 走 `regexp`，否则 `strings.Contains`（**子串匹配**，不是前缀匹配）。
- `parser.go:130-143`：每条命令与**其输出结果**（`lastRes`，`:235-252` 剥离 prompt 行后）写入 `session_cmd` 表 → 得到「命令 + 结果」的审计流水，而不是只有命令。

> 可验证证据：`session/parser.go:104-107`、`connector/handlers.go:479-484`、`go.mod` 依赖 `github.com/veops/go-ansiterm`。

### 2.2 会话录制：asciinema v2 + 对象存储

- `internal/session/record.go:27-57`：写 header JSON `{version:2,width,height,timestamp,title,env}`。
- `record.go:59-75`：事件行 `[相对秒, "o", 输出]`，resize 事件 `[相对秒, "r", "WxH"]`。**纯追加式、无外部依赖、前端播放器现成**。
- `record.go:78-90`：`Close()` 优先存对象存储（`storage.DefaultSessionReplayAdapter.SaveReplay`），失败**回落本地**（`saveToLocalFile`）。
- `record.go:93-124`：本地按 `日期目录/sessionID.cast` 分层，避免单目录爆炸。
- `record.go:127-183`：读取端做了三重兼容（对象存储 → 根目录老格式 → 日期目录），RDP 录制无扩展名也一并兼容。
- `record.go:236-325`：`MigrateLocalReplaysToStorage()` 提供存量本地录制迁移到对象存储的一次性任务。
- 挂载点：`connector/handlers.go:219-221` 创建、`:409-413` 在 `HandleTerm` 的 defer 里 Close 落盘——**录制生命周期严格绑定会话生命周期**。

### 2.3 在线会话管理与干预

- 注册表：`connector/handlers.go:359-360` `GetOnlineSession().Store(sessionId, sess)` + `UpsertSession` 落库。
- **管理员旁观**：`handlers.go:73-132` `ConnectMonitor` —— 校验 `IsAdmin`，从内存取在线会话，把观察者的 `ws` 存进 `sess.Monitors`（`sync.Map`，key 含 uid+纳秒防碰撞），只读转发输出。
- **强制下线**：`handlers.go:134-160` `ConnectClose` —— `IsAdmin` 校验 → 置 `SESSIONSTATUS_OFFLINE` + `ClosedAt` → 写 `CloseChan`，会话主循环在 `:453-457` 收到后回写「被 admin 关闭」并退出。
- **空闲超时**：`:440-443` `IdleTk` 到点写 `ErrIdleTimeout` 并断开。
- **访问时间窗**：`:444-452` 每 1 分钟重新取资产，`CheckTime(asset.AccessAuth)` 不通过即断开；分享链接还要额外校验 `ShareEnd`。

### 2.4 网关 / 跳板隧道（对上层完全透明）

- `internal/tunneling/tunnel.go:238-276` `Proxy()`：解析出目标 `ip:port` → 若资产绑了网关，则 `OpenTunnel` 换成 `localhost:随机端口` 返回。
- `tunnel.go:35-74`：本地 `net.Listen("tcp","localhost:0")` → `Accept()` → 经网关的 `sshClient.DialContext` 连目标 → 双向 `io.Copy`。带 3 秒打开超时、失败时统一关闭两端连接。
- `tunnel.go:100-161`：**按 `gatewayId` 复用 `ssh.Client` + 引用计数**（`sshClientsCount`），会话结束 `CloseTunnels` 递减到 0 才真正关闭；`sshCli.Wait()` 退出时自动摘除缓存。
- 价值：`connector/protocols/ssh.go:31-46` 里**完全感知不到跳板**，只拿到 `ip/port` 就 Dial。

### 2.5 凭据安全：对象绑定 + 多密钥轮换 + 版本号

- `pkg/secret/codec.go`：信封 `{v, k, n, c}`（版本号 / **key id** / nonce / 密文），前缀 `oneterm-secret:v1:`；**`associatedData` 绑定了对象 id + context**（`codec.go:70-73`），密文被搬到别的对象上直接解不开；密钥是多把（`active` + `keys` map），支持**灰度轮换**；有 `MaxMaterialSize` 上限。
- `internal/service/credential.go`：凭据写入前先 `ssh.ParsePrivateKey` **预校验**（`credentialMaterial`），并且**带版本号落库**（`credential_version_id` / `credential_revision`，`:25`），事务内 `Stage`。

### 2.6 细粒度授权（动作位模型）

- `internal/model/authorization_v2.go:63-71`：动作只有 6 个，但覆盖了堡垒机全部可授权行为 —— `connect` / `file_upload` / `file_download` / `copy` / `paste` / `share`；`AuthPermissions` 结构 + `IsAllowed(action)` 判定（`:183-200`、`:372-380`）。
- **按协议要求不同动作**：`connector/handlers.go:230-248` —— 所有协议都要 `connect`；`ssh` 额外要 `file_upload + file_download`（因为要初始化 SFTP）；`http/https` 要 `file_download`；`rdp/vnc` 要 `copy/paste/文件`。
- **选择器匹配**：`ruleMatchesSession`（`command_analyzer.go:159-190`）用 `AssetSelector / AccountSelector`（`ids` / `all` / 正则 / 标签）把规则落到具体资产与账号。

### 2.7 其他值得抄的小而硬的功能

| 功能 | 位置 | 价值 |
|---|---|---|
| 会话分享链接（免登录进入，带次数/时间窗） | `internal/model/share.go:11-27`（`Uuid/NoLimit/Times/Start/End`） | 排障时把会话递给同事 |
| 配置变更审计（old/new 全量） | `internal/model/history.go:9-20` | `remote_ip/type/target_id/action_type/old/new`，谁把凭据改了、改前改后是什么 |
| SSH 客户端直连入口 | `sshsrv/sshsrv.go:19-33` | 用 `gliderlabs/ssh` 起真 SSH server，**Password/PublicKey handler 直接复用同一套 ACL 登录**，审计口径统一 |
| 会话级复用 SSH 客户端做文件传输 | `connector/handlers.go:362-390` + `fileservice.DefaultFileService.InitSessionFileClient` | 文件传输不另开连接，天然继承会话授权与审计 |
| 按会话维度分通道的并发编排 | `session/session.go`（`Chans`）+ `handlers.go:422-506` | 单会话内集齐输入/输出/窗口/关闭/空闲/时间窗六路事件，`ticker=100ms` 合并刷新，避免逐字节写 WS |
| 存储清理任务 | `internal/service/storage_cleaner.go` | 录制文件的保留策略 |

---

## 三、能力对标表

| 能力 | oneterm | GoPanel 现状 | 差距等级 |
|---|---|---|---|
| 主机资产 / 分组 | 资产树 + 节点链 + 分组 | 扁平分组（已够用） | ✅ 已具备 |
| 凭据托管加密 | AES-256-GCM + key id + 对象绑定 + 版本号 | AES-256-GCM + 固定派生密钥 + 无版本号 | ⚠️ 中 |
| 临时凭据（不落库） | 支持 | 支持（一次性票据携带） | ✅ 已具备 |
| 二次门禁 | 角色 / ACL / MFA | 安全码（内存 gate） | ✅ 设计不同，够用 |
| 连通性检测 | 有 | 有（含周期巡检 + 表单预检） | ✅ 已具备 |
| Web 终端 | WS + PTY | WS + PTY（同样干净） | ✅ 已具备 |
| **会话注册表 / 在线列表** | 有 | **无** | 🔴 缺失 |
| **会话录制 / 回放** | asciinema v2 + 对象存储 | **无** | 🔴 缺失 |
| **旁观 / 强制下线 / 空闲超时** | 有 | **无** | 🔴 缺失 |
| **命令级审计与拦截** | 屏幕仿真提取 + 正则/子串 + 落库 | **无** | 🔴 缺失 |
| **细粒度授权（资源×账号×动作）** | 6 动作位 + 选择器匹配 | **无（登录即可连任意机）** | 🔴 缺失 |
| **网关 / 跳板** | 有（本地端口 + 引用计数复用） | **无（直连）** | 🟠 高 |
| 访问时间窗 | 有（周 + 时段 + 单次起止） | 无 | 🟠 高 |
| 文件传输 + 审计 | SFTP（会话复用）+ guacd | 无 | 🟡 中 |
| 会话分享 | 有 | 无 | 🟡 中 |
| 配置变更审计 | 有 | 仅通用日志 | 🟡 中 |
| 主机指纹校验 | 不校验（`InsecureIgnoreHostKey`） | 不校验 | ⚪ 同弱 |
| 多协议代理（RDP/VNC/DB/Web） | 有（guacd 等） | 无 | ⚪ 不建议做 |

---

## 四、优化方案（按优先级分阶段）

### P0 — 会话底座（不做这层，后面全是空中楼阁）

**P0-1 会话表 + 会话注册表**
- 新增 `bastion_session` 表：`session_id`(唯一) / `host_id` / `user_id` / `username` / `host_info` / `client_ip` / `protocol` / `start_at` / `end_at` / `status`(online|offline) / `close_by` / `recording_size` / `err_msg`。
- 新增进程内注册表 `onlineSessions map[string]*Session`（`sync.Map`），终端建立时注册、断开时删除并落库。
- 改动点集中：`terminal_ws.go:53` 之后建会话对象，`:152-159` 的 `select` 收敛处做收尾（**录制 Close / 注销 / 落库都在这里**）。
- 验收：连一次终端 → 断开 → `bastion_session` 有一行且 `end_at` 非空；进程内 `onlineSessions` 长度回到 0。

**P0-2 会话录制（asciinema v2）**
- 抄 `record.go:27-90` 的格式，**不要自研格式**：header + `[t,"o",data]` + `[t,"r","WxH"]`。
- 挂载点：在 `terminal_ws.go:93-109` 的 stdout 泵里，把 `buf[:n]` 同时写录制器；`session.WindowChange`（`:131`）处补 `r` 事件。
- 落盘策略：先本地 `data/bastion/replay/<YYYY-MM-DD>/<session_id>.cast`，同时定义 `ReplayStorage` 接口（`Save/Open/Delete`）为将来的对象存储留口子。
- 前端：新增回放页，用 `asciinema-player` 直接播 `.cast`。
- 验收：录制 30 秒含 `vim` 操作的会话 → 回放画面与终端一致（含全屏切换）。

**P0-3 在线会话管理页**
- 后端：`GET /bastion/sessions`（在线列表，管理员）、`GET /bastion/sessions/:id/monitor`（旁观，复用 WebSocket，只读转发）、`POST /bastion/sessions/:id/close`（强制下线，写 `closeChan`）。
- 实现要点抄 `handlers.go:73-132`：旁观者只往 `sess.Monitors` 里挂 `ws`，**不给写权限**（只回放输出）。
- 空闲超时：给会话加 `idleTimer`，输出/输入都续期，超时主动断开（参数落系统设置）。
- 验收：A 浏览器连终端，B 浏览器能旁观到 A 的操作；B 点「断开」后 A 的终端立刻显示「已被管理员断开」。

**P0-4 凭据密钥硬化（安全债，先还）— 已完成**
- `masterSecret()` 原有的 `gopanel-default-secret:` + hostname 兜底是**可预测密钥**：同一台机器上任何人拿到 DB 就能解密。该口径与其实现已整体删除。
- 现状：主密钥取自 env `GOPANEL_BASTION_KEY`，缺失时**生成一次随机密钥写入 `data/master.key`（0600）**并复用；两者都不可用时密钥视为不可用，加解密直接报错（不阻断面板启动）。该主密钥为面板级基础设施（`internal/secret`），同时服务于堡垒机凭据、DNS 账号凭据与安全码摘要（按 context 做密钥域分离）。
- key id 与多密钥支持：密文格式 `enc:v2:<keyid>:<b64>`，`keyid` 为密钥指纹，`secret.RegisterKey` 支持轮换期登记旧密钥。
- **开发阶段口径：不保留任何向后兼容**——`enc:v1:` 密文、无前缀明文、`GOPANEL_BASTION_SALT`、主机名派生口径全部不再处理；非当前格式的存量一律返回 `secret.ErrDecrypt`（格式非法），需重新保存凭据；安全码摘要改由主密钥派生，升级后既有安全码需重置一次。
- 验收（已通过）：密钥文件缺失时首启自动生成并复用、环境变量优先于密钥文件；更换/篡改密钥文件后解密失败并给出可读提示；跨 context 解密必定失败。

### P1 — 命令审计与细粒度授权（这是「堡垒机」和「SSH 客户端」的分水岭）

**P1-1 命令库 + 拦截 + 命令流水**
- 新增三张表：`bastion_command`（`cmd` / `is_re` / `enable` / `remark`）、`bastion_command_template`（模板 → 命令集合）、`bastion_session_cmd`（`session_id` / `cmd` / `result` / `created_at`）。
- 命令提取：**分两步走，先易后难**
  - 第一步（可立即落地）：在 `terminal_ws.go:113-139` 的 WS→SSH 泵里，按 `\r` 切分输入缓冲、处理 `\x7f`(退格) 与 `\x15`(清行)，得到候选命令行 —— 覆盖 90% 的常规命令场景。
  - 第二步（补齐正确性）：引入终端仿真提取，抄 `session/parser.go:41-110`（`go-ansiterm` 建 Screen + prompt 剥离），解决 `Tab` 补全、`Ctrl+R` 历史搜索、多行粘贴等场景。
- 拦截：命中即向浏览器回写 `xxx is forbidden` + 清行，**不写入 SSH 通道**（抄 `handlers.go:479-484`）。
- 全屏豁免必须有（抄 `parser.go:320-355`），否则用户进 `vim` 后所有按键都会被当命令。
- 命令 + 结果落库（抄 `parser.go:235-252` 的结果剥离逻辑）。
- 验收：把 `rm -rf` 配成禁命令 → 终端里敲 `rm -rf /tmp/x` 被吃掉且目标机 `history` 无记录；敲 `sudo rm -rf /tmp/x`（子串命中）同样被拦；进 `vim` 后正常编辑不被拦。
- ⚠️ 定位声明：命令拦截**尽力而为**，`base64` 解码执行、脚本内命令、全屏程序内部命令都会绕过。产品文案必须是「审计为主、拦截为辅」，不能宣传成硬管控。

**P1-2 细粒度授权最小闭环**
- 表：`bastion_role` / `bastion_role_grant`（`role_id` / `host_id` 或分组 / `account_username` / 动作位）。
- 动作位先做 4 个：`connect` / `monitor`(查看录制与旁观) / `file_download` / `share`。够用且能对上 oneterm 的模型。
- 判定位置：**在 `BastionHostConnectTicket`（`terminal.go:96-118`）入口一次性判定并固化进票据**，而不是散落在各 handler 里（抄 `connector/handlers.go:230-263` 的「连接前批量判定 + 写进 session」思路）。
- 同时把 `requireGate`（`bastion_util.go:54-62`）从「安全码」升级为「安全码 + 授权」，避免两套判定并存。
- 验收：给用户 A 只授 `host#1` → A 连 `host#2` 返回 403；A 连 `host#1` 成功；A 无 `monitor` 动作时看不到会话页与录制。

**P1-3 访问时间窗**
- 表字段抄 `internal/model/asset.go:171-184`：`{Start, End, Ranges:[{Week, Times}], Allow}` 落在 `ssh_host` 上。
- 校验：连接时判一次 + 会话内每 60 秒复判（抄 `handlers.go:444-452`），不通过则断开并回写原因。
- 验收：把主机时间窗设为「工作日 09:00-18:00」→ 非工作时间连接被拒；会话进行中跨过 18:00 被断开。

### P2 — 跳板与协议扩展

**P2-1 网关 / 跳板隧道**
- 抄 `tunneling/tunnel.go` 全部要点：本地 `localhost:0` listener → `ssh.Client.DialContext` 到目标 → 双向 `io.Copy`；**按网关 id 复用 `ssh.Client` + 引用计数**；3 秒打开超时。
- 对上层保持透明：`client.go:83` 的 `ssh.Dial` 入参改为「先过 `Proxy()` 拿真实 ip/port」，其余代码零改动。
- 新增 `bastion_gateway` 表（`name/host/port/username/auth_type/password/private_key`）+ `ssh_host.gateway_id`。
- 验收：把目标机放在内网、只让跳板可达 → 通过网关能连通、能开终端；关闭会话后跳板的 SSH 连接被释放（引用计数归零）。

**P2-2 主机指纹校验（TOFU）**
- `client.go:69` 的 `InsecureIgnoreHostKey()` 换成：首次连接记录指纹（`known_hosts` 落库），后续不一致则拒绝并告警，管理员可显式重置。
- 这条比 oneterm 更强（oneterm 也是全放行），属于我们的加分项。

**P2-3 文件传输 + 审计**
- 会话内复用已建立的 `ssh.Client`（抄 `connector/handlers.go:362-390`）开 SFTP，天然继承会话授权与录制上下文；新增 `bastion_file_history`（`session_id/方向/路径/大小/结果`）。

---

## 五、明确不做 / 不照搬

| 项 | 原因 |
|---|---|
| guacd / RDP / VNC / Web 资产代理 | 要引入 guacd 进程 + Guacamole 协议前端，成本远超面板定位；真有需求应独立插件 |
| bubbletea 的 SSH 客户端 TUI（`sshsrv/view.go` 916 行） | 我们已有 Web 终端，投入产出不划算 |
| 双授权体系并存 | oneterm 自己就在还债：`asset.go:34-115` 为 V1→V2 兼容写了 80 行 `Scan/UnmarshalJSON` 分支，`AccessAuth` 标了 Deprecated 还在用。我们**一次成型 V2 模型**，不留兼容层 |
| 「分享链接免登录」+「不校验主机指纹」同时存在 | 两者叠加等于把主机暴露给任何拿到链接的人；分享必须叠加动作位与时间窗，且指纹要校验 |
| 录制文件无保留策略 | 会吃满磁盘；参考 `storage_cleaner.go` 做天级清理任务 |

---

## 六、落地顺序建议与提交边界

按「一次一个可验证闭环」拆，每个阶段一次提交：

1. **提交 1**：`bastion_session` 表 + 会话注册表 + 断开落库（P0-1）
2. **提交 2**：会话录制 + 本地存储 + 回放页（P0-2）
3. **提交 3**：在线会话列表 / 旁观 / 强制下线 / 空闲超时（P0-3）
4. **提交 4**：凭据密钥硬化 + key id 轮换（P0-4）
5. **提交 5**：命令库 + 输入流切分拦截 + 命令流水（P1-1 第一步）
6. **提交 6**：终端仿真命令提取（P1-1 第二步，替换第一步的解析器）
7. **提交 7**：角色-资源-动作位授权 + 连接入口统一判定（P1-2）
8. **提交 8**：访问时间窗（P1-3）
9. **提交 9**：网关隧道（P2-1）
10. **提交 10**：主机指纹 TOFU（P2-2）
11. **提交 11**：SFTP + 传输审计（P2-3）

依赖关系：`1 → 2/3`（录制与旁观都要会话对象）；`1 → 5`（命令流水要 `session_id`）；`7` 建议在 `5/6` 之后（授权要能管住命令控制）；`9` 独立，可随时插入。

---

## 七、验收基线（每阶段跑一遍）

```bash
# 后端
go build ./... && go test ./internal/... 

# 前端
cd frontend/management && pnpm build
```

功能冒烟（建议固化为 `docs/smoke-checklist.md` 的堡垒机章节）：

1. 新增主机（密码 / 私钥两种）→ 表单预检通过 → 保存
2. 连通性检测 → 在线 / 离线状态与失败原因正确
3. 发起连接 → 终端可用 → `resize` 生效 → 断开
4. 会话表出现记录，录制文件可回放
5. 在线会话列表可见 → 旁观可看 → 强制下线生效
6. 禁命令被拦截且目标机无痕迹
7. 越权连接返回 403
8. 非授权时间窗连接被拒
