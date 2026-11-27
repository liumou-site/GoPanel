# 容器管理单元测试覆盖率完善 — 规格

## 目标

为容器管理域补齐单元测试，重点覆盖手头任务指定的缺口：列表 / 生命周期 / 日志 / 导出 / 清理、
`runtime_client` 的 `ResolveEndpoint` / `Probe` 边界、`handler/container` 门禁与参数解析、
`info_cache` 缓存边界。**不改产品代码**（只加 `*_test.go`；若发现不可测点需要最小可测性调整，单独列出再确认）。

## 现状基线（已实测）

- `go build ./...` 通过，`go test ./internal/...` 全绿（基线干净，工作区遗留改动已验证）。
- 覆盖率：`internal/service/container` **44.2%**、`internal/handler/container` **13.5%**、
  `internal/service/settings/container` **46.5%**、`internal/model/settings/container` 无测试文件。
- 0% 重点函数（缺口）：
  - service：`ListContainers`/`portSummary`/`ContainerAction`（containers.go）、
    `ContainerLogs`/`ComposeLogs`/`collectStream`（logs_query.go）、`StreamLogs`/`logTargets`/
    `streamSequential`/`streamConcurrent`/`streamOne`（logs.go）、`ExportCompose`/`ExportAllCompose`/
    `groupContainersByProject`/`writePerContainerEntries`（export.go）、`ListCleanImages`/
    `isUntaggedImage`/`normalizeImageID`（image_clean.go）、`Counts`/`collectSystemInfo`（system.go）、
    `ContainerStats`/`cpuPercent`/`memPercent`/`memCacheBytes`/`round2`/`ContainerSize`（stats.go）、
    `Probe`/`newClientAt`（runtime_client.go）、网络/卷 CRUD（network.go / volume.go）、
    `waitForInfo`/`InvalidateStaticInfo`（info_cache.go）。
  - handler：query.go 全部 handler、`intQuery`/`boolQuery`/`logQueryFromQuery`、`Runtime`、
    `requireDockerOnly` 的引擎未确定分支。
  - settings：`endpointExists`、`RuntimeSave`/`SetRuntimeDefaults`/`cloneRuntimeDefaults`/
    `isSupportedKind`、`ValidatePullStrategy`/`NormalizePullStrategy`/`PullStrategyGet|Save`。

## 已确认的技术事实（决定测试方案）

1. **端点注入**：`ResolveEndpoint` 优先读 `DOCKER_HOST` 环境变量 → 测试用
   `t.Setenv("DOCKER_HOST", "unix://"+tmp/docker.sock)` 可把服务层全部引擎调用指向伪引擎。
2. **moby client**：`github.com/moby/moby/client v0.6.3`（api v1.57.0）。`WithAPIVersionNegotiation`
   首个请求 `HEAD /_ping`（失败回退 GET），响应需带 `API-Version` 头；随后所有请求路径带
   `/vX.Y` 前缀 → 伪引擎路由需剥离版本前缀。上报 `API-Version: 1.57` 使 DiskUsage 走新版
   `system.DiskUsage` 格式（≥1.52 分支）。
3. **线上 JSON 形状**：client 直接用 api 类型解码，伪引擎直接 marshal 同一类型即可保证兼容：
   `/containers/json` → `[]container.Summary`；`/containers/{id}/json` → `container.InspectResponse`；
   `/version` → `system.VersionResponse`（含 `Components`，Probe 据此识别 Podman）；
   `/info` → `system.InfoResponse`（Probe 据 `Name`/`OperatingSystem`/`DefaultRuntime` 识别 Kiri）；
   `/system/df` → `system.DiskUsage`；`/volumes` → `volume.ListResponse`；`/images/json` → `[]image.Summary`。
4. **日志流**：`streamOne` 先 `ContainerInspect`（看 `Config.Tty`）再拉 `/containers/{id}/logs`；
   非 TTY 是 stdcopy 8 字节帧（`[type,0,0,0,size4]`），TTY 是原始行流。REST 拉取累计超
   `logCollectMax`（8MB）置 `Truncated`。
5. **可注入缝隙**（已有）：`infoCache.collect` 函数字段、`SetEndpointExistsForTest`、
   `ResetRuntimeCacheForTest`。handler 错误分支用不存在的 unix socket 即可触发，无需伪引擎。
