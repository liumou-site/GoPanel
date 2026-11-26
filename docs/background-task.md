# 后台任务化规范与清单

> 背景：前端请求超时 **15 秒**（`frontend/management/src/api/client/index.ts`），
> 服务端 `WriteTimeout` 120 秒。任何可能超过 15 秒的操作，**同步执行必然失败**，
> 而且失败形态最糟：前端先超时，服务端还在跑（用户以为没成功，实际数据已经在改，
> 大文件还会被重复上传）。
>
> 本文回答两个问题：**哪些操作必须后台任务化**，以及**任务应该长什么样**。

## 一、判定标准

一个接口若命中以下任一条，就必须任务化（创建任务 → 立即返回 `task_id`）：

| 信号 | 说明 |
| --- | --- |
| 涉及网络下载 | 拉镜像、拉升级包、探测远端仓库（带宽不可控） |
| 涉及大文件读写 | 上传 / 解压 / 打包归档，GB 级数据 |
| 涉及外部命令 | `systemctl` / `docker compose` / 包管理器安装 |
| 涉及全盘扫描 | 遍历数据根统计层大小（`docker system df`） |
| 自身已有「放宽超时」 | 代码里出现 `timeout: 300000` 之类的前端特例 —— 那是在用超时换平安 |

反例（**不该**任务化）：单次 Docker API 查询、读一个配置文件、列一次目录。
这些接口的时间由本机 IO 决定，任务化只会让前端多轮一次，徒增复杂度。

## 二、已完成任务化的域

| 域 | 任务类型 | 说明 |
| --- | --- | --- |
| 应用商店安装 | `app` / `install` | 预拉取镜像单独成步，逐层进度可实时看 |
| 面板升级 | `upgrade` | 中途终止会留下半成品 → 不允许强制终止 |
| 证书签发 / 续期 | `certificate` | ACME 交互含 DNS 传播等待 |
| 容器 / 编排 | `docker` | 创建、镜像更新、编排更新、镜像 / 网络 / 卷清理、容器批量删除 |
| 宿主机服务安装 | `service` | 包管理器在线安装，输出逐行回传 |
| **镜像归档导入** | `docker` / `import` | 2GiB 上传 + 引擎解包数分钟（本次补齐） |
| **数据全量导出 / 导入** | `data` / `export`、`import` | 整个 `data/` 打包 / 解压，上限 1GB（本次补齐） |

## 三、仍需关注的同步接口

以下接口目前同步执行，**当前数据量下可接受，但属于「下一批候选」**：

| 接口 | 风险点 | 建议 |
| --- | --- | --- |
| `POST /manager/container/container_commit` | 层数据落盘，超时放宽到 300 秒 | 大容器提交时任务化 |
| `POST /manager/container/daemon_restart` | 备份 + 重启 + 等 API 恢复（最长 60 秒） | 任务化后进度更直观 |
| `GET /manager/container/container_export_all` | 全量容器配置打包 ZIP | 容器多时任务化 + 产物下载 |
| `GET /manager/container/image_update_check` | 远端逐镜像查询（60 秒） | 镜像多时任务化 |
| `POST /manager/container/compose_action` | `compose up` 可能拉镜像 | 已有 `compose_update` 任务，可复用 |

判断新的接口是否该加入清单，直接用第一节的表格对号入座即可。

## 四、任务日志：文件而非数据库列

任务日志曾经存在任务行的 `logs` 文本列里，问题有二：

1. 镜像拉取这类任务动辄上千行，`panel_task` 表被日志撑大；
2. 前端每轮询一次详情就要把全文读一遍，响应体随之膨胀。

现在日志一律落**文件**：

```
data/task-log/<任务ID>_<类型>.task     例如 3f2b…-…_docker.task
```

- 命名：任务 ID 在前保证唯一可检索，类型后缀让人一眼看出业务域；
- 写入：追加写，前端读文件即可实时渲染，**不必等任务结束**；
- 读取：`GET /tasks/:id/logs` 只回日志文本，可与详情接口分开、更高频轮询；
- 轮转：目录内默认保留 **200** 份，超出删最旧（`[task].max_log_files` /
  `GOPANEL_TASK_MAX_LOG_FILES` 可调），轮转落在任务结束边界，不在热路径上扫目录。

### 覆盖行协议

`Run(0)` 的逐层进度如果每来一个事件就写一行，几千行里全是 `10% / 50%`。
但日志是**追加写**的文件，不可能回头改中间某一行，于是约定一个行内协议：

```
\x1e<marker>\x1f<内容>
```

读取端按 `marker` 折叠 —— 同一 marker 只显示最后一次的内容，位置取首次出现处
（观感与「原地刷新」一致）。写入端在内存尾部窗口里命中时直接原地改写，窗口淘汰后
再追加新的覆盖行，两种路径读出来是同一行。

## 五、任务产物

长耗时任务的**结果**（全量备份 ZIP 等）写到：

```
data/task-artifact/<任务ID>_<类型>.<后缀>     例如 …_data.zip
```

- 产物随任务 ID 定位，前端凭 `task_id` 调下载接口取包；
- 启动时回收超过 24 小时的产物（产物是「一次性下载物」，不需要长期留存）；
- 任务记录被删除时，日志文件与产物一并清理。

## 六、新增一个后台任务的骨架

```go
id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
    Type:         taskdata.TypeDocker,          // 业务域
    Operate:      taskdata.OperateImport,       // 操作
    Name:         fmt.Sprintf(`导入镜像 [%s]`, name),
    ResourceUuid: `image-import`,               // 防重入粒度（同域同资源并发拒绝）
    ForceStop:    true,                         // 无害任务才开放强制终止
    OnFinish: func(*taskdata.Task) {            // 收尾（清临时文件 / 修正业务状态）
        _ = os.Remove(tmpPath)
    },
}, tasksvc.Step{Name: `加载镜像归档`, Fn: step}, ...)
```

步骤里用 `r.Logf` 写过程输出（进日志文件），`r.SetResult` 写对用户有结论的摘要
（进任务终态通知），`r.TaskID()` 拿任务 ID 定位产物。

**两条纪律**：

- 需要真正中断外部命令的步骤，必须把 `ctx` 传进底层调用（`exec.CommandContext`、
  Docker API 的 `ctx`），否则「强制终止」只是不再推进步骤，命令还在后台跑；
- 临时文件的所有权交给任务（`OnFinish` 里删）。请求句柄的 `defer` 在响应返回时
  就执行了，那时后台任务往往还没开始读文件。
