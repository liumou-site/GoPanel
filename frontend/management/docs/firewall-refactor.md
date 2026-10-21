# 任务：防火墙管理模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅防火墙（firewall）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

防火墙模块为「页面 + 小写子目录」形态：

1. 页面入口平铺为 `views/manager/Firewall.tsx`（170 行）；
2. 子目录 `views/manager/firewall/` 内含 `RulesTab.tsx`（207 行，临界）、
   `RuleFormModal.tsx`（138 行）；
3. 未抽出列定义与数据逻辑 hook。

目标：防火墙模块收敛为 `views/Firewall/`，为后续超过 250 行预留拆分位。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/Firewall.tsx`（170） | `views/Firewall/index.tsx` | 迁移 + 数据逻辑抽到 hook |
| `views/manager/firewall/RulesTab.tsx`（207） | `views/Firewall/RulesTab.tsx` + `RulesColumns.tsx` | **拆分**：列定义抽出，留出余量 |
| `views/manager/firewall/RuleFormModal.tsx`（138） | `views/Firewall/RuleFormModal.tsx` | 迁移 |
| `views/manager/firewall/firewall.css`（16） | `views/Firewall/firewall.css` | 迁移 |
| —（新增） | `src/hooks/useFirewall.ts` | **新增**：防火墙实现探测、状态与启停 |
| —（新增） | `src/hooks/useFirewallRules.ts` | **新增**：规则列表/分页/增删改 |

## 3. 拆分要点

### 3.1 `useFirewall.ts`

- 状态：`status`（实现类型 / 是否运行 / 版本）、`loading`；
- 操作：`load`（探测 + 读状态）、`toggle`（启停防火墙）。

### 3.2 `RulesTab.tsx`

- 列定义抽到 `RulesColumns.tsx`（含协议、端口、来源、动作等）；
- 数据逻辑抽到 `useFirewallRules.ts`；
- `RuleFormModal` 的 `FormInstance` 由 `RulesTab` 创建并传入。

## 4. 保持不变

- **路由 URL**：`#/manager/firewall` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/Firewall` → `@/views/Firewall`；
- 接口层不动：`src/api/firewall.ts`；
- 类型层不动：`src/types/firewall/**`；
- 组件行为、文案、交互、样式规则一律不变。


## 5. 验收标准

- [ ] 模块目录符合规范：`views/<模块>/` PascalCase + `index.tsx` 入口，模块内文件带模块前缀；
- [ ] `find src -name '*.ts*' -exec wc -l {} + | awk '$1 > 250'` **无输出**；
- [ ] `npm run typecheck` 通过、`npm run lint` 零告警；
- [ ] 旧文件与旧目录全部删除，全局无残留引用（`grep -rn "旧路径" src` 无结果）；
- [ ] 路由 URL 不变，页面功能、文案、交互、样式经验证无变化。


## 6. 执行步骤

1. 新建/调整目标模块目录，先搬运无需改动的文件（纯迁移）；
2. 新增 `use<模块>.ts` hook，把数据逻辑从页面组件搬出；
3. 抽出 Columns / Toolbar / FormFields 等子组件，把超限文件压到 250 行以内；
4. 修改 `src/router/index.tsx` 中的 lazy import 路径；
5. 删除旧文件与旧目录；
6. `npm run typecheck` + `npm run lint` + 行数检查 + 残留引用搜索，闭环验收。

> 闭环口径同 [bastion-refactor.md 第 6 节](./bastion-refactor.md#6-执行步骤)：
> 先迁移可直接搬运的文件 → 再做拆分 → 最后改 import 路径、删旧文件、
> 跑 typecheck + 行数检查 + 全局残留引用搜索。

## 7. 分页与多节点适配（2026-10-21）

### 7.1 接口分页

- `GET /firewall/rules`：新增 `page` / `size` / `exclude_docker`，响应补 `page` / `size` / `docker_filtered`；
- `GET /firewall/forwards`：新增 `page` / `size`，响应补 `page` / `size`；
- 口径：`page<1 → 1`，`size==0 → 20`，`size<0 → 不分页`（跨节点聚合用），`size>500 → 500`；
- Docker 自动规则由后端在分页前剔除（`exclude_docker=true`），否则会占掉页内名额、`total` 失真；
  分页不写进 `FirewallService.ListRules`，规则体检（`CheckRules`）仍走全量，避免只体检第一页。

### 7.2 前端文件

| 文件 | 职责 |
|---|---|
| `hooks/useFirewallRules.ts` | 规则列表：单节点后端分页 / 综合视图并行聚合 + 节点筛选 + 前端分页 / 删除按行节点 |
| `hooks/firewallRules.ts` | 筛选值类型、查询参数拼装、逐节点拉取、按节点过滤（纯逻辑，无 React 状态） |
| `hooks/useForwards.ts` | 转发列表：分页口径同上 + 引擎状态 + 按行启停 / 删除 |
| `views/Firewall/ForwardsColumns.tsx` | 转发列定义（含节点列、启停开关、删除） |
| `views/Firewall/ForwardsToolbar.tsx` | 转发工具栏（节点筛选 / 刷新 / 新增） |

### 7.3 综合视图约定

- 综合视图下拦截器不改写 URL，聚合与写操作显式使用 `/node/<uuid>/firewall/...`
  （`api/firewall.ts` 的 `...At` 变体），单节点模式仍走无前缀方法由拦截器补前缀；
- 表格首列为「节点」标签列，工具栏提供节点筛选（全部节点 / 本机 / 各受管节点）；
- 删除、启停按行所属节点执行；新增在弹窗内选择目标节点，并按该节点校验写权限（规则）
  或 socat 可用性（转发）；
- 规则体检按当前节点筛选值执行，未筛到具体节点时按钮禁用；
- 顶部防火墙状态卡片与转发引擎提示仅反映本机；
- 逐节点请求失败降级为空并在页面提示失败节点数，不阻断整体汇总。
