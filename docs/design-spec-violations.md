# GoPanel 前后端设计规范违规分析报告

> 生成时间：2026-09-23
> 分析范围：全量后端 Go 代码（internal/、cmd/、tool/）+ 前端 management（src/）
> 规范依据：
> - 后端：`gvt-project-conventions` skill 及 `references/conventions.md`
> - 前端：`frontend/management/docs/frontend-spec.md`
> 验证状态：`go build ./...` 通过；`npx tsc --noEmit` 通过；注释修改零行为变更

---

## 一、总览

| 维度 | 硬违规 | 风格偏离 |
|------|--------|----------|
| 后端 - model 层 | 1 | 5 |
| 后端 - handler + repository | 9 | 16 |
| 后端 - service（A-M） | 2 | 6 |
| 后端 - service（N-Z） | 7 | 4 |
| 后端 - 其他包 | 3 | 6 |
| 前端 - types + api | 4 类 | 8 |
| 前端 - views + hooks | 1 | 2 类 |
| **合计** | **27 项/类** | **47 项/类** |

**硬违规定义**：直接违反规范中明确禁止的规则（跨层调用、凭据泄露、GetByXxx、panic 等）。
**风格偏离定义**：与规范字面不符但有合理上下文，建议重构时修正。

---

## 二、后端硬违规

### 2.1 跨层调用（handler 直接 import repository）

| 文件 | 行号 | 违规描述 | 规范依据 | 建议修复 |
|------|------|----------|----------|----------|
| `internal/handler/user/user.go` | 14 | `import "…/internal/repository/user"` | handler→service→repository，禁止跨层 | 新建 `internal/service/user/`，handler 改为依赖 service |
| `internal/handler/user/user.go` | 23 | `users *user.Repo` 直接持有仓储实例 | 同上 | 改为 `svc *usersvc.Service` |
| `internal/handler/user/user.go` | 27 | `New(users *user.Repo)` 构造函数接收 repo | 同上 | 改为 `New(svc *usersvc.Service)` |
| `internal/handler/user/user.go` | 53,113,118,122 | 直接调用 `h.users.GetByUsername()` 等仓储方法 | 同上 | 经 service 层调用 |

### 2.2 ParseUint 忽略错误 / 手写数字解析

| 文件 | 行号 | 违规描述 | 规范依据 | 建议修复 |
|------|------|----------|----------|----------|
| `internal/handler/hostnode/hostnode.go` | 224 | `n, _ := strconv.ParseUint(...)` 丢弃 error | 解析 URL ID 不得忽略错误 | 检查 error 并返回 0 / 错误响应 |
| `internal/handler/proxy/proxy.go` | 182 | 同上 | 同上 | 同上 |
| `internal/handler/upstream/upstream_util.go` | 15 | 同上 | 同上 | 同上 |
| `internal/handler/store/store.go` | 54-63 | `idOf()` 手写逐字符累加解析数字 | 必须用 ParseUint | 改为 `strconv.ParseUint` |
| `internal/handler/dnsaccount/dnsaccount.go` | 195-204 | 同上手写解析 | 同上 | 同上 |

### 2.3 Repository 创建 GetByXxx 特定方法

| 文件 | 行号 | 违规描述 | 规范依据 | 建议修复 |
|------|------|----------|----------|----------|
| `internal/repository/user/user.go` | 62 | `GetByUsername(username)` | 只暴露 `GetBy(query)`，不建特定方法 | 构造 query 走 `GetBy(query)` |
| `internal/repository/bastionsession/session.go` | 88 | `GetBySessionID(sessionID)` | 同上 | 同上 |
| `internal/repository/kv/kv.go` | 56 | `GetByKey(typ, key)` | 同上 | 同上 |
| `internal/repository/kv/kv.go` | 71 | `GetByKeyOptional(typ, key)` | 同上 | Optional 语义由上层判断 ErrNotFound |

### 2.4 返回 GORM 原始结果 / map

