# 任务：应用商店模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅应用商店（store）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

应用商店模块为「页面 + 小写子目录」形态，子目录已相对规整，但存在超限与命名问题：

1. 页面入口平铺为 `views/manager/Store.tsx`（208 行）；
2. **2 个文件超 250 行硬约束**：`RepoPanel.tsx` 274 行、`InstalledPanel.tsx` 249 行（临界）；
3. 子目录内未抽出列定义与 hook。

目标：应用商店收敛为 `views/Store/`，超限文件拆分到位。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/Store.tsx`（208） | `views/Store/index.tsx` | 迁移 + Tab 编排 |
| `views/manager/store/RepoPanel.tsx`（274） | `views/Store/RepoPanel.tsx` + `RepoPanelForm.tsx` | **拆分**：仓库源表单抽出 |
| `views/manager/store/InstalledPanel.tsx`（249） | `views/Store/InstalledPanel.tsx` + `InstalledColumns.tsx` | **拆分**：列定义抽出，留出余量 |
| `views/manager/store/InstallDrawer.tsx`（191） | `views/Store/InstallDrawer.tsx` | 迁移 |
| `views/manager/store/DynamicOptionForm.tsx`（162） | `views/Store/DynamicOptionForm.tsx` | 迁移 |
| `views/manager/store/AppCard.tsx`（68） | `views/Store/AppCard.tsx` | 迁移 |
| `views/manager/store/store.css`（61） | `views/Store/store.css` | 迁移 |
| —（新增） | `src/hooks/useStore.ts` | **新增**：应用市场列表/同步/安装 |
| —（新增） | `src/hooks/useStoreRepos.ts` | **新增**：仓库源列表与增删改 |
| —（新增） | `src/hooks/useInstalledApps.ts` | **新增**：已安装应用列表/卸载/清理 |

## 3. 拆分要点

### 3.1 `RepoPanel.tsx`

- 保留仓库源列表与操作；
- 新增/编辑仓库源的 Modal 与字段抽到 `RepoPanelForm.tsx`；
- 数据逻辑抽到 `useStoreRepos.ts`。

### 3.2 `InstalledPanel.tsx`

- 列定义抽到 `InstalledColumns.tsx`；
- 数据逻辑抽到 `useInstalledApps.ts`。

### 3.3 Tab 编排

`index.tsx` 只保留 Tabs 编排（应用市场 / 仓库源 / 已安装）与刷新回调串联。

## 4. 保持不变

- **路由 URL**：`#/manager/store` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/Store` → `@/views/Store`；
- 接口层不动：`src/api/store.ts`；
- 类型层不动：`src/types/store/**`；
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
