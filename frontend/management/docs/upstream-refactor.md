# 任务：上游管理模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅上游管理（upstream）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

上游管理页目前是**单文件大页面**（`views/manager/Upstream.tsx` 255 行，已超 250 行硬约束），
列表、筛选、列定义、弹窗编排、表单全部堆在一个文件里：

1. 文件平铺在 `views/manager/` 下，不符合 `views/<模块>/` 目录规范；
2. 列定义 / 工具栏内联在页面组件内，未按 `<模块>Columns.tsx` / `<模块>Toolbar.tsx` 拆分；
3. 列表数据逻辑（分页、筛选、增删改、扫描节点）未抽到 `use<模块>` hook。

目标：`Upstream` 迁移为规范模块，作为「网站服务」域的迁移样板。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/Upstream.tsx`（255） | `views/Upstream/index.tsx` | **拆分**：数据逻辑抽到 hook，列/工具栏抽出 |
| `views/manager/UpstreamForm.tsx`（223） | `views/Upstream/UpstreamForm.tsx` | 迁移（若拆分后仍 > 250 行再拆字段） |
| —（新增） | `src/hooks/useUpstream.ts` | **新增**：列表/分页/筛选/增删改/节点扫描 |
| —（新增） | `views/Upstream/UpstreamColumns.tsx` | **新增**：表格列定义工厂函数 |
| —（新增） | `views/Upstream/UpstreamToolbar.tsx` | **新增**：搜索框与新增/刷新按钮 |
| —（新增） | `views/Upstream/upstream.css` | **新增**：仅当存在模块私有样式时创建，类名加 `upstream-` 前缀 |

## 3. 拆分要点

### 3.1 `useUpstream.ts`

承接现 `Upstream.tsx` 中的数据逻辑：

- 状态：`rows`、`loading`、`page`、`pageSize`、`total`、`keyword`；
- 操作：`load`（拉取上游列表）、`scan`（探测节点可用性）、分页与筛选状态设置；
- 返回值直接给 `index.tsx` 与 `UpstreamColumns` 使用。

### 3.2 `UpstreamColumns.tsx`

导出列定义工厂 `buildUpstreamColumns(props)`，入参为
`onEdit` / `onDelete` / `onScan` 等回调集合，返回 `ColumnsType<UpstreamItem>`；
时间列使用现成的 `formatDateTime`，不在模块级持有可变状态。

### 3.3 `UpstreamToolbar.tsx`

承载关键词输入、搜索、刷新、新增按钮，props 为受控值与回调；
不自行请求数据。

## 4. 保持不变

- **路由 URL**：`#/manager/upstream` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/Upstream` → `@/views/Upstream`；
- 接口层不动：`src/api/manager/upstream.ts`；
- 类型层不动：`src/types/manager/**`（项目既定嵌套约定）；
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
