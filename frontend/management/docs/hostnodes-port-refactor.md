# 任务：主机节点与端口监控模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅主机节点（hostnodes）与端口监控（port）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

两个模块同属「主机资源」域，结构相似，均为「页面 + 小写子目录」：

1. 页面入口平铺为 `views/manager/HostNodes.tsx`（198 行）、`views/manager/Port.tsx`（211 行）；
2. 子目录内 `columns.tsx` 无模块前缀；`PortDetailDrawer.tsx`（99 行）平铺命名正确但未带模块前缀；
3. 未抽出数据逻辑 hook。

目标：两个模块分别收敛为 `views/HostNodes/` 与 `views/Port/`。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/HostNodes.tsx`（198） | `views/HostNodes/index.tsx` | **拆分**：数据逻辑抽到 hook |
| `views/manager/hostnodes/columns.tsx`（97） | `views/HostNodes/HostNodeColumns.tsx` | 迁移 + 改名 |
| `views/manager/hostnodes/HostNodeForm.tsx`（75） | `views/HostNodes/HostNodeForm.tsx` | 迁移 |
| `views/manager/hostnodes/hostnodes.css`（14） | `views/HostNodes/hostnodes.css` | 迁移 |
| `views/manager/Port.tsx`（211） | `views/Port/index.tsx` | **拆分**：数据逻辑抽到 hook |
| `views/manager/port/columns.tsx`（114） | `views/Port/PortColumns.tsx` | 迁移 + 改名 |
| `views/manager/port/PortDetailDrawer.tsx`（99） | `views/Port/PortDetailDrawer.tsx` | 迁移 |
| `views/manager/port/port.css`（33） | `views/Port/port.css` | 迁移 |
| —（新增） | `src/hooks/useHostNodes.ts` | **新增**：节点列表/分页/增删改/配置推送 |
| —（新增） | `src/hooks/usePorts.ts` | **新增**：端口列表/分页/筛选/详情 |
| —（新增） | `views/HostNodes/HostNodeToolbar.tsx` | **新增**：搜索与新增工具栏 |
| —（新增） | `views/Port/PortToolbar.tsx` | **新增**：搜索与刷新工具栏 |

## 3. 拆分要点

### 3.1 `useHostNodes.ts`

- 状态：`rows`、`loading`、分页、`keyword`；
- 操作：`load`、`remove`、`pushConfig`（配置推送）、分页与筛选状态设置。

### 3.2 `usePorts.ts`

- 状态：`rows`、`loading`、分页、`keyword`、`selected`（详情抽屉当前端口）；
- 操作：`load`、`openDetail` / `closeDetail`；
- 「端口是否已放行」的派生渲染仍在 `PortColumns.tsx` 内完成。

## 4. 保持不变

- **路由 URL**：`#/manager/hostnodes`、`#/manager/port` 均不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/HostNodes` → `@/views/HostNodes`，`@/views/manager/Port` → `@/views/Port`；
- 接口层不动：`src/api/hostnode.ts`、`src/api/port.ts`；
- 类型层不动：`src/types/host/**`、`src/types/port/**`；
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