| 文件 | 行号 | 违规描述 | 规范依据 | 建议修复 |
|------|------|----------|----------|----------|
| `internal/repository/verification/verification.go` | 35 | `List()` 返回 `[]map[string]interface{}` | 需转换为 model 结构体 | 定义 `VerificationListItem`，Scan 到结构体 |
| `internal/repository/verification/verification.go` | 72 | `Detail()` 返回 `map[string]interface{}` | 同上 | 定义 `VerificationDetail` |
| `internal/service/store/store_repo_service.go` | 26 | `ListRepos` 返回 `[]*storedata.Repo`（GORM 模型） | service 不得直接返回 GORM 模型 | 定义 `RepoView` 完成转换 |
| `internal/service/store/store_repo_service.go` | 32 | `CreateRepo` 接收 `*storedata.Repo` 入参 | 应使用 XxxCreateInput | 定义 `RepoCreateInput` |
| `internal/service/store/store_repo_service.go` | 57 | `UpdateRepo` 接收 `*storedata.Repo` 入参 | 应使用 XxxUpdateInput | 定义 `RepoUpdateInput` |
| `internal/service/store/store_installed_service.go` | 20 | `ListInstalled` 返回 `[]*storedata.Installed` | 同上 | 定义 `InstalledView` |
| `internal/service/store/store_detail.go` | 28 | `ListReposByID` 返回 `*storedata.Repo` | 同上 | 返回 View 或调用处转换 |
| `internal/service/upstream/upstream.go` | 116 | `Create` 接收 `*upstreamdata.Upstream` + `[]Node` | 应使用 UpstreamCreateInput | 定义 Input 内含 Node 列表 |
| `internal/service/upstream/upstream.go` | 132 | `Update` 接收 `*upstreamdata.Upstream` | 应使用 UpstreamUpdateInput | 定义 Input |
| `internal/service/hostnode/hostnode.go` | 48 | `Create(m *hostnodedata.HostNode)` 直接接收 model | 应使用 HostNodeCreateInput | 定义 Input 并转换 |
| `internal/service/hostnode/hostnode.go` | 64 | `Update(id, m *hostnodedata.HostNode)` 直接接收 model | 应使用 HostNodeUpdateInput | 定义 Input 并转换 |

### 2.5 凭据字段未 json:"-"

| 文件 | 行号 | 违规描述 | 规范依据 | 建议修复 |
|------|------|----------|----------|----------|
| `internal/model/hostnode/model.go` | 20 | `Token string` tag 为 `json:"token"`，节点认证令牌随响应输出 | 密码/凭据字段必须 `json:"-"` | 改为 `json:"-"`，列表用 `has_token` 标志 |

### 2.6 日志未使用 zap

| 文件 | 行号 | 违规描述 | 规范依据 | 建议修复 |
|------|------|----------|----------|----------|
| `internal/server/server.go` | 189, 201 | 使用标准库 `log/slog` 而非项目统一 zap | 使用 zap 结构化日志 | 改为 `logger.Info(..., zap.String(...))` |

### 2.7 panic 处理异常

| 文件 | 行号 | 违规描述 | 规范依据 | 建议修复 |
|------|------|----------|----------|----------|
| `internal/auth/sm2.go` | 34 | `panic("SM2 密钥生成失败: %v")`（crypto/rand 失败） | 业务错误用 fmt.Errorf，不 panic | 改为返回 error，由启动层 `logger.Fatal` |
| `internal/auth/password.go` | 42 | `panic("读取随机数失败: " + err.Error())` | 同上 | 同上 |

### 2.8 函数参数超 3 个未封装

| 文件 | 行号 | 违规描述 | 规范依据 | 建议修复 |
|------|------|----------|----------|----------|
| `internal/repository/kv/kv.go` | 154 | `List(typ, q string, page, size int)` 共 4 参数 | 超 3 个参数封装 XxxParams | 改为 `List(query *KVQuery)` |

---

## 三、后端风格偏离

### 3.1 Query 结构体字段非指针

| 文件 | 行号 | 偏离描述 | 建议 |
|------|------|----------|------|
| `internal/model/bastion/session.go` | 75-83 | `SessionQuery` 中 SessionId/Username/Status 为非指针 string，From/To 为非指针 uint | 改为指针，nil 表示不筛选 |
| `internal/model/loginlog/Params.go` | 13-18 | `ListParams` 中 OwnerType/Username/Success 为非指针 | 改为指针 |
| 各域 QueryRequest（bastion/certificate/dnsaccount/proxy/hostnode/store/upstream） | 多处 | Keyword/LikeName 等模糊搜索字段、Page/Size 为非指针 | 项目一致惯例（空串=不筛），建议文档明确 |

### 3.2 Input 结构体命名不规范

