---
name: fix-listen-port-env
overview: 修复 GoPanel 端口配置未生效的缺陷：`-port` / `GOPANEL_PORT` / config.yaml 的 `server.port` 只被自研 viper 层解析（仅用于日志与自检），从未传给 webcore 框架，导致实际监听端口恒为 webcore 默认的 9999。方案是在 `webcore.Start` 前把最终端口以 `-p` 形式注入给 webcore，并同步测试与文档。
todos:
  - id: listen-port-inject
    content: 新增 application/listen_port.go 实现端口校验与 -p 注入
    status: completed
  - id: value-source
    content: 为启动参数增加取值来源记录（CLIConfig.sources 与 ValueSource）
    status: completed
  - id: wire-main-log
    content: main.go 接入端口注入，自检日志输出最终端口与来源
    status: completed
    dependencies:
      - listen-port-inject
      - value-source
  - id: listen-port-test
    content: 编写 listen_port_test.go 覆盖注入、跳过与非法端口场景
    status: completed
    dependencies:
      - listen-port-inject
  - id: docs-compose-sync
    content: 同步 README、config.yaml.sample、Dockerfile 与 compose 注释说明
    status: completed
    dependencies:
      - listen-port-inject
  - id: verify-all
    content: 运行 go vet/build/test 及 gvt hook 全量检查并通过
    status: completed
    dependencies:
      - wire-main-log
      - listen-port-test
      - docs-compose-sync
---

## 产品概述

容器化部署场景下，后端服务实际监听的端口与配置/环境变量声明的端口不一致：启动自检日志显示 `listen_port=12395`，而 webcore 内置 HTTP 服务实际监听 `[::]:9999`，导致健康检查、前端反向代理（均指向 12395）全部失败，管理后台无法访问。

## 核心功能

- 定位并修复「监听端口未按环境变量/配置文件生效」的缺陷，使 `GOPANEL_PORT`（及 config.yaml 中 `server.port`、命令行 `-port`）真正决定服务实际监听端口。
- 保持既有取值优先级不变：命令行参数 > 环境变量 > 配置文件 > 内置默认值；命令行显式指定 `-p/--port` 时以命令行参数为准，不被覆盖。
- 启动自检日志输出「最终生效的监听端口」及其取值来源（命令行/环境变量/配置文件/默认值），并基于最终端口做端口可用性自检，便于容器排障时第一屏即可定位问题。
- 同步修正 Dockerfile、docker-compose 模板、README 与 config.yaml.sample 中关于端口生效方式的说明，消除「文档称环境变量生效、实际不生效」的不一致。
- 端口取值非法（非数字或超出 1-65535）时给出明确告警并回退到框架默认端口，不导致启动解析崩溃。

## 技术栈

- 语言/框架：Go（沿用现有 `github.com/coscms/webcore` v0.13.3-0.20260904084537-b869c2f03094 与 spf13/viper、spf13/pflag/cobra）。
- 配置解析：复用 `application/cliconfig*.go` 现有 viper 四层取值体系（命令行 > 环境变量 > 配置文件 > 默认值）。
- 日志：复用 `backend/logger`（zap 结构化日志）。
- 测试：标准库 `testing`，不依赖宿主机环境。

## 根因（已读代码确认）

- GoPanel 自研参数层：`application/cliconfig_specs.go` 中 `port` 由 viper 解析（`GOPANEL_PORT` > `server.port` > 默认 `12395`），结果仅存于 `application.CLIConfig.Port`，全仓库只有 `application/startup_log.go` 消费它（打印日志 + 端口可绑定性自检），从未传给框架。
- webcore 实际监听端口：`library/config/cliconfig.go:59` 定义 `DefaultPort = 9999`，`:83` 通过 pflag 注册 `-p/--port`（默认 9999，且不读取 `GOPANEL_*` 环境变量）；`cmd/root.go:188` 用 `config.FromCLI().Address:Port` 组装监听地址。由于 `Execute()` 中 `InitFlag` 总会以默认值写入该变量，事先赋值 `CLIConfig.Port` 也会被覆盖。
- 因此仅设置 `GOPANEL_PORT` 的部署方式（`Dockerfile.backend` 的 CMD、`docker-compose/*.yml.template`）实际监听 9999；而 dev 编排因显式传了 `-p 12395` 一直正常，掩盖了该缺陷。

## 实现策略

在 `main.go` 调用 `webcore.Start` 之前，把自研参数层解析出的最终端口以 `-p` 形式注入 `os.Args`，交由 webcore 的 pflag 解析，从而在不侵入第三方框架、不改变其默认行为的前提下打通两条参数链路。

关键决策与理由：