6. **settings 持久化**：KV 走 `store.GetDB`；sqlite 测试模式见
   [kv_test.go](file:///vdb/git/cnb/liumou178/GoPanel/internal/repository/kv/kv_test.go)：
   `store.Open(config.DB{Type:"sqlite", Database: t.TempDir()+"/x.db"})` + `store.SetDefault` + `store.Migrate`。
7. **goleak**：[goleak_test.go](file:///vdb/git/cnb/liumou178/GoPanel/internal/service/container/goleak_test.go)
   存在，伪引擎 `http.Server` 必须 `t.Cleanup` 关闭。
8. 测试风格（项目约定）：注释中文、Table-driven、错误与数据「双 nil 都要查」、
   参考既有 `*_test.go` 的断言写法。

## 变更清单（全部为新增测试文件）

### A. `internal/service/container/fake_engine_test.go`（伪 Docker Engine 辅助）

- `startFakeEngine(t) *fakeEngine`：`t.TempDir()/docker.sock` 上 `net.Listen("unix")` +
  `http.Server`；自动 `t.Setenv("DOCKER_HOST", ...)`；`t.Cleanup(server.Close)`。
- 路由表 `map[string]http.HandlerFunc`，key 为 `METHOD /path`；请求先剥离 `/vX.Y` 前缀；
  未注册路径返回 404 `{"message":"..."}`（moby 错误体）。
- 默认处理 `HEAD`/`GET /_ping`：200、body `OK`、头 `API-Version: 1.57`。
- 记录最近请求（method、path、query）供参数透传断言。
- 辅助：`writeJSON`、`muxFrame(stream byte, payload []byte)`（stdcopy 帧封装）。

### B. `internal/service/container/containers_ops_test.go`（列表 / 生命周期）

- `TestListContainers`：3 条 `container.Summary`（含 Names/Ports 的 public 与仅 private 两种），
  断言字段映射、name 关键字大小写不敏感过滤、`portSummary` 输出 `8080:80/tcp` 与 `53/udp`；
  status 过滤参数透传；`/containers/json` 返回 500 → `ListContainers` 报错且数据为 nil。
- `TestContainerAction`：table-driven `start/stop/restart/remove`，断言打到
  `/containers/{id}/start|stop|restart`（DELETE `/containers/{id}`）；非法 action → `不支持的操作`；
  daemon 404 → 错误透传且不吞。

### C. `internal/service/container/logs_rest_test.go`（日志）

- `TestContainerLogsNonTTY`：inspect `Tty=false` + stdcopy 双流帧 → 行内容正确；
  断言 `tail/since/until/timestamps` 透传到 `/containers/{id}/logs` query。
- `TestContainerLogsTTY`：`Tty=true` 走原始流。
- `TestContainerLogsTruncated`：TTY 原始流输出 >`logCollectMax` → `Truncated=true`。
- `TestContainerLogsInvalidQuery`：`Tail:-1`、`Type:"bogus"` → `NormalizeLogQuery` 报错。
- `TestComposeLogsAggregated`：`/containers/json` 返回带 `composeLabelProject` 标签的多容器
  （乱序）→ 合并行带 `[容器名] ` 前缀且按名称排序；项目下无容器 → 报错。

### D. `internal/service/container/probe_test.go`（Probe 边界）

- `TestProbeKinds`：table：version Components 含 `podman` → KindPodman；`/info` Name=Kiri →
  KindKiri；默认 → KindDocker；断言 Reachable/Version/APIVersion/Endpoint。
- `TestProbeInvalidEndpoint`：`Probe("ftp://x")` → Reachable=false + Message。
- `TestProbeUnreachable`：`Probe("unix:///nonexistent/x.sock")` → Reachable=false + `无法连接引擎`。
- `TestProbeEmptyEndpoint`：`Probe("")` 走 `ResolveEndpoint`（DOCKER_HOST 指向伪引擎）→ 成功。

### E. `internal/service/container/system_info_test.go`（概览采集 / Counts）

- `TestCollectSystemInfo`：`/version`+`/info`+`/system/df`+`/networks` → 断言各字段映射；
  传非 nil static 时不再请求 `/version`（伪引擎计数断言）。
- `TestCollectSystemInfoDiskUsageFallback`：`/system/df` 500 → 回退 `/volumes` 数卷，磁盘占用为 0。
- `TestCounts`：经伪引擎 → `ResourceCounts` 映射正确。

### F. `internal/service/container/image_clean_list_test.go`（清理候选）

- `TestIsUntaggedImage` / `TestNormalizeImageID`：纯函数 table（含 `sha256:` 前缀归一化）。
- `TestListCleanImages`：`/images/json` + `/containers/json`：untagged 模式只留悬空未引用；
  unused 模式留全部未引用；被容器引用（含 `sha256:` 前缀差异）的镜像排除。
  （`applyImageRealSizes` 的依赖执行时确认，必要时在伪引擎补端点。）

### G. `internal/service/container/stats_math_test.go`（统计纯函数）

- `cpuPercent`（delta≤0 → 0；OnlineCPUs=0 按 1 核）、`memPercent`（limit=0 → 0）、
  `memCacheBytes`（cgroup v1 `cache` / v2 `inactive_file` 回退）、`round2`。

### H. `internal/service/container/netvol_crud_test.go`（网络 / 卷 CRUD）

- `CreateNetwork`/`RemoveNetwork`/`ConnectNetwork`/`DisconnectNetwork`/`CreateVolume`/`RemoveVolume`：
  成功路径断言请求端点与参数，失败路径错误透传。
  （具体签名与请求路径执行时对齐 network.go / volume.go。）

### I. `internal/service/container/export_full_test.go`（导出）

- `TestExportComposeDerived`：伪引擎 inspect 无编排标签 → `ExportCompose` 返回 Source=SourceDerived
  且 YAML 内容来自反推。
- `TestExportAllCompose`：同项目 2 容器 + 独立 1 容器 + 1 个 inspect 失败（记 Skipped 不中断）
  → ZIP 可解、计数/分组统计/清单文件正确。
  （若 `exportFromComposeSource` 的目录不可注入，只覆盖 derived 路径。）

### J. `internal/service/container/info_cache_more_test.go`（缓存边界）

- `TestInvalidateStaticInfo`：静态快照清空后下次采集重新走完整采集（collect 收到 nil static）。
- `TestWaitForInfoConcurrent`：慢 collect 期间并发 `Info()` → 后到者经 `waitForInfo` 拿到同一快照。

### K. `internal/handler/container/query_handlers_test.go`（门禁 / 参数 / 错误透出）

- `TestIntQueryBoolQuery` / `TestLogQueryFromQuery`：gin 测试上下文解析（默认值、非法值、
  `timestamps` 大小写与 1/true/yes/on）。
- `TestQueryHandlersEngineError`：`DOCKER_HOST=unix:///nonexistent/x.sock`，
  GET `containers/images/networks/volumes/info` + POST `info/refresh` → 500 且响应含
  `连接容器引擎失败` / `查询容器列表失败` 等前缀与底层错误（错误透出改动的回归）。
- `TestQueryHandlerBadParams`：`ContainerAction` 缺 id/action、`ContainerLogs` 缺 id、
  `ImageRemove` 缺 id → 400。
- `TestRuntimeHandlerUnreachable`：GET `runtime` → 200、`reachable=false`、带 message。
  （handler 成功路径在 service 层已覆盖，不在 handler 侧重造伪引擎。）

### L. `internal/service/settings/container/`（设置读写）

- `runtime_save_test.go`（sqlite KV）：`TestRuntimeSaveAndLoad`（保存后 `UserSelected=true`、
  `ResetRuntimeCacheForTest` 后从 KV 重载）、`TestRuntimeSaveInvalid`（非法端点 / 非法 kind 报错，
  空端点恢复默认）、`TestLoadRuntimeSettingsBadJSON`（坏 JSON 回退默认）、
  `TestSetRuntimeDefaultsAndClone`（默认值注入 + kind 推断 + 副本独立）。
- `engine_detect_more_test.go`：`TestEndpointExists`（unix 存在/缺失、tcp 视为存在、非法 URL）、
  `TestAvailableEnginesCombos`（`SetEndpointExistsForTest` 模拟 0/1/2 引擎、自定义端点补入与去重）。
- `pull_strategy_test.go`：`TestNormalizePullStrategy` / `TestValidatePullStrategy` /
  `TestPullStrategySaveGet`（sqlite KV）。

## 明确不做（范围外）

- compose 编排全链路（compose_* 大部分 0% 函数）、容器创建（container_create*）、
  daemon 配置/重启、镜像拉取任务、WS 日志流（logstream）——这些已有部分测试或依赖重，
  不在本次「容器管理核心」优先级内。
- `internal/model/settings/container` 不单独加模型测试（纯结构体）。
- 不修改任何产品代码；不提交 / 不推送（等用户指示）。

## 验证步骤

1. `go build ./...` 通过。
2. `go test ./internal/service/container/... ./internal/handler/container/... ./internal/service/settings/container/... -cover`
   全绿；预期覆盖率：service/container **≥60%**、handler/container **≥35%**、settings/container **≥65%**
   （目标值，允许小幅偏差，以实际报数为准）。
3. `go test ./internal/...` 全量通过（含 goleak、不破坏既有测试）。
4. `go vet ./internal/...` 干净。
5. 完成后按项目约定：`git add` → `gvt bump --patch --set backend` → `gvt hook -t`（后台跑，勿并发）。

## 风险 / 执行时确认项

- `applyImageRealSizes` 的引擎依赖未读 → 若需额外端点，在伪引擎补。
- `exportFromComposeSource` 编排目录路径是否可注入未读 → 不可注入则只测 derived 路径。
- `network.go` / `volume.go` 具体方法签名与请求路径未逐一读取 → 实现 H 时对齐。
- `composeLabelProject` 常量值未读 → 测试直接引用常量，不硬编码字符串。
- 8MB 截断测试会传输 8MB 数据（内存管道，秒级）；若拖慢可降级为只测截断标记逻辑。