| 文件 | 行号 | 偏离描述 | 建议 |
|------|------|----------|------|
| `internal/service/bastion/service.go` | 80,113 | 创建/更新共用 `HostInput`，未拆分为 CreateInput/UpdateInput | 可拆分 |
| `internal/service/dnsaccount/ops.go` | 39,69 | 入参命名为通用 `Input` | 改为 `DnsAccountCreateInput` 等 |
| `internal/service/ssl/service.go` | 33 | 入参命名 `Input`，Issue 和 Update 共用 | 拆分为 `SSLCreateInput`/`SSLUpdateInput` |
| `internal/service/ssl/acme_issue.go` | 42 | 入参命名 `ACMEInput` | 改为 `ACMEIssueInput` |

### 3.3 函数参数超 3 个（风格级）

| 文件 | 行号 | 偏离描述 | 建议 |
|------|------|----------|------|
| `internal/service/bastion/record.go` | 45 | `NewSessionRecorder(w, path, cols, rows, title)` 5 参 | 可封装 `RecorderParams` |
| `internal/service/ssl/ca.go` | 157 | `issueLeaf(domains, keyType, serialHex, validDays)` 4 参 | 封装 `leafParams` |
| `internal/auth/sm2.go` | 76 | `SM2DecryptPassword(hexCipher, ip, userAgent, now)` 4 参 | 封装 `SM2Request` |
| `internal/response/response.go` | 64 | `newBody(c, code, message, data)` 4 参（未导出 helper） | 影响小，可接受 |

### 3.4 其他风格偏离

| 文件 | 行号 | 偏离描述 | 建议 |
|------|------|----------|------|
| `internal/store/db.go` | 10 | `defaultDB` 包级可变单例，未加 sync.Once/RWMutex | 启动期单次写入风险低，后续可加锁 |
| `cmd/gopanel/main.go` | 77 | `fmt.Println(bootstrap.Version())`（logger 未初始化时） | 合理例外，可保留 |
| `internal/log/*` | 多处 | zap 文件目标打开失败时 `fmt.Fprintln(os.Stderr)` 降级 | 日志系统自身兜底，合理 |
| `cmd/gopanel/main.go` | 127-128 | 入口层直接调用 `EnsureOfficialRepo`/`SyncRepoAsync` | 可下沉为 service 级 `Bootstrap(ctx)` |
| `internal/handler/dnslink/dnslink.go` 等 6 文件 | 多处 | `atoi()`/`parseInt()` 使用 `strconv.Atoi` 且丢弃 error | 分页参数可用 Atoi，建议统一错误处理 |
| `internal/handler/backup/backup.go` | 42 | `Export()` 用 `c.Data()` 输出 ZIP，绕过 response.OK | 文件下载合理例外 |
| `internal/handler/docker/docker_compose_handlers.go` | 192 | `gin.H{"dir": dir}` 作为 data | 建议定义命名结构体 |
| `internal/repository/kv/kv.go` | 43 | `Get(id uint)` 主键查询未用 GetBy(query) 模式 | 主键查询常见，可接受 |
| service 多个子域 | — | service struct 命名为 `Service`（包内简短名），未带子域前缀 | 已满足"后缀为 Service"，可接受 |
| `internal/service/firewall/` | — | Runner/Detector/后端适配 struct 未以 Service 结尾 | 私有内部实现，非领域服务，可接受 |

---

## 四、前端硬违规

### 4.1 凭据字段出现在 response / 实体类型

| 文件 | 行号 | 字段 | 违规描述 | 建议修复 |
|------|------|------|----------|----------|
| `src/types/host/response.ts` | 5 | `HostNodeItem.token?: string` | 节点接入令牌随列表下发 | 实体只保留 `has_token: boolean`，token 仅上行；编辑回填用独立接口 |
| `src/types/dns/account/response.ts` | 17 | `DNSAccountItem.access_key: string` | AccessKey 明文随列表下发（同文件已有 mask） | 删除 `access_key`，仅展示 `access_key_mask`，编辑留空沿用原值 |

> 例外：`src/types/ssh/response.ts` 的 `SSHGeneratedKey.private_key` 是一次性生成密钥，非落库凭据，属合理下发。

### 4.2 types 层缺失桶文件（index.ts）

- **不存在** `src/types/index.ts` 根桶文件。
- 17 个模块子目录中**无一**拥有本模块 `index.ts` re-export 桶文件。
- 影响：调用方全部走 `@/types/<模块>/request|response` 深路径，无法统一从 `@/types` 导入。
- 建议：为每个模块补 `index.ts`（`export * from "./request"; export * from "./response";`），并新建 `src/types/index.ts` 汇总。

### 4.3 单文件超 250 行

