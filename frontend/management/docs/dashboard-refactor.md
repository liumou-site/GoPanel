# 任务：仪表盘模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅仪表盘（Dashboard）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

仪表盘模块已完成 `views/Dashboard/` 目录化（含 `host/` 子目录），剩余问题：

1. 入口文件名为 `Index.tsx`，不符合「页面入口统一为 `index.tsx`」的规范；
2. **`UpgradeModal.tsx` 240 行**，逼近上限；
3. `views/Dashboard/host/PortList.tsx` 237 行，同样逼近上限；
4. 仪表盘数据获取（`getDashboard`）内联在页面组件内，未抽 hook。

目标：仪表盘完全符合规范，作为「已完成大部分拆分」模块的收口样板。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/Dashboard/Index.tsx`（105） | `views/Dashboard/index.tsx` | **改名**（保持目录内入口约定） |
| `views/Dashboard/UpgradeModal.tsx`（240） | `views/Dashboard/UpgradeModal.tsx` + `UpgradeFormFields.tsx` | **拆分**：表单字段 / 步骤区抽出 |
| `views/Dashboard/host/PortList.tsx`（237） | `views/Dashboard/host/PortList.tsx` + `PortListColumns.tsx` | **拆分**：列定义抽出 |
| `views/Dashboard/host/**`（其余 9 个文件） | 位置不变 | 仅按需微调，不动职责 |
| —（新增） | `src/hooks/useDashboard.ts` | **新增**：仪表盘聚合数据与加载状态 |

## 3. 拆分要点

### 3.1 `index.tsx`

- 保持 `PageTitle` + `StatCard` + `HostPanel` + `UpgradeModal` 的组合结构；
- 数据获取移入 `useDashboard`，页面只消费返回值。

### 3.2 `UpgradeModal.tsx`

- 保留 Modal 骨架与提交/进度编排；
- 表单字段与版本信息步骤抽到 `UpgradeFormFields.tsx`；
- 与「系统维护 → 软件升级」页共用能力时**不新建跨模块组件目录**，
  差异逻辑留在各自模块内。

### 3.3 `host/PortList.tsx`

- 列定义（端口 / 协议 / 进程 / 状态）抽到 `PortListColumns.tsx`。

## 4. 保持不变

- **路由 URL**：`#/dashboard/index` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/Dashboard/Index` → `@/views/Dashboard`；
- 接口层不动：`src/api/index.ts`；
- 类型层不动：`src/types/dashboard/**`；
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
