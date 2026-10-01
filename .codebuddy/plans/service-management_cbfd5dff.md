---
name: service-management
overview: 实现服务管理模块：后端新建 webserver/service 域，基于 systemd（复用 sshmanager 的 nsenter/宿主机执行模式）提供可扩展服务清单（默认 nginx/caddy）的状态查询与完整生命周期控制（start/stop/restart/reload/enable/disable），前端新增管理页面展示状态并提供操作按钮，注册路由与菜单。
design:
  architecture:
    framework: react
  styleKeywords:
    - 管理后台
    - 卡片化
    - 状态色彩语义
  fontSystem:
    fontFamily: PingFang SC
    heading:
      size: 20px
      weight: 600
    subheading:
      size: 16px
      weight: 500
    body:
      size: 14px
      weight: 400
  colorSystem:
    primary:
      - "#1677FF"
    background:
      - "#F5F7FA"
      - "#FFFFFF"
    text:
      - "#1F2329"
      - "#86909C"
    functional:
      - "#00B42A"
      - "#F53F3F"
      - "#FF7D00"
todos:
  - id: backend-servicemgr-service
    content: 实现 internal/service/servicemgr：服务清单 catalog、环境探测、Status/ListStatus 状态查询与 lifecycle 全量 systemd 操作（含错误定义与超时控制）
    status: completed
  - id: backend-handler-route
    content: 实现 internal/handler/services（GET 批量状态、POST action 白名单操作），在 internal/server/server.go 注册 /manager/services 路由并补充 swagger 注解
    status: completed
  - id: frontend-api-types
    content: 创建前端 src/types/services/ 类型定义与 src/api/services.ts 接口封装（使用 @/ 别名导入）
    status: completed
  - id: frontend-services-page
    content: 创建 src/views/manager/Services.tsx 服务管理页面（状态卡片、刷新、操作二次确认）并在 router/index.tsx 与 menu.tsx 注册
    status: completed
  - id: verify-build-docs
    content: 验证：go vet/build 后端、前端 tsc 构建，运行 swag 重新生成 docs 文档并做接口联调检查
    status: completed
---

## 产品概述

在 GoPanel 中新增「服务管理」模块：集中查看和管理宿主机（或容器场景下宿主命名空间）中的 systemd 服务状态，首期覆盖 NGINX 与 Caddy，并设计为可扩展的服务清单，后续可加入 MySQL、Redis 等服务。

## 核心功能

- 服务列表：按后端可扩展服务清单展示各服务卡片/列表项，含显示名、是否安装、运行状态（running/inactive/failed）、开机自启状态、版本号
- 状态查看：一键刷新列表状态；检测 systemd 可用性，不可用时给出部署/权限提示（Hint）
- 生命周期操作：对已安装服务执行启动、停止、重启、重载配置、开启自启、关闭自启（systemd 全量管理操作），操作前二次确认，操作后自动刷新状态
- 环境自适应：宿主机直连执行；Docker 容器部署时经 nsenter 转发宿主机执行（与 SSH 管理/防火墙模块一致）
- 错误反馈：操作失败（如服务未安装、systemd 不可用、权限不足）返回明确中文错误信息
- 前端新增侧边菜单项「服务管理」及对应页面，风格与现有 manager 系列页面一致

## 技术栈

- 后端：Go + gin（现有栈），无持久化需求，数据结构定义在 service 域 `types.go`（遵循项目规范，不进 internal/model）
- 前端：React + TypeScript + antd（与 frontend/management 现有页面一致），跨目录导入使用 `@/` 别名
- 命令执行：复用 `firewall.Runner`（宿主机直连 / 容器 nsenter 双模式、Exists/FileExists）；若其不可跨包复用，则按 `sshmanager/service.go` 的 `run()`/`hasSystemd()` 模式在本域内实现

## 实现思路

1. 克隆 sshmanager 三件套模式新建 `internal/service/servicemgr/`：

- `catalog.go`：可扩展服务清单（名称、显示名、systemd unit 名候选、版本探测命令），首期注册 nginx、caddy，新增服务只需追加条目
- `service.go`：环境探测（`GOPANEL_HOST_ROOT`/`/host` + nsenter）、`hasSystemd()`、`Status(name)`（`systemctl is-active/is-enabled` + 版本读取）、`ListStatus()` 批量查询
- `lifecycle.go`：`Action(name, action)`，白名单校验 start/stop/restart/reload/enable/disable，定义 `ErrNotAvailable`/`ErrInvalidInput` 等错误

2. 新建 `internal/handler/services/`：`GET /`（批量状态）、`POST /:name/action`（服务操作），swagger 注解 + `response.OK()` 信封
3. `internal/server/server.go` 注册 `authed.Group("/manager/services")`（对齐 server.go:143 docker 注册模式）
4. 前端三件套：`src/types/services/` + `src/api/services.ts` + `src/views/manager/Services.tsx`，并在 `src/router/index.tsx` 与 `src/router/menu.tsx`（系统维护分组）注册

## 架构

```mermaid
graph LR
  UI[views/manager/Services.tsx] --> API[src/api/services.ts]
  API -->|/api/manager/services| H[handler/services]
  H --> S[servicemgr: catalog+status+lifecycle]
  S -->|宿主机直连| SYS[systemctl]
  S -->|容器模式 nsenter| HOST[宿主机 systemctl]
```

## 性能与可靠性

- 批量状态查询为顺序 systemctl 调用，服务数量少（个位数）且每命令设置超时（参考 sshmanager 模式），无 N+1 风险
- 所有操作参数（服务名、动作）做白名单校验，防止任意命令注入
- 服务清单收敛在 catalog 单文件，扩展新服务零侵入

## 设计风格

沿用 GoPanel 现有 manager 系列页面风格（antd 组件 + 现有暗色/亮色主题变量），不引入新设计体系。