| 文件 | 行数 | 建议 |
|------|------|------|
| `src/types/store/response.ts` | 312 | 拆出 StoreOption/StoreMount/StorePort 等到 `options.ts`，或按仓库/应用/安装记录拆文件 |
| `src/views/Store/InstallDrawer.tsx` | 304 | 将第 1 步表单逻辑抽到 `useInstallDrawer.ts`，或拆为 `InstallStep1.tsx` + `InstallStep2.tsx` |

> 后端超 250 行文件均为测试文件（`file_test.go` 287 行、`export_compose_test.go` 283 行），为预存问题，本次注释未新增行数。

### 4.4 api 层存在业务嵌套子目录

| 文件 | 问题 | 建议 |
|------|------|------|
| `src/api/manager/settings.ts` | 业务 API 落在 `api/manager/` 嵌套目录 | 拍平为 `src/api/dns_settings.ts`，删除 `api/manager/` 目录 |

> 例外：`src/api/client/` 是统一请求封装本身，属合理拆分，不计违规。

---

## 五、前端风格偏离

### 5.1 api 函数命名不统一

规范要求 `get<模块>List / add<模块> / edit<模块> / delete<模块>`，以下偏离：

| 文件 | 现状 | 建议 |
|------|------|------|
| `api/bastion.ts:37` | `getBastionHosts` | `getBastionList` |
| `api/bastion.ts:56/64/72` | `addBastionHost`/`editBastionHost`/`deleteBastionHost` | `addBastion`/`editBastion`/`deleteBastion` |
| `api/bastion.ts:122/130` | `createBastionGroup`/`renameBastionGroup` | `addBastionGroup`/`editBastionGroup` |
| `api/dns.ts:7/24/32` | `getDNSRecords`/`addDNSRecord`/`editDNSRecord` | `getDnsList`/`addDns`/`editDns` |
| `api/dns_account.ts:12` | `getDNSAccounts` | `getDnsAccountList` |
| `api/store.ts:23/38/46/54` | `getStoreRepos` 等 | `getStoreRepoList` 等（加 List 后缀） |

### 5.2 console.log/error 残留（应使用 reportError）

| 文件 | 行号 | 描述 | 建议 |
|------|------|------|------|
| `src/views/Certificate/CertificateForm.tsx` | 82 | `console.log("MODAL CANCEL")` 调试日志 | 删除 |
| `src/views/Dashboard/UpgradeModal.tsx` | 71 | `console.error(...)` | 替换为 `reportError(err, "…")` |
| `src/hooks/useUpgrade.ts` | 21 | `.catch(e => console.warn(...))` | 替换为 reportError |
| `src/context/auth/entry.ts` | 47 | `console.error(...)` | 替换为 reportError |

### 5.3 Form 弹窗自行创建 form 实例（应通过 props 传入）

以下 13 个组件在内部 `Form.useForm()` 创建实例，违反"由页面传入"约定：

`CertificateForm.tsx`、`ConnectModal.tsx`、`SecurityModal.tsx`、`HostForm.tsx`、`ImportModal.tsx`、`ExportModal.tsx`、`DNSAccountForm.tsx`、`RuleFormModal.tsx`、`HostNodeForm.tsx`、`AddKeyModal.tsx`、`InstallDrawer.tsx`、`UpstreamForm.tsx`、`ProxyForm.tsx`

> 已合规组件：`ImportOptionsForm`、`AddKeyGenerateForm`、`AddKeyImportForm`、`DynamicOptionForm`（均通过 props 接收 form）。

### 5.4 其他风格偏离

| 类别 | 描述 | 建议 |
|------|------|------|
| client 实现为目录 | `src/api/client/` 而非规范描述的 `client.ts` | 功能等价，建议更新规范措辞 |
| api 层散落类型 | `DockerExportResult`、`FileListQuery`、`SetupState` 等定义在 api 文件内 | 迁移到 `types/<模块>/` |
| 跨模块共享类型未沉淀 | `types/common/` 不存在；分页结果 `{list,total,page,size}` 在十余处重复 | 抽 `PagedResult<T>`/`ListResult<T>` 到 common |
| types/manager/network 目录名不符 | 实际承载 proxy/upstream/ip_whitelist 等多域 | 按域拆分 |
| file 模块未三文件拆分 | `types/file/index.ts` 混装 request/response | 拆为 request.ts/response.ts |
| URL RPC 式风格 | `/manager/dns/record_add`、`record_edit` | 改为 REST `POST /manager/dns/records` |
| probe.ts 直接调 axios | `src/api/client/probe.ts` 绕过信封拦截器 | 故意设计（探测 healthz），建议规范中说明例外 |

