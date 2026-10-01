# 任务：堡垒机模块目录规范化重构（已完成）

> 依据：[frontend-spec.md](./frontend-spec.md)
> 范围：**仅堡垒机（bastion）模块**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。
> 状态：**已完成**（随「前端全面重构」一次性落地，见 `refactor-status.md`）。

## 1. 背景与目标

堡垒机功能已开发完成（含「不记住凭据、连接时手动输入」能力），但前端文件组织不符合规范：

1. 页面文件平铺在 `views/manager/Bastion.tsx`，子组件放在小写目录 `views/manager/bastion/`，与规范的 `views/<模块>/`（PascalCase + `index.tsx` 入口）不一致；
2. 3 个源文件超过 **250 行**硬约束：`Bastion.tsx` 331 行、`ImportModal.tsx` 286 行、`HostForm.tsx` 276 行；
3. 数据逻辑（列表加载、分页、检测）堆在页面组件内，未按规范抽到 `use<模块>` hook。

目标：堡垒机迁移为符合规范的标准模块，并作为后续其他模块迁移的样板。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/Bastion.tsx`（331） | `views/Bastion/index.tsx` | **拆分**：数据逻辑抽到 hook |
| —（新增） | `src/hooks/useBastion.ts` | **新增**：列表/分页/筛选/检测数据逻辑 |
| `bastion/columns.tsx`（151） | `views/Bastion/BastionColumns.tsx` | 迁移 + 改名 |
| `bastion/Toolbar.tsx`（72） | `views/Bastion/BastionToolbar.tsx` | 迁移 + 改名 |
| `bastion/HostForm.tsx`（276） | `views/Bastion/HostForm.tsx` | **拆分**：凭据字段抽出 |
| —（新增） | `views/Bastion/HostFormFields.tsx` | **新增**：密码 / 密钥凭据字段组件 |
| `bastion/ConnectModal.tsx`（107） | `views/Bastion/ConnectModal.tsx` | 迁移 |
| `bastion/ImportModal.tsx`（286） | `views/Bastion/ImportModal.tsx` | **拆分**：选项表单与结果区抽出 |
| —（新增） | `views/Bastion/ImportOptionsForm.tsx` | **新增**：格式/统一凭据/分组策略等表单项 |
| —（新增） | `views/Bastion/ImportResult.tsx` | **新增**：警告 + 汇总 + 逐条结果表 |
| `bastion/ExportModal.tsx`（209） | `views/Bastion/ExportModal.tsx` | 迁移 |
| `bastion/SecurityModal.tsx`（79） | `views/Bastion/SecurityModal.tsx` | 迁移 |
| `bastion/SecurityPanel.tsx`（221） | `views/Bastion/SecurityPanel.tsx` | 迁移 |
| `bastion/Terminal.tsx`（154） | `views/Bastion/Terminal.tsx` | 迁移 |
| `bastion/bastion.css`（55） | `views/Bastion/bastion.css` | 迁移 |
| `bastion/terminal.css`（80） | `views/Bastion/terminal.css` | 迁移 |

## 3. 拆分要点

### 3.1 `useBastion.ts`

承接现 `Bastion.tsx` 中的数据逻辑并对外暴露：

- 状态：`rows`、`status`、`groups`、`loading`、`page`、`pageSize`、`total`、`keyword`、`groupFilter`、`checkingId`；
- 操作：`load`（并行拉取主机列表 / 堡垒机概览 / 分组）、`checkHost`（单台连通性检测）、分页与筛选状态设置；
- `index.tsx` 仅保留 UI 编排状态（表单弹窗、编辑对象、安全码门禁、连接目标）与回调串联。

### 3.2 `HostFormFields.tsx`

- 导出凭据字段组件，入参含 `authType`、`rememberOn`、`isEdit`；
- 内部渲染「登录密码」或「私钥内容 + 私钥口令」Form.Item（含现有的必填规则与 tooltip 逻辑）；
- `HostForm.tsx` 保留 Modal、基础字段（名称/地址/端口/用户）、认证方式、记住凭据开关。

### 3.3 `ImportOptionsForm.tsx` / `ImportResult.tsx`

- `ImportOptionsForm`：解析格式、登录用户、统一凭据、分组策略、统一备注、覆盖选项等全部 Form.Item（含 EMPTY_FORM 常量）；
- `ImportResult`：warnings 提示、汇总 Tag 行、逐条结果 Table（含 ACTION_MAP）；
- `ImportModal.tsx` 保留 Modal、Upload.Dragger、导入提交逻辑与子组件组合。

## 4. 保持不变

- **路由 URL**：`#/manager/bastion`（页面）与 `#/bastion/terminal/:id`（终端）均不变；
- 仅修改 `src/router/index.tsx` 中两处 lazy import 路径：
  - `@/views/manager/Bastion` → `@/views/Bastion`
  - `@/views/manager/bastion/Terminal` → `@/views/Bastion/Terminal`
- 接口层不动：`src/api/bastion.ts`、`src/api/bastionTransfer.ts`；
- 类型层不动：`src/types/bastion/{request.ts,response.ts,index.ts}`（项目既定嵌套约定）；
- 组件行为、文案、交互、样式规则一律不变。

## 5. 验收标准（全部达成）

- [x] `views/Bastion/` 下文件齐全，`index.tsx` 为页面入口；
- [x] 全部新文件 ≤ 250 行：`find src -name '*.ts*' -exec wc -l {} + | awk '$1 > 250'` 无输出；
- [x] `npm run typecheck` / `npm run lint` 通过；
- [x] 旧文件与旧目录（`views/manager/Bastion.tsx`、`views/manager/bastion/`）全部删除，全局无残留引用；
- [x] 路由 URL 不变（`#/manager/bastion`、`#/bastion/terminal/:id`），仅 lazy import 路径变化。

## 6. 执行步骤

1. 新建 `src/hooks/useBastion.ts`；
2. 新建 `views/Bastion/` 各文件（先迁移直接搬运的文件，再做拆分文件）；
3. 修改 `src/router/index.tsx` 两处 import 路径；
4. 删除旧文件；
5. typecheck + 行数检查 + 残留引用搜索，闭环验收。