1. 采用「注入 `-p`」而非直接赋值 `config.FromCLI().Port`：后者会被 `InitFlag` 的默认值覆盖，且依赖框架内部实现；注入命令行参数与现有 dev 编排（`command: ["-c","config/config.yaml","-p","12395"]`）的做法完全一致，属于已验证可行的路径。
2. 显式优先：若 `os.Args` 中已出现 `-p` / `-port` / `--port`（含 `=` 写法），则跳过注入，保证「命令行 > 环境变量 > 配置文件」的语义不被破坏。
3. 注入动作使用包级 `sync.Once` + 结果缓存，幂等且只发生一次；注入点位于所有「仅做管理动作后退出」的分支（`HandleService`/`HandleResetPassword`/`HandleSafeEntry`）之后，不影响 systemd 注册、密码重置等场景。
4. 核心逻辑拆为纯函数（输入 `[]string` 与端口，输出新参数列表与是否注入），便于不污染全局 `os.Args` 的单元测试。
5. 端口来源（cli/env/config/default）通过扩展 `commandSpec.lookup` 返回来源信息实现，避免重复实现取值逻辑（DRY），仅新增少量字段与方法。

## 性能与可靠性

- 纯启动期一次性的字符串解析与切片追加，无运行时开销、无热路径影响、无新增依赖。
- 端口校验（1-65535 的十进制数字）失败时不注入并输出 warn，保证进程仍能按框架默认端口启动，故障可观测而非崩溃。
- 不修改 webcore 代码与 `go.mod`，变更面集中在 `application` 包与文档，回归风险可控。

## 实现要点

- 复用既有工具函数：`cutFlag`（`application/cliconfig_env.go`）、`sliceHasFlag` / `sliceFlagValue`（`application/cliconfig_service.go`）、`toInt`（`application/cliconfig_types.go`），不新增重复解析逻辑。
- 日志字段命名沿用自检日志风格：`listen_port`（最终生效值）、`listen_port_source`（cli-env/config/default）、`listen_port_arg`（注入内容）。
- 端口可绑定性自检 `portAvailable` 改用最终生效端口。
- 文件行数遵循项目规范：单文件 250 行警告 / 300 行限制，测试文件 300 / 500；超出即拆文件，不使用白名单。
- 测试须隔离 `os.Args`（保存-恢复），并覆盖与 `extractStartupArgs` 的协同（注入的 `-p` 不应被自有参数解析误消费）。

## 架构设计

改动为单体内垂直修复，不引入新架构模式，数据流如下：

```mermaid
graph LR
A[os.Args / GOPANEL_PORT / config.yaml] --> B[application.CLIConfig 解析]
B --> C[ApplyListenPort 校验与注入 -p]
C --> D[webcore cobra/pflag -p --port]
D --> E[config.FromCLI Port]
E --> F[HTTP 服务监听 0.0.0.0:最终端口]
B --> G[LogStartup 输出最终端口与来源]
```

## 目录结构

```
GoPanel/
├── main.go                                  # [MODIFY] 在 LogStartup 之后、webcore.Start 之前调用 application.ApplyListenPort()
├── application/
│   ├── listen_port.go                       # [NEW] 端口同步核心：解析最终端口与来源、合法性校验、向 os.Args 注入 -p（幂等 + 缓存），纯函数便于测试；复用 cutFlag/sliceHasFlag/toInt
│   ├── listen_port_test.go                  # [NEW] 单测：无 -p 时注入、已显式 -p/--port/-port（含 = 写法）时跳过、非法端口不注入、os.Args 隔离与恢复
│   ├── cliconfig.go                         # [MODIFY] CLIConfig 新增 sources 字段与 ValueSource(name) 查询方法，供日志标注取值来源
│   ├── cliconfig_load.go                    # [MODIFY] load() 同时记录每个参数的取值来源（env/config/alias/default）
│   ├── cliconfig_specs.go                   # [MODIFY] commandSpec 增加带来源的取函数（lookupWithSource），lookup 复用其结果，避免逻辑重复
│   ├── startup_log.go                       # [MODIFY] 自检日志的 listen_port 改为最终生效端口，新增 listen_port_source；portAvailable 改用最终端口
│   └── cliconfig_args_test.go               # [MODIFY] 适配参数来源相关断言（如涉及）
├── README.md                                # [MODIFY] 端口参数表与说明补充：GOPANEL_PORT / server.port 会同步为实际监听端口，-p 优先级最高
├── README_docker.md                         # [MODIFY] 同步容器场景端口生效机制说明
├── config/config.yaml.sample                # [MODIFY] server.port 注释补充「等价于 -port / GOPANEL_PORT，并作为实际监听端口」
├── Dockerfile.backend                       # [MODIFY] 修正/校准端口说明注释，与修复后行为一致
└── docker-compose/                          # [MODIFY] 各模板与 dev 编排注释统一：说明显式 -p 与 GOPANEL_PORT 的等价关系
```

## Key Code Structures

```
// application/listen_port.go
// ApplyListenPort 将最终生效端口同步给 webcore 的监听参数（-p）。
// 幂等：仅首个调用执行注入；返回最终端口与来源，供启动自检日志使用。
func ApplyListenPort() (port string, source string)

// injectPortArgs 纯函数：当 args 未显式指定 -p/--port/-port 时，追加 -p port。
// 返回值 ok 表示发生了注入。
func injectPortArgs(args []string, port string) (result []string, ok bool)

// resolveListenPort 计算最终端口与来源（CLI -p 优先，其次 startup-args 的 env/config/default）。
func resolveListenPort(args []string) (port string, source string)
```