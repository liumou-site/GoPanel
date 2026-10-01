# 前端规范与重构任务书索引

> 目录定位：`frontend/management/docs`
> 生效范围：`frontend/management`（GoPanel 管理后台前端）

## 1. 文档清单

| 文档 | 作用 |
|---|---|
| [frontend-spec.md](./frontend-spec.md) | **规范正文**：技术栈、目录结构、命名、250 行硬约束、模块分工、类型/接口/样式规范、验收方式 |
| [bastion-refactor.md](./bastion-refactor.md) | 堡垒机重构任务书 —— **任务书样板**（结构、粒度、验收口径均以它为准） |
| 本文件 | 全部模块的**重构总览 + 执行顺序 + 验收口径** |
| `<模块>-refactor.md` | 各模块重构任务书，见下方清单 |

约定：新增模块重构任务书请**复制 `bastion-refactor.md` 的章节结构**，
并按本文件第 4 节的执行顺序编号，避免同一模块出现两份任务书。

## 2. 重构任务书清单

| # | 任务书 | 覆盖模块 | 路由 | 当前主要问题 |
|---|---|---|---|---|
| — | [bastion-refactor.md](./bastion-refactor.md) | 堡垒机 | `#/manager/bastion`、`#/bastion/terminal/:id` | 平铺页面 + 3 个超限文件（已作为样板） |
| 1 | [upstream-refactor.md](./upstream-refactor.md) | 上游管理 | `#/manager/upstream` | 单文件 255 行超限、无 Columns/Toolbar/hook |
| 2 | [proxy-refactor.md](./proxy-refactor.md) | 反向代理 | `#/manager/proxy` | 文件平铺 + 命名前缀不一致、无 hook |
| 3 | [certificate-refactor.md](./certificate-refactor.md) | SSL 证书 | `#/manager/certificate` | 页面 285 行超限、小写子目录、`columns.tsx` 无前缀 |
| 4 | [dns-refactor.md](./dns-refactor.md) | DNS 解析 | `#/manager/dns` | 页面平铺 + 账号子页面职责混杂 |
| 5 | [ssh-refactor.md](./ssh-refactor.md) | SSH 管理 | `#/manager/ssh` | 3 个文件超限/临界（293 / 256 / 250） |
| 6 | [firewall-refactor.md](./firewall-refactor.md) | 防火墙 | `#/manager/firewall` | 页面平铺、`RulesTab` 207 行无余量 |
| 7 | [ip-list-refactor.md](./ip-list-refactor.md) | IP 白名单 / 黑名单 | `#/manager/ip_whitelist`、`#/manager/ip_blacklist` | 两个单文件页，无拆分 |
| 8 | [store-refactor.md](./store-refactor.md) | 应用商店 | `#/manager/store` | `RepoPanel` 274 行超限、`InstalledPanel` 临界 |
| 9 | [docker-refactor.md](./docker-refactor.md) | Docker 管理 | `#/manager/docker` | 子文件无模块前缀、`ImagesTab` 245 行临界 |
| 10 | [hostnodes-port-refactor.md](./hostnodes-port-refactor.md) | 主机节点 / 端口监控 | `#/manager/hostnodes`、`#/manager/port` | 页面平铺、`columns.tsx` 无前缀 |
| 11 | [safe-entry-cors-refactor.md](./safe-entry-cors-refactor.md) | 安全入口 / 跨域设置 | `#/manager/safe_entry`、`#/manager/cors` | 单文件页，表单与数据逻辑未分离 |
| 12 | [services-upgrade-refactor.md](./services-upgrade-refactor.md) | 服务管理 / 软件升级 | `#/manager/services`、`#/manager/upgrade` | `Services` 248 行临界、升级双流程未拆 |
| 13 | [dashboard-refactor.md](./dashboard-refactor.md) | 仪表盘 | `#/dashboard/index` | 入口名为 `Index.tsx`、2 个文件临界 |
| 14 | [auth-entry-refactor.md](./auth-entry-refactor.md) | 登录 / 安装向导 / 改密 / 入口引导 | `#/login`、`#/setup`、`#/captcha`、`#/user/password`、`#/error/safe-entry` | 2 个超限文件（302 / 275）、目录大小写不一 |

> 「主要问题」一栏的行数为执行本任务书前的现状，执行后必须清零。

## 3. 全局硬约束（每份任务书都适用）

1. **单文件 ≤ 250 行**：`find src -name '*.ts*' -exec wc -l {} + | awk '$1 > 250'` 必须无输出；
2. **目录结构**：`views/<模块>/`（PascalCase）+ `index.tsx` 入口，模块内文件带模块前缀；
3. **分工**：数据逻辑进 `src/hooks/use<模块>.ts`，列定义进 `<模块>Columns.tsx`，
   工具栏进 `<模块>Toolbar.tsx`，表单进 `<模块>Form.tsx`（表单实例由页面创建并传入）；
4. **接口层**：`src/api/<模块>.ts` 扁平文件，统一走 `src/api/client.ts` 的 `request`；
5. **类型层**：`src/types/<模块>/{request,response,index}.ts` 嵌套约定不变；
6. **纯结构重构**：路由 URL、组件行为、文案、交互、样式规则一律不变；
7. **不新增文档**：除本目录任务书外不主动创建文档（规范第 9 节）。

## 4. 执行顺序

按「风险低 → 风险高、依赖少 → 依赖多」排序，每个模块**独立提交、独立验收**：

```
第 1 批（单文件列表页，模式统一，先立样板）
  1 upstream      → 2 proxy        → 7 ip-list
第 2 批（子目录已有雏形，补齐命名与 hook）
  3 certificate   → 6 firewall     → 9 docker       → 10 hostnodes-port
第 3 批（Tab 型多面板，拆分点多）
  5 ssh           → 8 store        → 4 dns          → 11 safe-entry-cors
第 4 批（系统域与认证入口，回归面大）
  12 services-upgrade → 13 dashboard → 14 auth-entry
```

堡垒机（样板）已完成，不再重复。

## 5. 每个模块的闭环验收口径

```bash
cd frontend/management
npm run typecheck                 # 必须通过
npm run lint                      # 零告警
find src -name '*.ts*' -exec wc -l {} + | awk '$1 > 250'   # 必须无输出
grep -rn "views/manager/<旧文件>" src                       # 必须无结果
```

外加：

- 路由 URL 与菜单 `src/router/menu.tsx` 保持一致，无死链；
- 页面功能、文案、交互、样式经人工验证无变化；
- 每个模块一次 PR，描述中引用对应任务书文件。

## 6. 全量进度

- [x] 堡垒机（样板）
- [ ] 1 上游管理
- [ ] 2 反向代理
- [ ] 3 SSL 证书
- [ ] 4 DNS 解析
- [ ] 5 SSH 管理
- [ ] 6 防火墙
- [ ] 7 IP 名单
- [ ] 8 应用商店
- [ ] 9 Docker 管理
- [ ] 10 主机节点 / 端口监控
- [ ] 11 安全入口 / 跨域设置
- [ ] 12 服务管理 / 软件升级
- [ ] 13 仪表盘
- [ ] 14 登录 / 安装向导 / 改密 / 入口引导