---

## 六、合规项确认

### 后端合规

| 规范 | 状态 |
|------|------|
| 统一响应 `{code, message, data}` | ✅ response 包提供全套信封 |
| 环境变量配置（viper） | ✅ GOPANEL_* 与裸名别名 |
| handler 无 c.JSON 裸返回 | ✅ 全部使用 response 封装 |
| 无 fmt.Println / log.Println（业务代码） | ✅ 仅版本打印和日志降级例外 |
| 无业务 panic | ✅ 仅 2 处 crypto/rand 致命错误（已列硬违规） |
| struct 后缀（Handler/Repo/Service） | ✅ 全部符合 |
| 无 type X = Y 别名 | ✅ 全库 0 处 |
| service 不 import handler | ✅ 全库 0 处 |
| model 不 import 上层 | ✅ 全库 0 处 |
| 中间件仅横切无业务逻辑 | ✅ |
| setup sync.Once 单例 | ✅ auth/log 均正确使用 |

### 前端合规

| 规范 | 状态 |
|------|------|
| 业务 api 无自行 axios.create | ✅ 全部走 @/api/client |
| 列定义用工厂函数 | ✅ BastionColumns/UpstreamColumns 等 |
| 目录命名 PascalCase | ✅ 所有 views 子目录 |
| hook 文件命名 useXxx.ts | ✅ |
| 无裸 alert() | ✅ |
| 样式类名加模块前缀 | ✅ docker-/ssh-/dns-/store- 等 |
| api 调用走 src/api 层 | ✅ views/hooks 无直接 import axios |

---

## 七、字段注释补齐统计

### 后端（Go struct）

| 分片 | 修改文件 | 涉及 struct | 新增注释字段 |
|------|----------|------------|-------------|
| internal/model | 60 | ~120 | ~350+ |
| internal/handler + repository | 24 | 24（有字段的） | ~50+ |
| internal/service（A-M） | 50 | ~90 | ~200+ |
| internal/service（N-Z） | 29 | ~50 | ~150+ |
| 其他包 | ~20 | ~28 | ~60+ |
| 遗漏清理（ssl/acme、sysconfig 等） | 15 | ~25 | 60 |
| **合计** | **~198** | **~337** | **~870+** |

### 前端（TS interface/type）

| 分片 | 修改文件 | 涉及类型 | 新增注释字段 |
|------|----------|---------|-------------|
| src/types + src/api | 44 | ~200 | ~500+ |
| src/views + hooks + 其他 | ~124 | ~140 | ~600+ |
| **合计** | **~168** | **~340** | **~1100+** |

> 注释原则：只加注释不改代码；中文行内 `//` 格式；说明含义/单位/取值范围/特殊语义；已有注释保持原样。

---

## 八、验证结果

| 验证项 | 命令 | 结果 |
|--------|------|------|
| 后端编译 | `go build ./...` | ✅ exit 0，无错误 |
| 后端静态检查 | 各分片 `go vet` | ✅ 全部通过 |
| 前端类型检查 | `npx tsc --noEmit` | ✅ exit 0，无错误 |
| 后端行数 | 扫描 internal/+cmd/ | ⚠️ 2 个测试文件超 250 行（预存） |
| 前端行数 | 扫描 src/ | ⚠️ 2 个文件超 250 行（预存，已列硬违规） |
| gofmt | 全量 `gofmt -l internal/ cmd/ tool/` | ✅ 无残留未格式化（含预存的 ssl/acme、sysconfig 子目录已一并格式化） |

---

## 九、优先修复建议

按严重程度排序：

1. **安全类**：hostnode Token 字段 `json:"-"`（后端）、前端 HostNodeItem.token / DNSAccountItem.access_key 从 response 移除 — 凭据泄露风险
2. **架构类**：handler/user 跨层调用 repository — 违反分层架构
3. **架构类**：store/upstream/hostnode service 直接透传 GORM model — 应使用 Input/View 结构体
4. **健壮性类**：5 处 ParseUint 忽略错误 / 手写解析 — ID 解析可能静默失败
5. **规范类**：4 个 GetByXxx 方法 — 应统一 GetBy(query)
6. **规范类**：2 处 crypto/rand panic — 应返回 error
7. **规范类**：server.go 使用 slog 而非 zap
8. **前端类**：补 types 桶文件 index.ts、拍平 api/manager/、拆分超 250 行文件
9. **前端类**：13 个 Form 组件改为接收 form prop、4 处 console 替换为 reportError
