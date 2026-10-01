# 任务：服务管理与软件升级模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅服务管理（services）与软件升级（upgrade）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

两个「系统维护」页面均为单文件（`Services.tsx` 248 行、`Upgrade.tsx` 167 行）：

1. 文件平铺在 `views/manager/` 下；
2. `Services.tsx` 逼近 250 行上限，缺少拆分余量；
3. 升级页包含「在线升级」「手动上传」两套流程，逻辑可分离。

目标：两个模块分别收敛为 `views/Services/` 与 `views/Upgrade/`。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/Services.tsx`（248） | `views/Services/index.tsx` + `ServicesColumns.tsx` | **拆分**：列定义抽出，留出余量 |
| `views/manager/Upgrade.tsx`（167） | `views/Upgrade/index.tsx` + `OnlineUpgradeCard.tsx` | **拆分**：在线升级卡片抽出 |
| —（新增） | `src/hooks/useServices.ts` | **新增**：服务列表/状态/启停重载/自启 |
| —（新增） | `src/hooks/useUpgrade.ts` | **新增**：版本检查/下载/进度/重启 |
| —（新增） | `views/Upgrade/UpgradeUploadCard.tsx` | **新增**：手动上传升级包卡片 |
| —（新增） | `views/Services/ServicesToolbar.tsx` | **新增**：刷新与状态筛选工具栏 |

## 3. 拆分要点

### 3.1 `useServices.ts`

- 状态：`rows`、`loading`、`acting`（当前操作中的服务名）；
- 操作：`load`、`act`（start / stop / restart / reload）、`toggleAutoStart`；
- 生命周期操作前的二次确认仍由页面（或 `ServicesColumns` 的 Popconfirm）发起。

### 3.2 `useUpgrade.ts`

- 状态：`checking`、`current`（版本信息）、`latest`、`progress`、`downloading`；
- 操作：`check`、`download`、`restart`、`upload`（手动包）。

### 3.3 卡片拆分

在线升级与手动上传分别抽为 `OnlineUpgradeCard.tsx` / `UpgradeUploadCard.tsx`，
`index.tsx` 只做卡片组合。

## 4. 保持不变

- **路由 URL**：`#/manager/services`、`#/manager/upgrade` 均不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/Services` → `@/views/Services`，`@/views/manager/Upgrade` → `@/views/Upgrade`；
- 接口层不动：`src/api/services.ts`、`src/api/upgrade.ts`、`src/api/system.ts`；
- 类型层不动：`src/types/services/**`、`src/types/upgrade/**`；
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
