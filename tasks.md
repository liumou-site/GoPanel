# 任务清单 — 容器管理单元测试覆盖率完善

1. [x] A. 新增 `internal/service/container/fake_engine_test.go`：unix socket 伪 Docker Engine（路由表、`/_ping` 版本协商、请求记录、stdcopy 帧封装、goleak 安全关闭）
2. [x] B. 新增 `internal/service/container/containers_ops_test.go`：`ListContainers` / `portSummary` / `ContainerAction`（成功 + 参数错误 + daemon 错误透传）
3. [x] C. 新增 `internal/service/container/logs_rest_test.go`：`ContainerLogs`（TTY/非TTY/截断/非法参数）+ `ComposeLogs`（多容器合并前缀、排序、空项目报错）
4. [x] D. 新增 `internal/service/container/probe_test.go`：`Probe` 引擎识别（Docker/Kiri/Podman）、非法端点、不可达、空端点走 `ResolveEndpoint`
5. [x] E. 新增 `internal/service/container/system_info_test.go`：`collectSystemInfo` 字段映射、static 复用、DiskUsage 失败回退 `VolumeList`、`Counts`
6. [x] F. 新增 `internal/service/container/image_clean_list_test.go`：`isUntaggedImage` / `normalizeImageID` 纯函数 + `ListCleanImages` untagged/unused 模式与引用排除
7. [x] G. 新增 `internal/service/container/stats_math_test.go`：`cpuPercent` / `memPercent` / `memCacheBytes` / `round2` 纯函数
8. [x] H. 新增 `internal/service/container/netvol_crud_test.go`：网络 / 卷 CRUD 成功与错误透传（实现时对齐 network.go / volume.go 签名）
9. [x] I. 新增 `internal/service/container/export_full_test.go`：`ExportCompose`（derived 路径）+ `ExportAllCompose`（分组、Skipped、ZIP 结构）
10. [x] J. 新增 `internal/service/container/info_cache_more_test.go`：`InvalidateStaticInfo` 静态快照重采 + `waitForInfo` 并发等待
11. [x] K. 新增 `internal/handler/container/query_handlers_test.go`：`intQuery`/`boolQuery`/`logQueryFromQuery`、query 错误透出回归（500 含底层原因）、缺参 400、`Runtime` 不可达分支
12. [x] L. 新增 `internal/service/settings/container/` 测试：`runtime_save_test.go`（sqlite KV 保存/重载/坏 JSON/默认值）、`engine_detect_more_test.go`（`endpointExists`、`AvailableEngines` 组合）、`pull_strategy_test.go`（归一化/校验/读写）
13. [x] M. 全量验证：`go build ./...`、`go test ./internal/...`、`go vet ./internal/...`，汇总三包覆盖率
14. [x] N. 收尾（不自动提交）：`git add` → `gvt bump --patch --set backend` → `gvt hook -t`（后台，勿并发），向用户汇报覆盖率结果并等待提交/推送指示（gvt 全部检查通过）

## 验收标准

- 上述测试全部通过，`go test ./internal/...` 全量绿（含 goleak）。
- 覆盖率提升：service/container ≥60%、handler/container ≥35%、settings/container ≥65%（目标值，以实际报数为准）。
- 不修改产品代码；测试注释中文；错误与数据双 nil 检查。
